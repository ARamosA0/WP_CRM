package database_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// Only the schema owner sets up RLS, from migrations. Without EXECUTE the
// application role fails on the function itself; with it, it would fail
// later ("must be owner of table"), so the message tells both apart.
func TestAppRole_CannotExecuteEnableTenantRLS(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	ctx := context.Background()
	if _, err := db.Owner.Exec(ctx, `create table revoke_probe(id uuid primary key, organization_id uuid not null)`); err != nil {
		t.Fatal(err)
	}
	_, err := db.App.Exec(ctx, `select app_enable_tenant_rls('revoke_probe')`)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" || !strings.Contains(pgErr.Message, "permission denied for function app_enable_tenant_rls") {
		t.Fatalf("err = %v, want permiso denegado sobre la función", err)
	}
}
