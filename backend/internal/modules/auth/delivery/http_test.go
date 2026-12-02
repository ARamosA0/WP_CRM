package delivery_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/delivery"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/infrastructure"
	orgsapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/application"
	orgsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/infrastructure"
	usersapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/application"
	usersdomain "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/domain"
	usersinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// The endpoints are driven with httptest over a real application.Service:
// the real users and organizations services and repositories (connected to
// the auth ports by the small adapters below, as cmd/api does), the real
// auth stores and argon2id hasher, on PostgreSQL as the application role.
// Only the clock and the mailer are fake. The handler under test is the
// server with Register's routes behind RequireSameOrigin, as cmd/api serves
// /api/. The middlewares also have unit tests of their own at the end.

const (
	publicOrigin = "https://app.example.pe"
	ttl          = 720 * time.Hour
	password     = "ñandú2026"
	claveNueva   = "nueva-clave-1"
	jsonCT       = "application/json"
)

// start has microseconds, the precision of timestamptz.
var start = time.Date(2026, 12, 2, 15, 4, 5, 123456000, time.UTC)

// ------------------------------------------------------------- adapters

type userPort struct{ s *usersapp.Service }

func toRef(u usersdomain.User) application.UserRef {
	return application.UserRef{ID: u.ID, Email: u.Email, Name: u.Name, PasswordHash: u.PasswordHash}
}

func (a userPort) Create(ctx context.Context, email, name, hash string) (application.UserRef, error) {
	u, err := a.s.Create(ctx, email, name, hash)
	return toRef(u), err
}

func (a userPort) GetByEmail(ctx context.Context, email string) (application.UserRef, error) {
	u, err := a.s.GetByEmail(ctx, email)
	return toRef(u), err
}

func (a userPort) GetByID(ctx context.Context, id uuid.UUID) (application.UserRef, error) {
	u, err := a.s.GetByID(ctx, id)
	return toRef(u), err
}

func (a userPort) SetPasswordHash(ctx context.Context, id uuid.UUID, hash string) error {
	return a.s.SetPasswordHash(ctx, id, hash)
}

type orgPort struct{ s *orgsapp.Service }

func (a orgPort) Create(ctx context.Context, id uuid.UUID, name, businessType, timezone string, owner uuid.UUID) error {
	_, err := a.s.CreateOrganization(ctx, orgsapp.CreateInput{
		ID: id, Name: name, BusinessType: businessType, Timezone: timezone, OwnerUserID: owner,
	})
	return err
}

func (a orgPort) MembershipsOfUser(ctx context.Context, userID uuid.UUID) ([]application.MembershipRef, error) {
	ms, err := a.s.MembershipsOfUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]application.MembershipRef, 0, len(ms))
	for _, m := range ms {
		out = append(out, application.MembershipRef{OrganizationID: m.OrganizationID, Role: string(m.Role)})
	}
	return out, nil
}

// orgReader connects the organizations service to auth.OrganizationReader.
type orgReader struct{ s *orgsapp.Service }

func (a orgReader) Get(ctx context.Context, id uuid.UUID) (application.OrganizationRef, error) {
	o, err := a.s.Get(ctx, id)
	if err != nil {
		return application.OrganizationRef{}, err
	}
	return application.OrganizationRef{ID: o.ID, Name: o.Name, BusinessType: string(o.BusinessType)}, nil
}

// ---------------------------------------------------------------- fakes

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type mail struct{ to, subject, body string }

// fakeMailer records every attempt; with err set, every Send fails with it.
type fakeMailer struct {
	mu       sync.Mutex
	err      error
	attempts int
	sent     []mail
}

func (m *fakeMailer) Send(_ context.Context, to, subject, textBody string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.attempts++
	if m.err != nil {
		return m.err
	}
	m.sent = append(m.sent, mail{to: to, subject: subject, body: textBody})
	return nil
}

func (m *fakeMailer) all() []mail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.sent)
}

func (m *fakeMailer) tries() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.attempts
}

// failingSessions makes Get fail like a database that is down.
type failingSessions struct {
	application.SessionStore
	err error
}

func (f failingSessions) Get(context.Context, []byte) (domain.StoredSession, bool, error) {
	return domain.StoredSession{}, false, f.err
}

// ------------------------------------------------------------------ env

type env struct {
	db     *testkit.DB
	clock  *fakeClock
	mailer *fakeMailer
	deps   application.Deps
	svc    *application.Service
	h      http.Handler
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWith(t, delivery.CookieConfig{Secure: true, TTL: ttl})
}

// newEnvWith builds the env with cookie as the cookie configuration; the
// service's SessionTTL is cookie.TTL, as cmd/api sets both from SESSION_TTL.
func newEnvWith(t *testing.T, cookie delivery.CookieConfig) *env {
	t.Helper()
	db := testkit.NewPostgres(t)
	m := database.NewTxManager(db.App)
	e := &env{db: db, clock: &fakeClock{t: start}, mailer: &fakeMailer{}}
	users := usersapp.NewService(usersinfra.NewPostgresRepository(m), m, e.clock.Now)
	orgs := orgsapp.NewService(orgsinfra.NewPostgresRepository(m), m, eventbus.NewPublisher(m), e.clock.Now)
	e.deps = application.Deps{
		Users:        userPort{users},
		Orgs:         orgPort{orgs},
		OrgReader:    orgReader{orgs},
		Hasher:       infrastructure.NewArgon2Hasher(),
		Sessions:     infrastructure.NewPostgresSessions(m),
		Attempts:     infrastructure.NewPostgresAttempts(m),
		Resets:       infrastructure.NewPostgresResets(m),
		Mailer:       e.mailer,
		Tx:           m,
		Now:          e.clock.Now,
		SessionTTL:   cookie.TTL,
		PublicOrigin: publicOrigin,
	}
	e.svc = application.NewService(e.deps)
	srv := httpserver.New(slog.New(slog.DiscardHandler))
	delivery.Register(srv, e.svc, cookie)
	e.h = delivery.RequireSameOrigin(publicOrigin)(srv.Handler())
	return e
}

