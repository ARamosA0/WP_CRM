// Package domain holds the auth rules: passwords and session tokens.
package domain

import (
	"unicode/utf8"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

const (
	minPasswordRunes = 8
	maxPasswordRunes = 128
)

// ValidatePassword checks the length of p in runes: fewer than 8 is
// auth.password_too_short, more than 128 auth.password_too_long.
func ValidatePassword(p string) error {
	switch n := utf8.RuneCountInString(p); {
	case n < minPasswordRunes:
		return apperr.Invalid("auth.password_too_short", "La contraseña debe tener al menos 8 caracteres.")
	case n > maxPasswordRunes:
		return apperr.Invalid("auth.password_too_long", "La contraseña puede tener como máximo 128 caracteres.")
	}
	return nil
}
