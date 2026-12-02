// Package jobs implements jobs.Scheduler on PostgreSQL and the runner that
// executes scheduled and periodic jobs.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/jobs"
)

// ErrNoTransaction is returned by Schedule when ctx carries no transaction:
// a job written outside the caller's unit of work could run for changes
// that were rolled back.
var ErrNoTransaction = errors.New("programar tareas requiere una transacción en curso (InTx o InOrgTx)")

var _ jobs.Scheduler = (*Scheduler)(nil)

// Scheduler writes jobs inside the caller's transaction.
type Scheduler struct {
	m *database.TxManager
}

// NewScheduler returns a Scheduler that joins the transactions of m.
func NewScheduler(m *database.TxManager) *Scheduler {
	return &Scheduler{m: m}
}

// Schedule implements jobs.Scheduler. A job whose DedupeKey matches a
// pending job is ignored without error. An empty DedupeKey never matches.
func (s *Scheduler) Schedule(ctx context.Context, j jobs.Job) error {
	if !s.m.InTransaction(ctx) {
		return ErrNoTransaction
	}
	switch {
	case strings.TrimSpace(j.Kind) == "" || !storable(j.Kind):
		return errors.New("programar: tarea sin tipo o con un tipo que no es UTF-8 válido")
	case !storable(j.DedupeKey):
		return fmt.Errorf("programar %s: la clave no es UTF-8 válido o tiene bytes NUL", j.Kind)
	case j.RunAt.IsZero():
		return fmt.Errorf("programar %s: sin fecha", j.Kind)
	}
	payload := j.Payload
	if len(payload) == 0 {
		payload = json.RawMessage("null")
	}
	if !json.Valid(payload) {
		return fmt.Errorf("programar %s: el contenido no es JSON válido", j.Kind)
	}
	_, err := s.m.Q(ctx).Exec(ctx, `
		insert into scheduled_jobs (kind, organization_id, run_at, payload, dedupe_key, status, next_attempt_at)
		values ($1, nullif($2::uuid, '00000000-0000-0000-0000-000000000000'), $3, $4::jsonb, nullif($5, ''), 'pending', $3)
		on conflict (dedupe_key) where status = 'pending' do nothing`,
		j.Kind, j.OrganizationID, j.RunAt, string(payload), j.DedupeKey)
	if err != nil {
		return fmt.Errorf("programar %s: %w", j.Kind, err)
	}
	return nil
}

// Cancel implements jobs.Scheduler: the pending job with dedupeKey, if any,
// will not run, and the key is free to schedule again. It joins the
// transaction in ctx when there is one.
func (s *Scheduler) Cancel(ctx context.Context, dedupeKey string) error {
	if dedupeKey == "" {
		return errors.New("cancelar: clave vacía")
	}
	if _, err := s.m.Q(ctx).Exec(ctx,
		`update scheduled_jobs set status = 'canceled' where dedupe_key = $1 and status = 'pending'`,
		dedupeKey); err != nil {
		return fmt.Errorf("cancelar %q: %w", dedupeKey, err)
	}
	return nil
}
