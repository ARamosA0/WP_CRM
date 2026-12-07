// Package application holds the leads use cases: for now, turning whoever
// writes to the business into a client.
package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/leads/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/messages"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/tx"
)

// Service runs the leads use cases.
type Service struct {
	clients domain.ClientRepository
	txr     tx.Runner
	now     func() time.Time
}

// NewService returns a Service over clients.
func NewService(clients domain.ClientRepository, txr tx.Runner, now func() time.Time) *Service {
	return &Service{clients: clients, txr: txr, now: now}
}

// RecordContact makes c a client of org, once; at is when c wrote.
func (s *Service) RecordContact(ctx context.Context, org uuid.UUID, c messages.Contact, at time.Time) error {
	return s.txr.InOrgTx(ctx, org, func(ctx context.Context) error {
		return s.clients.Upsert(ctx, domain.Client{
			ID:             uuid.New(),
			OrganizationID: org,
			WhatsAppID:     c.WhatsAppID,
			Phone:          c.Phone,
			ProfileName:    c.ProfileName,
			LastContactAt:  at.UTC(),
			CreatedAt:      s.now().UTC(),
		})
	})
}
