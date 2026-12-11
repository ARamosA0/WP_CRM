package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/messages"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/tx"
)

// EventStateReported is published, for each business that connected a
// number of the account, when Meta reports that it disconnected or
// reconnected the account. Its payload is a domain.StateReport.
const EventStateReported = "canal.estado_informado"

// EventDisconnected is published when Meta disconnects a business's
// number, and EventConnected when it is connected again. Their payload is
// a ConnectionChanged.
const (
	EventDisconnected = "canal.desconectado"
	EventConnected    = "canal.conectado"
)

// ConnectionChanged is the payload of EventDisconnected and EventConnected.
type ConnectionChanged struct {
	DisplayPhoneNumber string `json:"display_phone_number"`
	// Reason is why Meta disconnected the number (PRIMARY_INACTIVITY…);
	// empty in EventConnected.
	Reason string `json:"reason,omitempty"`
}

// StateService keeps the state of the connection of each number.
type StateService struct {
	numbers domain.NumberRepository
	txr     tx.Runner
	pub     events.Publisher
}

// NewStateService returns a StateService over its ports.
func NewStateService(numbers domain.NumberRepository, txr tx.Runner, pub events.Publisher) *StateService {
	return &StateService{numbers: numbers, txr: txr, pub: pub}
}

// ApplyReport applies to org's number what Meta reported and, when the
// number goes from connected to disconnected or back, publishes
// EventDisconnected or EventConnected, in the same transaction.
func (s *StateService) ApplyReport(ctx context.Context, org uuid.UUID, r domain.StateReport) error {
	return s.txr.InOrgTx(ctx, org, func(ctx context.Context) error {
		changed, err := s.numbers.ApplyReport(ctx, org, r)
		if err != nil || !changed {
			return err
		}
		n, _, err := s.numbers.Get(ctx, org)
		if err != nil {
			return err
		}
		eventType := EventConnected
		if n.Disconnected() {
			eventType = EventDisconnected
		}
		ev, err := events.New(eventType, org, partitionKey(org),
			ConnectionChanged{DisplayPhoneNumber: n.DisplayPhoneNumber, Reason: n.DisconnectReason})
		if err != nil {
			return fmt.Errorf("anunciar el cambio de la conexión: %w", err)
		}
		return s.pub.Publish(ctx, ev)
	})
}

// RecordEcho keeps the time the phone of org's number sent e.
func (s *StateService) RecordEcho(ctx context.Context, org uuid.UUID, e messages.PhoneEcho) error {
	return s.txr.InOrgTx(ctx, org, func(ctx context.Context) error {
		return s.numbers.RecordEcho(ctx, org, e.SentAt)
	})
}

// partitionKey keeps the events about the connection of one business in
// order.
func partitionKey(org uuid.UUID) string {
	return "canal:" + org.String()
}
