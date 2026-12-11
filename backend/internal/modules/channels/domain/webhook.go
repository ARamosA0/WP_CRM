// Package domain holds the channels model: the connected WhatsApp numbers
// and the notifications Meta sends about them.
package domain

import (
	"context"

	"github.com/google/uuid"
)

// WebhookInbox keeps the notifications Meta signed, exactly as they came.
type WebhookInbox interface {
	// Save stores body, the raw body of one notification, and returns the
	// id of the stored row. If the same body was already stored it stores
	// nothing and returns isNew false.
	Save(ctx context.Context, body []byte) (id int64, isNew bool, err error)
	// Load returns the body stored with id.
	Load(ctx context.Context, id int64) ([]byte, error)
}

// NumberOwners finds which business connected a number. It works without
// a business in the transaction: a webhook names only the number.
type NumberOwners interface {
	// OwnerOf returns the business that connected phoneNumberID; ok is
	// false when none did.
	OwnerOf(ctx context.Context, phoneNumberID string) (org uuid.UUID, ok bool, err error)
	// OwnersOfAccount returns the businesses that connected a number of
	// the WhatsApp Business Account wabaID.
	OwnersOfAccount(ctx context.Context, wabaID string) ([]uuid.UUID, error)
}
