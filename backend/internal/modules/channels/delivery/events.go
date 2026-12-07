package delivery

import (
	"context"
	"encoding/json"
	"fmt"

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
