// Package adversarial_test holds the adversarial tests of story 7 of
// Phase 1 (feature/fase1-estado-conexion): they try to break what NIMBRA
// does with the account_update and smb_message_echoes webhooks of Meta, the
// state of the connection through the API (disconnected, phone_idle), the
// reconnection through Embedded Signup and the email to the owners, over a
// real database as the application role. Integration tests skip under
// -short through testkit.
package adversarial_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	authapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/application"
	authdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/delivery"
	authinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/infrastructure"
	channelsapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/application"
	channelsdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/delivery"
	channelsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/infrastructure"
	convapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/application"
	convdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/delivery"
	convinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/infrastructure"
	orgsapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/application"
	orgsdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/delivery"
	orgsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/infrastructure"
	usersapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/application"
	usersdomain "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/domain"
	usersinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/secrets"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/notifications"
	"github.com/ARamosA0/WP_CRM/backend/internal/workers"
	"github.com/ARamosA0/WP_CRM/backend/tests/fakemeta"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

const (
	appOrigin    = "https://app.example.pe"
	cookieName   = "wacrm_session"
	sessionTTL   = 720 * time.Hour
	goodPass     = "ñandú2026"
	advAppID     = "1234567890"
	advConfigID  = "9876543210"
	advSecret    = "secreto-de-la-app-adversarial" //nolint:gosec // G101: fake secret of the tests.
	advVerifyTok = "token-de-verificacion-adv"     //nolint:gosec // G101: fake token of the tests.
)

// advKeyRaw is the token encryption key of the tests (32 bytes).
var advKeyRaw = []byte("0123456789abcdef0123456789abcdef")

// syncBuffer is an io.Writer safe for concurrent use: it collects logs.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// mail is one email the recording mailer was asked to send.
type mail struct{ to, subject, body string }

// recMailer records the emails it is asked to send. fail, when set, decides
// whether one send fails (attempt counts the sends to that address, from 1).
type recMailer struct {
	mu       sync.Mutex
	sent     []mail
	attempts map[string]int
	fail     func(to string, attempt int) error
}

func (m *recMailer) Send(_ context.Context, to, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.attempts == nil {
		m.attempts = map[string]int{}
	}
	m.attempts[to]++
	if m.fail != nil {
		if err := m.fail(to, m.attempts[to]); err != nil {
			return err
		}
	}
	m.sent = append(m.sent, mail{to, subject, body})
	return nil
}

func (m *recMailer) mails() []mail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]mail(nil), m.sent...)
}

// to returns the emails delivered to addr.
func (m *recMailer) to(addr string) []mail {
	var out []mail
	for _, x := range m.mails() {
		if x.to == addr {
			out = append(out, x)
		}
	}
	return out
}

var errSMTP = errors.New("smtp: 451 intente más tarde")

// env is the API, the receptor and the workers (with the notices by email)
// over one fresh database, composed as cmd/api, cmd/receptor and
// cmd/workers compose them, with the Graph API of fakemeta behind graph.
type env struct {
	t        *testing.T
	db       *testkit.DB
	m        *database.TxManager
	api      http.Handler
	receptor http.Handler
	d        *eventbus.Dispatcher
	logs     *syncBuffer
	fake     *fakemeta.Fake
	mail     *recMailer
	cipher   *secrets.Cipher
	// gate, when set, wraps every request to the Graph API.
	gate func(w http.ResponseWriter, r *http.Request, next http.Handler)
	gmu  sync.Mutex
}

type envOpt struct {
	backoff func(int) time.Duration
	// mailer replaces the recording mailer (for example, a real SMTP one).
	mailer notifications.Mailer
}

func newEnv(t *testing.T) *env { return newEnvWith(t, envOpt{}) }

