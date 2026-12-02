// Package authctx carries the authenticated principal (who is calling, for
// which organization and with which role) in the request context.
package authctx

import (
	"context"

	"github.com/google/uuid"
)

// Principal is the authenticated caller of a request.
type Principal struct {
	UserID, OrganizationID uuid.UUID
	// Role is the caller's role in OrganizationID ("owner" or "seller").
	Role string
}

type key struct{}

// With returns a copy of ctx that carries p.
func With(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, key{}, p)
}

// From returns the principal carried by ctx, and false when there is none.
func From(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(key{}).(Principal)
	return p, ok
}
