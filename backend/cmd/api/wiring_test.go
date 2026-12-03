package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/config"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// newAPI is driven as main serves it: over a testkit database as the
// application role, with a fake mailer and a fake clock. Every identifier
// of this file starts with wt so it cannot clash with the adapters of
// wiring.go.

const (
	wtOrigin     = "https://app.example.pe"
	wtPassword   = "ñandú2026"
	wtClaveNueva = "nueva-clave-1"
	wtCookieName = "wacrm_session"
)

var wtStart = time.Date(2026, 12, 2, 15, 4, 5, 123456000, time.UTC)

type wtClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *wtClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *wtClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type wtMail struct{ to, body string }

type wtMailer struct {
	mu   sync.Mutex
	sent []wtMail
}

func (m *wtMailer) Send(_ context.Context, to, _, textBody string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, wtMail{to: to, body: textBody})
	return nil
}

func (m *wtMailer) all() []wtMail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.sent)
}

type wtEnv struct {
	db     *testkit.DB
	cfg    config.Config
	clock  *wtClock
	mailer *wtMailer
	h      http.Handler
}

// newWtEnv builds newAPI with a configuration like the one config.Load
// gives by default, changed by change when it is not nil.
func newWtEnv(t *testing.T, change func(cfg *config.Config)) *wtEnv {
	t.Helper()
	db := testkit.NewPostgres(t)
	cfg := config.Config{
		Env:             "development",
		HTTPAddr:        ":0",
		DatabaseURL:     db.AppURL,
		DefaultTimezone: "America/Lima",
		SessionTTL:      720 * time.Hour,
		CookieSecure:    true,
		PublicOrigin:    wtOrigin,
		SMTPAddr:        "127.0.0.1:1",
		MailFrom:        "no-responder@wacrm.test",
	}
	if change != nil {
		change(&cfg)
	}
	e := &wtEnv{db: db, cfg: cfg, clock: &wtClock{t: wtStart}, mailer: &wtMailer{}}
	e.h = newAPI(cfg, db.App, e.mailer, slog.New(slog.DiscardHandler), e.clock.Now)
	return e
}

type wtOpt func(r *http.Request)

func wtWithCookie(raw string) wtOpt {
	return func(r *http.Request) { r.Header.Add("Cookie", wtCookieName+"="+raw) }
}

// wtWithOrigin sets the Origin header; "" removes it.
func wtWithOrigin(o string) wtOpt {
	return func(r *http.Request) {
		if o == "" {
			r.Header.Del("Origin")
			return
		}
		r.Header.Set("Origin", o)
	}
}

func wtWithContentType(ct string) wtOpt {
	return func(r *http.Request) { r.Header.Set("Content-Type", ct) }
}

// do sends a request to the API. Requests other than GET and HEAD carry
// the configured public Origin and a JSON Content-Type unless an option
// changes them.
func (e *wtEnv) do(method, path, body string, opts ...wtOpt) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if method != http.MethodGet && method != http.MethodHead {
		r.Header.Set("Origin", e.cfg.PublicOrigin)
		r.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(r)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	return rec
}

func wtJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return string(b)
}

func wtSignupFields(email string) map[string]string {
	return map[string]string{
		"business_name": "Zapatería Lupita",
		"business_type": "zapateria",
		"owner_name":    "Ana Torres",
		"email":         email,
		"password":      wtPassword,
	}
}

func wtSessionCookie(t *testing.T, rec *httptest.ResponseRecorder, what string) *http.Cookie {
	t.Helper()
	var found []*http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == wtCookieName {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s: %d cookies %s en Set-Cookie %q, se esperaba 1", what, len(found), wtCookieName, rec.Header().Values("Set-Cookie"))
	}
	return found[0]
}

// signup signs up email and returns its session cookie's value and its
// business's ID as the response tells them.
func (e *wtEnv) signup(t *testing.T, email string) (raw, orgID string) {
	t.Helper()
	rec := e.do(http.MethodPost, "/api/auth/signup", wtJSON(t, wtSignupFields(email)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/auth/signup = %d (%s), se esperaba 201", rec.Code, rec.Body)
	}
	p := wtDecodeProfile(t, rec, http.StatusCreated, "signup")
	return wtSessionCookie(t, rec, "signup").Value, p.Organization.ID
}

type wtProfile struct {
	User struct {
		ID, Name, Email string
	} `json:"user"`
	Organization struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		BusinessType string `json:"business_type"`
	} `json:"organization"`
}

