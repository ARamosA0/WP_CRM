package authctx_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
)

// Catches a With that drops the principal or a From that loses a field: the
// handlers would act with a zero user, organization or role.
func TestFrom_ReturnsThePrincipalGivenToWith(t *testing.T) {
	p := authctx.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: "owner"}
	got, ok := authctx.From(authctx.With(t.Context(), p))
	if !ok {
		t.Fatal("From no encontró el principal que se guardó con With")
	}
	if got != p {
		t.Fatalf("From = %+v, se esperaba %+v", got, p)
	}
}

// Catches a From that answers true for a request without a session (for
// example, by ignoring the ok of the type assertion): a handler would then
// trust a zero principal.
func TestFrom_BareContext_IsFalse(t *testing.T) {
	got, ok := authctx.From(context.Background())
	if ok {
		t.Fatalf("From en un contexto sin principal devolvió ok=true (%+v)", got)
	}
	if got != (authctx.Principal{}) {
		t.Fatalf("From en un contexto sin principal = %+v, se esperaba el valor cero", got)
	}
}

// Catches a With that mutates shared state instead of deriving a new
// context: a later With would change the principal seen through the parent.
func TestWith_InnerWinsAndParentKeepsItsPrincipal(t *testing.T) {
	a := authctx.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: "owner"}
	b := authctx.Principal{UserID: uuid.New(), OrganizationID: uuid.New(), Role: "seller"}
	parent := authctx.With(t.Context(), a)
	child := authctx.With(parent, b)

	if got, ok := authctx.From(child); !ok || got != b {
		t.Fatalf("From(hijo) = %+v, %v; se esperaba el principal interno %+v", got, ok, b)
	}
	if got, ok := authctx.From(parent); !ok || got != a {
		t.Fatalf("From(padre) = %+v, %v; el padre debía conservar %+v", got, ok, a)
	}
}
