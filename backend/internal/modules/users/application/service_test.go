package application_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/users/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/users/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

// now is the service clock in every test.
var now = time.Date(2026, 12, 2, 15, 4, 5, 123456000, time.UTC)

func clock() time.Time { return now }

// ---------------------------------------------------------------- fakes

// scopeKey marks the context of a fake transaction with its organization
// (uuid.Nil: a transaction without one).
type scopeKey struct{}

// callerKey marks the context the test passes in, so the fake repository can
// tell whether the service kept it (and with it the caller's transaction).
type callerKey struct{}

func scopeOf(ctx context.Context) (org uuid.UUID, inTx bool) {
	org, inTx = ctx.Value(scopeKey{}).(uuid.UUID)
	return org, inTx
}

// fakeTx is a tx.Runner that runs fn at once. Like database.TxManager, it
// carries the organization in the context and joins an outer transaction.
// outer counts the transactions it really opened.
type fakeTx struct{ outer int }

func (f *fakeTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := scopeOf(ctx); ok {
		return fn(ctx)
	}
	f.outer++
	return fn(context.WithValue(ctx, scopeKey{}, uuid.Nil))
}

func (f *fakeTx) InOrgTx(ctx context.Context, org uuid.UUID, fn func(ctx context.Context) error) error {
	if org == uuid.Nil {
		return errors.New("fakeTx: InOrgTx sin negocio")
	}
	if cur, ok := scopeOf(ctx); ok {
		if cur != org {
			return fmt.Errorf("fakeTx: InOrgTx(%s) anidado en una transacción de %s", org, cur)
		}
		return fn(ctx)
	}
	f.outer++
	return fn(context.WithValue(ctx, scopeKey{}, org))
}

// repoCall is what the fake repository saw in one call.
type repoCall struct {
	method string
	scope  uuid.UUID
	inTx   bool
	caller any
}

// fakeRepo keeps users in memory. Like the unique index of the real table it
// rejects an email already stored (the service must normalize before
// calling, so an exact comparison is enough). It refuses to work outside a
// transaction and records the context of every call.
type fakeRepo struct {
	users   map[uuid.UUID]domain.User
	calls   []repoCall
	creates int
}

func newFakeRepo() *fakeRepo { return &fakeRepo{users: map[uuid.UUID]domain.User{}} }

func notFound() error { return apperr.NotFound("user.not_found", "No encontramos al usuario.") }

func (r *fakeRepo) record(ctx context.Context, method string) error {
	org, inTx := scopeOf(ctx)
	r.calls = append(r.calls, repoCall{method: method, scope: org, inTx: inTx, caller: ctx.Value(callerKey{})})
	if !inTx {
		return fmt.Errorf("fakeRepo: %s fuera de una transacción", method)
	}
	return nil
}

func (r *fakeRepo) Create(ctx context.Context, u domain.User) error {
	if err := r.record(ctx, "Create"); err != nil {
		return err
	}
	for _, x := range r.users {
		if x.Email == u.Email {
			return apperr.Conflict("user.email_taken", "Ese correo ya tiene una cuenta.")
		}
	}
	r.creates++
	r.users[u.ID] = u
	return nil
}

func (r *fakeRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	if err := r.record(ctx, "GetByEmail"); err != nil {
		return domain.User{}, err
	}
	for _, u := range r.users {
		if u.Email == email {
			return u, nil
		}
	}
	return domain.User{}, notFound()
}

func (r *fakeRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	if err := r.record(ctx, "GetByID"); err != nil {
		return domain.User{}, err
	}
	u, ok := r.users[id]
	if !ok {
		return domain.User{}, notFound()
	}
	return u, nil
}

func (r *fakeRepo) SetPasswordHash(ctx context.Context, id uuid.UUID, hash string) error {
	if err := r.record(ctx, "SetPasswordHash"); err != nil {
		return err
	}
	u, ok := r.users[id]
	if !ok {
		return notFound()
	}
	u.PasswordHash = hash
	r.users[id] = u
	return nil
}

type unit struct {
	svc  *application.Service
	repo *fakeRepo
	txr  *fakeTx
}

func newUnit() unit {
	u := unit{repo: newFakeRepo(), txr: &fakeTx{}}
	u.svc = application.NewService(u.repo, u.txr, clock)
	return u
}

func assertAppErr(t *testing.T, err error, kind apperr.Kind, code, what string) {
	t.Helper()
	ae, ok := errors.AsType[*apperr.Error](err)
	if !ok || ae == nil || ae.Kind != kind || ae.Code != code {
		t.Fatalf("%s: err = %v, se esperaba *apperr.Error %s con código %s", what, err, kind, code)
	}
}

