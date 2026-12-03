// Package jobs defines the scheduled jobs modules ask for, without depending
// on the storage that keeps them.
package jobs

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Job is work to run at RunAt.
type Job struct {
	Kind           string
	OrganizationID uuid.UUID
	RunAt          time.Time
	Payload        json.RawMessage
	DedupeKey      string
}

// Scheduler schedules and cancels jobs.
type Scheduler interface {
	Schedule(ctx context.Context, j Job) error
	Cancel(ctx context.Context, dedupeKey string) error
}
