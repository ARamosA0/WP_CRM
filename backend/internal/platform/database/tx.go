package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/tx"
)

// ErrNoOrganization is returned by InOrgTx when orgID is uuid.Nil: running
// without an organization must be asked for explicitly, with InTx.
var ErrNoOrganization = errors.New("InOrgTx requiere un negocio: organization_id vacío")

// ErrOrganizationMismatch is returned by a nested InOrgTx whose organization
// differs from the one of the transaction already in the context, or when
// that transaction has none. The running transaction keeps its organization.
var ErrOrganizationMismatch = errors.New("la transacción en curso pertenece a otro negocio o a ninguno")

// Querier runs SQL. Both pgx.Tx and *pgxpool.Pool satisfy it.
type Querier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

var (
	_ Querier   = (*pgxpool.Pool)(nil)
	_ Querier   = pgx.Tx(nil)
	_ tx.Runner = (*TxManager)(nil)
)

// rollbackTimeout bounds the rollback, which runs even when the caller's
// context is already canceled.
const rollbackTimeout = 5 * time.Second

// txKey is the context key of the transaction running on pool. Every manager
// over the same pool shares it, so adapters that hold their own manager join
// the caller's transaction; a manager over another pool (another role) never
// runs its queries on a connection that is not its own.
type txKey struct{ pool *pgxpool.Pool }

// txState is the transaction carried by the context.
type txState struct {
	tx  pgx.Tx
	org uuid.UUID // uuid.Nil when the transaction has no organization.
}

// TxManager implements tx.Runner over a pool. It holds no per-call state, so
// it is safe for concurrent use: each outermost call takes its own connection
// and transaction. The transaction in a context must not be used by several
// goroutines at once.
//
// Event handlers and periodic jobs must not be wrapped in InTx by whoever
// runs them (the event dispatcher, the job runner): a handler opens its own
// transaction, and its InOrgTx(org) inside an InTx without an organization
// would fail with ErrOrganizationMismatch.
type TxManager struct {
	pool *pgxpool.Pool
}

// NewTxManager returns a TxManager whose transactions run on pool.
func NewTxManager(pool *pgxpool.Pool) *TxManager {
	return &TxManager{pool: pool}
}

// Q returns the transaction carried by ctx, or the pool when there is none.
// Queries on the pool run without an organization.
//
// The context given to fn is valid only until the outermost call returns;
// afterwards its queries fail with pgx.ErrTxClosed and never run on the pool.
func (m *TxManager) Q(ctx context.Context) Querier {
	if st, ok := m.current(ctx); ok {
		return st.tx
	}
	return m.pool
}

// InTx implements tx.Runner.
func (m *TxManager) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := m.current(ctx); ok {
		return fn(ctx)
	}
	return m.run(ctx, uuid.Nil, fn)
}

// InOrgTx implements tx.Runner. It scopes the transaction with
// set_config('app.organization_id', orgID, true), which lasts until the
// transaction ends, so the setting never reaches the next user of the
// connection.
func (m *TxManager) InOrgTx(ctx context.Context, orgID uuid.UUID, fn func(ctx context.Context) error) error {
	if orgID == uuid.Nil {
		return ErrNoOrganization
	}
	if st, ok := m.current(ctx); ok {
		if st.org != orgID {
			return fmt.Errorf("%w (en curso: %s, pedido: %s)", ErrOrganizationMismatch, orgLabel(st.org), orgID)
		}
		return fn(ctx)
	}
	return m.run(ctx, orgID, fn)
}

// InTransaction reports whether ctx carries a transaction of this manager's
// pool, opened by InTx or InOrgTx. Code that must write inside the caller's
// unit of work, such as the event outbox, refuses to run without one.
func (m *TxManager) InTransaction(ctx context.Context) bool {
	_, ok := m.current(ctx)
	return ok
}

func (m *TxManager) current(ctx context.Context) (*txState, bool) {
	st, ok := ctx.Value(txKey{m.pool}).(*txState)
	return st, ok
}

// run opens the outermost transaction. It commits when fn returns nil and
// rolls back otherwise; on a panic it rolls back and lets the panic go on.
func (m *TxManager) run(ctx context.Context, org uuid.UUID, fn func(ctx context.Context) error) (err error) {
	t, err := m.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("iniciar la transacción: %w", err)
	}
	// Set before COMMIT: pgx closes the transaction even when COMMIT fails.
	committing := false
	defer func() {
		if committing {
			return
		}
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
		defer cancel()
		if rerr := t.Rollback(rctx); rerr != nil {
			err = errors.Join(err, fmt.Errorf("deshacer la transacción: %w", rerr))
		}
	}()

	// Always set, also to '' (no organization): a session-level value left
	// on the pooled connection by a raw set_config must not leak in.
	setting := ""
	if org != uuid.Nil {
		setting = org.String()
	}
	if _, err := t.Exec(ctx, `select set_config('app.organization_id', $1, true)`, setting); err != nil {
		return fmt.Errorf("fijar el negocio de la transacción: %w", err)
	}
	if err := fn(context.WithValue(ctx, txKey{m.pool}, &txState{tx: t, org: org})); err != nil {
		return err
	}
	committing = true
	if err := t.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar la transacción: %w", err)
	}
	return nil
}

func orgLabel(org uuid.UUID) string {
	if org == uuid.Nil {
		return "sin negocio"
	}
	return org.String()
}
