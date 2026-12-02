package infrastructure_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/domain"
)

func assertSameSession(t *testing.T, got, want domain.StoredSession, what string) {
	t.Helper()
	if !bytes.Equal(got.TokenHash, want.TokenHash) || got.UserID != want.UserID || got.OrganizationID != want.OrganizationID {
		t.Fatalf("%s = {%x %s %s}, se esperaba {%x %s %s}", what,
			got.TokenHash, got.UserID, got.OrganizationID, want.TokenHash, want.UserID, want.OrganizationID)
	}
	if !got.ExpiresAt.Equal(want.ExpiresAt) || !got.CreatedAt.Equal(want.CreatedAt) {
		t.Fatalf("%s: ExpiresAt/CreatedAt = %v/%v, se esperaba %v/%v", what, got.ExpiresAt, got.CreatedAt, want.ExpiresAt, want.CreatedAt)
	}
}

func (e env) getSession(t *testing.T, hash []byte) (domain.StoredSession, bool) {
	t.Helper()
	s, ok, err := e.sessions.Get(t.Context(), hash)
	if err != nil {
		t.Fatalf("Get(%x): %v", hash, err)
	}
	return s, ok
}

// The sign-up creates the session inside the InOrgTx of the new business,
// and every request reads it before any business is set. Catches a missing
// column, a field not read back, times stored with less precision, and a
// sessions table under row-level security.
func TestSessions_CreateInsideOrgTx_ThenGetWithoutTransaction(t *testing.T) {
	e := setup(t)
	user, org := e.seedUser(t, "ana@mail.com"), e.seedOrg(t)
	s := domain.StoredSession{
		TokenHash: hashOf("token-1"), UserID: user, OrganizationID: org,
		ExpiresAt: t0.Add(720 * time.Hour), CreatedAt: t0,
	}
	if err := e.m.InOrgTx(t.Context(), org, func(ctx context.Context) error { return e.sessions.Create(ctx, s) }); err != nil {
		t.Fatalf("Create dentro de InOrgTx: %v", err)
	}
	got, ok := e.getSession(t, s.TokenHash)
	if !ok {
		t.Fatal("Get no encontró la sesión recién creada")
	}
	assertSameSession(t, got, s, "Get")
	if n := e.ownerCount(t, `select count(*) from sessions where token_hash = $1`, s.TokenHash); n != 1 {
		t.Fatalf("sessions tiene %d filas con ese token_hash, se esperaba 1 guardado tal cual (bytea)", n)
	}
}

// Expiry is the service's decision, made with its own clock. Catches a Get
// that filters with the database's now(): with a service clock ahead of or
// behind the database, sessions would vanish or never expire.
func TestSessions_GetReturnsAnExpiredSessionAsIs(t *testing.T) {
	e := setup(t)
	user, org := e.seedUser(t, "ana@mail.com"), e.seedOrg(t)
	s := domain.StoredSession{
		TokenHash: hashOf("vieja"), UserID: user, OrganizationID: org,
		ExpiresAt: time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC), CreatedAt: time.Date(2000, 12, 1, 0, 0, 0, 0, time.UTC),
	}
	if err := e.sessions.Create(t.Context(), s); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, ok := e.getSession(t, s.TokenHash)
	if !ok {
		t.Fatal("Get ocultó una sesión vencida; el vencimiento lo decide el servicio con su reloj")
	}
	assertSameSession(t, got, s, "Get de una sesión vencida")
}

// Catches an unknown token reported as an error (every request with a stale
// cookie would be a 500) or as found, and a lookup that matches a hash that
// is only similar (a prefix of the stored one).
func TestSessions_GetUnknown_IsNotFoundWithoutError(t *testing.T) {
	e := setup(t)
	user, org := e.seedUser(t, "ana@mail.com"), e.seedOrg(t)
	s := domain.StoredSession{TokenHash: hashOf("conocido"), UserID: user, OrganizationID: org, ExpiresAt: t0.Add(time.Hour), CreatedAt: t0}
	if err := e.sessions.Create(t.Context(), s); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, ok := e.getSession(t, s.TokenHash); !ok {
		t.Fatal("Get no encontró la sesión guardada")
	}
	for _, h := range [][]byte{hashOf("desconocido"), s.TokenHash[:31], {}} {
		if got, ok := e.getSession(t, h); ok {
			t.Fatalf("Get(%x) de un token desconocido devolvió %+v", h, got)
		}
	}
}

