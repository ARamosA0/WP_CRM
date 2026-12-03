package apperr_test

import (
	"fmt"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

// A function that returns a nil *apperr.Error as error yields a non-nil
// error holding a nil pointer. It must fail closed instead of panicking.
func TestKindOf_TypedNilIsInternal(t *testing.T) {
	var ae *apperr.Error
	var err error = ae
	if got := apperr.KindOf(err); got != apperr.KindInternal {
		t.Fatalf("KindOf(typed nil) = %v, want KindInternal", got)
	}
	if got := apperr.KindOf(fmt.Errorf("svc: %w", err)); got != apperr.KindInternal {
		t.Fatalf("KindOf(wrapped typed nil) = %v, want KindInternal", got)
	}
}

func TestError_NilReceiverHasPlaceholderText(t *testing.T) {
	var ae *apperr.Error
	if got := ae.Error(); got != "apperr: nil *Error" {
		t.Fatalf("Error() = %q, want %q", got, "apperr: nil *Error")
	}
}

func TestUnwrap_NilReceiverIsNil(t *testing.T) {
	var ae *apperr.Error
	if got := ae.Unwrap(); got != nil {
		t.Fatalf("Unwrap() = %v, want nil", got)
	}
}

func TestKind_FormatsAsName(t *testing.T) {
	cases := []struct {
		kind apperr.Kind
		want string
	}{
		{apperr.KindInternal, "internal"},
		{apperr.KindInvalid, "invalid"},
		{apperr.KindUnauthorized, "unauthorized"},
		{apperr.KindForbidden, "forbidden"},
		{apperr.KindNotFound, "not_found"},
		{apperr.KindConflict, "conflict"},
		{apperr.KindRateLimited, "rate_limited"},
		{apperr.Kind(99), "Kind(99)"},
		{apperr.Kind(-1), "Kind(-1)"},
	}
	for _, c := range cases {
		if got := fmt.Sprint(c.kind); got != c.want {
			t.Errorf("Kind %d prints %q, want %q", int(c.kind), got, c.want)
		}
	}
}