func newEnvWith(t *testing.T, o envOpt) *env {
	t.Helper()
	db := testkit.NewPostgres(t)
	logs := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	e := &env{t: t, db: db, m: database.NewTxManager(db.App), logs: logs, mail: &recMailer{}}

	e.fake = fakemeta.New(advAppID, advSecret)
	fh := e.fake.Handler()
	srvGraph := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.gmu.Lock()
		g := e.gate
		e.gmu.Unlock()
		if g != nil {
			g(w, r, fh)
			return
		}
		fh.ServeHTTP(w, r)
	}))
	t.Cleanup(srvGraph.Close)

	m := e.m
	now := time.Now
	users := usersapp.NewService(usersinfra.NewPostgresRepository(m), m, now)
	orgs := orgsapp.NewService(orgsinfra.NewPostgresRepository(m), m, eventbus.NewPublisher(m), now)
	auth := authapp.NewService(authapp.Deps{
		Users:        userPort{users},
		Orgs:         orgPort{orgs},
		OrgReader:    orgReader{orgs},
		Hasher:       authinfra.NewArgon2Hasher(),
		Sessions:     authinfra.NewPostgresSessions(m),
		Attempts:     authinfra.NewPostgresAttempts(m),
		Resets:       authinfra.NewPostgresResets(m),
		Mailer:       noMail{},
		Tx:           m,
		Now:          now,
		SessionTTL:   sessionTTL,
		PublicOrigin: appOrigin,
	})
	cipher, err := secrets.NewCipher(advKeyRaw)
	if err != nil {
		t.Fatal(err)
	}
	e.cipher = cipher
	srv := httpserver.New(logger)
	authdelivery.Register(srv, auth, authdelivery.CookieConfig{Secure: true, TTL: sessionTTL})
	orgsdelivery.Register(srv, orgs, authdelivery.RequireSession(auth))
	connection := channelsapp.NewConnectionService(channelsapp.ConnectionDeps{
		Numbers: channelsinfra.NewPostgresNumbers(m),
		Graph:   channelsinfra.NewMetaGraph(srvGraph.URL, "v26.0", advAppID, advSecret),
		Sealer:  cipher,
		Tx:      m,
		Now:     now,
	})
	conversations := convapp.NewService(convinfra.NewPostgresRepository(m), m, now)
	convdelivery.Register(srv, conversations, authdelivery.RequireSession(auth))
	channelsdelivery.Register(srv, connection, channelsdelivery.Setup{AppID: advAppID, ConfigID: advConfigID, GraphVersion: "v26.0"},
		authdelivery.RequireSession(auth))
	routes := srv.Handler()
	mux := http.NewServeMux()
	mux.Handle("/api/", authdelivery.RequireSameOrigin(appOrigin)(routes))
	mux.Handle("/", routes)
	e.api = mux

	// The receptor, as cmd/receptor/main.go composes it.
	rsrv := httpserver.New(logger)
	rx := channelsapp.NewService(channelsinfra.NewPostgresInbox(m), m, eventbus.NewPublisher(m))
	channelsdelivery.RegisterWebhooks(rsrv, logger, rx, advVerifyTok, advSecret)
	e.receptor = rsrv.Handler()

	backoff := o.backoff
	if backoff == nil {
		backoff = func(int) time.Duration { return 0 }
	}
	e.d = eventbus.NewDispatcher(db.App, eventbus.Options{Logger: logger, Backoff: backoff})
	workers.Subscribe(e.d, db.App, logger)
	var mailer notifications.Mailer = e.mail
	if o.mailer != nil {
		mailer = o.mailer
	}
	workers.SubscribeNotices(e.d, db.App, mailer, appOrigin)
	return e
}

func (e *env) setGate(g func(w http.ResponseWriter, r *http.Request, next http.Handler)) {
	e.gmu.Lock()
	defer e.gmu.Unlock()
	e.gate = g
}

type noMail struct{}

func (noMail) Send(context.Context, string, string, string) error { return nil }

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

// --- API ---

// call sends a request to the API with the session cookie raw (if any).
// Requests other than GET carry the app's Origin and JSON.
func (e *env) call(method, path, body, raw string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	if method != http.MethodGet {
		r.Header.Set("Origin", appOrigin)
		r.Header.Set("Content-Type", "application/json")
	}
	if raw != "" {
		r.Header.Set("Cookie", cookieName+"="+raw)
	}
	rec := httptest.NewRecorder()
	e.api.ServeHTTP(rec, r)
	return rec
}

// signup registers a business and returns its session cookie and id.
func (e *env) signup(email, business string) (string, uuid.UUID) {
	e.t.Helper()
	return e.signupAs(email, business, "Ana Torres")
}

