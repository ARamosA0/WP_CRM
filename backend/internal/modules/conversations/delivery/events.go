// Package delivery is the entry point of the conversations module: the
// events it handles and the Chats routes.
package delivery

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/messages"
)

// HandleMessageReceived keeps each message a person wrote in its
// conversation (messages.EventReceived).
func HandleMessageReceived(s *application.Service) events.Handler {
	return func(ctx context.Context, ev events.Event) error {
		var m messages.Received
		if err := json.Unmarshal(ev.Payload, &m); err != nil {
			return fmt.Errorf("leer el evento %s: %w", ev.ID, err)
		}
		return s.RecordIncoming(ctx, ev.OrganizationID, m)
	}
}
