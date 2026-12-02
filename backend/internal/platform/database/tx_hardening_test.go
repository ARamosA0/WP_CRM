package database_test

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// singleConnPool returns an app_login pool with one connection, so every
// call reuses the same server session.
func singleConnPool(t *testing.T, db *testkit.DB) *pgxpool.Pool {
	t.Helper()
	u, err := url.Parse(db.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("pool_max_conns", "1")
	u.RawQuery = q.Encode()
	pool, err := database.Open(t.Context(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// A context kept after the outermost call returned must fail loudly, never
// fall back to the pool and run outside the finished transaction.
func TestQ_StaleContextAfterTxEnds_FailsWithErrTxClosed(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m := database.NewTxManager(db.App)
	a := uuid.New()
	for _, mode := range []string{"tras confirmar", "tras deshacer"} {
		t.Run(mode, func(t *testing.T) {
			var stale context.Context
			_ = m.InOrgTx(t.Context(), a, func(ctx context.Context) error {
				stale = ctx
				if mode == "tras deshacer" {
					return errors.New("x")
				}
				return nil
			})

			if _, err := m.Q(stale).Exec(stale, `select 1`); !errors.Is(err, pgx.ErrTxClosed) {
				t.Errorf("Q(ctx vencido).Exec: err = %v, want pgx.ErrTxClosed", err)
			}
			err := m.InTx(stale, func(ctx context.Context) error {
				var n int
				return m.Q(ctx).QueryRow(ctx, `select count(*) from rls_probe`).Scan(&n)
			})
			if !errors.Is(err, pgx.ErrTxClosed) {
				t.Errorf("InTx(ctx vencido): err = %v, want pgx.ErrTxClosed", err)
			}
		})
	}
}

// The rollback runs on a context detached from the caller's cancellation, so
// it succeeds and the result carries only fn's error.
func TestInTx_CanceledContext_RollbackDoesNotFailOnCancellation(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m := database.NewTxManager(db.App)
	a := uuid.New()
	errX := errors.New("x")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := m.InOrgTx(ctx, a, func(ctx context.Context) error {
		if _, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2)`, uuid.New(), a); err != nil {
			return err
		}
		cancel()
		return errX
	})
	if !errors.Is(err, errX) || errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want solo el error de la función (el rollback no debe fallar por la cancelación)", err)
	}
}

// Defense in depth: a raw session-level set_config left on a pooled
// connection must not give a later InTx an organization.
func TestInTx_IgnoresSessionLevelOrganization(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m := database.NewTxManager(singleConnPool(t, db))
	a := uuid.New()
	insertProbe(t, m, a)
	ctx := t.Context()
	if _, err := m.Q(ctx).Exec(ctx, `select set_config('app.organization_id', $1, false)`, a.String()); err != nil {
		t.Fatal(err)
	}
	// The only connection is poisoned: outside a transaction it sees org A.
	var poisoned int
	if err := m.Q(ctx).QueryRow(ctx, `select count(*) from rls_probe`).Scan(&poisoned); err != nil || poisoned != 1 {
		t.Fatalf("conexión envenenada ve %d filas (%v), want 1", poisoned, err)
	}

	n := -1
	err := m.InTx(ctx, func(ctx context.Context) error {
		return m.Q(ctx).QueryRow(ctx, `select count(*) from rls_probe`).Scan(&n)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("InTx sin negocio ve %d filas del negocio de la sesión, want 0", n)
	}
}
