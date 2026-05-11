package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"time"

	"github.com/1garo/atlas/internal/job"
	"github.com/1garo/atlas/internal/metrics"
	"github.com/1garo/atlas/internal/processor"
	"github.com/1garo/atlas/internal/store"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
)

type Config struct {
	MaxRetries      int
	BackoffBase     time.Duration
	BackoffMax      time.Duration
	ReclaimInterval time.Duration
	MetricsAddr     string
	MetricsInterval time.Duration
}

type Worker struct {
	store      *store.Store
	processors processor.Registry
	cfg        Config
	log        *slog.Logger
	metrics    *metrics.Metrics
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
		metrics:    metrics.Default(),
	}
}

func (w *Worker) Run(ctx context.Context) error {
	if err := w.startMonitoring(ctx); err != nil {
		return err
	}

	metrics.StartQueueSampler(ctx, w.log, w.store, w.metrics, w.store.QueueKey(), w.cfg.MetricsInterval)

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

func (w *Worker) startMonitoring(ctx context.Context) error {
	if w.cfg.MetricsAddr == "" {
		return nil
	}

	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("GET /healthz", func(wr http.ResponseWriter, r *http.Request) {
		writeMonitoringJSON(wr, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(wr http.ResponseWriter, r *http.Request) {
		if err := w.store.Client().Ping(r.Context()).Err(); err != nil {
			writeMonitoringJSON(wr, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
			return
		}
		writeMonitoringJSON(wr, http.StatusOK, map[string]string{"status": "ready"})
	})

	ln, err := net.Listen("tcp", w.cfg.MetricsAddr)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	go func() {
		w.log.Info("worker monitoring listening", "addr", w.cfg.MetricsAddr)
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			w.log.Error("worker monitoring stopped with error", "err", err)
		}
	}()

	return nil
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
	startedAt := time.Now()

	proc, ok := w.processors[j.Type]
	if !ok {
		return w.deadLetter(ctx, id, j, fmt.Errorf("unknown processor type %q", j.Type), startedAt)
	}

	if err := proc.Process(ctx, j); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return w.failJob(ctx, id, j, err, startedAt)
	}

	if _, err := w.store.MarkSucceeded(ctx, id, now); err != nil {
		return err
	}
	w.metrics.ObserveJobEvent("succeeded", j.Type)
	w.metrics.ObserveJobProcessing("success", j.Type, time.Since(startedAt))
	w.log.Info("job succeeded", "job_id", id, "type", j.Type)
	return nil
}

func (w *Worker) failJob(ctx context.Context, id string, j job.Job, cause error, startedAt time.Time) error {
	nextRetries := j.Retries + 1
	if nextRetries > w.cfg.MaxRetries {
		return w.deadLetter(ctx, id, j, cause, startedAt)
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
	w.metrics.ObserveJobEvent("retrying", j.Type)
	w.metrics.ObserveJobProcessing("retry", j.Type, time.Since(startedAt))
	w.log.Warn("job scheduled for retry", "job_id", id, "type", j.Type, "retries", updated.Retries, "delay", delay.String(), "err", cause)
	return nil
}

func (w *Worker) deadLetter(ctx context.Context, id string, j job.Job, cause error, startedAt time.Time) error {
	if _, err := w.store.MarkDeadLettered(ctx, id, cause, time.Now()); err != nil {
		return err
	}
	w.metrics.ObserveJobEvent("dead_lettered", j.Type)
	w.metrics.ObserveJobProcessing("dead_letter", j.Type, time.Since(startedAt))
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

func writeMonitoringJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
