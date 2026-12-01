// Package tx defines the unit of work that the application layer asks for,
// without depending on the database that provides it.
package tx

import (
	"context"

	"github.com/google/uuid"
)

// Runner runs a function inside a transaction. The transaction travels in
// the context given to fn, so the repositories called with that context join
// it. fn's changes are committed when it returns nil and rolled back when it
// returns an error or panics.
//
// A call made with a context that already carries a transaction joins it
// instead of opening another one: the outermost call commits or rolls back
// everything. There are no savepoints: if a nested call fails and the outer
// fn ignores its error, the outermost call still commits whatever was
// written, so callers must propagate errors.
//
// The context given to fn is valid only until the outermost call returns.
// Afterwards, work done with it fails with an error instead of running
// outside a transaction, so it must not be kept (for example, by a goroutine
// that outlives fn).
type Runner interface {
	// InTx runs fn in a transaction without an organization: business
	// tables protected by row-level security show no rows and reject writes.
	// A nested InTx keeps the organization of the outer transaction.
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
	// InOrgTx runs fn in a transaction scoped to orgID: business tables show
	// and accept only that organization's rows. orgID must not be uuid.Nil.
	// A nested InOrgTx must ask for the organization of the outer
	// transaction; any other organization, or an outer transaction without
	// one, is an error and fn does not run.
	InOrgTx(ctx context.Context, orgID uuid.UUID, fn func(ctx context.Context) error) error
}
