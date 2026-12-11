package delivery

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
)

// HandleMetaWebhookReceived processes each notification the receptor
// stored (application.EventMetaWebhookReceived).
func HandleMetaWebhookReceived(p *application.Processor) events.Handler {
	return func(ctx context.Context, ev events.Event) error {
		var payload application.MetaWebhookReceived
		if err := json.Unmarshal(ev.Payload, &payload); err != nil {
			return fmt.Errorf("leer el evento %s: %w", ev.ID, err)
		}
		return p.ProcessMetaWebhook(ctx, payload.WebhookID)
	}
}

// handle decodes the payload of each event into a T and passes it, with
// the business of the event, to f.
func handle[T any](f func(ctx context.Context, org uuid.UUID, payload T) error) events.Handler {
	return func(ctx context.Context, ev events.Event) error {
		var payload T
		if err := json.Unmarshal(ev.Payload, &payload); err != nil {
			return fmt.Errorf("leer el evento %s: %w", ev.ID, err)
		}
		return f(ctx, ev.OrganizationID, payload)
	}
}

// HandleStateReported applies what Meta reported about the connection of
// the business's number (application.EventStateReported).
func HandleStateReported(s *application.StateService) events.Handler {
	return handle(s.ApplyReport)
}

// HandlePhoneActivity keeps when the phone of the business's number last
// sent a message (application.EventPhoneActivity).
func HandlePhoneActivity(s *application.StateService) events.Handler {
	return handle(s.RecordActivity)
}

// HandleDisconnected asks for one email to each owner of the business whose
// number Meta disconnected (application.EventDisconnected).
func HandleDisconnected(n *application.DisconnectionNotice) events.Handler {
	return handle(n.Fanout)
}

// HandleDisconnectionNotice sends the email to one owner
// (application.EventDisconnectionNotice).
func HandleDisconnectionNotice(n *application.DisconnectionNotice) events.Handler {
	return handle(n.Send)
}