// ------------------------------------------------------------- requests

type reqOpt func(r *http.Request)

// withCookie sends raw as the session cookie, as a browser does.
func withCookie(raw string) reqOpt {
	return func(r *http.Request) { r.Header.Add("Cookie", delivery.CookieName+"="+raw) }
}

// withOrigin sets the Origin header; "" removes it.
func withOrigin(o string) reqOpt {
	return func(r *http.Request) { setOrDel(r.Header, "Origin", o) }
}

// withContentType sets the Content-Type header; "" removes it.
func withContentType(ct string) reqOpt {
	return func(r *http.Request) { setOrDel(r.Header, "Content-Type", ct) }
}

func setOrDel(h http.Header, key, v string) {
	if v == "" {
		h.Del(key)
		return
	}
	h.Set(key, v)
}

// serve sends the request to h. Requests other than GET and HEAD carry
// the public Origin and a JSON Content-Type, as the app sends them, unless
// an option changes them.
func serve(h http.Handler, method, path, body string, opts ...reqOpt) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if method != http.MethodGet && method != http.MethodHead {
		r.Header.Set("Origin", publicOrigin)
		r.Header.Set("Content-Type", jsonCT)
	}
	for _, o := range opts {
		o(r)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func (e *env) do(method, path, body string, opts ...reqOpt) *httptest.ResponseRecorder {
	return serve(e.h, method, path, body, opts...)
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return string(b)
}

// signupFields is a valid sign-up without timezone.
func signupFields(email string) map[string]string {
	return map[string]string{
		"business_name": "Zapatería Lupita",
		"business_type": "zapateria",
		"owner_name":    "Ana Torres",
		"email":         email,
		"password":      password,
	}
}

func (e *env) signupRec(t *testing.T, email string) *httptest.ResponseRecorder {
	t.Helper()
	return e.do(http.MethodPost, "/api/auth/signup", jsonOf(t, signupFields(email)))
}

// signup signs up email and returns its session cookie's value.
func (e *env) signup(t *testing.T, email string) string {
	t.Helper()
	rec := e.signupRec(t, email)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/auth/signup (%s) = %d (%s), se esperaba 201", email, rec.Code, rec.Body)
	}
	return sessionCookie(t, rec, "signup").Value
}

func (e *env) loginRec(t *testing.T, email, pw string) *httptest.ResponseRecorder {
	t.Helper()
	return e.do(http.MethodPost, "/api/auth/login", jsonOf(t, map[string]string{"email": email, "password": pw}))
}

func (e *env) me(raw string) *httptest.ResponseRecorder {
	return e.do(http.MethodGet, "/api/auth/me", "", withCookie(raw))
}

// ------------------------------------------------------------ assertions

// sessionCookie returns the one wacrm_session cookie set by rec.
func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder, what string) *http.Cookie {
	t.Helper()
	var found []*http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == delivery.CookieName {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s: %d cookies %s en Set-Cookie %q, se esperaba 1", what, len(found), delivery.CookieName, rec.Header().Values("Set-Cookie"))
	}
	return found[0]
}

func assertNoSetCookie(t *testing.T, rec *httptest.ResponseRecorder, what string) {
	t.Helper()
	if sc := rec.Header().Values("Set-Cookie"); len(sc) != 0 {
		t.Fatalf("%s: la respuesta %d puso cookies %q, no debía poner ninguna", what, rec.Code, sc)
	}
}

// assertSessionCookie checks the attributes of a session cookie.
func assertSessionCookie(t *testing.T, c *http.Cookie, secure bool, maxAge int, what string) {
	t.Helper()
	if c.Path != "/" || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Secure != secure || c.MaxAge != maxAge {
		t.Fatalf("%s: cookie %s = Path %q, HttpOnly %v, SameSite %v, Secure %v, MaxAge %d; se esperaba Path \"/\", HttpOnly, SameSite=Lax, Secure %v, MaxAge %d",
			what, c.Name, c.Path, c.HttpOnly, c.SameSite, c.Secure, c.MaxAge, secure, maxAge)
	}
	if _, ok := domain.HashToken(c.Value); !ok {
		t.Fatalf("%s: el valor de la cookie %q no es un token de sesión", what, c.Value)
	}
}

// assertClearingCookie checks the cookie that logout sends to delete the
// session cookie.
func assertClearingCookie(t *testing.T, c *http.Cookie, secure bool, what string) {
	t.Helper()
	if c.MaxAge >= 0 || c.Value != "" {
		t.Fatalf("%s: cookie %s = %q con MaxAge %d; se esperaba vacía con Max-Age=0 (MaxAge < 0 al leerla)", what, c.Name, c.Value, c.MaxAge)
	}
	if c.Path != "/" || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Secure != secure {
		t.Fatalf("%s: cookie que borra = Path %q, HttpOnly %v, SameSite %v, Secure %v; se esperaban los atributos de la cookie de sesión (Path \"/\", HttpOnly, Lax, Secure %v)",
			what, c.Path, c.HttpOnly, c.SameSite, c.Secure, secure)
	}
}

func assertJSONContentType(t *testing.T, rec *httptest.ResponseRecorder, what string) {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, jsonCT) {
		t.Fatalf("%s: Content-Type = %q, se esperaba application/json", what, ct)
	}
}

func keysOf(m map[string]json.RawMessage) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

