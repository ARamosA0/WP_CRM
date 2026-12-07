// Package application holds the channels use cases: receiving the
// notifications of Meta.
package application

import (
	"context"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
)

// Service runs the channels use cases.
type Service struct {
	inbox domain.WebhookInbox
}

// NewService returns a Service that keeps notifications in inbox.
func NewService(inbox domain.WebhookInbox) *Service {
	return &Service{inbox: inbox}
}

// ReceiveMetaWebhook keeps body, the raw body of a notification whose
// signature the caller already checked.
func (s *Service) ReceiveMetaWebhook(ctx context.Context, body []byte) error {
	return s.inbox.Save(ctx, body)
}
