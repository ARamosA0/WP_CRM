package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/domain"
)

// UserRef is what auth needs to know about a user.
type UserRef struct {
	ID                        uuid.UUID
	Email, Name, PasswordHash string
}

// UserPort is the users module as seen by auth. cmd/api implements it.
type UserPort interface {
	Create(ctx context.Context, email, name, hash string) (UserRef, error)
	GetByEmail(ctx context.Context, email string) (UserRef, error)
	GetByID(ctx context.Context, id uuid.UUID) (UserRef, error)
	SetPasswordHash(ctx context.Context, id uuid.UUID, hash string) error
}

// MembershipRef is a user's role in an organization.
type MembershipRef struct {
	OrganizationID uuid.UUID
	Role           string
}

// OrganizationPort is the organizations module as seen by auth. cmd/api
// implements it.
type OrganizationPort interface {
	Create(ctx context.Context, id uuid.UUID, name, businessType, timezone string, owner uuid.UUID) error
	MembershipsOfUser(ctx context.Context, userID uuid.UUID) ([]MembershipRef, error)
}

// OrganizationRef is what auth shows about a business.
type OrganizationRef struct {
	ID                 uuid.UUID
	Name, BusinessType string
}

// OrganizationReader reads a business for the profile. cmd/api implements
// it.
type OrganizationReader interface {
	Get(ctx context.Context, id uuid.UUID) (OrganizationRef, error)
}

// Hasher hashes and verifies passwords.
type Hasher interface {
	Hash(p string) (string, error)
	Verify(p, hash string) (bool, error)
}

// SessionStore keeps sessions by the hash of their token.
type SessionStore interface {
	Create(ctx context.Context, s domain.StoredSession) error
	Get(ctx context.Context, tokenHash []byte) (domain.StoredSession, bool, error)
	Delete(ctx context.Context, tokenHash []byte) error
	DeleteAllOfUser(ctx context.Context, userID uuid.UUID) error
}

// AttemptStore keeps the failed login attempts per email.
type AttemptStore interface {
	Record(ctx context.Context, email string, at time.Time) error
	CountSince(ctx context.Context, email string, since time.Time) (int, error)
	Clear(ctx context.Context, email string) error
	// Reserve records an attempt only if fewer than limit are after since, and
	// returns its id and whether it was recorded. Concurrent calls for one
	// email decide one after the other.
	Reserve(ctx context.Context, email string, at, since time.Time, limit int) (id int64, reserved bool, err error)
	// Release removes the reserved attempt id.
	Release(ctx context.Context, id int64) error
}

// ResetStore keeps the password reset tokens by their hash.
type ResetStore interface {
	Create(ctx context.Context, tokenHash []byte, userID uuid.UUID, expiresAt time.Time) error
	// Consume atomically marks an unused, unexpired token as used and
	// returns its user; false otherwise.
	Consume(ctx context.Context, tokenHash []byte, now time.Time) (uuid.UUID, bool, error)
}