// Catches a Delete that removes nothing, removes every session of the user
// (closing the other devices), or fails on an unknown token.
func TestSessions_DeleteRemovesOnlyThatSession(t *testing.T) {
	e := setup(t)
	user, org := e.seedUser(t, "ana@mail.com"), e.seedOrg(t)
	a := domain.StoredSession{TokenHash: hashOf("a"), UserID: user, OrganizationID: org, ExpiresAt: t0.Add(time.Hour), CreatedAt: t0}
	b := domain.StoredSession{TokenHash: hashOf("b"), UserID: user, OrganizationID: org, ExpiresAt: t0.Add(time.Hour), CreatedAt: t0}
	for _, s := range []domain.StoredSession{a, b} {
		if err := e.sessions.Create(t.Context(), s); err != nil {
			t.Fatalf("Create: %v", err)
		}
		if _, ok := e.getSession(t, s.TokenHash); !ok {
			t.Fatalf("Get no encontró la sesión %x recién creada", s.TokenHash)
		}
	}
	if err := e.sessions.Delete(t.Context(), a.TokenHash); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok := e.getSession(t, a.TokenHash); ok {
		t.Fatal("la sesión borrada sigue existiendo")
	}
	if _, ok := e.getSession(t, b.TokenHash); !ok {
		t.Fatal("Delete(a) borró también la otra sesión del usuario")
	}
	if err := e.sessions.Delete(t.Context(), hashOf("desconocido")); err != nil {
		t.Fatalf("Delete de un token desconocido = %v, se esperaba nil", err)
	}
}

// Catches a DeleteAllOfUser that removes only the sessions of one business,
// or the sessions of other users too.
func TestSessions_DeleteAllOfUser_RemovesEveryBusinessButOnlyThatUser(t *testing.T) {
	e := setup(t)
	ana, beto := e.seedUser(t, "ana@mail.com"), e.seedUser(t, "beto@mail.com")
	org1, org2 := e.seedOrg(t), e.seedOrg(t)
	mk := func(tok string, user, org uuid.UUID) domain.StoredSession {
		return domain.StoredSession{TokenHash: hashOf(tok), UserID: user, OrganizationID: org, ExpiresAt: t0.Add(time.Hour), CreatedAt: t0}
	}
	all := []domain.StoredSession{mk("ana-1", ana, org1), mk("ana-2", ana, org2), mk("ana-3", ana, org1), mk("beto-1", beto, org1)}
	for _, s := range all {
		if err := e.sessions.Create(t.Context(), s); err != nil {
			t.Fatalf("Create: %v", err)
		}
		if _, ok := e.getSession(t, s.TokenHash); !ok {
			t.Fatalf("Get no encontró la sesión %x recién creada", s.TokenHash)
		}
	}
	if err := e.m.InTx(t.Context(), func(ctx context.Context) error { return e.sessions.DeleteAllOfUser(ctx, ana) }); err != nil {
		t.Fatalf("DeleteAllOfUser: %v", err)
	}
	for _, s := range all[:3] {
		if _, ok := e.getSession(t, s.TokenHash); ok {
			t.Fatalf("quedó una sesión de ana en %s", s.OrganizationID)
		}
	}
	if _, ok := e.getSession(t, all[3].TokenHash); !ok {
		t.Fatal("DeleteAllOfUser(ana) borró la sesión de beto")
	}
	if err := e.sessions.DeleteAllOfUser(t.Context(), uuid.New()); err != nil {
		t.Fatalf("DeleteAllOfUser de un usuario sin sesiones = %v, se esperaba nil", err)
	}
}
