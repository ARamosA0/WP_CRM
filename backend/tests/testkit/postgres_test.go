package testkit_test

import (
	"context"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// Every test opens two pools against one shared server: each pool is capped
// so that many tests (or a test with many goroutines) stay far below the
// server limit.
func TestNewPostgres_CapsEachPoolAt10Connections(t *testing.T) {
	db := testkit.NewPostgres(t)
	if got := db.Owner.Config().MaxConns; got != 10 {
		t.Errorf("Owner MaxConns = %d, want 10", got)
	}
	if got := db.App.Config().MaxConns; got != 10 {
		t.Errorf("App MaxConns = %d, want 10", got)
	}
}

func TestNewPostgres_ServerAllows300Connections(t *testing.T) {
	db := testkit.NewPostgres(t)
	var maxConns string
	if err := db.Owner.QueryRow(context.Background(), `show max_connections`).Scan(&maxConns); err != nil {
		t.Fatal(err)
	}
	if maxConns != "300" {
		t.Fatalf("max_connections = %s, want 300", maxConns)
	}
}
