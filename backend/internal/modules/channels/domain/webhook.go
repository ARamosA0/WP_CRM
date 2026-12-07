// Package domain holds the channels model: the connected WhatsApp numbers
// and the notifications Meta sends about them.
package domain

import "context"

// WebhookInbox keeps the notifications Meta signed, exactly as they came.
type WebhookInbox interface {
	// Save stores body, the raw body of one notification.
	Save(ctx context.Context, body []byte) error
}