// objectWithKeys decodes raw as a JSON object with exactly the keys want
// (sorted).
func objectWithKeys(t *testing.T, raw []byte, what string, want ...string) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		t.Fatalf("%s: no es un objeto JSON: %v (%s)", what, err, raw)
	}
	if got := keysOf(m); !slices.Equal(got, want) {
		t.Fatalf("%s: claves %v, se esperaban exactamente %v (%s)", what, got, want, raw)
	}
	return m
}

// assertError checks status and the uniform body
// {"error":{"code":code,"message":"<non-empty>"}}.
func assertError(t *testing.T, rec *httptest.ResponseRecorder, status int, code, what string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("%s = %d (%s), se esperaba %d %s", what, rec.Code, rec.Body, status, code)
	}
	assertJSONContentType(t, rec, what)
	top := objectWithKeys(t, rec.Body.Bytes(), what+": cuerpo", "error")
	detail := objectWithKeys(t, top["error"], what+": error", "code", "message")
	var gotCode, msg string
	if json.Unmarshal(detail["code"], &gotCode) != nil || json.Unmarshal(detail["message"], &msg) != nil {
		t.Fatalf("%s: code y message deben ser textos (%s)", what, rec.Body)
	}
	if gotCode != code || msg == "" {
		t.Fatalf("%s: error {code %q, message %q}, se esperaba el código %q con un mensaje", what, gotCode, msg, code)
	}
}

type profileJSON struct {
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

// decodeProfile checks status and that the body is exactly
// {"user":{"id","name","email"},"organization":{"id","name","business_type"}}.
func decodeProfile(t *testing.T, rec *httptest.ResponseRecorder, status int, what string) profileJSON {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("%s = %d (%s), se esperaba %d", what, rec.Code, rec.Body, status)
	}
	assertJSONContentType(t, rec, what)
	top := objectWithKeys(t, rec.Body.Bytes(), what+": cuerpo", "organization", "user")
	objectWithKeys(t, top["user"], what+": user", "email", "id", "name")
	objectWithKeys(t, top["organization"], what+": organization", "business_type", "id", "name")
	var p profileJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("%s: %v (%s)", what, err, rec.Body)
	}
	return p
}

// ids returns the user with email and their business, read as the owner.
func (e *env) ids(t *testing.T, email string) (userID, orgID uuid.UUID) {
	t.Helper()
	err := e.db.Owner.QueryRow(t.Context(),
		`select u.id, m.organization_id from users u join memberships m on m.user_id = u.id where u.email = $1`,
		email).Scan(&userID, &orgID)
	if err != nil {
		t.Fatalf("buscar el usuario %s y su negocio: %v", email, err)
	}
	return userID, orgID
}

// assertProfileOf checks that rec is the profile of the user signed up with
// signupFields(email), whose email is stored as stored.
func (e *env) assertProfileOf(t *testing.T, rec *httptest.ResponseRecorder, status int, stored, what string) {
	t.Helper()
	p := decodeProfile(t, rec, status, what)
	userID, orgID := e.ids(t, stored)
	if p.User.ID != userID.String() || p.User.Name != "Ana Torres" || p.User.Email != stored {
		t.Fatalf("%s: user = %+v, se esperaba {id %s, name Ana Torres, email %s}", what, p.User, userID, stored)
	}
	if p.Organization.ID != orgID.String() || p.Organization.Name != "Zapatería Lupita" || p.Organization.BusinessType != "zapateria" {
		t.Fatalf("%s: organization = %+v, se esperaba {id %s, name Zapatería Lupita, business_type zapateria}", what, p.Organization, orgID)
	}
}

func (e *env) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	n := -1
	if err := e.db.Owner.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("contar (%s): %v", sql, err)
	}
	return n
}

func sha(raw string) []byte {
	h := sha256.Sum256([]byte(raw))
	return h[:]
}

func (e *env) sessionsOf(t *testing.T, raw string) int {
	t.Helper()
	return e.count(t, `select count(*) from sessions where token_hash = $1`, sha(raw))
}

func freshToken(t *testing.T) string {
	t.Helper()
	raw, _, err := domain.NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	return raw
}

var linkRE = regexp.MustCompile(regexp.QuoteMeta(publicOrigin+"/restablecer?token=") + `([A-Za-z0-9_-]{43})`)

func tokenOf(t *testing.T, m mail) string {
	t.Helper()
	found := linkRE.FindAllStringSubmatch(m.body, -1)
	if len(found) != 1 {
		t.Fatalf("el correo debe tener un enlace %s/restablecer?token=…; tiene %d:\n%s", publicOrigin, len(found), m.body)
	}
	return found[0][1]
}

func (e *env) requestReset(t *testing.T, email string) *httptest.ResponseRecorder {
	t.Helper()
	return e.do(http.MethodPost, "/api/auth/password-reset/request", jsonOf(t, map[string]string{"email": email}))
}

func (e *env) confirmReset(t *testing.T, token, pw string) *httptest.ResponseRecorder {
	t.Helper()
	return e.do(http.MethodPost, "/api/auth/password-reset/confirm", jsonOf(t, map[string]string{"token": token, "password": pw}))
}

// --------------------------------------------------------------- signup

// The plan's test. Catches a cookie without HttpOnly, SameSite=Lax, Path /,
// Secure or the TTL as Max-Age; a cookie that is not the session's raw
// token; and a body that is not the profile of the new user and business.
func TestSignupEndpoint_SetsSecureSessionCookie(t *testing.T) {
	e := newEnv(t)
	rec := e.signupRec(t, "  Ana@Mail.com ")
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/auth/signup = %d (%s), se esperaba 201", rec.Code, rec.Body)
	}
	c := sessionCookie(t, rec, "signup")
	assertSessionCookie(t, c, true, 2592000, "signup")
	if n := e.sessionsOf(t, c.Value); n != 1 {
		t.Fatalf("hay %d sesiones con el SHA-256 del valor de la cookie; la cookie debe llevar el token de la sesión creada", n)
	}
	e.assertProfileOf(t, rec, http.StatusCreated, "ana@mail.com", "signup")
}

