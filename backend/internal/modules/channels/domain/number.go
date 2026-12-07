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
