// Package eventbus implements events.Publisher on PostgreSQL with a
// transactional outbox, and the dispatcher that delivers the events to
// their handlers with retries and per-partition ordering.
package eventbus

import (
	"context"
	"errors"
	"fmt"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
)

// ErrNoTransaction is returned by Publish when ctx carries no transaction:
// an event written outside the caller's unit of work could be delivered
// for changes that were rolled back.
var ErrNoTransaction = errors.New("publicar eventos requiere una transacción en curso (InTx o InOrgTx)")

var _ events.Publisher = (*Publisher)(nil)

// Publisher writes events to the outbox inside the caller's transaction.
type Publisher struct {
	m *database.TxManager
}

// NewPublisher returns a Publisher that joins the transactions of m.
func NewPublisher(m *database.TxManager) *Publisher {
	return &Publisher{m: m}
}

// Publish implements events.Publisher. It writes nothing unless every event
// is valid; the dispatcher sees them once the caller's transaction commits.
func (p *Publisher) Publish(ctx context.Context, evs ...events.Event) error {
	if len(evs) == 0 {
		return nil
	}
	if !p.m.InTransaction(ctx) {
		return ErrNoTransaction
	}
	for _, ev := range evs {
		if err := ev.Validate(); err != nil {
			return fmt.Errorf("publicar: %w", err)
		}
	}
	q := p.m.Q(ctx)
	for _, ev := range evs {
		if _, err := q.Exec(ctx, `
			insert into outbox_events (id, type, organization_id, partition_key, occurred_at, payload)
			values ($1, $2, nullif($3::uuid, '00000000-0000-0000-0000-000000000000'), $4, $5, $6::jsonb)`,
			ev.ID, ev.Type, ev.OrganizationID, ev.PartitionKey, ev.OccurredAt, string(ev.Payload)); err != nil {
			return fmt.Errorf("publicar el evento %s (%s): %w", ev.ID, ev.Type, err)
		}
	}
	return nil
}
