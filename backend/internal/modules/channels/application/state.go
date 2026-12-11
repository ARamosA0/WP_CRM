package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/tx"
)

// EventStateReported is published, for each business that connected a
// number of the account, when Meta reports that it disconnected or
// reconnected the account. Its payload is a domain.StateReport.
const EventStateReported = "canal.estado_informado"

// EventPhoneActivity is published, once per notification and business,
// when the phone of the business's number sent messages. Its payload is a
// PhoneActivity. One event, not one per message: only the latest matters,
// and a burst of messages must not queue a burst of work.
const EventPhoneActivity = "canal.actividad_celular"

// PhoneActivity is the payload of EventPhoneActivity.
type PhoneActivity struct {
	// At is when the phone sent the latest of those messages.
	At time.Time `json:"at"`
}

// The events about the connection of a number, re-exported for the
// modules that subscribe to them.
const (
	EventDisconnected = domain.EventDisconnected
	EventConnected    = domain.EventConnected
)

// StateService keeps the state of the connection of each number.
type StateService struct {
	numbers domain.NumberRepository
	txr     tx.Runner
}

// NewStateService returns a StateService over its ports.
func NewStateService(numbers domain.NumberRepository, txr tx.Runner) *StateService {
	return &StateService{numbers: numbers, txr: txr}
}

// ApplyReport applies to org's number what Meta reported; the repository
// announces the change, if any, in the same transaction.
func (s *StateService) ApplyReport(ctx context.Context, org uuid.UUID, r domain.StateReport) error {
	return s.txr.InOrgTx(ctx, org, func(ctx context.Context) error {
		return s.numbers.ApplyReport(ctx, org, r)
	})
}

// RecordActivity keeps when the phone of org's number last sent a message.
func (s *StateService) RecordActivity(ctx context.Context, org uuid.UUID, a PhoneActivity) error {
	return s.txr.InOrgTx(ctx, org, func(ctx context.Context) error {
		return s.numbers.RecordEcho(ctx, org, a.At)
	})
}

// partitionKey keeps the events about the connection of one business in
// order.
func partitionKey(org uuid.UUID) string {
	return "canal:" + org.String()
}
