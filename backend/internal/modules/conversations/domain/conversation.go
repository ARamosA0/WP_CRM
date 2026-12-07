// Package domain holds the conversations model: the conversation of a
// business with each person and its messages.
package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Direction says who sent a message.
type Direction string

const (
	// Incoming is a message the person sent to the business.
	Incoming Direction = "in"
	// Outgoing is a message the business sent.
	Outgoing Direction = "out"
)

// Conversation is the chat of a business with one person.
type Conversation struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	// WhatsAppID identifies the person for this business (BSUID, or the
	// phone when WhatsApp sent none).
	WhatsAppID string
	// ContactPhone is empty when WhatsApp does not share it.
	ContactPhone  string
	ContactName   string
	LastMessageAt time.Time
	CreatedAt     time.Time
}

// Message is one message of a conversation.
type Message struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	ConversationID uuid.UUID
	// WAMID is WhatsApp's id of the message.
	WAMID     string
	Direction Direction
	// Type is WhatsApp's type: text, image, audio…
	Type string
	// Text is the body of a text or the caption of a media message.
	Text      string
	SentAt    time.Time
	CreatedAt time.Time
}

// Repository keeps the conversations, inside a transaction scoped to their
// business.
type Repository interface {
	// UpsertConversation returns the id of the conversation of c's business
	// with c.WhatsAppID, adding c when there is none. It keeps the latest
	// contact data and the latest message time. A conversation recorded by the
	// phone (no BSUID then) takes c.WhatsAppID when it comes with that phone.
	UpsertConversation(ctx context.Context, c Conversation) (uuid.UUID, error)
	// AddMessage stores m unless its business already has a message with
	// m.WAMID.
	AddMessage(ctx context.Context, m Message) error
	// List returns the conversations of the business, the most recent
	// first, each with its last message.
	List(ctx context.Context) ([]Summary, error)
	// Messages returns the messages of conversation id, oldest first; ok
	// is false when the business has no such conversation.
	Messages(ctx context.Context, id uuid.UUID) (ms []Message, ok bool, err error)
}

// Summary is a conversation as Chats lists it.
type Summary struct {
	Conversation
	LastMessage Message
}
