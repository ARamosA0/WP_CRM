package delivery

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/messages"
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

// HandleStateReported applies what Meta reported about the connection of
// the business's number (application.EventStateReported).
func HandleStateReported(s *application.StateService) events.Handler {
	return func(ctx context.Context, ev events.Event) error {
		var r domain.StateReport
		if err := json.Unmarshal(ev.Payload, &r); err != nil {
			return fmt.Errorf("leer el evento %s: %w", ev.ID, err)
		}
		return s.ApplyReport(ctx, ev.OrganizationID, r)
	}
}

// HandlePhoneEcho keeps when the phone of the business's number last sent
// a message (messages.EventPhoneEcho).
func HandlePhoneEcho(s *application.StateService) events.Handler {
	return func(ctx context.Context, ev events.Event) error {
		var e messages.PhoneEcho
		if err := json.Unmarshal(ev.Payload, &e); err != nil {
			return fmt.Errorf("leer el evento %s: %w", ev.ID, err)
		}
		return s.RecordEcho(ctx, ev.OrganizationID, e)
	}
}

// HandleDisconnected emails the owners that Meta disconnected their number
// (application.EventDisconnected).
func HandleDisconnected(n *application.DisconnectionNotice) events.Handler {
	return func(ctx context.Context, ev events.Event) error {
		var c application.ConnectionChanged
		if err := json.Unmarshal(ev.Payload, &c); err != nil {
			return fmt.Errorf("leer el evento %s: %w", ev.ID, err)
		}
		return n.Send(ctx, ev.OrganizationID, c)
	}
}
