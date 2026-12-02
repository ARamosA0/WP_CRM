package apperr_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

func TestKindOf_UnwrapsWrappedErrors(t *testing.T) {
	err := fmt.Errorf("repo: %w", apperr.NotFound("a.b", "c"))
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatal("no desenvuelve")
	}
	if apperr.KindOf(errors.New("x")) != apperr.KindInternal {
		t.Fatal("desconocido debe ser interno")
	}
}

func TestConstructors_SetKindCodeAndMessage(t *testing.T) {
	cases := []struct {
		name string
		ctor func(code, msg string) *apperr.Error
		kind apperr.Kind
	}{
		{"Invalid", apperr.Invalid, apperr.KindInvalid},
		{"Unauthorized", apperr.Unauthorized, apperr.KindUnauthorized},
		{"Forbidden", apperr.Forbidden, apperr.KindForbidden},
		{"NotFound", apperr.NotFound, apperr.KindNotFound},
		{"Conflict", apperr.Conflict, apperr.KindConflict},
		{"RateLimited", apperr.RateLimited, apperr.KindRateLimited},
	}
	for _, c := range cases {
		e := c.ctor("m.reason", "Mensaje")
		if e.Kind != c.kind || e.Code != "m.reason" || e.Message != "Mensaje" || e.Err != nil {
			t.Errorf("%s → %+v", c.name, e)
		}
		if apperr.KindOf(e) != c.kind {
			t.Errorf("%s: KindOf = %v, want %v", c.name, apperr.KindOf(e), c.kind)
		}
	}
}

// An Error built without a Kind must fail closed: treated as internal, so its
// message is never shown to the user.
func TestKind_ZeroValueIsInternal(t *testing.T) {
	var e apperr.Error
	if e.Kind != apperr.KindInternal {
		t.Fatalf("zero Kind = %v, want KindInternal", e.Kind)
	}
}

func TestError_StringIncludesCodeAndCause(t *testing.T) {
	if got := apperr.NotFound("a.b", "No existe").Error(); got != "a.b" {
		t.Errorf("sin causa: %q, want %q", got, "a.b")
	}
	e := &apperr.Error{Kind: apperr.KindConflict, Code: "a.taken", Message: "Ya existe", Err: errors.New("unique violation")}
	if got := e.Error(); got != "a.taken: unique violation" {
		t.Errorf("con causa: %q, want %q", got, "a.taken: unique violation")
	}
}

func TestError_UnwrapExposesCause(t *testing.T) {
	cause := errors.New("unique violation")
	e := &apperr.Error{Kind: apperr.KindConflict, Code: "a.taken", Err: cause}
	if !errors.Is(e, cause) {
		t.Fatal("errors.Is no encuentra la causa")
	}
	if !errors.Is(fmt.Errorf("svc: %w", e), cause) {
		t.Fatal("errors.Is no encuentra la causa a través de un envoltorio")
	}
}
