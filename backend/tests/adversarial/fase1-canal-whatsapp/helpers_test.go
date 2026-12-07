// Package adversarial_test holds the adversarial tests of story 2 of
// Phase 1 (feature/fase1-canal-whatsapp): they try to break the Meta
// webhook receptor, the processing of messages in the workers, the
// WhatsApp connection through Embedded Signup and the Chats routes, over a
// real database as the application role. Integration tests skip under
// -short through testkit.
package adversarial_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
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

// advKey is the token encryption key of the tests (32 bytes).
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

// env is the API, the receptor and the workers over one fresh database,
// composed as cmd/api, cmd/receptor and cmd/workers compose them, with the
// Graph API at graphURL.
type env struct {
	t        *testing.T
	db       *testkit.DB
	m        *database.TxManager
	api      http.Handler
	receptor http.Handler
	d        *eventbus.Dispatcher
	logs     *syncBuffer
	fake     *fakemeta.Fake
}

type envOpt struct {
	graphURL string // empty: a fakemeta server
	backoff  func(int) time.Duration
}

func newEnv(t *testing.T) *env { return newEnvWith(t, envOpt{}) }

func newEnvWith(t *testing.T, o envOpt) *env {
	t.Helper()
	db := testkit.NewPostgres(t)
	logs := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	e := &env{t: t, db: db, m: database.NewTxManager(db.App), logs: logs}

	graphURL := o.graphURL
	if graphURL == "" {
		e.fake = fakemeta.New(advAppID, advSecret)
		srv := httptest.NewServer(e.fake.Handler())
		t.Cleanup(srv.Close)
		graphURL = srv.URL
	}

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
	srv := httpserver.New(logger)
	authdelivery.Register(srv, auth, authdelivery.CookieConfig{Secure: true, TTL: sessionTTL})
	orgsdelivery.Register(srv, orgs, authdelivery.RequireSession(auth))
	connection := channelsapp.NewConnectionService(channelsapp.ConnectionDeps{
		Numbers: channelsinfra.NewPostgresNumbers(m),
		Graph:   channelsinfra.NewMetaGraph(graphURL, "v26.0", advAppID, advSecret),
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

	// The receptor, as cmd/receptor/main.go newServer composes it.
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
	return e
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
	return e.callCtx(context.Background(), method, path, body, raw)
}

func (e *env) callCtx(ctx context.Context, method, path, body, raw string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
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
	body := toJSON(e.t, map[string]string{
		"business_name": business, "business_type": "zapateria", "owner_name": "Ana Torres",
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

// connect connects number n to the business of raw through the API, with a
// code the fake knows.
func (e *env) connect(raw, code string, n fakemeta.Number) *httptest.ResponseRecorder {
	e.t.Helper()
	e.fake.AddSignup(code, n)
	return e.call(http.MethodPost, "/api/channels/whatsapp/connect",
		toJSON(e.t, map[string]string{"code": code, "waba_id": n.WABAID, "phone_number_id": n.PhoneNumberID}), raw)
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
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

// post sends body to POST /webhooks/meta with the given signature headers
// (each value is one X-Hub-Signature-256 header).
func (e *env) post(body []byte, sigs ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/webhooks/meta", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for _, s := range sigs {
		r.Header.Add("X-Hub-Signature-256", s)
	}
	rec := httptest.NewRecorder()
	e.receptor.ServeHTTP(rec, r)
	return rec
}

// deliver posts body correctly signed and expects 200.
func (e *env) deliver(body []byte) {
	e.t.Helper()
	if rec := e.post(body, sign(body)); rec.Code != http.StatusOK {
		e.t.Fatalf("webhook firmado = %d %s, se esperaba 200", rec.Code, rec.Body)
	}
}

// pump runs the workers until nothing is left to do now. It does not fail
// the test on dispatcher errors: it returns the last one.
func (e *env) pump() error {
	e.t.Helper()
	var last error
	for range 40 {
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

// connectRaw connects phoneNumberID to org directly in the database.
func (e *env) connectRaw(org uuid.UUID, phoneNumberID string) {
	e.t.Helper()
	if _, err := e.db.Owner.Exec(e.t.Context(), `
		INSERT INTO channels_whatsapp_numbers
		  (organization_id, waba_id, phone_number_id, display_phone_number, verified_name, access_token, connected_at)
		VALUES ($1, 'waba-'||$2, $2, '+51 987 654 321', 'Negocio', '\x00', now())`, org, phoneNumberID); err != nil {
		e.t.Fatalf("conectar el número: %v", err)
	}
}

// business creates a business directly in the database, connected to
// phoneNumberID when not empty.
func (e *env) business(name, phoneNumberID string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	if _, err := e.db.Owner.Exec(e.t.Context(), `
		INSERT INTO organizations (id, name, business_type, timezone, hours, created_at)
		VALUES ($1, $2, 'zapateria', 'America/Lima', '{}', now())`, id, name); err != nil {
		e.t.Fatalf("crear el negocio: %v", err)
	}
	if phoneNumberID != "" {
		e.connectRaw(id, phoneNumberID)
	}
	return id
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.Owner.QueryRow(e.t.Context(), q, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
	return n
}

// msg is one message of a webhook as Meta's Cloud API sends it; raw keys
// go into the message object as they are.
type msg map[string]any

func textMsg(wamid, from, bsuid, body string, at int64) msg {
	m := msg{"id": wamid, "timestamp": strconv.FormatInt(at, 10), "type": "text", "text": map[string]any{"body": body}}
	if from != "" {
		m["from"] = from
	}
	if bsuid != "" {
		m["from_user_id"] = bsuid
	}
	return m
}

type contact struct{ waID, bsuid, name string }

// hook returns the body of a "messages" notification for phoneNumberID.
func hook(t *testing.T, phoneNumberID string, contacts []contact, msgs ...msg) []byte {
	t.Helper()
	return mustJSON(t, map[string]any{
		"object": "whatsapp_business_account",
		"entry":  []any{entry(phoneNumberID, contacts, msgs...)},
	})
}

func entry(phoneNumberID string, contacts []contact, msgs ...msg) map[string]any {
	cs := make([]any, 0, len(contacts))
	for _, c := range contacts {
		m := map[string]any{"profile": map[string]any{"name": c.name}}
		if c.waID != "" {
			m["wa_id"] = c.waID
		}
		if c.bsuid != "" {
			m["user_id"] = c.bsuid
		}
		cs = append(cs, m)
	}
	ms := make([]any, 0, len(msgs))
	for _, m := range msgs {
		ms = append(ms, map[string]any(m))
	}
	return map[string]any{
		"id": "waba-" + phoneNumberID,
		"changes": []any{map[string]any{
			"field": "messages",
			"value": map[string]any{
				"messaging_product": "whatsapp",
				"metadata":          map[string]any{"display_phone_number": "51987654321", "phone_number_id": phoneNumberID},
				"contacts":          cs,
				"messages":          ms,
			},
		}},
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// texts returns the texts of the messages of org, by sent_at then wamid.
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

// deadOrPending lists deliveries that did not end as done.
func (e *env) notDone() []string {
	e.t.Helper()
	rows, err := e.db.Owner.Query(e.t.Context(),
		`SELECT left(handler || ':' || status || ':' || coalesce(last_error, ''), 220) FROM event_deliveries WHERE status <> 'done' ORDER BY id`)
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

// conversationsOf returns GET /api/conversations of raw.
type convJSON struct {
	ID           string `json:"id"`
	ContactName  string `json:"contact_name"`
	ContactPhone string `json:"contact_phone"`
	LastMessage  struct {
		Text   string    `json:"text"`
		Type   string    `json:"type"`
		SentAt time.Time `json:"sent_at"`
	} `json:"last_message"`
}

func (e *env) conversationsOf(raw string) []convJSON {
	e.t.Helper()
	rec := e.call(http.MethodGet, "/api/conversations", "", raw)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("GET /api/conversations = %d %s", rec.Code, rec.Body)
	}
	var b struct {
		Conversations []convJSON `json:"conversations"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		e.t.Fatal(err)
	}
	return b.Conversations
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func newReq(method, path, body string) *http.Request {
	return httptest.NewRequest(method, path, strings.NewReader(body))
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}
