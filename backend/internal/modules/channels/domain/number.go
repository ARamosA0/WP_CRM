package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Number is the WhatsApp number a business connected.
type Number struct {
	OrganizationID     uuid.UUID
	WABAID             string
	PhoneNumberID      string
	DisplayPhoneNumber string
	VerifiedName       string
	ConnectedAt        time.Time
	// DisconnectedAt is when Meta disconnected the number; zero while it is
	// connected. DisconnectReason says why, as Meta says it.
	DisconnectedAt   time.Time
	DisconnectReason string
	// ReconnectedAt is when Meta last reported the account connected again
	// (ACCOUNT_RECONNECTED); zero if never.
	ReconnectedAt time.Time
	// LastEchoAt is when the phone last sent a message; zero if never.
	LastEchoAt time.Time
}

// Events about the connection of a business's number, published in the
// same transaction that changes it: EventDisconnected when Meta disconnects
// it, EventConnected when it is connected again, by Meta or by the owner.
// Their payload is a ConnectionChanged.
const (
	EventDisconnected = "canal.desconectado"
	EventConnected    = "canal.conectado"
)

// ConnectionChanged is the payload of EventDisconnected and EventConnected.
type ConnectionChanged struct {
	DisplayPhoneNumber string `json:"display_phone_number"`
	// Reason is why Meta disconnected the number (PRIMARY_INACTIVITY…), and
	// DisconnectedAt when; both empty in EventConnected.
	Reason         string    `json:"reason,omitempty"`
	DisconnectedAt time.Time `json:"disconnected_at,omitzero"`
}

// Disconnected reports whether Meta disconnected the number.
func (n Number) Disconnected() bool {
	return !n.DisconnectedAt.IsZero()
}

// PhoneIdleAfter is how long the phone may go without sending a message
// before NIMBRA warns: Meta disconnects the number when WhatsApp Business
// goes about 14 days without being opened, and a message sent from the
// phone is the only sign NIMBRA has that it was.
const PhoneIdleAfter = 10 * 24 * time.Hour

// PhoneIdle reports whether, at now, the phone of a connected number has
// gone PhoneIdleAfter without sending a message since it was connected or
// reconnected.
func (n Number) PhoneIdle(now time.Time) bool {
	if n.Disconnected() {
		return false
	}
	last := n.ConnectedAt
	for _, t := range []time.Time{n.ReconnectedAt, n.LastEchoAt} {
		if t.After(last) {
			last = t
		}
	}
	return now.Sub(last) >= PhoneIdleAfter
}

// ErrAlreadyConnected is returned when the business already has a number.
var ErrAlreadyConnected = errors.New("el negocio ya tiene un número conectado")

// ErrNumberTaken is returned when another business connected the number.
var ErrNumberTaken = errors.New("el número ya está conectado a otro negocio")

// NumberRepository keeps the connected numbers. It runs inside a
// transaction scoped to the business.
type NumberRepository interface {
	// Get returns the number of org; ok is false when it has none.
	Get(ctx context.Context, org uuid.UUID) (n Number, ok bool, err error)
	// Add stores n with its sealed access token. It returns
	// ErrAlreadyConnected or ErrNumberTaken when the business or the number
	// is already connected.
	Add(ctx context.Context, n Number, sealedToken []byte) error
	// Reconnect replaces the number of n.OrganizationID with n and its
	// sealed access token, after the owner completed Embedded Signup again,
	// and publishes EventConnected if it was disconnected. connectedAt is
	// the ConnectedAt the owner started from: if another reconnection
	// changed it meanwhile it returns ErrAlreadyConnected. A reconnection
	// Meta reported meanwhile does not count: the owner's number and token
	// stay. It returns ErrNumberTaken when another business connected n.
	Reconnect(ctx context.Context, n Number, sealedToken []byte, connectedAt time.Time) error
	// ApplyReport applies to org's number what Meta reported and, when the
	// number goes from connected to disconnected or back, publishes
	// EventDisconnected or EventConnected. Meta writes whole seconds: a
	// report of a second before the last one applied (or the connection)
	// changes nothing, and in the same second a disconnection wins, so the
	// result does not depend on the order the reports arrive in.
	ApplyReport(ctx context.Context, org uuid.UUID, r StateReport) error
	// RecordEcho keeps at as the time the phone of org's number last sent
	// a message, unless it already has a later one.
	RecordEcho(ctx context.Context, org uuid.UUID, at time.Time) error
}

// ErrMetaRejected is returned when Meta refuses a request: an expired or
// used code, or a token that does not reach the number.
var ErrMetaRejected = errors.New("la solicitud fue rechazada por Meta")

// Graph is the Graph API of Meta.
type Graph interface {
	// ExchangeCode exchanges the code of Embedded Signup for the business
	// access token.
	ExchangeCode(ctx context.Context, code string) (token string, err error)
	// PhoneNumber returns how the number phoneNumberID shows and the
	// business name Meta verified.
	PhoneNumber(ctx context.Context, phoneNumberID, token string) (display, verifiedName string, err error)
	// FirstPhoneNumber returns the id of the first number of the WhatsApp
	// Business Account wabaID, for when Embedded Signup did not report it.
	FirstPhoneNumber(ctx context.Context, wabaID, token string) (phoneNumberID string, err error)
	// SubscribeApp subscribes the app to the webhooks of the WhatsApp
	// Business Account wabaID.
	SubscribeApp(ctx context.Context, wabaID, token string) error
}

// TokenSealer encrypts access tokens bound to their business.
type TokenSealer interface {
	Seal(plaintext []byte, org uuid.UUID) ([]byte, error)
}
