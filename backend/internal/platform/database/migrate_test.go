package database_test

import (
	"context"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

func TestMigrate_IsIdempotentAndCreatesRLSHelper(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	if err := database.Migrate(context.Background(), db.OwnerURL); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.Owner.QueryRow(context.Background(), `select count(*) from pg_proc where proname in ('app_enable_tenant_rls','app_current_org')`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("funciones = %d, want 2", n)
	}
}

func TestAppRole_CannotBypassRLS(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	var super, bypass bool
	if err := db.App.QueryRow(context.Background(), `select rolsuper, rolbypassrls from pg_roles where rolname = current_user`).Scan(&super, &bypass); err != nil {
		t.Fatal(err)
	}
	if super || bypass {
		t.Fatalf("rol de la app: super=%v bypass=%v", super, bypass)
	}
}

// After a transaction-local set_config ends, the setting reads as an empty
// string (not NULL) on that connection; app_current_org must still be NULL
// so that no row matches the tenant policy.
func TestAppCurrentOrg_IsNullWhenUnset(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	ctx := context.Background()
	conn, err := db.App.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()

	isNull := func() bool {
		t.Helper()
		var null bool
		if err := conn.QueryRow(ctx, `select app_current_org() is null`).Scan(&null); err != nil {
			t.Fatal(err)
		}
		return null
	}
	if !isNull() {
		t.Fatal("sin fijar: app_current_org() no es NULL")
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	const org = "6f1c2a8e-3b0d-4c55-9a1e-2f4b8c7d9e01"
	if _, err := tx.Exec(ctx, `select set_config('app.organization_id', $1, true)`, org); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := tx.QueryRow(ctx, `select app_current_org()::text`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != org {
		t.Fatalf("dentro de la transacción: app_current_org() = %q, want %q", got, org)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	if !isNull() {
		t.Fatal("tras la transacción: app_current_org() no es NULL")
	}
}

func TestEnableTenantRLS_ForcesRLSOnTheTable(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	ctx := context.Background()
	for _, q := range []string{
		`create table tenant_probe(id uuid primary key, organization_id uuid not null)`,
		`select app_enable_tenant_rls('tenant_probe')`,
	} {
		if _, err := db.Owner.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	var enabled, forced bool
	if err := db.Owner.QueryRow(ctx, `select relrowsecurity, relforcerowsecurity from pg_class where oid = 'tenant_probe'::regclass`).Scan(&enabled, &forced); err != nil {
		t.Fatal(err)
	}
	if !enabled || !forced {
		t.Fatalf("rls=%v force=%v, want ambos true", enabled, forced)
	}
	var policies int
	if err := db.Owner.QueryRow(ctx, `select count(*) from pg_policies where tablename = 'tenant_probe' and policyname = 'tenant_isolation'`).Scan(&policies); err != nil {
		t.Fatal(err)
	}
	if policies != 1 {
		t.Fatalf("políticas = %d, want 1", policies)
	}
}

// Tables and sequences created by the owner after migration 00001 (later
// migrations, the tests' own tables) must be usable by the application role
// through the default privileges granted to app_user.
func TestAppRole_CanUseTablesCreatedByOwnerLater(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	ctx := context.Background()
	if _, err := db.Owner.Exec(ctx, `create table platform_probe(id bigserial primary key, note text not null)`); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`insert into platform_probe(note) values ('a')`,
		`update platform_probe set note = 'b'`,
		`select count(*) from platform_probe`,
		`delete from platform_probe`,
	} {
		if _, err := db.App.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func TestMigrate_InvalidURL_Fails(t *testing.T) {
	err := database.Migrate(context.Background(), "esto no es una url")
	if err == nil {
		t.Fatal("Migrate aceptó una URL inválida")
	}
}
