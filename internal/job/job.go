package job

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Status string

const (
	StatusQueued     Status = "queued"
	StatusProcessing Status = "processing"
	StatusRetrying   Status = "retrying"
	StatusSucceeded  Status = "succeeded"
	StatusDeadLetter Status = "dead_lettered"
)

type Job struct {
	ID          string          `json:"id"`
	Type        string          `json:"type"`
	Payload     json.RawMessage `json:"payload"`
	Status      Status          `json:"status"`
	Retries     int             `json:"retries"`
	LastError   string          `json:"last_error,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	NextRunAt   *time.Time      `json:"next_run_at,omitempty"`
	CompletedAt *time.Time      `json:"completed_at,omitempty"`
}

type CreateRequest struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

var ErrInvalidJob = errors.New("invalid job")

func ValidateCreateRequest(req CreateRequest) error {
	req.Type = strings.TrimSpace(req.Type)
	if req.Type == "" {
		return fmt.Errorf("%w: type is required", ErrInvalidJob)
	}
	if len(req.Payload) == 0 {
		return fmt.Errorf("%w: payload is required", ErrInvalidJob)
	}
	if !json.Valid(req.Payload) {
		return fmt.Errorf("%w: payload must be valid JSON", ErrInvalidJob)
	}
	return nil
}

func New(jobType string, payload json.RawMessage, now time.Time) Job {
	return Job{
		ID:        newID(),
		Type:      strings.TrimSpace(jobType),
		Payload:   append(json.RawMessage(nil), payload...),
		Status:    StatusQueued,
		Retries:   0,
		CreatedAt: now.UTC(),
		UpdatedAt: now.UTC(),
	}
}

func newID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (j Job) Clone() Job {
	j.Payload = append(json.RawMessage(nil), j.Payload...)
	if j.NextRunAt != nil {
		next := *j.NextRunAt
		j.NextRunAt = &next
	}
	if j.CompletedAt != nil {
		done := *j.CompletedAt
		j.CompletedAt = &done
	}
	return j
}