// Catches a handler that drops the timezone field or one that does not
// leave it to the default when it is missing.
func TestSignupEndpoint_PassesTheTimezone_AndDefaultsToLima(t *testing.T) {
	e := newEnv(t)
	f := signupFields("bogota@mail.com")
	f["timezone"] = "America/Bogota"
	if rec := e.do(http.MethodPost, "/api/auth/signup", jsonOf(t, f)); rec.Code != http.StatusCreated {
		t.Fatalf("signup con timezone = %d (%s), se esperaba 201", rec.Code, rec.Body)
	}
	e.signup(t, "lima@mail.com")
	for email, want := range map[string]string{"bogota@mail.com": "America/Bogota", "lima@mail.com": "America/Lima"} {
		_, orgID := e.ids(t, email)
		var tz string
		if err := e.db.Owner.QueryRow(t.Context(), `select timezone from organizations where id = $1`, orgID).Scan(&tz); err != nil {
			t.Fatalf("leer la zona del negocio de %s: %v", email, err)
		}
		if tz != want {
			t.Fatalf("negocio de %s: timezone %q, se esperaba %q", email, tz, want)
		}
	}
}

// Catches a hard-coded Secure or Max-Age: both come from CookieConfig, on
// the cookie that opens a session and on the one that deletes it.
func TestSignupEndpoint_FollowsTheCookieConfig(t *testing.T) {
	e := newEnvWith(t, delivery.CookieConfig{Secure: false, TTL: 2 * time.Hour})
	rec := e.signupRec(t, "ana@mail.com")
	if rec.Code != http.StatusCreated {
		t.Fatalf("signup = %d (%s), se esperaba 201", rec.Code, rec.Body)
	}
	c := sessionCookie(t, rec, "signup con Secure=false")
	assertSessionCookie(t, c, false, 7200, "signup con Secure=false y TTL 2h")

	out := e.do(http.MethodPost, "/api/auth/logout", "", withCookie(c.Value))
	if out.Code != http.StatusNoContent {
		t.Fatalf("logout = %d (%s), se esperaba 204", out.Code, out.Body)
	}
	assertClearingCookie(t, sessionCookie(t, out, "logout con Secure=false"), false, "logout con Secure=false")
}

// Catches a duplicate answered with a 500 or another code, or with a
// session cookie.
func TestSignupEndpoint_DuplicateEmail_Is409WithoutCookie(t *testing.T) {
	e := newEnv(t)
	e.signup(t, "ana@mail.com")
	rec := e.signupRec(t, " ANA@mail.com")
	assertError(t, rec, http.StatusConflict, "auth.email_taken", "signup con un correo ya registrado")
	assertNoSetCookie(t, rec, "signup duplicado")
}

// Catches validation errors that lose their code or status on the way out,
// that set a cookie, or that leave a user behind.
func TestSignupEndpoint_InvalidInput_Is400WithItsCode(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct{ field, value, code string }{
		{"password", "1234567", "auth.password_too_short"},
		{"email", "ana", "user.email_invalid"},
		{"owner_name", "", "user.name_invalid"},
		{"business_type", "panaderia", "organization.business_type_invalid"},
		{"business_name", "A", "organization.name_invalid"},
		{"timezone", "Marte/Base", "organization.timezone_invalid"},
	} {
		f := signupFields("ana@mail.com")
		f[c.field] = c.value
		rec := e.do(http.MethodPost, "/api/auth/signup", jsonOf(t, f))
		what := "signup con " + c.field + " = " + c.value
		assertError(t, rec, http.StatusBadRequest, c.code, what)
		assertNoSetCookie(t, rec, what)
	}
	if n := e.count(t, `select count(*) from users`); n != 0 {
		t.Fatalf("quedaron %d usuarios tras registros inválidos", n)
	}
}

// Catches a decoder that accepts unknown fields or a malformed body, on
// any of the JSON endpoints.
func TestJSONEndpoints_MalformedBodyOrUnknownField_Is400InvalidJSON(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{
		"/api/auth/signup",
		"/api/auth/login",
		"/api/auth/password-reset/request",
		"/api/auth/password-reset/confirm",
	} {
		for _, body := range []string{"{", "", `{"campo_raro":1}`, `{"email":"ana@mail.com","recordarme":true}`} {
			rec := e.do(http.MethodPost, path, body)
			what := "POST " + path + " con " + body
			assertError(t, rec, http.StatusBadRequest, "request.invalid_json", what)
			assertNoSetCookie(t, rec, what)
		}
	}
	if n := e.count(t, `select count(*) from users`); n != 0 || e.mailer.tries() != 0 {
		t.Fatalf("los cuerpos inválidos dejaron %d usuarios y %d correos", n, e.mailer.tries())
	}
}

// ---------------------------------------------------------------- login

// Catches a login without a cookie, one that reuses the old session, a
// cookie with other attributes than the sign-up's, and a wrong body.
func TestLogin_Is200WithANewCookieAndTheProfile(t *testing.T) {
	e := newEnv(t)
	first := e.signup(t, "ana@mail.com")
	rec := e.loginRec(t, " ANA@mail.com ", password)
	e.assertProfileOf(t, rec, http.StatusOK, "ana@mail.com", "login")
	c := sessionCookie(t, rec, "login")
	assertSessionCookie(t, c, true, 2592000, "login")
	if c.Value == first {
		t.Fatal("login devolvió la cookie del registro; debe abrir una sesión nueva")
	}
	e.assertProfileOf(t, e.me(c.Value), http.StatusOK, "ana@mail.com", "me con la cookie del login")
}

