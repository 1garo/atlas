package processor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/1garo/atlas/internal/job"
)

type Processor interface {
	Process(ctx context.Context, j job.Job) error
}

type Registry map[string]Processor

func DefaultRegistry() Registry {
	return Registry{
		"email_send":      EmailProcessor{},
		"fraud_check":     FraudProcessor{},
		"report_generate": ReportProcessor{},
	}
}

type failurePayload struct {
	AlwaysFail            bool `json:"always_fail"`
	FailuresBeforeSuccess int  `json:"failures_before_success"`
	WorkMS                int  `json:"work_ms"`
}

func processWithPolicy(ctx context.Context, j job.Job, label string) error {
	var payload failurePayload
	_ = json.Unmarshal(j.Payload, &payload)
	if payload.WorkMS > 0 {
		timer := time.NewTimer(time.Duration(payload.WorkMS) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	if payload.AlwaysFail {
		return errors.New(label + ": forced failure")
	}
	if j.Retries < payload.FailuresBeforeSuccess {
		return fmt.Errorf("%s: forced failure on attempt %d", label, j.Retries+1)
	}
	return nil
}

type EmailProcessor struct{}

func (EmailProcessor) Process(ctx context.Context, j job.Job) error {
	return processWithPolicy(ctx, j, "email_send")
}

type FraudProcessor struct{}

func (FraudProcessor) Process(ctx context.Context, j job.Job) error {
	return processWithPolicy(ctx, j, "fraud_check")
}

type ReportProcessor struct{}

func (ReportProcessor) Process(ctx context.Context, j job.Job) error {
	return processWithPolicy(ctx, j, "report_generate")
}
