// Package application holds the channels use cases: receiving the
// notifications of Meta.
package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/tx"
)

// EventMetaWebhookReceived is published, without a business, for each
// notification of Meta the receptor stored.
const EventMetaWebhookReceived = "webhook.meta_recibido"

// MetaWebhookReceived is the payload of EventMetaWebhookReceived.
type MetaWebhookReceived struct {
	// WebhookID is the id of the stored notification.
	WebhookID int64 `json:"webhook_id"`
}

// Service runs the channels use cases.
type Service struct {
	inbox domain.WebhookInbox
	txr   tx.Runner
	pub   events.Publisher
}

// NewService returns a Service that keeps notifications in inbox and
// announces them through pub, inside the transactions of txr.
func NewService(inbox domain.WebhookInbox, txr tx.Runner, pub events.Publisher) *Service {
	return &Service{inbox: inbox, txr: txr, pub: pub}
}

// ReceiveMetaWebhook keeps body, the raw body of a notification whose
// signature the caller already checked, and publishes
// EventMetaWebhookReceived in the same transaction. A notification already
// kept (Meta resends them) is neither stored nor announced again.
func (s *Service) ReceiveMetaWebhook(ctx context.Context, body []byte) error {
	return s.txr.InTx(ctx, func(ctx context.Context) error {
		id, isNew, err := s.inbox.Save(ctx, body)
		if err != nil || !isNew {
			return err
		}
		ev, err := events.New(EventMetaWebhookReceived, uuid.Nil, "", MetaWebhookReceived{WebhookID: id})
		if err != nil {
			return fmt.Errorf("anunciar el webhook de Meta: %w", err)
		}
		return s.pub.Publish(ctx, ev)
	})
}