// Catches credential errors that reveal which part failed, lose the
// uniform body, or still set a cookie.
func TestLogin_WrongPasswordOrUnknownEmail_Is401WithoutCookie(t *testing.T) {
	e := newEnv(t)
	e.signup(t, "ana@mail.com")
	for _, c := range []struct{ email, pw string }{
		{"ana@mail.com", "contraseña-mala"},
		{"nadie@mail.com", password},
	} {
		rec := e.loginRec(t, c.email, c.pw)
		what := "login " + c.email + " / " + c.pw
		assertError(t, rec, http.StatusUnauthorized, "auth.invalid_credentials", what)
		assertNoSetCookie(t, rec, what)
	}
}

// Catches a rate limit that becomes a 500 or loses its code.
func TestLogin_AfterFiveFailures_Is429(t *testing.T) {
	e := newEnv(t)
	e.signup(t, "ana@mail.com")
	for i := range 5 {
		if rec := e.loginRec(t, "ana@mail.com", "contraseña-mala"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("fallo %d = %d (%s), se esperaba 401", i+1, rec.Code, rec.Body)
		}
	}
	rec := e.loginRec(t, "ana@mail.com", password)
	assertError(t, rec, http.StatusTooManyRequests, "auth.too_many_attempts", "6.º login, con la contraseña correcta")
	assertNoSetCookie(t, rec, "login bloqueado")
}

// ------------------------------------------------------------------- me

func TestMe_WithTheSessionCookie_IsTheProfile(t *testing.T) {
	e := newEnv(t)
	raw := e.signup(t, "ana@mail.com")
	e.assertProfileOf(t, e.me(raw), http.StatusOK, "ana@mail.com", "me")
}

// The plan's test (Review Focus 5). Catches /me without RequireSession,
// and a RequireSession that accepts an invented, malformed or expired
// cookie, or a missing one.
func TestMe_WithExpiredOrUnknownCookie_Is401(t *testing.T) {
	e := newEnv(t)
	raw := e.signup(t, "ana@mail.com")
	assertError(t, e.me(freshToken(t)), http.StatusUnauthorized, "auth.required", "me con una cookie inventada")
	assertError(t, e.me("no-es-un-token"), http.StatusUnauthorized, "auth.required", "me con una cookie malformada")
	assertError(t, e.do(http.MethodGet, "/api/auth/me", ""), http.StatusUnauthorized, "auth.required", "me sin cookie")
	if rec := e.me(raw); rec.Code != http.StatusOK {
		t.Fatalf("me con la cookie vigente = %d (%s), se esperaba 200", rec.Code, rec.Body)
	}
	e.clock.Advance(ttl)
	assertError(t, e.me(raw), http.StatusUnauthorized, "auth.required", "me con la cookie vencida (reloj + TTL)")
}

// --------------------------------------------------------------- logout

// The plan's test (Review Focus 5). Catches a logout that only clears the
// cookie (the session would still work), one that does not clear it, and
// one that closes every session of the user instead of this one.
func TestLogout_ClearsCookieAndSession(t *testing.T) {
	e := newEnv(t)
	raw := e.signup(t, "ana@mail.com")
	other := sessionCookie(t, e.loginRec(t, "ana@mail.com", password), "login").Value

	rec := e.do(http.MethodPost, "/api/auth/logout", "", withCookie(raw))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("POST /api/auth/logout = %d (%s), se esperaba 204", rec.Code, rec.Body)
	}
	assertClearingCookie(t, sessionCookie(t, rec, "logout"), true, "logout")
	if n := e.sessionsOf(t, raw); n != 0 {
		t.Fatalf("tras logout quedan %d sesiones con ese token", n)
	}
	assertError(t, e.me(raw), http.StatusUnauthorized, "auth.required", "me con la cookie cerrada")
	if got := e.me(other); got.Code != http.StatusOK {
		t.Fatalf("me con otra sesión del mismo usuario = %d (%s); logout solo cierra la suya", got.Code, got.Body)
	}
}

// Catches logout outside RequireSession.
func TestLogout_WithoutSession_Is401(t *testing.T) {
	e := newEnv(t)
	assertError(t, e.do(http.MethodPost, "/api/auth/logout", ""), http.StatusUnauthorized, "auth.required", "logout sin cookie")
	assertError(t, e.do(http.MethodPost, "/api/auth/logout", "", withCookie(freshToken(t))),
		http.StatusUnauthorized, "auth.required", "logout con una cookie inventada")
}

// ------------------------------------------------------- password reset

// Catches an answer that tells which emails have an account (another
// status or body for an unknown or malformed email) and a request that
// does not reach the service.
func TestPasswordResetRequest_Is202ForAnyEmail_AndMailsOnlyAKnownOne(t *testing.T) {
	e := newEnv(t)
	e.signup(t, "ana@mail.com")
	var bodies []string
	for _, email := range []string{"nadie@mail.com", "no-es-correo", ""} {
		rec := e.requestReset(t, email)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("password-reset/request con %q = %d (%s), se esperaba 202", email, rec.Code, rec.Body)
		}
		assertNoSetCookie(t, rec, "password-reset/request")
		bodies = append(bodies, rec.Body.String())
	}
	if n := e.mailer.tries(); n != 0 {
		t.Fatalf("se intentaron %d correos para correos sin cuenta, se esperaba 0", n)
	}
	rec := e.requestReset(t, " ANA@mail.com ")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("password-reset/request con un correo registrado = %d (%s), se esperaba 202", rec.Code, rec.Body)
	}
	for _, b := range bodies {
		if b != rec.Body.String() {
			t.Fatalf("la respuesta para un correo registrado (%q) difiere de la de uno sin cuenta (%q): revela qué correos existen", rec.Body, b)
		}
	}
	sent := e.mailer.all()
	if len(sent) != 1 || sent[0].to != "ana@mail.com" {
		t.Fatalf("correos enviados = %+v, se esperaba 1 para ana@mail.com", sent)
	}
	tokenOf(t, sent[0])
}

