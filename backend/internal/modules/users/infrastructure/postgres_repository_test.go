package infrastructure_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/users/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/users/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// Every test runs as the application role (testkit's App pool: no superuser,
// no BYPASSRLS), like production. The Owner pool is used only to look at
// what was actually written.

type env struct {
	db   *testkit.DB
	m    *database.TxManager
	repo *infrastructure.PostgresRepository
}

func setup(t *testing.T) env {
	t.Helper()
	db := testkit.NewPostgres(t)
	m := database.NewTxManager(db.App)
	return env{db: db, m: m, repo: infrastructure.NewPostgresRepository(m)}
}

// createdAt has microseconds, the precision of timestamptz, so it must come
// back exactly.
var createdAt = time.Date(2026, 12, 2, 15, 4, 5, 123456000, time.UTC)

// sampleHash looks like a stored argon2id hash; the repository does not
// care what it contains.
const sampleHash = "$argon2id$v=19$m=65536,t=2,p=2$c2FsdA$a2V5"

// newUser builds a User directly, so these tests do not depend on NewUser.
func newUser(email, name string) domain.User {
	return domain.User{
		ID:           uuid.New(),
		Email:        email,
		Name:         name,
		PasswordHash: sampleHash,
		CreatedAt:    createdAt,
	}
}

// create commits u in its own InTx.
func (e env) create(t *testing.T, u domain.User) error {
	t.Helper()
	return e.m.InTx(t.Context(), func(ctx context.Context) error { return e.repo.Create(ctx, u) })
}

func (e env) ownerCount(t *testing.T, sql string, args ...any) int {
	t.Helper()
	n := -1
	if err := e.db.Owner.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("contar como dueño (%s): %v", sql, err)
	}
	return n
}

func assertAppErr(t *testing.T, err error, kind apperr.Kind, code, what string) {
	t.Helper()
	ae, ok := errors.AsType[*apperr.Error](err)
	if !ok || ae == nil || ae.Kind != kind || ae.Code != code {
		t.Fatalf("%s: err = %v, se esperaba *apperr.Error %s con código %s", what, err, kind, code)
	}
}

func assertSameUser(t *testing.T, got, want domain.User, what string) {
	t.Helper()
	if got.ID != want.ID || got.Email != want.Email || got.Name != want.Name || got.PasswordHash != want.PasswordHash {
		t.Fatalf("%s = {%s %q %q %q}, se esperaba {%s %q %q %q}", what,
			got.ID, got.Email, got.Name, got.PasswordHash, want.ID, want.Email, want.Name, want.PasswordHash)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) {
		t.Fatalf("%s: CreatedAt = %v, se esperaba %v", what, got.CreatedAt, want.CreatedAt)
	}
}

