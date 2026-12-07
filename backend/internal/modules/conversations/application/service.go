// Package application holds the conversations use cases: keeping the
// messages people write and showing them in Chats.
package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/messages"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/tx"
)

// Service runs the conversations use cases.
type Service struct {
	repo domain.Repository
	txr  tx.Runner
	now  func() time.Time
}

// NewService returns a Service over repo.
func NewService(repo domain.Repository, txr tx.Runner, now func() time.Time) *Service {
	return &Service{repo: repo, txr: txr, now: now}
}

// List returns the conversations of the caller's business, the most recent
// first.
func (s *Service) List(ctx context.Context, p authctx.Principal) ([]domain.Summary, error) {
	var out []domain.Summary
	err := s.txr.InOrgTx(ctx, p.OrganizationID, func(ctx context.Context) error {
		var err error
		out, err = s.repo.List(ctx)
		return err
	})
	return out, err
}

// Messages returns the messages of conversation id of the caller's
// business, oldest first.
func (s *Service) Messages(ctx context.Context, p authctx.Principal, id uuid.UUID) ([]domain.Message, error) {
	var out []domain.Message
	err := s.txr.InOrgTx(ctx, p.OrganizationID, func(ctx context.Context) error {
		ms, ok, err := s.repo.Messages(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound()
		}
		out = ms
		return nil
	})
	return out, err
}

// ErrNotFound is the error of a conversation the business does not have.
func ErrNotFound() error {
	return apperr.NotFound("conversation.not_found", "La conversación no existe.")
}

// RecordIncoming keeps m, a message a person wrote to org, in its
// conversation with that person. A message already kept (same WAMID) is
// not kept again.
func (s *Service) RecordIncoming(ctx context.Context, org uuid.UUID, m messages.Received) error {
	now := s.now().UTC()
	return s.txr.InOrgTx(ctx, org, func(ctx context.Context) error {
		convID, err := s.repo.UpsertConversation(ctx, domain.Conversation{
			ID:             uuid.New(),
			OrganizationID: org,
			WhatsAppID:     m.Contact.WhatsAppID,
			ContactPhone:   m.Contact.Phone,
			ContactName:    m.Contact.ProfileName,
			LastMessageAt:  m.SentAt,
			CreatedAt:      now,
		})
		if err != nil {
			return err
		}
		return s.repo.AddMessage(ctx, domain.Message{
			ID:             uuid.New(),
			OrganizationID: org,
			ConversationID: convID,
			WAMID:          m.WAMID,
			Direction:      domain.Incoming,
			Type:           m.Type,
			Text:           m.Text,
			SentAt:         m.SentAt,
			CreatedAt:      now,
		})
	})
}
