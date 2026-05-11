package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/1garo/atlas/internal/job"
	"github.com/redis/go-redis/v9"
)

type Store struct {
	client        *redis.Client
	queueKey      string
	processingKey string
	delayedKey    string
	dlqKey        string
	jobKeyPrefix  string
}

func New(client *redis.Client, queueName string) *Store {
	return &Store{
		client:        client,
		queueKey:      queueName,
		processingKey: queueName + ":processing",
		delayedKey:    queueName + ":delayed",
		dlqKey:        queueName + ":dlq",
		jobKeyPrefix:  queueName + ":job:",
	}
}

func (s *Store) Client() *redis.Client {
	return s.client
}

func (s *Store) QueueKey() string {
	return s.queueKey
}

func (s *Store) QueueDepth(ctx context.Context) (int64, error) {
	return s.client.LLen(ctx, s.queueKey).Result()
}

func (s *Store) ProcessingKey() string {
	return s.processingKey
}

func (s *Store) ProcessingDepth(ctx context.Context) (int64, error) {
	return s.client.LLen(ctx, s.processingKey).Result()
}

func (s *Store) DelayedKey() string {
	return s.delayedKey
}

func (s *Store) DelayedDepth(ctx context.Context) (int64, error) {
	return s.client.ZCard(ctx, s.delayedKey).Result()
}

func (s *Store) DLQKey() string {
	return s.dlqKey
}

func (s *Store) DLQDepth(ctx context.Context) (int64, error) {
	return s.client.LLen(ctx, s.dlqKey).Result()
}

func (s *Store) JobKey(id string) string {
	return s.jobKeyPrefix + id
}

func (s *Store) CreateJob(ctx context.Context, j job.Job) (job.Job, error) {
	if err := s.saveJob(ctx, j); err != nil {
		return job.Job{}, err
	}
	if err := s.client.LPush(ctx, s.queueKey, j.ID).Err(); err != nil {
		return job.Job{}, err
	}
	return j, nil
}

func (s *Store) GetJob(ctx context.Context, id string) (job.Job, bool, error) {
	raw, err := s.client.Get(ctx, s.JobKey(id)).Bytes()
	if err != nil {
		if err == redis.Nil {
			return job.Job{}, false, nil
		}
		return job.Job{}, false, err
	}
	var j job.Job
	if err := json.Unmarshal(raw, &j); err != nil {
		return job.Job{}, false, err
	}
	return j, true, nil
}

func (s *Store) saveJob(ctx context.Context, j job.Job) error {
	buf, err := json.Marshal(j)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, s.JobKey(j.ID), buf, 0).Err()
}

func (s *Store) RemoveFromProcessing(ctx context.Context, id string) error {
	return s.client.LRem(ctx, s.processingKey, 1, id).Err()
}

func (s *Store) MarkProcessing(ctx context.Context, id string, now time.Time) (job.Job, error) {
	return s.mutateJob(ctx, id, func(j *job.Job) error {
		j.Status = job.StatusProcessing
		j.UpdatedAt = now.UTC()
		j.LastError = ""
		return nil
	})
}

func (s *Store) MarkSucceeded(ctx context.Context, id string, now time.Time) (job.Job, error) {
	return s.mutateJob(ctx, id, func(j *job.Job) error {
		j.Status = job.StatusSucceeded
		j.UpdatedAt = now.UTC()
		j.LastError = ""
		done := now.UTC()
		j.CompletedAt = &done
		j.NextRunAt = nil
		return nil
	})
}

func (s *Store) MarkRetrying(ctx context.Context, id string, retries int, err error, nextRun time.Time) (job.Job, error) {
	return s.mutateJob(ctx, id, func(j *job.Job) error {
		j.Status = job.StatusRetrying
		j.Retries = retries
		j.UpdatedAt = time.Now().UTC()
		j.LastError = err.Error()
		j.NextRunAt = &nextRun
		return nil
	})
}

func (s *Store) MarkDeadLettered(ctx context.Context, id string, err error, now time.Time) (job.Job, error) {
	j, err2 := s.mutateJob(ctx, id, func(j *job.Job) error {
		j.Status = job.StatusDeadLetter
		j.UpdatedAt = now.UTC()
		j.LastError = err.Error()
		return nil
	})
	if err2 != nil {
		return job.Job{}, err2
	}
	if err := s.client.LPush(ctx, s.dlqKey, id).Err(); err != nil {
		return job.Job{}, err
	}
	return j, nil
}

func (s *Store) RequeueDelayedDue(ctx context.Context, now time.Time) (int, error) {
	ids, err := s.client.ZRangeByScore(ctx, s.delayedKey, &redis.ZRangeBy{
		Min: "-inf",
		Max: strconv.FormatInt(now.UTC().UnixMilli(), 10),
	}).Result()
	if err != nil {
		return 0, err
	}
	moved := 0
	for _, id := range ids {
		if err := s.client.ZRem(ctx, s.delayedKey, id).Err(); err != nil {
			return moved, err
		}
		if _, err := s.mutateJob(ctx, id, func(j *job.Job) error {
			j.Status = job.StatusQueued
			j.UpdatedAt = now.UTC()
			j.NextRunAt = nil
			return nil
		}); err != nil {
			return moved, err
		}
		if err := s.client.LPush(ctx, s.queueKey, id).Err(); err != nil {
			return moved, err
		}
		moved++
	}
	return moved, nil
}

func (s *Store) ScheduleRetry(ctx context.Context, id string, due time.Time) error {
	return s.client.ZAdd(ctx, s.delayedKey, redis.Z{
		Score:  float64(due.UTC().UnixMilli()),
		Member: id,
	}).Err()
}

func (s *Store) RecoverProcessing(ctx context.Context) error {
	ids, err := s.client.LRange(ctx, s.processingKey, 0, -1).Result()
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	for _, id := range ids {
		if err := s.client.LPush(ctx, s.queueKey, id).Err(); err != nil {
			return err
		}
	}
	return s.client.Del(ctx, s.processingKey).Err()
}

func (s *Store) ClearProcessing(ctx context.Context) error {
	return s.client.Del(ctx, s.processingKey).Err()
}

func (s *Store) mutateJob(ctx context.Context, id string, fn func(*job.Job) error) (job.Job, error) {
	current, ok, err := s.GetJob(ctx, id)
	if err != nil {
		return job.Job{}, err
	}
	if !ok {
		return job.Job{}, fmt.Errorf("job %s not found", id)
	}
	if err := fn(&current); err != nil {
		return job.Job{}, err
	}
	if err := s.saveJob(ctx, current); err != nil {
		return job.Job{}, err
	}
	return current, nil
}