func wtDecodeProfile(t *testing.T, rec *httptest.ResponseRecorder, status int, what string) wtProfile {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("%s = %d (%s), se esperaba %d", what, rec.Code, rec.Body, status)
	}
	var p wtProfile
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("%s: el cuerpo no es el perfil: %v (%s)", what, err, rec.Body)
	}
	if p.User.ID == "" || p.User.Email == "" || p.User.Name == "" || p.Organization.ID == "" {
		t.Fatalf("%s: perfil incompleto: %s", what, rec.Body)
	}
	return p
}

// wtAssertError checks status and the uniform body with code.
func wtAssertError(t *testing.T, rec *httptest.ResponseRecorder, status int, code, what string) {
	t.Helper()
	var body struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if rec.Code != status {
		t.Fatalf("%s = %d (%s), se esperaba %d %s", what, rec.Code, rec.Body, status, code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error == nil {
		t.Fatalf("%s: el cuerpo no es {\"error\":{\"code\",\"message\"}}: %v (%s)", what, err, rec.Body)
	}
	if body.Error.Code != code || body.Error.Message == "" {
		t.Fatalf("%s: error %+v, se esperaba el código %q con un mensaje", what, *body.Error, code)
	}
}

func (e *wtEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	n := -1
	if err := e.db.Owner.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("contar (%s): %v", sql, err)
	}
	return n
}

type wtOrganization struct {
	ID           string                     `json:"id"`
	Name         string                     `json:"name"`
	BusinessType string                     `json:"business_type"`
	Timezone     string                     `json:"timezone"`
	Hours        map[string]json.RawMessage `json:"hours"`
}

func (e *wtEnv) getOrganization(t *testing.T, raw string) (wtOrganization, string) {
	t.Helper()
	rec := e.do(http.MethodGet, "/api/organization", "", wtWithCookie(raw))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/organization = %d (%s), se esperaba 200", rec.Code, rec.Body)
	}
	var o wtOrganization
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil {
		t.Fatalf("GET /api/organization: %v (%s)", err, rec.Body)
	}
	return o, rec.Body.String()
}

func wtFreshToken(t *testing.T) string {
	t.Helper()
	raw, _, err := domain.NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	return raw
}

// ---------------------------------------------------------------- tests

// The plan's test. Catches organizations' routes left out, served without
// RequireSession (the handler would see no principal), or with a session
// that is not auth's; and a sign-up whose organizacion.creada never
// reaches the outbox (organizations built without the real publisher).
func TestWiring_SignupThenGetOrganization(t *testing.T) {
	e := newWtEnv(t, nil)
	raw, orgID := e.signup(t, "ana@mail.com")
	o, body := e.getOrganization(t, raw)
	if o.ID != orgID || o.Name != "Zapatería Lupita" || o.BusinessType != "zapateria" || o.Timezone != "America/Lima" {
		t.Fatalf("GET /api/organization = %s; se esperaba el negocio %s, Zapatería Lupita, zapateria, America/Lima", body, orgID)
	}
	if n := e.count(t, `select count(*) from outbox_events where type = 'organizacion.creada' and organization_id::text = $1`, orgID); n != 1 {
		t.Fatalf("hay %d eventos organizacion.creada del negocio, se esperaba 1", n)
	}
}

// Catches organizations' routes wired without RequireSession, or with a
// requireSession that answers with another code.
func TestWiring_OrganizationRoutesWithoutSession_Are401(t *testing.T) {
	e := newWtEnv(t, nil)
	hours := `{"monday":[{"open":"08:00","close":"12:00"}]}`
	wtAssertError(t, e.do(http.MethodGet, "/api/organization", ""), http.StatusUnauthorized, "auth.required", "GET /api/organization sin cookie")
	wtAssertError(t, e.do(http.MethodGet, "/api/organization", "", wtWithCookie(wtFreshToken(t))),
		http.StatusUnauthorized, "auth.required", "GET /api/organization con una cookie inventada")
	wtAssertError(t, e.do(http.MethodPut, "/api/organization/hours", hours), http.StatusUnauthorized, "auth.required", "PUT /api/organization/hours sin cookie")
}

