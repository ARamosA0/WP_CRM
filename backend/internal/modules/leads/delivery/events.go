// Package delivery is the entry point of the leads module: the events it
// handles.
package delivery

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/leads/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/messages"
)

// HandleMessageReceived makes whoever wrote a client of the business
// (messages.EventReceived).
func HandleMessageReceived(s *application.Service) events.Handler {
	return func(ctx context.Context, ev events.Event) error {
		var m messages.Received
		if err := json.Unmarshal(ev.Payload, &m); err != nil {
			return fmt.Errorf("leer el evento %s: %w", ev.ID, err)
		}
		return s.RecordContact(ctx, ev.OrganizationID, m.Contact, m.SentAt)
	}
}
