package database_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

func TestOpen_InvalidURL_Fails(t *testing.T) {
	pool, err := database.Open(context.Background(), "esto no es una url")
	if err == nil {
		pool.Close()
		t.Fatal("Open aceptó una URL inválida")
	}
}

func TestOpen_UnreachableServer_FailsWithoutLeakingPassword(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Port 1 on localhost: nothing listens there, so the connection is refused.
	pool, err := database.Open(ctx, "postgres://u:s3cr3t-p4ss@127.0.0.1:1/db?sslmode=disable&connect_timeout=2")
	if err == nil {
		pool.Close()
		t.Fatal("Open no comprobó la conexión")
	}
	if strings.Contains(err.Error(), "s3cr3t-p4ss") {
		t.Fatalf("el error expone la contraseña: %v", err)
	}
}

func TestOpen_ConnectsAsTheURLUser(t *testing.T) {
	if testing.Short() {
		t.Skip("integración")
	}
	db := testkit.NewPostgres(t)
	pool, err := database.Open(context.Background(), db.AppURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var user string
	if err := pool.QueryRow(context.Background(), `select current_user`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if user != "app_login" {
		t.Fatalf("current_user = %q, want app_login", user)
	}
}