// Catches a missing or misnamed column, a field not read back, or created_at
// stored with less precision. Reads run without a transaction (on the pool),
// as login does before it knows the organization.
func TestCreate_ThenGetByEmailAndByID_RoundTripsEveryField(t *testing.T) {
	e := setup(t)
	u := newUser("ana@mail.com", "Ana Torres")
	if err := e.create(t, u); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := e.repo.GetByEmail(t.Context(), "ana@mail.com")
	if err != nil {
		t.Fatalf("GetByEmail: %v", err)
	}
	assertSameUser(t, got, u, "GetByEmail")
	got, err = e.repo.GetByID(t.Context(), u.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	assertSameUser(t, got, u, "GetByID")
}

// users is a global table: the sign-up creates the user inside the
// InOrgTx of the new business, and login reads it with no business set.
// Catches a users table under row-level security (or without grants for the
// application role).
func TestUsersTable_IsGlobal_WritableInAnOrgAndVisibleFromAnywhere(t *testing.T) {
	e := setup(t)
	u := newUser("ana@mail.com", "Ana Torres")
	org := uuid.New()
	if err := e.m.InOrgTx(t.Context(), org, func(ctx context.Context) error { return e.repo.Create(ctx, u) }); err != nil {
		t.Fatalf("Create dentro de InOrgTx de un negocio: %v", err)
	}
	for _, scope := range []struct {
		name string
		run  func(fn func(ctx context.Context) error) error
	}{
		{"sin negocio (InTx)", func(fn func(ctx context.Context) error) error { return e.m.InTx(t.Context(), fn) }},
		{"desde otro negocio", func(fn func(ctx context.Context) error) error { return e.m.InOrgTx(t.Context(), uuid.New(), fn) }},
	} {
		var got domain.User
		err := scope.run(func(ctx context.Context) error {
			var err error
			got, err = e.repo.GetByID(ctx, u.ID)
			return err
		})
		if err != nil {
			t.Fatalf("GetByID %s: %v", scope.name, err)
		}
		assertSameUser(t, got, u, "GetByID "+scope.name)
	}
}

// The unique index is on lower(email). Catches an index on email alone
// (which lets "ANA@Mail.com" in next to "ana@mail.com") and a unique
// violation that comes out as an internal error instead of 409.
func TestCreate_DuplicateEmail_IgnoringCase_IsEmailTaken(t *testing.T) {
	e := setup(t)
	if err := e.create(t, newUser("ana@mail.com", "Ana Torres")); err != nil {
		t.Fatalf("Create del primero: %v", err)
	}
	for _, email := range []string{"ana@mail.com", "ANA@Mail.com"} {
		err := e.create(t, newUser(email, "Otra Ana"))
		assertAppErr(t, err, apperr.KindConflict, "user.email_taken", "Create con "+email)
	}
	if n := e.ownerCount(t, `select count(*) from users`); n != 1 {
		t.Fatalf("users tiene %d filas, se esperaba 1 (los duplicados no deben guardarse)", n)
	}
}

// Catches a missing row reported as an internal error (pgx.ErrNoRows) or as
// a zero User with no error.
func TestGet_Unknown_IsNotFound(t *testing.T) {
	e := setup(t)
	if err := e.create(t, newUser("ana@mail.com", "Ana Torres")); err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err := e.repo.GetByEmail(t.Context(), "nadie@mail.com")
	assertAppErr(t, err, apperr.KindNotFound, "user.not_found", "GetByEmail de un correo desconocido")
	_, err = e.repo.GetByID(t.Context(), uuid.New())
	assertAppErr(t, err, apperr.KindNotFound, "user.not_found", "GetByID de un id desconocido")
}

// Catches an update without a WHERE (every user gets the new password), an
// update that is not saved, and an unknown user that passes silently.
func TestSetPasswordHash_ChangesOnlyThatUser(t *testing.T) {
	e := setup(t)
	ana, beto := newUser("ana@mail.com", "Ana Torres"), newUser("beto@mail.com", "Beto Díaz")
	for _, u := range []domain.User{ana, beto} {
		if err := e.create(t, u); err != nil {
			t.Fatalf("Create(%s): %v", u.Email, err)
		}
	}
	const newHash = "$argon2id$v=19$m=65536,t=2,p=2$bnVldmE$bnVldm8"
	if err := e.m.InTx(t.Context(), func(ctx context.Context) error { return e.repo.SetPasswordHash(ctx, ana.ID, newHash) }); err != nil {
		t.Fatalf("SetPasswordHash: %v", err)
	}
	got, err := e.repo.GetByID(t.Context(), ana.ID)
	if err != nil {
		t.Fatalf("GetByID(ana): %v", err)
	}
	if got.PasswordHash != newHash {
		t.Fatalf("PasswordHash de ana = %q, se esperaba %q", got.PasswordHash, newHash)
	}
	got, err = e.repo.GetByID(t.Context(), beto.ID)
	if err != nil {
		t.Fatalf("GetByID(beto): %v", err)
	}
	if got.PasswordHash != beto.PasswordHash {
		t.Fatalf("SetPasswordHash(ana) cambió también a beto: %q", got.PasswordHash)
	}

	err = e.m.InTx(t.Context(), func(ctx context.Context) error { return e.repo.SetPasswordHash(ctx, uuid.New(), newHash) })
	assertAppErr(t, err, apperr.KindNotFound, "user.not_found", "SetPasswordHash de un id desconocido")
}