// Catches a mailer failure that becomes a 500 or shows up in the body.
func TestPasswordResetRequest_WhenTheMailerFails_IsStill202(t *testing.T) {
	e := newEnv(t)
	e.signup(t, "ana@mail.com")
	unknown := e.requestReset(t, "nadie@mail.com")
	e.mailer.err = errors.New("smtp caído: detalle-interno-secreto")
	rec := e.requestReset(t, "ana@mail.com")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("password-reset/request con el correo caído = %d (%s), se esperaba 202", rec.Code, rec.Body)
	}
	if e.mailer.tries() != 1 {
		t.Fatalf("se intentaron %d correos, se esperaba 1: la prueba debe pasar por el fallo del correo", e.mailer.tries())
	}
	if rec.Body.String() != unknown.Body.String() || strings.Contains(rec.Body.String(), "detalle-interno-secreto") {
		t.Fatalf("con el correo caído el cuerpo es %q; debe ser el mismo que para un correo sin cuenta (%q)", rec.Body, unknown.Body)
	}
}

// The full recovery through HTTP. Catches a confirm that does not change
// the password, that leaves old sessions open, or that lets the token be
// used twice.
func TestPasswordResetConfirm_Is204_ThenTheNewPasswordWorks_AndTheOldCookieIs401(t *testing.T) {
	e := newEnv(t)
	raw := e.signup(t, "ana@mail.com")
	if rec := e.requestReset(t, "ana@mail.com"); rec.Code != http.StatusAccepted {
		t.Fatalf("password-reset/request = %d (%s)", rec.Code, rec.Body)
	}
	sent := e.mailer.all()
	if len(sent) != 1 {
		t.Fatalf("se enviaron %d correos, se esperaba 1", len(sent))
	}
	token := tokenOf(t, sent[0])

	rec := e.confirmReset(t, token, claveNueva)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("password-reset/confirm = %d (%s), se esperaba 204", rec.Code, rec.Body)
	}
	assertError(t, e.me(raw), http.StatusUnauthorized, "auth.required", "me con la cookie de antes del cambio")
	assertError(t, e.loginRec(t, "ana@mail.com", password), http.StatusUnauthorized, "auth.invalid_credentials", "login con la contraseña anterior")
	e.assertProfileOf(t, e.loginRec(t, "ana@mail.com", claveNueva), http.StatusOK, "ana@mail.com", "login con la contraseña nueva")
	assertError(t, e.confirmReset(t, token, "otra-clave-2"), http.StatusBadRequest, "auth.reset_invalid", "2.º confirm con el mismo token")
}

// Catches confirm errors that lose their code or status.
func TestPasswordResetConfirm_Errors_Are400WithTheirCodes(t *testing.T) {
	e := newEnv(t)
	e.signup(t, "ana@mail.com")
	e.requestReset(t, "ana@mail.com")
	sent := e.mailer.all()
	if len(sent) != 1 {
		t.Fatalf("se enviaron %d correos, se esperaba 1", len(sent))
	}
	token := tokenOf(t, sent[0])
	assertError(t, e.confirmReset(t, freshToken(t), claveNueva), http.StatusBadRequest, "auth.reset_invalid", "confirm con un token inventado")
	assertError(t, e.confirmReset(t, "no-es-un-token", claveNueva), http.StatusBadRequest, "auth.reset_invalid", "confirm con un token malformado")
	assertError(t, e.confirmReset(t, token, "1234567"), http.StatusBadRequest, "auth.password_too_short", "confirm con 7 runas")
	assertError(t, e.confirmReset(t, token, strings.Repeat("ñ", 129)), http.StatusBadRequest, "auth.password_too_long", "confirm con 129 runas")
	if rec := e.confirmReset(t, token, claveNueva); rec.Code != http.StatusNoContent {
		t.Fatalf("confirm tras los rechazos = %d (%s); una contraseña inválida no gasta el token", rec.Code, rec.Body)
	}
}

// ------------------------------------------------ origin and media type

// The plan's test (Review Focus 5), through the routes. Catches signup,
// login, logout or the reset outside RequireSameOrigin: a foreign or
// missing Origin is rejected before anything runs.
func TestMutatingRequest_WithForeignOrigin_IsForbidden(t *testing.T) {
	e := newEnv(t)
	raw := e.signup(t, "ana@mail.com")
	for _, origin := range []string{"https://evil.example", ""} {
		for _, r := range []struct{ path, body string }{
			{"/api/auth/signup", jsonOf(t, signupFields("otra@mail.com"))},
			{"/api/auth/login", jsonOf(t, map[string]string{"email": "ana@mail.com", "password": password})},
			{"/api/auth/logout", ""},
			{"/api/auth/password-reset/request", `{"email":"ana@mail.com"}`},
		} {
			rec := e.do(http.MethodPost, r.path, r.body, withOrigin(origin), withCookie(raw))
			what := "POST " + r.path + " con Origin " + origin
			assertError(t, rec, http.StatusForbidden, "auth.bad_origin", what)
			assertNoSetCookie(t, rec, what)
		}
	}
	if n := e.count(t, `select count(*) from users`); n != 1 {
		t.Fatalf("hay %d usuarios, se esperaba solo el primero", n)
	}
	if e.mailer.tries() != 0 {
		t.Fatalf("se intentaron %d correos con un Origin ajeno", e.mailer.tries())
	}
	if rec := e.me(raw); rec.Code != http.StatusOK {
		t.Fatalf("el logout con Origin ajeno cerró la sesión: me = %d", rec.Code)
	}
}

