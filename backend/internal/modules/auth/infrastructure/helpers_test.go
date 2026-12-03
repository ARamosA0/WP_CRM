package infrastructure_test

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/infrastructure"
	orgsdomain "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/domain"
	orgsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/infrastructure"
	usersdomain "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/domain"
	usersinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

var (
	_ application.SessionStore = (*infrastructure.PostgresSessions)(nil)
	_ application.AttemptStore = (*infrastructure.PostgresAttempts)(nil)
	_ application.ResetStore   = (*infrastructure.PostgresResets)(nil)
)

// The store tests run as the application role (testkit's App pool: no
// superuser, no BYPASSRLS), like production. The Owner pool is used only to
// look at what was actually written.

// t0 has microseconds, the precision of timestamptz, so times must come
// back exactly.
var t0 = time.Date(2026, 12, 2, 15, 4, 5, 123456000, time.UTC)

type env struct {
	db       *testkit.DB
	m        *database.TxManager
	sessions *infrastructure.PostgresSessions
	attempts *infrastructure.PostgresAttempts
	resets   *infrastructure.PostgresResets
}

func setup(t *testing.T) env {
	t.Helper()
	db := testkit.NewPostgres(t)
	m := database.NewTxManager(db.App)
	return env{
		db:       db,
		m:        m,
		sessions: infrastructure.NewPostgresSessions(m),
		attempts: infrastructure.NewPostgresAttempts(m),
		resets:   infrastructure.NewPostgresResets(m),
	}
}

// seedUser stores a user through the users repository, so the tests work
// whether or not the auth tables reference users.
func (e env) seedUser(t *testing.T, email string) uuid.UUID {
	t.Helper()
	u := usersdomain.User{ID: uuid.New(), Email: email, Name: "Usuario de prueba", PasswordHash: "hash", CreatedAt: t0}
	if err := e.m.InTx(t.Context(), func(ctx context.Context) error {
		return usersinfra.NewPostgresRepository(e.m).Create(ctx, u)
	}); err != nil {
		t.Fatalf("crear el usuario %s: %v", email, err)
	}
	return u.ID
}

// seedOrg stores a business through the organizations repository, so the
// tests work whether or not sessions reference organizations.
func (e env) seedOrg(t *testing.T) uuid.UUID {
	t.Helper()
	o, err := orgsdomain.NewOrganization(uuid.New(), "Bodega Rosita", orgsdomain.BusinessTypeBodega, "", t0)
	if err != nil {
		t.Fatalf("NewOrganization: %v", err)
	}
	if err := e.m.InOrgTx(t.Context(), o.ID, func(ctx context.Context) error {
		return orgsinfra.NewPostgresRepository(e.m).Create(ctx, o)
	}); err != nil {
		t.Fatalf("crear el negocio: %v", err)
	}
	return o.ID
}

func (e env) ownerCount(t *testing.T, sql string, args ...any) int {
	t.Helper()
	n := -1
	if err := e.db.Owner.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("contar como dueño (%s): %v", sql, err)
	}
	return n
}

// hashOf returns a token hash like the one the service stores.
func hashOf(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}
