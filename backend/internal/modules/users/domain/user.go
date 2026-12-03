// Package domain holds the users model: the person who signs in, identified
// by a normalized email.
package domain

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

const (
	// maxEmailLen is the longest address SMTP allows, in bytes.
	maxEmailLen  = 254
	maxNameRunes = 80
)

// NormalizeEmail trims s and lower-cases it. The result must have exactly one
// '@', a non-empty local part, a domain with at least one '.', no whitespace
// or control characters and at most 254 bytes; otherwise it is a
// user.email_invalid error.
func NormalizeEmail(s string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(s))
	local, domain, ok := strings.Cut(e, "@")
	if !ok || local == "" || !strings.Contains(domain, ".") || strings.Contains(domain, "@") ||
		len(e) > maxEmailLen || strings.ContainsFunc(e, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", apperr.Invalid("user.email_invalid", "El correo no es válido.")
	}
	return e, nil
}

// User is a person who can sign in.
type User struct {
	ID                        uuid.UUID
	Email, Name, PasswordHash string
	CreatedAt                 time.Time
}

// NewUser builds a User with a normalized email and a trimmed name of 1 to
// 80 runes (user.name_invalid).
func NewUser(id uuid.UUID, email, name, passwordHash string, now time.Time) (User, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return User{}, err
	}
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxNameRunes {
		return User{}, apperr.Invalid("user.name_invalid", "El nombre debe tener entre 1 y 80 caracteres.")
	}
	return User{ID: id, Email: email, Name: name, PasswordHash: passwordHash, CreatedAt: now}, nil
}

// Repository stores users.
type Repository interface {
	Create(ctx context.Context, u User) error
	GetByEmail(ctx context.Context, email string) (User, error)
	GetByID(ctx context.Context, id uuid.UUID) (User, error)
	SetPasswordHash(ctx context.Context, id uuid.UUID, hash string) error
}
