// Package adversarial_test holds the adversarial tests of the Hito B
// (feature/fase0-cuentas): they try to break sign-up, login, sessions,
// origins, business hours and tenant isolation through the composed HTTP
// API, over a real database as the application role. Integration tests
// skip under -short through testkit.
package adversarial_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	authapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/application"
	authdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/delivery"
	authinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/infrastructure"
	orgsapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/application"
	orgsdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/delivery"
	orgsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/infrastructure"
	usersapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/application"
	usersdomain "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/domain"
	usersinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

const (
	appOrigin  = "https://app.example.pe"
	cookieName = "wacrm_session"
	sessionTTL = 720 * time.Hour
	// goodPass is a valid password of the tests (neutral name for gosec).
	goodPass = "ñandú2026"
)

var start = time.Date(2026, 12, 2, 15, 4, 5, 0, time.UTC)

// clock is a fake clock safe for concurrent use.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type mail struct{ to, body string }

// mailer is a fake notifications.Mailer that keeps what it sends.
type mailer struct {
	mu   sync.Mutex
	sent []mail
}

func (m *mailer) Send(_ context.Context, to, _, textBody string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, mail{to: to, body: textBody})
	return nil
}

func (m *mailer) all() []mail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.sent)
}

// env is the API composed as cmd/api composes it (newAPI in wiring.go),
// over a fresh database as the application role.
type env struct {
	db     *testkit.DB
	clock  *clock
	mailer *mailer
	h      http.Handler
	m      *database.TxManager
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db := testkit.NewPostgres(t)
	e := &env{db: db, clock: &clock{t: start}, mailer: &mailer{}}
	e.m = database.NewTxManager(db.App)
	now := e.clock.Now

	users := usersapp.NewService(usersinfra.NewPostgresRepository(e.m), e.m, now)
	orgs := orgsapp.NewService(orgsinfra.NewPostgresRepository(e.m), e.m, eventbus.NewPublisher(e.m), now)
	auth := authapp.NewService(authapp.Deps{
		Users:        userPort{users},
		Orgs:         orgPort{orgs},
		OrgReader:    orgReader{orgs},
		Hasher:       authinfra.NewArgon2Hasher(),
		Sessions:     authinfra.NewPostgresSessions(e.m),
		Attempts:     authinfra.NewPostgresAttempts(e.m),
		Resets:       authinfra.NewPostgresResets(e.m),
		Mailer:       e.mailer,
		Tx:           e.m,
		Now:          now,
		SessionTTL:   sessionTTL,
		PublicOrigin: appOrigin,
	})
	srv := httpserver.New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	authdelivery.Register(srv, auth, authdelivery.CookieConfig{Secure: true, TTL: sessionTTL})
	orgsdelivery.Register(srv, orgs, authdelivery.RequireSession(auth))

	routes := srv.Handler()
	mux := http.NewServeMux()
	mux.Handle("/api/", authdelivery.RequireSameOrigin(appOrigin)(routes))
	mux.Handle("/", routes)
	e.h = mux
	return e
}

// Adapters copied from cmd/api/wiring.go (package main cannot be imported).

type userPort struct{ s *usersapp.Service }

func userRef(u usersdomain.User) authapp.UserRef {
	return authapp.UserRef{ID: u.ID, Email: u.Email, Name: u.Name, PasswordHash: u.PasswordHash}
}

func (p userPort) Create(ctx context.Context, email, name, hash string) (authapp.UserRef, error) {
	u, err := p.s.Create(ctx, email, name, hash)
	return userRef(u), err
}

func (p userPort) GetByEmail(ctx context.Context, email string) (authapp.UserRef, error) {
	u, err := p.s.GetByEmail(ctx, email)
	return userRef(u), err
}

func (p userPort) GetByID(ctx context.Context, id uuid.UUID) (authapp.UserRef, error) {
	u, err := p.s.GetByID(ctx, id)
	return userRef(u), err
}

func (p userPort) SetPasswordHash(ctx context.Context, id uuid.UUID, hash string) error {
	return p.s.SetPasswordHash(ctx, id, hash)
}

type orgPort struct{ s *orgsapp.Service }

func (p orgPort) Create(ctx context.Context, id uuid.UUID, name, businessType, timezone string, owner uuid.UUID) error {
	_, err := p.s.CreateOrganization(ctx, orgsapp.CreateInput{
		ID: id, Name: name, BusinessType: businessType, Timezone: timezone, OwnerUserID: owner,
	})
	return err
}

func (p orgPort) MembershipsOfUser(ctx context.Context, userID uuid.UUID) ([]authapp.MembershipRef, error) {
	ms, err := p.s.MembershipsOfUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]authapp.MembershipRef, 0, len(ms))
	for _, m := range ms {
		out = append(out, authapp.MembershipRef{OrganizationID: m.OrganizationID, Role: string(m.Role)})
	}
	return out, nil
}

type orgReader struct{ s *orgsapp.Service }