// The plan's test. Catches a form post (what a cross-site <form> can send
// without a preflight) reaching the handlers.
func TestMutatingRequest_FormEncoded_Is415(t *testing.T) {
	e := newEnv(t)
	form := "business_name=Zapater%C3%ADa&business_type=zapateria&owner_name=Ana&email=ana%40mail.com&password=" + password
	rec := e.do(http.MethodPost, "/api/auth/signup", form, withContentType("application/x-www-form-urlencoded"))
	assertError(t, rec, http.StatusUnsupportedMediaType, "request.unsupported_media_type", "signup como formulario")
	assertNoSetCookie(t, rec, "signup como formulario")
	if n := e.count(t, `select count(*) from users`); n != 0 {
		t.Fatalf("el formulario creó %d usuarios", n)
	}
}

// ------------------------------------------------------------- secrets

// Catches a body or header that carries the session token, the password
// or its hash: the token travels only in Set-Cookie.
func TestResponses_NeverCarryThePasswordHashOrTheToken(t *testing.T) {
	e := newEnv(t)
	signup := e.signupRec(t, "ana@mail.com")
	signupToken := sessionCookie(t, signup, "signup").Value
	login := e.loginRec(t, "ana@mail.com", password)
	loginToken := sessionCookie(t, login, "login").Value
	var hash string
	if err := e.db.Owner.QueryRow(t.Context(), `select password_hash from users where email = 'ana@mail.com'`).Scan(&hash); err != nil {
		t.Fatalf("leer el hash: %v", err)
	}
	me := e.me(loginToken)
	logout := e.do(http.MethodPost, "/api/auth/logout", "", withCookie(loginToken))
	for _, c := range []struct {
		name  string
		rec   *httptest.ResponseRecorder
		token string
	}{
		{"signup", signup, signupToken},
		{"login", login, loginToken},
		{"me", me, loginToken},
		{"logout", logout, loginToken},
	} {
		name, body := c.name, c.rec.Body.String()
		for _, secret := range []string{c.token, signupToken, hash, password, "argon2"} {
			if strings.Contains(body, secret) {
				t.Fatalf("%s: el cuerpo contiene %q: %s", name, secret, body)
			}
		}
		for key, vals := range c.rec.Header() {
			if key == "Set-Cookie" {
				continue
			}
			for _, v := range vals {
				if strings.Contains(v, c.token) {
					t.Fatalf("%s: la cabecera %s lleva el token", name, key)
				}
			}
		}
	}
}

// ------------------------------------------------ RequireSession (unit)

// next records what reached it and answers with a recognizable response.
type next struct {
	calls     int
	principal authctx.Principal
	hasP      bool
	method    string
	header    http.Header
	body      string
}

func (n *next) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.calls++
		n.principal, n.hasP = authctx.From(r.Context())
		n.method = r.Method
		n.header = r.Header.Clone()
		b, _ := io.ReadAll(r.Body)
		n.body = string(b)
		w.Header().Set("X-Next", "si")
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("respuesta de next"))
	})
}

func assertFromNext(t *testing.T, rec *httptest.ResponseRecorder, what string) {
	t.Helper()
	if rec.Code != http.StatusTeapot || rec.Header().Get("X-Next") != "si" || rec.Body.String() != "respuesta de next" {
		t.Fatalf("%s: respuesta %d %q (%s); se esperaba la de next sin cambios", what, rec.Code, rec.Header(), rec.Body)
	}
}

// Catches a middleware that puts no principal, or another one, in the
// context, or that changes next's response.
func TestRequireSession_WithAValidCookie_PutsThePrincipalAndCallsNext(t *testing.T) {
	e := newEnv(t)
	sess, err := e.svc.SignUp(t.Context(), application.SignUpInput{
		BusinessName: "Zapatería Lupita", BusinessType: "zapateria", OwnerName: "Ana Torres", Email: "ana@mail.com", Password: password,
	})
	if err != nil {
		t.Fatalf("SignUp: %v", err)
	}
	n := &next{}
	rec := serve(delivery.RequireSession(e.svc)(n.handler()), http.MethodGet, "/cualquier-ruta", "", withCookie(sess.RawToken))
	assertFromNext(t, rec, "RequireSession con una sesión válida")
	if n.calls != 1 || !n.hasP || n.principal != sess.Principal {
		t.Fatalf("next: %d llamadas, principal %+v (presente %v); se esperaba 1 llamada con %+v", n.calls, n.principal, n.hasP, sess.Principal)
	}
}

// Catches a middleware that answers 401 but still calls next, or that
// accepts a missing, invented, malformed, expired or misnamed cookie.
func TestRequireSession_WithoutAValidSession_Is401AndDoesNotCallNext(t *testing.T) {
	e := newEnv(t)
	sess, err := e.svc.SignUp(t.Context(), application.SignUpInput{
		BusinessName: "Zapatería Lupita", BusinessType: "zapateria", OwnerName: "Ana Torres", Email: "ana@mail.com", Password: password,
	})
	if err != nil {
		t.Fatalf("SignUp: %v", err)
	}
	n := &next{}
	h := delivery.RequireSession(e.svc)(n.handler())
	misnamed := func(r *http.Request) { r.Header.Add("Cookie", "session="+sess.RawToken) }
	for what, opts := range map[string][]reqOpt{
		"sin cookie":                  nil,
		"con una cookie inventada":    {withCookie(freshToken(t))},
		"con una cookie malformada":   {withCookie("no-es-un-token")},
		"con una cookie vacía":        {withCookie("")},
		"con el token en otra cookie": {misnamed},
	} {
		assertError(t, serve(h, http.MethodGet, "/cualquier-ruta", "", opts...), http.StatusUnauthorized, "auth.required", "RequireSession "+what)
	}
	e.clock.Advance(ttl)
	assertError(t, serve(h, http.MethodGet, "/cualquier-ruta", "", withCookie(sess.RawToken)),
		http.StatusUnauthorized, "auth.required", "RequireSession con la sesión vencida")
	if n.calls != 0 {
		t.Fatalf("next se llamó %d veces sin una sesión válida", n.calls)
	}
}