func (e *env) signupAs(email, business, owner string) (string, uuid.UUID) {
	e.t.Helper()
	body := toJSON(e.t, map[string]string{
		"business_name": business, "business_type": "zapateria", "owner_name": owner,
		"email": email, "password": goodPass,
	})
	rec := e.call(http.MethodPost, "/api/auth/signup", body, "")
	if rec.Code != http.StatusCreated {
		e.t.Fatalf("signup %s = %d %s", email, rec.Code, rec.Body)
	}
	var raw string
	for _, c := range rec.Result().Cookies() {
		if c.Name == cookieName {
			raw = c.Value
		}
	}
	var p struct {
		Organization struct {
			ID string `json:"id"`
		} `json:"organization"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || raw == "" {
		e.t.Fatalf("signup sin cookie o perfil: %v %s", err, rec.Body)
	}
	return raw, uuid.MustParse(p.Organization.ID)
}

// num is a number of Meta for the fake, named by id.
func num(id string) fakemeta.Number {
	return fakemeta.Number{
		WABAID: "waba-" + id, PhoneNumberID: "pn-" + id,
		DisplayPhoneNumber: "+51 900 000 " + id, VerifiedName: "Negocio " + id,
	}
}

// connect connects number n to the business of raw through the API, with a
// code the fake knows.
func (e *env) connect(raw, code string, n fakemeta.Number) *httptest.ResponseRecorder {
	e.t.Helper()
	e.fake.AddSignup(code, n)
	return e.call(http.MethodPost, "/api/channels/whatsapp/connect",
		toJSON(e.t, map[string]string{"code": code, "waba_id": n.WABAID, "phone_number_id": n.PhoneNumberID}), raw)
}

// mustConnect connects n and expects 200.
func (e *env) mustConnect(raw, code string, n fakemeta.Number) {
	e.t.Helper()
	if rec := e.connect(raw, code, n); rec.Code != http.StatusOK {
		e.t.Fatalf("conectar %s = %d %s", n.PhoneNumberID, rec.Code, rec.Body)
	}
}

// statusJSON is GET /api/channels/whatsapp.
type statusJSON struct {
	Connected          bool   `json:"connected"`
	DisplayPhoneNumber string `json:"display_phone_number"`
	VerifiedName       string `json:"verified_name"`
	Disconnected       bool   `json:"disconnected"`
	PhoneIdle          bool   `json:"phone_idle"`
}

func (e *env) status(raw string) statusJSON {
	e.t.Helper()
	rec := e.call(http.MethodGet, "/api/channels/whatsapp", "", raw)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("GET /api/channels/whatsapp = %d %s", rec.Code, rec.Body)
	}
	var s statusJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func errCode(rec *httptest.ResponseRecorder) string {
	var b struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	return b.Error.Code
}

// --- receptor and workers ---

func sign(body []byte) string {
	mac := hmac.New(sha256.New, []byte(advSecret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// post sends body to POST /webhooks/meta, signed.
func (e *env) post(body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/webhooks/meta", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Hub-Signature-256", sign(body))
	rec := httptest.NewRecorder()
	e.receptor.ServeHTTP(rec, r)
	return rec
}

// deliver posts body correctly signed and expects 200.
func (e *env) deliver(body []byte) {
	e.t.Helper()
	if rec := e.post(body); rec.Code != http.StatusOK {
		e.t.Fatalf("webhook firmado = %d %s, se esperaba 200", rec.Code, rec.Body)
	}
}

// pump runs the workers until nothing is left to do now (at most rounds
// rounds). It returns the last dispatcher error.
func (e *env) pump() error { return e.pumpN(60) }

func (e *env) pumpN(rounds int) error {
	e.t.Helper()
	var last error
	for range rounds {
		fanned, err := e.d.FanOut(e.t.Context())
		if err != nil {
			last = err
		}
		processed, err := e.d.ProcessBatch(e.t.Context())
		if err != nil {
			last = err
		}
		if fanned == 0 && processed == 0 {
			return last
		}
	}
	return last
}

// receive delivers body and runs the workers.
func (e *env) receive(body []byte) {
	e.t.Helper()
	e.deliver(body)
	if err := e.pump(); err != nil {
		e.t.Fatalf("workers: %v", err)
	}
}

// business creates a business directly in the database, connected to
// phoneNumberID in the account wabaID when phoneNumberID is not empty.
func (e *env) business(name, wabaID, phoneNumberID string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	if _, err := e.db.Owner.Exec(e.t.Context(), `
		INSERT INTO organizations (id, name, business_type, timezone, hours, created_at)
		VALUES ($1, $2, 'zapateria', 'America/Lima', '{}', now())`, id, name); err != nil {
		e.t.Fatalf("crear el negocio: %v", err)
	}
	if phoneNumberID != "" {
		e.connectRaw(id, wabaID, phoneNumberID, time.Now().Add(-time.Hour))
	}
	return id
}

// connectRaw connects phoneNumberID of wabaID to org directly in the
// database, as Add does (state_reported_at = connected_at).
func (e *env) connectRaw(org uuid.UUID, wabaID, phoneNumberID string, at time.Time) {
	e.t.Helper()
	if _, err := e.db.Owner.Exec(e.t.Context(), `
		INSERT INTO channels_whatsapp_numbers
		  (organization_id, waba_id, phone_number_id, display_phone_number, verified_name, access_token, connected_at, state_reported_at)
		VALUES ($1, $2, $3, '+51 987 654 321', 'Negocio', '\x00', $4, $4)`, org, wabaID, phoneNumberID, at); err != nil {
		e.t.Fatalf("conectar el número: %v", err)
	}
}

// member adds a person with role to the business org and returns its id.
func (e *env) member(org uuid.UUID, role, name, email string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	ctx := e.t.Context()
	if _, err := e.db.Owner.Exec(ctx, `
		INSERT INTO users (id, email, name, password_hash, created_at) VALUES ($1, $2, $3, 'x', now())`,
		id, email, name); err != nil {
		e.t.Fatalf("crear el usuario: %v", err)
	}
	e.addMembership(org, id, role)
	return id
}

func (e *env) addMembership(org, user uuid.UUID, role string) {
	e.t.Helper()
	if _, err := e.db.Owner.Exec(e.t.Context(), `
		INSERT INTO memberships (organization_id, user_id, role, available, in_rotation, created_at)
		VALUES ($1, $2, $3, true, true, clock_timestamp())`, org, user, role); err != nil {
		e.t.Fatalf("crear la membresía: %v", err)
	}
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.Owner.QueryRow(e.t.Context(), q, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
	return n
}

// announced counts the events of eventType published for org.
func (e *env) announced(eventType string, org uuid.UUID) int {
	e.t.Helper()
	return e.count(`SELECT count(*) FROM outbox_events WHERE type = $1 AND organization_id = $2`, eventType, org)
}

// notDone lists deliveries that did not end as done.
func (e *env) notDone() []string {
	e.t.Helper()
	rows, err := e.db.Owner.Query(e.t.Context(),
		`SELECT left(handler || ':' || status || ':' || attempts || ':' || coalesce(last_error, ''), 220) FROM event_deliveries WHERE status <> 'done' ORDER BY id`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// conn is what NIMBRA keeps of the connection of a business's number.
type conn struct {
	WABAID          string
	PhoneNumberID   string
	ConnectedAt     time.Time
	DisconnectedAt  *time.Time
	Reason          *string
	StateReportedAt *time.Time
	LastEchoAt      *time.Time
	Token           []byte
}

func (c conn) disconnected() bool { return c.DisconnectedAt != nil }

func (e *env) conn(org uuid.UUID) conn {
	e.t.Helper()
	var c conn
	if err := e.db.Owner.QueryRow(e.t.Context(), `
		SELECT waba_id, phone_number_id, connected_at, disconnected_at, disconnect_reason, state_reported_at, last_echo_at, access_token
		FROM channels_whatsapp_numbers WHERE organization_id = $1`, org).
		Scan(&c.WABAID, &c.PhoneNumberID, &c.ConnectedAt, &c.DisconnectedAt, &c.Reason, &c.StateReportedAt, &c.LastEchoAt, &c.Token); err != nil {
		e.t.Fatalf("leer la conexión: %v", err)
	}
	return c
}

// exec runs q as the owner of the database (outside RLS).
func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.db.Owner.Exec(e.t.Context(), q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

// --- bodies of Meta ---

// update is one account_update change: entryID and time of its entry, and
// the value Meta reports. A nil time leaves the "time" key out; any other
// value goes as it is.
type update struct {
	entryID string
	time    any
	value   map[string]any
}

// accountUpdates returns one notification with one entry per update.
func accountUpdates(t *testing.T, us ...update) []byte {
	t.Helper()
	entries := make([]any, 0, len(us))
	for _, u := range us {
		en := map[string]any{
			"id":      u.entryID,
			"changes": []any{map[string]any{"field": "account_update", "value": u.value}},
		}
		if u.time != nil {
			en["time"] = u.time
		}
		entries = append(entries, en)
	}
	return mustJSON(t, map[string]any{"object": "whatsapp_business_account", "entry": entries})
}

// removed is a PARTNER_REMOVED of wabaID at at, for reason.
func removed(wabaID string, at time.Time, reason string) update {
	return update{entryID: "negocio-en-meta", time: at.Unix(), value: map[string]any{
		"event":              "PARTNER_REMOVED",
		"waba_info":          map[string]any{"waba_id": wabaID, "owner_business_id": "negocio-en-meta"},
		"disconnection_info": map[string]any{"reason": reason, "initiated_by": "SYSTEM"},
	}}
}

// offboarded is an ACCOUNT_OFFBOARDED of wabaID at at.
func offboarded(wabaID string, at time.Time) update {
	return update{entryID: wabaID, time: at.Unix(), value: map[string]any{"event": "ACCOUNT_OFFBOARDED"}}
}

// reconnected is an ACCOUNT_RECONNECTED of wabaID at at.
func reconnected(wabaID string, at time.Time) update {
	return update{entryID: wabaID, time: at.Unix(), value: map[string]any{"event": "ACCOUNT_RECONNECTED"}}
}

// echo is one message sent from the phone: its timestamp goes as it is.
type echo struct {
	id string
	ts any
}

// echoEntry is the entry of a smb_message_echoes notification of
// phoneNumberID.
func echoEntry(phoneNumberID string, es ...echo) map[string]any {
	ms := make([]any, 0, len(es))
	for _, x := range es {
		m := map[string]any{"from": "51987654321", "to": "51911222333", "id": x.id, "type": "text", "text": map[string]any{"body": "ok"}}
		if x.ts != nil {
			m["timestamp"] = x.ts
		}
		ms = append(ms, m)
	}
	return map[string]any{
		"id": "waba-de-" + phoneNumberID,
		"changes": []any{map[string]any{
			"field": "smb_message_echoes",
			"value": map[string]any{
				"messaging_product": "whatsapp",
				"metadata":          map[string]any{"display_phone_number": "51987654321", "phone_number_id": phoneNumberID},
				"message_echoes":    ms,
			},
		}},
	}
}

func echoes(t *testing.T, phoneNumberID string, es ...echo) []byte {
	t.Helper()
	return mustJSON(t, map[string]any{"object": "whatsapp_business_account", "entry": []any{echoEntry(phoneNumberID, es...)}})
}

func unix(at time.Time) string { return strconv.FormatInt(at.Unix(), 10) }

// messageEntry is the entry of a "messages" notification: a person writes
// text to phoneNumberID.
func messageEntry(phoneNumberID, wamid, text string, at time.Time) map[string]any {
	return map[string]any{
		"id": "waba-de-" + phoneNumberID,
		"changes": []any{map[string]any{
			"field": "messages",
			"value": map[string]any{
				"messaging_product": "whatsapp",
				"metadata":          map[string]any{"display_phone_number": "51987654321", "phone_number_id": phoneNumberID},
				"contacts":          []any{map[string]any{"wa_id": "51911222333", "user_id": "PE.1", "profile": map[string]any{"name": "Rosa"}}},
				"messages": []any{map[string]any{
					"from": "51911222333", "from_user_id": "PE.1", "id": wamid, "timestamp": unix(at),
					"type": "text", "text": map[string]any{"body": text},
				}},
			},
		}},
	}
}

// texts returns the texts of the messages of org.
func (e *env) texts(org uuid.UUID) []string {
	e.t.Helper()
	rows, err := e.db.Owner.Query(e.t.Context(),
		`SELECT text FROM conversation_messages WHERE organization_id = $1 ORDER BY sent_at, wamid`, org)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// near reports whether a and b are within d.
func near(a, b time.Time, d time.Duration) bool {
	x := a.Sub(b)
	return x <= d && x >= -d
}