func (r orgReader) Get(ctx context.Context, id uuid.UUID) (authapp.OrganizationRef, error) {
	o, err := r.s.Get(ctx, id)
	if err != nil {
		return authapp.OrganizationRef{}, err
	}
	return authapp.OrganizationRef{ID: o.ID, Name: o.Name, BusinessType: string(o.BusinessType)}, nil
}

// --- HTTP helpers ---

type opt func(r *http.Request)

func withCookie(raw string) opt {
	return func(r *http.Request) { r.Header.Add("Cookie", cookieName+"="+raw) }
}

func withRawCookieHeader(v string) opt {
	return func(r *http.Request) { r.Header.Set("Cookie", v) }
}

// withOrigins replaces the Origin headers; none removes them.
func withOrigins(origins ...string) opt {
	return func(r *http.Request) {
		r.Header.Del("Origin")
		for _, o := range origins {
			r.Header.Add("Origin", o)
		}
	}
}

func withContentType(ct string) opt {
	return func(r *http.Request) { r.Header.Set("Content-Type", ct) }
}

// do sends a request to the API. Requests other than GET and HEAD carry the
// app's Origin and a JSON Content-Type unless an option changes them.
func (e *env) do(method, path, body string, opts ...opt) *httptest.ResponseRecorder {
	// path is the request-target as sent on the wire, so encoded variants
	// reach the routers unchanged.
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if method != http.MethodGet && method != http.MethodHead {
		r.Header.Set("Origin", appOrigin)
		r.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(r)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	return rec
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return string(b)
}

func signupBody(email string) map[string]string {
	return map[string]string{
		"business_name": "Zapatería Lupita",
		"business_type": "zapateria",
		"owner_name":    "Ana Torres",
		"email":         email,
		"password":      goodPass,
	}
}

type profile struct {
	User struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"user"`
	Organization struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		BusinessType string `json:"business_type"`
	} `json:"organization"`
}

func decodeProfile(t *testing.T, rec *httptest.ResponseRecorder) profile {
	t.Helper()
	var p profile
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("perfil ilegible %q: %v", rec.Body, err)
	}
	return p
}

// sessionCookie returns the value of the only wacrm_session in Set-Cookie.
func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var vals []string
	for _, c := range rec.Result().Cookies() {
		if c.Name == cookieName {
			vals = append(vals, c.Value)
		}
	}
	if len(vals) != 1 {
		t.Fatalf("Set-Cookie = %q, se esperaba una cookie %s", rec.Header().Values("Set-Cookie"), cookieName)
	}
	return vals[0]
}

// signup registers fields and returns the session cookie and profile.
func (e *env) signup(t *testing.T, fields map[string]string) (string, profile) {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/auth/signup", toJSON(t, fields))
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup %q = %d %s, se esperaba 201", fields["email"], rec.Code, rec.Body)
	}
	return sessionCookie(t, rec), decodeProfile(t, rec)
}

func (e *env) login(t *testing.T, email, pass string) *httptest.ResponseRecorder {
	t.Helper()
	return e.do(http.MethodPost, "/api/auth/login", toJSON(t, map[string]string{"email": email, "password": pass}))
}

// errCode returns the error code of a JSON error body, or "".
func errCode(rec *httptest.ResponseRecorder) string {
	var b struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		return ""
	}
	return b.Error.Code
}

// expect checks the status and error code of rec.
func expect(t *testing.T, what string, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || errCode(rec) != code {
		t.Errorf("%s = %d %q (%s), se esperaba %d %q", what, rec.Code, errCode(rec), strings.TrimSpace(rec.Body.String()), status, code)
	}
}

// count runs a count(*) query as the owner role (it bypasses RLS).
func (e *env) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.db.Owner.QueryRow(t.Context(), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

// totals returns the rows of every table that a sign-up writes, except
// sessions, which logins also write.
func (e *env) totals(t *testing.T) map[string]int {
	t.Helper()
	return map[string]int{
		"users":         e.count(t, `select count(*) from users`),
		"organizations": e.count(t, `select count(*) from organizations`),
		"memberships":   e.count(t, `select count(*) from memberships`),
		"events":        e.count(t, `select count(*) from outbox_events where type = 'organizacion.creada'`),
	}
}

func expectTotals(t *testing.T, e *env, n int) {
	t.Helper()
	for table, got := range e.totals(t) {
		if got != n {
			t.Errorf("%s: %d filas, se esperaban %d", table, got, n)
		}
	}
}

type hoursJSON map[string][]map[string]string

func (e *env) getOrganization(t *testing.T, raw string) (map[string]any, hoursJSON) {
	t.Helper()
	rec := e.do(http.MethodGet, "/api/organization", "", withCookie(raw))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/organization = %d %s", rec.Code, rec.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	var h struct {
		Hours hoursJSON `json:"hours"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &h); err != nil {
		t.Fatal(err)
	}
	return body, h.Hours
}

// confirmJSON is the body of POST /api/auth/password-reset/confirm.
func confirmJSON(token, newPass string) string {
	b, err := json.Marshal(map[string]string{"token": token, "password": newPass})
	if err != nil {
		panic(err)
	}
	return string(b)
}
