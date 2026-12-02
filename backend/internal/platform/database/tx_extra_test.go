package database_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

func TestInOrgTx_NilOrganization_IsRejected(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	m := database.NewTxManager(db.App)
	cases := map[string]func(fn func(context.Context) error) error{
		"en el nivel superior": func(fn func(context.Context) error) error {
			return m.InOrgTx(t.Context(), uuid.Nil, fn)
		},
		// The outer transaction has no organization either, so an equality
		// check alone would let this one through.
		"anidado en un InTx": func(fn func(context.Context) error) error {
			return m.InTx(t.Context(), func(ctx context.Context) error {
				return m.InOrgTx(ctx, uuid.Nil, fn)
			})
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			called := false
			err := run(func(context.Context) error { called = true; return nil })
			if !errors.Is(err, database.ErrNoOrganization) {
				t.Fatalf("err = %v, want ErrNoOrganization", err)
			}
			if called {
				t.Fatal("la función corrió sin negocio")
			}
		})
	}
}

// A nested InOrgTx with another organization, or inside an InTx that has
// none, never switches the organization of the running transaction.
func TestNestedInOrgTx_Mismatch_ReturnsErrorWithoutRunningFn(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	m := database.NewTxManager(db.App)
	a, b := uuid.New(), uuid.New()
	cases := map[string]func(inner func(context.Context) error) error{
		"otro negocio": func(inner func(context.Context) error) error {
			return m.InOrgTx(t.Context(), a, inner)
		},
		"transacción sin negocio": func(inner func(context.Context) error) error {
			return m.InTx(t.Context(), inner)
		},
	}
	for name, outer := range cases {
		t.Run(name, func(t *testing.T) {
			called := false
			err := outer(func(ctx context.Context) error {
				return m.InOrgTx(ctx, b, func(context.Context) error { called = true; return nil })
			})
			if !errors.Is(err, database.ErrOrganizationMismatch) {
				t.Fatalf("err = %v, want ErrOrganizationMismatch", err)
			}
			if called {
				t.Fatal("la función anidada corrió con el negocio equivocado")
			}
		})
	}
}

// The nested call writes and the outer one fails afterwards: if the nested
// call had its own transaction, its row would survive.
func TestNestedInOrgTx_WithSameOrg_ReusesOuterTx(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m := database.NewTxManager(db.App)
	a := uuid.New()
	errX := errors.New("x")
	err := m.InOrgTx(t.Context(), a, func(ctx context.Context) error {
		err := m.InOrgTx(ctx, a, func(ctx context.Context) error {
			_, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2)`, uuid.New(), a)
			return err
		})
		if err != nil {
			return err
		}
		return errX
	})
	if !errors.Is(err, errX) {
		t.Fatalf("err = %v, want el error de la función externa", err)
	}
	if n := countAs(t, m, a); n != 0 {
		t.Fatalf("org A ve %d filas, want 0: el InOrgTx anidado confirmó por su cuenta", n)
	}
}

// The insert passes the RLS check only if the nested InTx keeps the
// organization of the outer transaction.
func TestNestedInTx_ReusesOuterTxAndKeepsOrg(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m := database.NewTxManager(db.App)
	a := uuid.New()
	errX := errors.New("x")
	err := m.InOrgTx(t.Context(), a, func(ctx context.Context) error {
		err := m.InTx(ctx, func(ctx context.Context) error {
			_, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2)`, uuid.New(), a)
			return err
		})
		if err != nil {
			return err
		}
		return errX
	})
	if !errors.Is(err, errX) {
		t.Fatalf("err = %v, want el error de la función externa", err)
	}
	if n := countAs(t, m, a); n != 0 {
		t.Fatalf("org A ve %d filas, want 0: el InTx anidado confirmó por su cuenta", n)
	}
}