func mustCreate(t *testing.T, u unit, email, name, hash string) domain.User {
	t.Helper()
	got, err := u.svc.Create(t.Context(), email, name, hash)
	if err != nil {
		t.Fatalf("Create(%q, %q): %v", email, name, err)
	}
	if got.ID == uuid.Nil {
		t.Fatalf("Create(%q, %q) devolvió un usuario sin ID: %+v", email, name, got)
	}
	return got
}

// ------------------------------------------------------------------ Create

// Catches a Create that stores the email as typed, keeps the spaces of the
// name, leaves the ID empty, reuses one ID for everybody, or ignores the
// injected clock.
func TestCreate_NormalizesAndGeneratesTheID(t *testing.T) {
	u := newUnit()
	ana := mustCreate(t, u, "  Ana@Mail.COM ", "  Ana Torres ", "hash-ana")
	if ana.ID == uuid.Nil {
		t.Fatal("Create devolvió un usuario sin ID")
	}
	if ana.Email != "ana@mail.com" || ana.Name != "Ana Torres" || ana.PasswordHash != "hash-ana" || !ana.CreatedAt.Equal(now) {
		t.Fatalf("Create = %+v; se esperaba correo ana@mail.com, nombre recortado, el hash dado y CreatedAt %v", ana, now)
	}
	saved, ok := u.repo.users[ana.ID]
	if !ok || saved.Email != "ana@mail.com" || saved.Name != "Ana Torres" || saved.PasswordHash != "hash-ana" || !saved.CreatedAt.Equal(now) {
		t.Fatalf("el repositorio guardó %+v (encontrado: %v), se esperaba el usuario devuelto %+v", saved, ok, ana)
	}
	beto := mustCreate(t, u, "beto@mail.com", "Beto Díaz", "hash-beto")
	if beto.ID == ana.ID {
		t.Fatalf("dos usuarios con el mismo ID %s", ana.ID)
	}
}

// Review Focus 1 at the users level. Catches a Create that does not
// normalize before storing, so " ANA@mail.com " becomes a second account.
func TestCreate_DuplicateEmail_IgnoringCaseAndSpaces_IsEmailTaken(t *testing.T) {
	u := newUnit()
	mustCreate(t, u, "ana@mail.com", "Ana Torres", "hash-1")
	for _, email := range []string{"ana@mail.com", " ANA@mail.com ", "Ana@Mail.Com"} {
		_, err := u.svc.Create(t.Context(), email, "Otra Ana", "hash-2")
		assertAppErr(t, err, apperr.KindConflict, "user.email_taken", "Create duplicado con "+email)
	}
	if u.repo.creates != 1 {
		t.Fatalf("se guardaron %d usuarios, se esperaba 1", u.repo.creates)
	}
}

// Catches validation done after storing, or skipped.
func TestCreate_InvalidInput_StoresNothing(t *testing.T) {
	u := newUnit()
	cases := []struct{ why, email, name, code string }{
		{"correo sin dominio", "ana@", "Ana Torres", "user.email_invalid"},
		{"correo con espacio", "ana maria@mail.com", "Ana Torres", "user.email_invalid"},
		{"nombre vacío", "ana@mail.com", "   ", "user.name_invalid"},
		{"nombre de 81 runas", "ana@mail.com", strings.Repeat("ñ", 81), "user.name_invalid"},
	}
	for _, c := range cases {
		_, err := u.svc.Create(t.Context(), c.email, c.name, "hash")
		assertAppErr(t, err, apperr.KindInvalid, c.code, c.why)
	}
	if u.repo.creates != 0 {
		t.Fatalf("se guardaron %d usuarios inválidos", u.repo.creates)
	}
}

// -------------------------------------------------------------- GetByEmail

// Catches a lookup with the email as typed (login with "ANA@mail.com" would
// not find the account), a malformed email reported as not found, and an
// unknown email reported as a zero user without error.
func TestGetByEmail_NormalizesAndReportsMalformedAndUnknown(t *testing.T) {
	u := newUnit()
	ana := mustCreate(t, u, "ana@mail.com", "Ana Torres", "hash-ana")
	got, err := u.svc.GetByEmail(t.Context(), "  ANA@Mail.com ")
	if err != nil {
		t.Fatalf("GetByEmail con mayúsculas y espacios: %v", err)
	}
	if got.ID != ana.ID || got.Email != "ana@mail.com" {
		t.Fatalf("GetByEmail = %+v, se esperaba %+v", got, ana)
	}
	_, err = u.svc.GetByEmail(t.Context(), "ana")
	assertAppErr(t, err, apperr.KindInvalid, "user.email_invalid", "GetByEmail de un correo mal formado")
	_, err = u.svc.GetByEmail(t.Context(), "nadie@mail.com")
	assertAppErr(t, err, apperr.KindNotFound, "user.not_found", "GetByEmail de un correo desconocido")
}

// ------------------------------------------------ GetByID, SetPasswordHash