// Catches RequireSameOrigin applied to some routes only, or not at all:
// it covers every /api/ path, organizations' and auth's, and even one that
// does not exist.
func TestWiring_OriginAndMediaTypeChecksCoverEveryAPIPath(t *testing.T) {
	e := newWtEnv(t, nil)
	raw, _ := e.signup(t, "ana@mail.com")
	_, before := e.getOrganization(t, raw)
	hours := `{"monday":[{"open":"08:00","close":"12:00"}]}`

	wtAssertError(t, e.do(http.MethodPut, "/api/organization/hours", hours, wtWithCookie(raw), wtWithOrigin("https://evil.example")),
		http.StatusForbidden, "auth.bad_origin", "PUT /api/organization/hours con Origin ajeno")
	wtAssertError(t, e.do(http.MethodPut, "/api/organization/hours", hours, wtWithCookie(raw), wtWithOrigin("")),
		http.StatusForbidden, "auth.bad_origin", "PUT /api/organization/hours sin Origin")
	wtAssertError(t, e.do(http.MethodPut, "/api/organization/hours", hours, wtWithCookie(raw), wtWithContentType("text/plain")),
		http.StatusUnsupportedMediaType, "request.unsupported_media_type", "PUT /api/organization/hours como text/plain")
	if _, after := e.getOrganization(t, raw); after != before {
		t.Fatalf("las peticiones rechazadas cambiaron el horario:\nantes %s\ndespués %s", before, after)
	}
	if rec := e.do(http.MethodPut, "/api/organization/hours", hours, wtWithCookie(raw)); rec.Code != http.StatusNoContent {
		t.Fatalf("PUT /api/organization/hours con el Origin correcto = %d (%s), se esperaba 204", rec.Code, rec.Body)
	}

	login := wtJSON(t, map[string]string{"email": "ana@mail.com", "password": wtPassword})
	wtAssertError(t, e.do(http.MethodPost, "/api/auth/login", login, wtWithOrigin("https://evil.example")),
		http.StatusForbidden, "auth.bad_origin", "POST /api/auth/login con Origin ajeno")
	wtAssertError(t, e.do(http.MethodPost, "/api/auth/signup", wtJSON(t, wtSignupFields("otra@mail.com")), wtWithOrigin("")),
		http.StatusForbidden, "auth.bad_origin", "POST /api/auth/signup sin Origin")
	wtAssertError(t, e.do(http.MethodPost, "/api/no-existe", "{}", wtWithOrigin("")),
		http.StatusForbidden, "auth.bad_origin", "POST /api/no-existe sin Origin")
	if n := e.count(t, `select count(*) from users`); n != 1 {
		t.Fatalf("hay %d usuarios; el registro sin Origin no debía crear nada", n)
	}
}

