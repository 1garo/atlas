package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/1garo/atlas/internal/job"
	"github.com/1garo/atlas/internal/processor"
	"github.com/1garo/atlas/internal/store"
	"github.com/redis/go-redis/v9"
)

type Config struct {
	MaxRetries      int
	BackoffBase     time.Duration
	BackoffMax      time.Duration
	ReclaimInterval time.Duration
}

type Worker struct {
	store      *store.Store
	processors processor.Registry
	cfg        Config
	log        *slog.Logger
}

func New(st *store.Store, registry processor.Registry, cfg Config, log *slog.Logger) *Worker {
	if registry == nil {
		registry = processor.DefaultRegistry()
	}
	if log == nil {
		log = slog.Default()
	}
	return &Worker{
		store:      st,
		processors: registry,
		cfg:        cfg,
		log:        log,
	}
}

func (w *Worker) Run(ctx context.Context) error {
	if err := w.store.RecoverProcessing(ctx); err != nil {
		w.log.Warn("recover processing failed", "err", err)
	}

	reclaimTicker := time.NewTicker(w.cfg.ReclaimInterval)
	defer reclaimTicker.Stop()

	go w.reclaimLoop(ctx, reclaimTicker.C)

	var conn *redis.Client
	var err error
	for {
		conn = w.store.Client()
		err = conn.Ping(ctx).Err()
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return nil
		}
		w.log.Warn("redis not ready yet", "err", err)
		time.Sleep(1 * time.Second)
	}

	processCtx := context.Background()

	for {
		id, err := conn.BRPopLPush(ctx, w.store.QueueKey(), w.store.ProcessingKey(), 0).Result()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			w.log.Error("claim failed", "err", err)
			time.Sleep(500 * time.Millisecond)
			continue
		}
		if err := w.handleJob(processCtx, id); err != nil && !errors.Is(err, context.Canceled) {
			w.log.Error("job handling failed", "job_id", id, "err", err)
		}
	}
}

func (w *Worker) reclaimLoop(ctx context.Context, ticks <-chan time.Time) {
	if err := w.reclaimDue(ctx); err != nil {
		w.log.Warn("initial delayed queue drain failed", "err", err)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			if err := w.reclaimDue(ctx); err != nil {
				w.log.Warn("delayed queue drain failed", "err", err)
			}
		}
	}
}

func (w *Worker) reclaimDue(ctx context.Context) error {
	moved, err := w.store.RequeueDelayedDue(ctx, time.Now())
	if err != nil {
		return err
	}
	if moved > 0 {
		w.log.Info("requeued delayed jobs", "count", moved)
	}
	return nil
}

func (w *Worker) handleJob(ctx context.Context, id string) error {
	now := time.Now()
	defer func() {
		_ = w.store.RemoveFromProcessing(ctx, id)
	}()

	j, ok, err := w.store.GetJob(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("job %s not found", id)
	}

	if _, err := w.store.MarkProcessing(ctx, id, now); err != nil {
		return err
	}

	proc, ok := w.processors[j.Type]
	if !ok {
		return w.deadLetter(ctx, id, j, fmt.Errorf("unknown processor type %q", j.Type))
	}

	if err := proc.Process(ctx, j); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return w.failJob(ctx, id, j, err)
	}

	if _, err := w.store.MarkSucceeded(ctx, id, now); err != nil {
		return err
	}
	w.log.Info("job succeeded", "job_id", id, "type", j.Type)
	return nil
}

func (w *Worker) failJob(ctx context.Context, id string, j job.Job, cause error) error {
	nextRetries := j.Retries + 1
	if nextRetries > w.cfg.MaxRetries {
		return w.deadLetter(ctx, id, j, cause)
	}

	delay := w.backoffFor(nextRetries)
	due := time.Now().Add(delay)
	updated, err := w.store.MarkRetrying(ctx, id, nextRetries, cause, due)
	if err != nil {
		return err
	}
	if err := w.store.ScheduleRetry(ctx, id, due); err != nil {
		return err
	}
	w.log.Warn("job scheduled for retry", "job_id", id, "type", j.Type, "retries", updated.Retries, "delay", delay.String(), "err", cause)
	return nil
}

func (w *Worker) deadLetter(ctx context.Context, id string, j job.Job, cause error) error {
	if _, err := w.store.MarkDeadLettered(ctx, id, cause, time.Now()); err != nil {
		return err
	}
	w.log.Error("job dead-lettered", "job_id", id, "type", j.Type, "err", cause)
	return nil
}

func (w *Worker) backoffFor(retryCount int) time.Duration {
	if retryCount < 1 {
		retryCount = 1
	}
	delay := float64(w.cfg.BackoffBase) * math.Pow(2, float64(retryCount-1))
	if delay > float64(w.cfg.BackoffMax) {
		delay = float64(w.cfg.BackoffMax)
	}
	return time.Duration(delay)
}