func TestGetByID_KnownAndUnknown(t *testing.T) {
	u := newUnit()
	ana := mustCreate(t, u, "ana@mail.com", "Ana Torres", "hash-ana")
	got, err := u.svc.GetByID(t.Context(), ana.ID)
	if err != nil || got.ID != ana.ID || got.Email != ana.Email || got.Name != ana.Name || got.PasswordHash != ana.PasswordHash {
		t.Fatalf("GetByID = %+v, %v; se esperaba %+v", got, err, ana)
	}
	_, err = u.svc.GetByID(t.Context(), uuid.New())
	assertAppErr(t, err, apperr.KindNotFound, "user.not_found", "GetByID de un id desconocido")
}

// Catches a SetPasswordHash that does not reach the repository, changes
// another user, or hides an unknown user.
func TestSetPasswordHash_UpdatesOnlyThatUser(t *testing.T) {
	u := newUnit()
	ana := mustCreate(t, u, "ana@mail.com", "Ana Torres", "hash-ana")
	beto := mustCreate(t, u, "beto@mail.com", "Beto Díaz", "hash-beto")
	if err := u.svc.SetPasswordHash(t.Context(), ana.ID, "hash-nuevo"); err != nil {
		t.Fatalf("SetPasswordHash: %v", err)
	}
	if got := u.repo.users[ana.ID].PasswordHash; got != "hash-nuevo" {
		t.Fatalf("hash de ana = %q, se esperaba hash-nuevo", got)
	}
	if got := u.repo.users[beto.ID].PasswordHash; got != "hash-beto" {
		t.Fatalf("SetPasswordHash(ana) cambió a beto: %q", got)
	}
	err := u.svc.SetPasswordHash(t.Context(), uuid.New(), "hash-x")
	assertAppErr(t, err, apperr.KindNotFound, "user.not_found", "SetPasswordHash de un id desconocido")
}

// --------------------------------------------------------- transactions

// Every method runs through txr.InTx: on its own it opens one transaction
// without a business; inside the sign-up's InOrgTx it joins it. Catches a
// method that calls the repository without a transaction, one that drops
// the caller's context (context.Background()), and one that asks for a
// transaction of its own with InOrgTx.
func TestMethods_RunInATransactionAndJoinTheCallers(t *testing.T) {
	u := newUnit()
	ana := mustCreate(t, u, "ana@mail.com", "Ana Torres", "hash-ana")

	run := func(ctx context.Context, newEmail string) []error {
		_, err1 := u.svc.Create(ctx, newEmail, "Carla Ruiz", "hash-carla")
		_, err2 := u.svc.GetByEmail(ctx, "ana@mail.com")
		_, err3 := u.svc.GetByID(ctx, ana.ID)
		err4 := u.svc.SetPasswordHash(ctx, ana.ID, "hash-otro")
		return []error{err1, err2, err3, err4}
	}

	// Alone: each call opens its own transaction.
	u.repo.calls, u.txr.outer = nil, 0
	ctx := context.WithValue(t.Context(), callerKey{}, "solo")
	for i, err := range run(ctx, "carla@mail.com") {
		if err != nil {
			t.Fatalf("llamada %d sin transacción externa: %v", i+1, err)
		}
	}
	if u.txr.outer < 4 {
		t.Fatalf("se abrieron %d transacciones para 4 llamadas, se esperaba al menos una por llamada", u.txr.outer)
	}
	for _, c := range u.repo.calls {
		if !c.inTx || c.scope != uuid.Nil || c.caller != "solo" {
			t.Fatalf("%s: en transacción=%v, negocio=%s, contexto del llamador=%v; se esperaba una transacción sin negocio sobre el contexto del llamador",
				c.method, c.inTx, c.scope, c.caller)
		}
	}

	// Inside the caller's InOrgTx: they join it and open nothing else.
	u.repo.calls, u.txr.outer = nil, 0
	org := uuid.New()
	var errs []error
	err := u.txr.InOrgTx(context.WithValue(t.Context(), callerKey{}, "registro"), org, func(ctx context.Context) error {
		errs = run(ctx, "dora@mail.com")
		return nil
	})
	if err != nil {
		t.Fatalf("InOrgTx externo: %v", err)
	}
	for i, err := range errs {
		if err != nil {
			t.Fatalf("llamada %d dentro de InOrgTx: %v", i+1, err)
		}
	}
	if u.txr.outer != 1 {
		t.Fatalf("se abrieron %d transacciones, se esperaba solo la del llamador", u.txr.outer)
	}
	if len(u.repo.calls) != 4 {
		t.Fatalf("el repositorio recibió %d llamadas, se esperaban 4", len(u.repo.calls))
	}
	for _, c := range u.repo.calls {
		if !c.inTx || c.scope != org || c.caller != "registro" {
			t.Fatalf("%s: en transacción=%v, negocio=%s, contexto del llamador=%v; se esperaba unirse a la transacción del llamador (%s)",
				c.method, c.inTx, c.scope, c.caller, org)
		}
	}
}