// Catches the origin check wrapped around the whole server: /healthz is
// for the orchestrator, which sends no Origin.
func TestWiring_Healthz_IsOutsideTheOriginCheck(t *testing.T) {
	e := newWtEnv(t, nil)
	rec := e.do(http.MethodGet, "/healthz", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"status":"ok"}` {
		t.Fatalf("GET /healthz = %d (%s), se esperaba 200 {\"status\":\"ok\"}", rec.Code, rec.Body)
	}
	post := e.do(http.MethodPost, "/healthz", "", wtWithOrigin(""))
	if post.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /healthz sin Origin = %d (%s), se esperaba el 405 del router: el chequeo de origen es solo para /api/", post.Code, post.Body)
	}
}

// The session's whole life through the router. Catches /me or logout
// without RequireSession, a profile without the business (no
// OrganizationReader), and a logout that leaves the session open.
func TestWiring_LoginMeLogoutMe(t *testing.T) {
	e := newWtEnv(t, nil)
	first, orgID := e.signup(t, "ana@mail.com")
	rec := e.do(http.MethodPost, "/api/auth/login", wtJSON(t, map[string]string{"email": " ANA@mail.com ", "password": wtPassword}))
	wtDecodeProfile(t, rec, http.StatusOK, "login")
	raw := wtSessionCookie(t, rec, "login").Value

	p := wtDecodeProfile(t, e.do(http.MethodGet, "/api/auth/me", "", wtWithCookie(raw)), http.StatusOK, "me")
	if p.User.Email != "ana@mail.com" || p.User.Name != "Ana Torres" ||
		p.Organization.ID != orgID || p.Organization.Name != "Zapatería Lupita" || p.Organization.BusinessType != "zapateria" {
		t.Fatalf("me = %+v; se esperaba Ana Torres (ana@mail.com) en Zapatería Lupita (%s, zapateria)", p, orgID)
	}

	out := e.do(http.MethodPost, "/api/auth/logout", "", wtWithCookie(raw))
	if out.Code != http.StatusNoContent {
		t.Fatalf("logout = %d (%s), se esperaba 204", out.Code, out.Body)
	}
	if c := wtSessionCookie(t, out, "logout"); c.MaxAge >= 0 {
		t.Fatalf("logout: la cookie tiene MaxAge %d, se esperaba Max-Age=0 para borrarla", c.MaxAge)
	}
	wtAssertError(t, e.do(http.MethodGet, "/api/auth/me", "", wtWithCookie(raw)), http.StatusUnauthorized, "auth.required", "me tras logout")
	if rec := e.do(http.MethodGet, "/api/auth/me", "", wtWithCookie(first)); rec.Code != http.StatusOK {
		t.Fatalf("me con la sesión del registro = %d (%s); logout cierra solo la suya", rec.Code, rec.Body)
	}
}

// Catches adapters that turn the errors of users and organizations into
// other errors: their codes must reach the client, and a failed sign-up
// leaves nothing.
func TestWiring_AdaptersKeepTheErrorCodes(t *testing.T) {
	e := newWtEnv(t, nil)
	for _, c := range []struct {
		field, value string
		status       int
		code         string
	}{
		{"business_type", "panaderia", http.StatusBadRequest, "organization.business_type_invalid"},
		{"business_name", "A", http.StatusBadRequest, "organization.name_invalid"},
		{"timezone", "Marte/Base", http.StatusBadRequest, "organization.timezone_invalid"},
		{"email", "ana", http.StatusBadRequest, "user.email_invalid"},
		{"owner_name", "", http.StatusBadRequest, "user.name_invalid"},
	} {
		f := wtSignupFields("ana@mail.com")
		f[c.field] = c.value
		wtAssertError(t, e.do(http.MethodPost, "/api/auth/signup", wtJSON(t, f)), c.status, c.code, "signup con "+c.field+" = "+c.value)
	}
	for _, table := range []string{"users", "organizations", "sessions"} {
		if n := e.count(t, "select count(*) from "+table); n != 0 {
			t.Fatalf("los registros fallidos dejaron %d filas en %s", n, table)
		}
	}
	e.signup(t, "ana@mail.com")
	wtAssertError(t, e.do(http.MethodPost, "/api/auth/signup", wtJSON(t, wtSignupFields(" ANA@mail.com"))),
		http.StatusConflict, "auth.email_taken", "signup duplicado")
}

// Catches a cookie or session built with constants instead of
// COOKIE_SECURE and SESSION_TTL, or services that ignore the injected
// clock.
func TestWiring_CookieAndSessionFollowTheConfig(t *testing.T) {
	e := newWtEnv(t, func(cfg *config.Config) {
		cfg.CookieSecure = false
		cfg.SessionTTL = 2 * time.Hour
	})
	rec := e.do(http.MethodPost, "/api/auth/signup", wtJSON(t, wtSignupFields("ana@mail.com")))
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup = %d (%s), se esperaba 201", rec.Code, rec.Body)
	}
	c := wtSessionCookie(t, rec, "signup")
	if c.Secure || c.MaxAge != 7200 || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Fatalf("cookie = Secure %v, MaxAge %d, HttpOnly %v, SameSite %v, Path %q; se esperaba no Secure, 7200, HttpOnly, Lax, \"/\"",
			c.Secure, c.MaxAge, c.HttpOnly, c.SameSite, c.Path)
	}
	if rec := e.do(http.MethodGet, "/api/auth/me", "", wtWithCookie(c.Value)); rec.Code != http.StatusOK {
		t.Fatalf("me = %d (%s), se esperaba 200", rec.Code, rec.Body)
	}
	e.clock.Advance(2 * time.Hour)
	wtAssertError(t, e.do(http.MethodGet, "/api/auth/me", "", wtWithCookie(c.Value)), http.StatusUnauthorized, "auth.required", "me tras SESSION_TTL")
}

// Catches auth built without the mailer or the public origin: the link
// must point to PUBLIC_ORIGIN, and the recovery works end to end.
func TestWiring_PasswordReset_MailsALinkToThePublicOrigin(t *testing.T) {
	const origin = "http://localhost:5173"
	e := newWtEnv(t, func(cfg *config.Config) { cfg.PublicOrigin = origin })
	e.signup(t, "ana@mail.com")
	rec := e.do(http.MethodPost, "/api/auth/password-reset/request", `{"email":"ana@mail.com"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("password-reset/request = %d (%s), se esperaba 202", rec.Code, rec.Body)
	}
	sent := e.mailer.all()
	if len(sent) != 1 || sent[0].to != "ana@mail.com" {
		t.Fatalf("correos = %+v, se esperaba 1 para ana@mail.com", sent)
	}
	m := regexp.MustCompile(regexp.QuoteMeta(origin+"/restablecer?token=") + `([A-Za-z0-9_-]{43})`).FindStringSubmatch(sent[0].body)
	if m == nil {
		t.Fatalf("el correo no tiene un enlace %s/restablecer?token=…:\n%s", origin, sent[0].body)
	}
	confirm := wtJSON(t, map[string]string{"token": m[1], "password": wtClaveNueva})
	if rec := e.do(http.MethodPost, "/api/auth/password-reset/confirm", confirm); rec.Code != http.StatusNoContent {
		t.Fatalf("password-reset/confirm = %d (%s), se esperaba 204", rec.Code, rec.Body)
	}
	login := e.do(http.MethodPost, "/api/auth/login", wtJSON(t, map[string]string{"email": "ana@mail.com", "password": wtClaveNueva}))
	wtDecodeProfile(t, login, http.StatusOK, "login con la contraseña nueva")
}
