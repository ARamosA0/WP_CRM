package database_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// Publishers that must write inside the caller's transaction (the event
// outbox, scheduled jobs) ask the manager whether ctx carries one.
func TestInTransaction_ReportsTheTransactionOfItsPool(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	app, owner := database.NewTxManager(db.App), database.NewTxManager(db.Owner)

	if app.InTransaction(t.Context()) {
		t.Fatal("sin transacción: InTransaction = true, want false")
	}
	var inTx, inOrgTx, otherPool bool
	if err := app.InTx(t.Context(), func(ctx context.Context) error {
		inTx = app.InTransaction(ctx)
		otherPool = owner.InTransaction(ctx)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.InOrgTx(t.Context(), uuid.New(), func(ctx context.Context) error {
		inOrgTx = app.InTransaction(ctx)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !inTx || !inOrgTx {
		t.Fatalf("dentro de InTx = %v, dentro de InOrgTx = %v, want true y true", inTx, inOrgTx)
	}
	if otherPool {
		t.Fatal("el manager de otro pool ve la transacción, want false")
	}
}