func TestInTx_RollsBackOnPanicAndRepanics(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m := database.NewTxManager(db.App)
	a := uuid.New()
	func() {
		defer func() {
			if r := recover(); r != "boom" {
				t.Errorf("recover() = %v, want el pánico original \"boom\"", r)
			}
		}()
		_ = m.InOrgTx(t.Context(), a, func(ctx context.Context) error {
			if _, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2)`, uuid.New(), a); err != nil {
				return err
			}
			panic("boom")
		})
	}()
	if n := countAs(t, m, a); n != 0 {
		t.Fatalf("org A ve %d filas tras el pánico, want 0", n)
	}
	if c := db.App.Stat().AcquiredConns(); c != 0 {
		t.Fatalf("%d conexiones sin devolver al pool", c)
	}
}

// A context canceled inside fn must not replace fn's error with the error
// of the rollback, nor leave the transaction open.
func TestInTx_CanceledContext_KeepsCallbackErrorAndRollsBack(t *testing.T) {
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
	if !errors.Is(err, errX) {
		t.Fatalf("err = %v, want el error de la función", err)
	}
	if n := countAs(t, m, a); n != 0 {
		t.Fatalf("org A ve %d filas, want 0", n)
	}
	if c := db.App.Stat().AcquiredConns(); c != 0 {
		t.Fatalf("%d conexiones sin devolver al pool", c)
	}
}

// If fn swallows a failed statement, PostgreSQL rolls the transaction back
// on COMMIT; InTx must report it instead of returning nil.
func TestInTx_AbortedTransaction_ReportsCommitFailure(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m := database.NewTxManager(db.App)
	a, b := uuid.New(), uuid.New()
	err := m.InOrgTx(t.Context(), a, func(ctx context.Context) error {
		if _, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2)`, uuid.New(), b); err == nil {
			return errors.New("el insert para otro negocio debió fallar")
		}
		return nil
	})
	if !errors.Is(err, pgx.ErrTxCommitRollback) {
		t.Fatalf("err = %v, want pgx.ErrTxCommitRollback", err)
	}
}

// With a single connection, the next query always reuses the connection of
// the finished transaction: the organization must not outlive it.
func TestInOrgTx_OrganizationDoesNotLeakToPooledConnection(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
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
	m := database.NewTxManager(pool)
	a := uuid.New()
	insertProbe(t, m, a)

	var n int
	if err := m.Q(t.Context()).QueryRow(t.Context(), `select count(*) from rls_probe`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("fuera de la transacción se ven %d filas, want 0", n)
	}
}

// Managers built over the same pool share the transaction of the context, so
// adapters that each hold their own manager join the caller's unit of work.
func TestTxManagers_OfTheSamePool_ShareTheTransaction(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m1, m2 := database.NewTxManager(db.App), database.NewTxManager(db.App)
	a := uuid.New()
	errX := errors.New("x")
	err := m1.InOrgTx(t.Context(), a, func(ctx context.Context) error {
		if _, err := m2.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2)`, uuid.New(), a); err != nil {
			return err
		}
		return errX
	})
	if !errors.Is(err, errX) {
		t.Fatalf("err = %v, want el error de la función", err)
	}
	if n := countAs(t, m1, a); n != 0 {
		t.Fatalf("org A ve %d filas, want 0: el segundo manager no usó la transacción", n)
	}
}

// A transaction belongs to a connection of one pool: a manager over another
// pool (another role) must not run its queries in it.
func TestTxManager_OfAnotherPool_DoesNotUseTheTransaction(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	app, owner := database.NewTxManager(db.App), database.NewTxManager(db.Owner)
	var want string
	if err := db.Owner.QueryRow(t.Context(), `select current_user`).Scan(&want); err != nil {
		t.Fatal(err)
	}
	var got string
	err := app.InOrgTx(t.Context(), uuid.New(), func(ctx context.Context) error {
		return owner.Q(ctx).QueryRow(ctx, `select current_user`).Scan(&got)
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("el manager del dueño consultó como %q, want %q", got, want)
	}
}

func TestInOrgTx_ConcurrentCallsAreIsolated(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m := database.NewTxManager(db.App)
	const workers = 8
	orgs := make([]uuid.UUID, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := range workers {
		orgs[i] = uuid.New()
		wg.Go(func() {
			errs[i] = m.InOrgTx(t.Context(), orgs[i], func(ctx context.Context) error {
				if _, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2)`, uuid.New(), orgs[i]); err != nil {
					return err
				}
				var n int
				if err := m.Q(ctx).QueryRow(ctx, `select count(*) from rls_probe`).Scan(&n); err != nil {
					return err
				}
				if n != 1 {
					return fmt.Errorf("dentro de la transacción se ven %d filas, want 1", n)
				}
				return nil
			})
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("negocio %d: %v", i, err)
		}
	}
	for i, org := range orgs {
		if n := countAs(t, m, org); n != 1 {
			t.Fatalf("negocio %d ve %d filas, want 1", i, n)
		}
	}
}