// Catches an internal failure answered as 401 (it would log everyone out
// while the database is down) or with its text in the body.
func TestRequireSession_WhenAuthenticateFails_Is500AndDoesNotCallNext(t *testing.T) {
	e := newEnv(t)
	d := e.deps
	d.Sessions = failingSessions{SessionStore: d.Sessions, err: errors.New("sesiones caídas: detalle-interno-secreto")}
	n := &next{}
	rec := serve(delivery.RequireSession(application.NewService(d))(n.handler()), http.MethodGet, "/cualquier-ruta", "", withCookie(freshToken(t)))
	assertError(t, rec, http.StatusInternalServerError, "internal", "RequireSession con las sesiones caídas")
	if strings.Contains(rec.Body.String(), "detalle-interno-secreto") {
		t.Fatalf("el 500 revela la causa: %s", rec.Body)
	}
	if n.calls != 0 {
		t.Fatalf("next se llamó %d veces con Authenticate fallando", n.calls)
	}
}

// --------------------------------------------- RequireSameOrigin (unit)

var mutating = []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

// Catches a prefix, suffix or case-insensitive comparison of Origin, a
// check limited to POST, and a 403 that still calls next.
func TestRequireSameOrigin_ForeignOrMissingOrigin_Is403OnEveryMutatingMethod(t *testing.T) {
	for _, method := range mutating {
		for _, origin := range []string{
			"",
			"https://evil.example",
			"https://app.example.pe.evil.com",
			"https://evil.app.example.pe",
			"http://app.example.pe",
			"https://app.example.pe:8443",
			"https://app.example.pe:443",
			"https://app.example.pe/",
			"https://APP.example.pe",
			"null",
		} {
			n := &next{}
			rec := serve(delivery.RequireSameOrigin(publicOrigin)(n.handler()), method, "/api/cualquier-ruta", `{}`, withOrigin(origin))
			what := method + " con Origin " + `"` + origin + `"`
			assertError(t, rec, http.StatusForbidden, "auth.bad_origin", what)
			if n.calls != 0 {
				t.Fatalf("%s: next se llamó", what)
			}
		}
	}
}

// Catches a Content-Type check by prefix or limited to POST, a missing
// Content-Type let through, and a 415 that still calls next.
func TestRequireSameOrigin_NonJSONContentType_Is415OnEveryMutatingMethod(t *testing.T) {
	for _, method := range mutating {
		for _, ct := range []string{
			"",
			"application/x-www-form-urlencoded",
			"multipart/form-data; boundary=xyz",
			"text/plain",
			"text/plain; charset=utf-8",
			"application/jsonx",
		} {
			n := &next{}
			rec := serve(delivery.RequireSameOrigin(publicOrigin)(n.handler()), method, "/api/cualquier-ruta", `{}`, withContentType(ct))
			what := method + " con Content-Type " + `"` + ct + `"`
			assertError(t, rec, http.StatusUnsupportedMediaType, "request.unsupported_media_type", what)
			if n.calls != 0 {
				t.Fatalf("%s: next se llamó", what)
			}
		}
	}
}

// Catches the checks in the wrong order: a foreign site learns nothing
// about the media type rules.
func TestRequireSameOrigin_ChecksTheOriginBeforeTheContentType(t *testing.T) {
	n := &next{}
	rec := serve(delivery.RequireSameOrigin(publicOrigin)(n.handler()), http.MethodPost, "/api/cualquier-ruta", "a=1",
		withOrigin("https://evil.example"), withContentType("application/x-www-form-urlencoded"))
	assertError(t, rec, http.StatusForbidden, "auth.bad_origin", "Origin ajeno y formulario")
}

// Catches a middleware that rejects JSON with parameters, that consumes the
// body, or that changes next's response.
func TestRequireSameOrigin_SameOriginJSON_ReachesNextWithItsBody(t *testing.T) {
	for _, method := range mutating {
		for _, ct := range []string{"application/json", "application/json; charset=utf-8"} {
			n := &next{}
			rec := serve(delivery.RequireSameOrigin(publicOrigin)(n.handler()), method, "/api/cualquier-ruta", `{"a":1}`, withContentType(ct))
			what := method + " con " + ct
			assertFromNext(t, rec, what)
			if n.calls != 1 || n.method != method || n.body != `{"a":1}` {
				t.Fatalf("%s: next recibió %d llamadas, método %q, cuerpo %q; se esperaba 1 con el cuerpo intacto", what, n.calls, n.method, n.body)
			}
		}
	}
}

// Catches a check applied to reads: GET, HEAD and OPTIONS pass whatever
// their Origin and Content-Type, untouched.
func TestRequireSameOrigin_Reads_PassUntouched(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions} {
		n := &next{}
		rec := serve(delivery.RequireSameOrigin(publicOrigin)(n.handler()), method, "/api/cualquier-ruta", "x=1",
			withOrigin("https://evil.example"), withContentType("application/x-www-form-urlencoded"))
		if n.calls != 1 || n.method != method || n.body != "x=1" ||
			n.header.Get("Origin") != "https://evil.example" || n.header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Fatalf("%s: next recibió %d llamadas, método %q, cuerpo %q, cabeceras %v; se esperaba la petición intacta", method, n.calls, n.method, n.body, n.header)
		}
		if method == http.MethodHead {
			if rec.Code != http.StatusTeapot || rec.Header().Get("X-Next") != "si" {
				t.Fatalf("HEAD: respuesta %d %v, se esperaba la de next", rec.Code, rec.Header())
			}
			continue
		}
		assertFromNext(t, rec, method)
	}
}
