// Package domain holds the leads model: the clients of a business.
package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Client is a person who wrote to the business.
type Client struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	// WhatsAppID identifies the person for this business (BSUID, or the
	// phone when WhatsApp sent none).
	WhatsAppID string
	// Phone is empty when WhatsApp does not share it.
	Phone       string
	ProfileName string
	// LastContactAt is when the person last wrote; the profile name is the
	// one of that message.
	LastContactAt time.Time
	CreatedAt     time.Time
}

// ClientRepository keeps the clients, inside a transaction scoped to their
// business.
type ClientRepository interface {
	// Upsert adds c, or, when the business already has a client with its
	// WhatsAppID, updates the phone and profile name WhatsApp now shares
	// without forgetting the ones it shared before. The profile name only
	// changes with a message newer than the last one seen. A client
	// recorded by its phone (no BSUID then) takes the BSUID when it comes
	// with that phone.
	Upsert(ctx context.Context, c Client) error
}
