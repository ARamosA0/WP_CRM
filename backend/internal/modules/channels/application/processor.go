package application

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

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

// ProcessMetaWebhook reads the notification stored with webhookID and, all
// in one transaction, publishes for the business that connected the number:
// messages.EventReceived for each message people wrote,
// EventPhoneActivity when the phone sent messages, and
// EventStateReported for each disconnection or reconnection of the
// account. A message to a number no business connected is dropped, and so
// is a notification that cannot be read or a message that cannot be
// announced: retrying would not change them, and one bad message must not
// lose the others.
func (p *Processor) ProcessMetaWebhook(ctx context.Context, webhookID int64) error {
	return p.txr.InTx(ctx, func(ctx context.Context) error {
		body, err := p.inbox.Load(ctx, webhookID)
		if err != nil {
			return err
		}
		received := p.now()
		msgs, err := domain.ParseMetaMessages(body, received)
		if err != nil {
			p.logger.Error("notificación de Meta descartada: no se puede leer", "webhook", webhookID, "error", err)
			return nil
		}
		if err := p.publishMessages(ctx, webhookID, msgs); err != nil {
			return err
		}
		reports, echoes, err := domain.ParseMetaConnection(body, received)
		if err != nil {
			p.logger.Error("estado de la conexión descartado: no se puede leer", "webhook", webhookID, "error", err)
			return nil
		}
		if err := p.publishActivity(ctx, webhookID, echoes); err != nil {
			return err
		}
		for _, r := range reports {
			orgs, err := p.owners.OwnersOfAccount(ctx, r.WABAID)
			if err != nil {
				return err
			}
			if len(orgs) == 0 {
				p.logger.Warn("estado de la conexión descartado: ningún negocio conectó la cuenta",
					"webhook", webhookID, "waba_id", r.WABAID)
			}
			for _, org := range orgs {
				if err := p.publish(ctx, webhookID, EventStateReported, org, partitionKey(org), r); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// publishActivity publishes EventPhoneActivity once for each business whose
// number sent some of echoes, with the time of the latest.
func (p *Processor) publishActivity(ctx context.Context, webhookID int64, echoes []domain.PhoneEcho) error {
	latest := map[string]time.Time{}
	var order []string
	for _, e := range echoes {
		at, seen := latest[e.PhoneNumberID]
		if !seen {
			order = append(order, e.PhoneNumberID)
		}
		if !seen || e.At.After(at) {
			latest[e.PhoneNumberID] = e.At
		}
	}
	for _, phoneNumberID := range order {
		org, ok, err := p.owners.OwnerOf(ctx, phoneNumberID)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if err := p.publish(ctx, webhookID, EventPhoneActivity, org, partitionKey(org), PhoneActivity{At: latest[phoneNumberID]}); err != nil {
			return err
		}
	}
	return nil
}

// publishMessages publishes messages.EventReceived for each message of
// msgs to a number some business connected.
func (p *Processor) publishMessages(ctx context.Context, webhookID int64, msgs []messages.Received) error {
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
		if err := p.publish(ctx, webhookID, messages.EventReceived, org, messages.PartitionKey(org, m.Contact), m); err != nil {
			return err
		}
	}
	return nil
}

// publish publishes an event of eventType for org. An event that cannot be
// built is logged and dropped: retrying would not change it.
func (p *Processor) publish(ctx context.Context, webhookID int64, eventType string, org uuid.UUID, key string, payload any) error {
	ev, err := events.New(eventType, org, key, payload)
	if err != nil {
		p.logger.Error("evento descartado: no se puede anunciar", "webhook", webhookID, "tipo", eventType, "error", err)
		return nil
	}
	return p.pub.Publish(ctx, ev)
}
