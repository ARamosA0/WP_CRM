// Package events defines the domain events modules use to talk to each
// other, without depending on the transport that carries them.
package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// MaxTextLen caps Type and PartitionKey, in bytes. Both go into database
// indexes, whose entries have a size limit; an event past it would make
// fan-out fail for every event after it.
const MaxTextLen = 256

// Event is something that happened in a module and that other modules may
// react to.
type Event struct {
	// ID identifies the event; handlers use it to ignore a repeated delivery.
	ID uuid.UUID
	// Type names what happened, as "<module>.<fact>".
	Type string
	// OrganizationID is the business the event belongs to, or uuid.Nil for
	// platform events.
	OrganizationID uuid.UUID
	// PartitionKey orders delivery: each handler gets the events of one
	// non-empty key one at a time, in publication order. Empty means no order.
	PartitionKey string
	OccurredAt   time.Time
	// Payload is the event data as JSON.
	Payload json.RawMessage
}

// Publisher publishes events. Implementations write them inside the
// transaction carried by ctx, so they are delivered only if it commits.
type Publisher interface {
	Publish(ctx context.Context, evs ...Event) error
}

// Handler reacts to an event. Delivery is at least once, so it must be
// idempotent. A returned error or a panic makes the delivery be retried.
type Handler func(ctx context.Context, ev Event) error

// New builds an event with a fresh ID, the current time and payload encoded
// as JSON.
func New(typ string, org uuid.UUID, partitionKey string, payload any) (Event, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return Event{}, fmt.Errorf("codificar el evento %q: %w", typ, err)
	}
	ev := Event{
		ID:             uuid.New(),
		Type:           typ,
		OrganizationID: org,
		PartitionKey:   partitionKey,
		OccurredAt:     time.Now().UTC(),
		Payload:        data,
	}
	return ev, ev.Validate()
}

// Validate reports whether ev can be published: it has an ID, a type, a
// time and a JSON payload, and its texts are valid UTF-8 without NUL bytes,
// which PostgreSQL text rejects.
func (ev Event) Validate() error {
	switch {
	case ev.ID == uuid.Nil:
		return errors.New("evento sin ID")
	case strings.TrimSpace(ev.Type) == "":
		return errors.New("evento sin tipo")
	case !storable(ev.Type):
		return fmt.Errorf("evento %s: el tipo no es UTF-8 válido o tiene bytes NUL", ev.ID)
	case len(ev.Type) > MaxTextLen:
		return fmt.Errorf("evento %s: el tipo supera %d bytes", ev.ID, MaxTextLen)
	case !storable(ev.PartitionKey):
		return fmt.Errorf("evento %s (%s): la clave de partición no es UTF-8 válido o tiene bytes NUL", ev.ID, ev.Type)
	case len(ev.PartitionKey) > MaxTextLen:
		return fmt.Errorf("evento %s (%s): la clave de partición supera %d bytes", ev.ID, ev.Type, MaxTextLen)
	case ev.OccurredAt.IsZero():
		return fmt.Errorf("evento %s (%s): sin fecha", ev.ID, ev.Type)
	case !json.Valid(ev.Payload):
		return fmt.Errorf("evento %s (%s): el contenido no es JSON válido", ev.ID, ev.Type)
	}
	return nil
}

func storable(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}
