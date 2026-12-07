package application

import (
	"context"
	"log/slog"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/messages"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/tx"
)

// Processor turns the stored notifications of Meta into messages of each
// business.
type Processor struct {
	inbox  domain.WebhookInbox
	owners domain.NumberOwners
	txr    tx.Runner
	pub    events.Publisher
	now    func() time.Time
	logger *slog.Logger
}

// NewProcessor returns a Processor over its ports.
func NewProcessor(inbox domain.WebhookInbox, owners domain.NumberOwners, txr tx.Runner, pub events.Publisher, now func() time.Time, logger *slog.Logger) *Processor {
	return &Processor{inbox: inbox, owners: owners, txr: txr, pub: pub, now: now, logger: logger}
}

// ProcessMetaWebhook reads the notification stored with webhookID and
// publishes messages.EventReceived, for the business that connected the
// number, for each message it carries, all in one transaction. A message
// to a number no business connected is dropped, and so is a notification
// that cannot be read or a message that cannot be announced: retrying
// would not change them, and one bad message must not lose the others.
func (p *Processor) ProcessMetaWebhook(ctx context.Context, webhookID int64) error {
	return p.txr.InTx(ctx, func(ctx context.Context) error {
		body, err := p.inbox.Load(ctx, webhookID)
		if err != nil {
			return err
		}
		msgs, err := domain.ParseMetaMessages(body, p.now())
		if err != nil {
			p.logger.Error("notificación de Meta descartada: no se puede leer", "webhook", webhookID, "error", err)
			return nil
		}
		for _, m := range msgs {
			org, ok, err := p.owners.OwnerOf(ctx, m.PhoneNumberID)
			if err != nil {
				return err
			}
			if !ok {
				p.logger.Warn("mensaje descartado: ningún negocio conectó el número",
					"webhook", webhookID, "phone_number_id", m.PhoneNumberID)
				continue
			}
			ev, err := events.New(messages.EventReceived, org, messages.PartitionKey(org, m.Contact), m)
			if err != nil {
				p.logger.Error("mensaje descartado: no se puede anunciar",
					"webhook", webhookID, "phone_number_id", m.PhoneNumberID, "error", err)
				continue
			}
			if err := p.pub.Publish(ctx, ev); err != nil {
				return err
			}
		}
		return nil
	})
}
