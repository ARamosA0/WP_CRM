package database_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// setupProbe creates rls_probe, a business table under the standard tenant
// policy. Only the owner role can set it up.
func setupProbe(t *testing.T, db *testkit.DB) {
	t.Helper()
	ctx := t.Context()
	for _, q := range []string{
		`create table rls_probe(id uuid primary key, organization_id uuid not null)`,
		`select app_enable_tenant_rls('rls_probe')`,
	} {
		if _, err := db.Owner.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
}

// insertProbe commits one row of rls_probe for org through InOrgTx.
func insertProbe(t *testing.T, m *database.TxManager, org uuid.UUID) {
	t.Helper()
	err := m.InOrgTx(t.Context(), org, func(ctx context.Context) error {
		_, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2)`, uuid.New(), org)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// countAs returns how many rows of rls_probe org sees through InOrgTx.
func countAs(t *testing.T, m *database.TxManager, org uuid.UUID) int {
	t.Helper()
	n := -1
	err := m.InOrgTx(t.Context(), org, func(ctx context.Context) error {
		return m.Q(ctx).QueryRow(ctx, `select count(*) from rls_probe`).Scan(&n)
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestInOrgTx_OnlySeesOwnRows(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m := database.NewTxManager(db.App)
	a, b := uuid.New(), uuid.New()
	ctx := t.Context()
	for _, org := range []uuid.UUID{a, b} {
		err := m.InOrgTx(ctx, org, func(ctx context.Context) error {
			_, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2)`, uuid.New(), org)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	var n int
	err := m.InOrgTx(ctx, a, func(ctx context.Context) error {
		return m.Q(ctx).QueryRow(ctx, `select count(*) from rls_probe`).Scan(&n)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("org A ve %d filas, want 1", n)
	}
}

func TestNoOrgSet_SeesNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m := database.NewTxManager(db.App)
	insertProbe(t, m, uuid.New())
	insertProbe(t, m, uuid.New())
	// The rows exist: the owner, a superuser, is not subject to RLS.
	var total int
	if err := db.Owner.QueryRow(t.Context(), `select count(*) from rls_probe`).Scan(&total); err != nil || total != 2 {
		t.Fatalf("filas insertadas = %d (%v), want 2", total, err)
	}

	n := -1
	err := m.InTx(t.Context(), func(ctx context.Context) error {
		return m.Q(ctx).QueryRow(ctx, `select count(*) from rls_probe`).Scan(&n)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("sin negocio fijado se ven %d filas, want 0", n)
	}
}

func TestInsertForOtherOrg_IsRejected(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m := database.NewTxManager(db.App)
	a, b := uuid.New(), uuid.New()
	err := m.InOrgTx(t.Context(), a, func(ctx context.Context) error {
		_, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2)`, uuid.New(), b)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "row-level security") {
		t.Fatalf("err = %v, want rechazo por row-level security", err)
	}
}

func TestInTx_RollsBackOnError(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m := database.NewTxManager(db.App)
	a := uuid.New()
	errX := errors.New("x")
	err := m.InOrgTx(t.Context(), a, func(ctx context.Context) error {
		if _, err := m.Q(ctx).Exec(ctx, `insert into rls_probe values ($1,$2)`, uuid.New(), a); err != nil {
			return err
		}
		return errX
	})
	// errX, and not an error of the insert, proves the row was written
	// before the rollback.
	if !errors.Is(err, errX) {
		t.Fatalf("err = %v, want el error de la función", err)
	}
	if n := countAs(t, m, a); n != 0 {
		t.Fatalf("org A ve %d filas tras el error, want 0", n)
	}
}

func TestNestedInOrgTx_WithDifferentOrg_Fails(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	setupProbe(t, db)
	m := database.NewTxManager(db.App)
	a, b := uuid.New(), uuid.New()
	err := m.InOrgTx(t.Context(), a, func(ctx context.Context) error {
		return m.InOrgTx(ctx, b, func(context.Context) error { return nil })
	})
	if err == nil {
		t.Fatal("un InOrgTx anidado con otro negocio no devolvió error")
	}
}
