// Package messages is the contract of the WhatsApp messages between the
// modules: channels publishes them, leads and conversations consume them.
package messages

import "time"

// EventReceived is published by channels, for the business that owns the
// number, for each message a person wrote to it. Its partition key is
// PartitionKey(contact), so the messages of one person are handled in order.
const EventReceived = "mensaje.recibido"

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

// PartitionKey is the partition key of the messages of c.
func PartitionKey(c Contact) string {
	return "wa:" + c.WhatsAppID
}
