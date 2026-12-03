package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

// The plan's test.
func TestValidatePassword(t *testing.T) {
	codeOf := func(err error) string {
		var ae *apperr.Error
		if errors.As(err, &ae) {
			return ae.Code
		}
		return ""
	}
	if codeOf(domain.ValidatePassword("1234567")) != "auth.password_too_short" {
		t.Fatal("7 runas")
	}
	if codeOf(domain.ValidatePassword(strings.Repeat("ñ", 129))) != "auth.password_too_long" {
		t.Fatal("129 runas")
	}
	if domain.ValidatePassword("ñandú2026") != nil {
		t.Fatal("válida rechazada")
	}
}

// Both limits with multi-byte runes. Catches counting bytes instead of runes
// (7 eñes are 14 bytes; 128 eñes are 256 bytes) and off-by-one errors at 8
// and 128.
func TestValidatePassword_LimitsCountRunes(t *testing.T) {
	cases := []struct {
		why, p, code string
	}{
		{"vacía", "", "auth.password_too_short"},
		{"7 eñes (14 bytes)", strings.Repeat("ñ", 7), "auth.password_too_short"},
		{"7 emojis (28 bytes)", strings.Repeat("🔑", 7), "auth.password_too_short"},
		{"8 eñes", strings.Repeat("ñ", 8), ""},
		{"8 letras", "abcdefgh", ""},
		{"128 eñes (256 bytes)", strings.Repeat("ñ", 128), ""},
		{"128 letras", strings.Repeat("a", 128), ""},
		{"129 letras", strings.Repeat("a", 129), "auth.password_too_long"},
		{"129 emojis", strings.Repeat("🔑", 129), "auth.password_too_long"},
	}
	for _, c := range cases {
		t.Run(c.why, func(t *testing.T) {
			err := domain.ValidatePassword(c.p)
			if c.code == "" {
				if err != nil {
					t.Fatalf("ValidatePassword(%s) = %v, se esperaba aceptarla", c.why, err)
				}
				return
			}
			ae, ok := errors.AsType[*apperr.Error](err)
			if !ok || ae == nil || ae.Kind != apperr.KindInvalid || ae.Code != c.code {
				t.Fatalf("ValidatePassword(%s) = %v, se esperaba *apperr.Error invalid con código %s", c.why, err, c.code)
			}
			if ae.Message == "" {
				t.Fatalf("ValidatePassword(%s): el error %s no tiene mensaje para el usuario", c.why, c.code)
			}
		})
	}
}
