// Package messages is the contract of the WhatsApp messages between the
// modules: channels publishes them, leads and conversations consume them.
package messages

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/google/uuid"
)

// EventReceived is published by channels, for the business that owns the
// number, for each message a person wrote to it. Its partition key is
// PartitionKey(org, contact), so the messages of one person to one business
// are handled in order.
const EventReceived = "mensaje.recibido"

// EventPhoneEcho is published by channels, for the business that owns the
// number, for each message the business sent from the WhatsApp Business
// app of its phone (an echo).
const EventPhoneEcho = "mensaje.eco_celular"

// PhoneEcho is the payload of EventPhoneEcho.
type PhoneEcho struct {
	// WAMID is the id WhatsApp gave the message.
	WAMID string `json:"wamid"`
	// PhoneNumberID is the business number that sent it.
	PhoneNumberID string `json:"phone_number_id"`
	// SentAt is when it was sent, never later than when it reached NIMBRA.
	SentAt time.Time `json:"sent_at"`
}

// Received is the payload of EventReceived.
type Received struct {
	// WAMID is the id WhatsApp gave the message; it identifies it when Meta
	// delivers it again.
	WAMID string `json:"wamid"`
	// PhoneNumberID is the business number that received it.
	PhoneNumberID string  `json:"phone_number_id"`
	Contact       Contact `json:"contact"`
	// Type is WhatsApp's type: text, image, audio, video, document,
	// sticker, location, contacts, reaction, unsupported…
	Type string `json:"type"`
	// Text is the body of a text, or the caption of a photo, video or
	// document; empty otherwise.
	Text   string    `json:"text,omitempty"`
	SentAt time.Time `json:"sent_at"`
}

// Contact is the person who wrote.
type Contact struct {
	// WhatsAppID identifies the person for this business: the
	// business-scoped user id (BSUID) WhatsApp sends since 2026, or the
	// phone when there is none.
	WhatsAppID string `json:"whatsapp_id"`
	// Phone is empty when WhatsApp does not share it.
	Phone string `json:"phone,omitempty"`
	// ProfileName is the name the person set in WhatsApp.
	ProfileName string `json:"profile_name,omitempty"`
}

// maxIDInKey keeps a partition key within events.MaxTextLen (256 bytes):
// "wa:" + 36 + ":" + 216.
const maxIDInKey = 216

// PartitionKey is the partition key of the messages of c to the business
// org. It includes the business, so a delivery that fails for one business
// never holds back the messages of the same person to another. It uses the
// phone when WhatsApp shares it, so a person's messages with and without
// BSUID go in order. An id too long to fit (no real one is) is replaced by
// its SHA-256.
func PartitionKey(org uuid.UUID, c Contact) string {
	id := c.WhatsAppID
	if c.Phone != "" {
		id = c.Phone
	}
	if len(id) > maxIDInKey {
		sum := sha256.Sum256([]byte(id))
		id = "sha256:" + hex.EncodeToString(sum[:])
	}
	return "wa:" + org.String() + ":" + id
}
