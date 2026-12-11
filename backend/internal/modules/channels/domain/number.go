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
	// LastEchoAt is when the phone last sent a message; zero if never.
	LastEchoAt time.Time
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
// gone PhoneIdleAfter without sending a message since it was connected.
func (n Number) PhoneIdle(now time.Time) bool {
	if n.Disconnected() {
		return false
	}
	last := n.ConnectedAt
	if n.LastEchoAt.After(last) {
		last = n.LastEchoAt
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
	// Reconnect replaces the disconnected number of n.OrganizationID with
	// n and its sealed access token. It returns ErrAlreadyConnected when
	// the business has no disconnected number, and ErrNumberTaken when
	// another business connected n.
	Reconnect(ctx context.Context, n Number, sealedToken []byte) error
	// ApplyReport applies to org's number what Meta reported, unless a
	// newer report or connection was already applied. changed is true when
	// the number went from connected to disconnected or back.
	ApplyReport(ctx context.Context, org uuid.UUID, r StateReport) (changed bool, err error)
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
