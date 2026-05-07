package processor

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/1garo/atlas/internal/job"
)

func TestProcessWithPolicy(t *testing.T) {
	t.Run("succeeds after forced retries", func(t *testing.T) {
		j := job.Job{
			Retries: 1,
			Payload: json.RawMessage(`{"failures_before_success":1}`),
		}
		if err := processWithPolicy(context.Background(), j, "test"); err != nil {
			t.Fatalf("expected success, got %v", err)
		}
	})

	t.Run("fails when forced", func(t *testing.T) {
		j := job.Job{
			Payload: json.RawMessage(`{"always_fail":true}`),
		}
		if err := processWithPolicy(context.Background(), j, "test"); err == nil {
			t.Fatal("expected failure")
		}
	})

	t.Run("honors work delay", func(t *testing.T) {
		j := job.Job{
			Payload: json.RawMessage(`{"work_ms":1}`),
		}
		start := time.Now()
		if err := processWithPolicy(context.Background(), j, "test"); err != nil {
			t.Fatalf("expected success, got %v", err)
		}
		if time.Since(start) < time.Millisecond {
			t.Fatal("expected at least a tiny delay")
		}
	})
}
