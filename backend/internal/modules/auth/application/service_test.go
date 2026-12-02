package application_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/infrastructure"
	orgsapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/application"
	orgsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/infrastructure"
	usersapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/application"
	usersdomain "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/domain"
	usersinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// Integration, as the plan asks: the real users and organizations services
// and repositories (connected to the auth ports by the small adapters
// below, as cmd/api will do), the real outbox publisher, the real auth
// stores and argon2id hasher, and database.TxManager as tx.Runner, all on
// PostgreSQL as the application role. Only the clock and the mailer are
// fake.

const (
	ttl      = 720 * time.Hour
	origin   = "https://app.wacrm.example"
	password = "ñandú2026"
	// claveDelDuplicado is the password of the rejected duplicate sign-up.
	claveDelDuplicado = "otra-clave-123"
)

// start has microseconds, the precision of timestamptz.
var start = time.Date(2026, 12, 2, 15, 4, 5, 123456000, time.UTC)

// ------------------------------------------------------------- adapters

// userPort connects the users service to auth.UserPort. Errors pass through
// unchanged, as the cmd/api adapter must do.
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

// orgPort connects the organizations service to auth.OrganizationPort.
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

type fakeMailer struct {
	mu   sync.Mutex
	sent []mail
}

func (m *fakeMailer) Send(_ context.Context, to, subject, textBody string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, mail{to: to, subject: subject, body: textBody})
	return nil
}

func (m *fakeMailer) all() []mail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.sent)
}

// countingHasher wraps the real argon2id hasher and records its use: how
// many hashes and verifications, the hashes it was asked to verify and the
// errors Verify returned.
type countingHasher struct {
	inner      application.Hasher
	mu         sync.Mutex
	hashes     int
	verifies   int
	verified   []string
	verifyErrs []error
}

func (h *countingHasher) Hash(p string) (string, error) {
	h.mu.Lock()
	h.hashes++
	h.mu.Unlock()
	return h.inner.Hash(p)
}

func (h *countingHasher) Verify(p, hash string) (bool, error) {
	ok, err := h.inner.Verify(p, hash)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.verifies++
	h.verified = append(h.verified, hash)
	if err != nil {
		h.verifyErrs = append(h.verifyErrs, err)
	}
	return ok, err
}

func (h *countingHasher) counts() (hashes, verifies int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hashes, h.verifies
}

// failingUsers makes GetByEmail fail like a database that is down.
type failingUsers struct {
	application.UserPort
	err error
}

func (f failingUsers) GetByEmail(context.Context, string) (application.UserRef, error) {
	return application.UserRef{}, f.err
}

// failingSessions makes Create or DeleteAllOfUser fail after the work that
// came before them.
type failingSessions struct {
	application.SessionStore
	createErr, deleteAllErr error
}

func (f failingSessions) Create(ctx context.Context, s domain.StoredSession) error {
	if f.createErr != nil {
		return f.createErr
	}
	return f.SessionStore.Create(ctx, s)
}

func (f failingSessions) DeleteAllOfUser(ctx context.Context, userID uuid.UUID) error {
	if f.deleteAllErr != nil {
		return f.deleteAllErr
	}
	return f.SessionStore.DeleteAllOfUser(ctx, userID)
}

// ------------------------------------------------------------------ env

type env struct {
	db     *testkit.DB
	m      *database.TxManager
	users  *usersapp.Service
	orgs   *orgsapp.Service
	clock  *fakeClock
	mailer *fakeMailer
	hasher *countingHasher
	deps   application.Deps
	svc    *application.Service
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db := testkit.NewPostgres(t)
	m := database.NewTxManager(db.App)
	e := &env{db: db, m: m, clock: &fakeClock{t: start}, mailer: &fakeMailer{}}
	e.hasher = &countingHasher{inner: infrastructure.NewArgon2Hasher()}
	e.users = usersapp.NewService(usersinfra.NewPostgresRepository(m), m, e.clock.Now)
	e.orgs = orgsapp.NewService(orgsinfra.NewPostgresRepository(m), m, eventbus.NewPublisher(m), e.clock.Now)
	e.deps = application.Deps{
		Users:        userPort{e.users},
		Orgs:         orgPort{e.orgs},
		Hasher:       e.hasher,
		Sessions:     infrastructure.NewPostgresSessions(m),
		Attempts:     infrastructure.NewPostgresAttempts(m),
		Resets:       infrastructure.NewPostgresResets(m),
		Mailer:       e.mailer,
		Tx:           m,
		Now:          e.clock.Now,
		SessionTTL:   ttl,
		PublicOrigin: origin,
	}
	e.svc = application.NewService(e.deps)
	return e
}

// with returns a service over the same database with some deps changed.
func (e *env) with(change func(d *application.Deps)) *application.Service {
	d := e.deps
	change(&d)
	return application.NewService(d)
}

func signUpInput(email string) application.SignUpInput {
	return application.SignUpInput{
		BusinessName: "Zapatería Lupita",
		BusinessType: "zapateria",
		OwnerName:    "Ana Torres",
		Email:        email,
		Password:     password,
	}
}

func (e *env) signUp(t *testing.T, email string) application.Session {
	t.Helper()
	s, err := e.svc.SignUp(t.Context(), signUpInput(email))
	if err != nil {
		t.Fatalf("SignUp(%q): %v", email, err)
	}
	if s.RawToken == "" || s.Principal.UserID == uuid.Nil || s.Principal.OrganizationID == uuid.Nil {
		t.Fatalf("SignUp(%q) devolvió una sesión incompleta: %+v", email, s)
	}
	return s
}

func (e *env) login(t *testing.T, email, pw string) application.Session {
	t.Helper()
	s, err := e.svc.Login(t.Context(), email, pw)
	if err != nil {
		t.Fatalf("Login(%q): %v", email, err)
	}
	return s
}

func (e *env) mustAuthenticate(t *testing.T, raw string, want authctx.Principal, what string) {
	t.Helper()
	p, err := e.svc.Authenticate(t.Context(), raw)
	if err != nil {
		t.Fatalf("%s: Authenticate = %v, se esperaba el principal %+v", what, err, want)
	}
	if p != want {
		t.Fatalf("%s: Authenticate = %+v, se esperaba %+v", what, p, want)
	}
}

func (e *env) assertAuthRequired(t *testing.T, raw, what string) {
	t.Helper()
	p, err := e.svc.Authenticate(t.Context(), raw)
	if err == nil {
		t.Fatalf("%s: Authenticate = %+v, nil; se esperaba auth.required", what, p)
	}
	assertAppErr(t, err, apperr.KindUnauthorized, "auth.required", what)
}

func (e *env) ownerCount(t *testing.T, sql string, args ...any) int {
	t.Helper()
	n := -1
	if err := e.db.Owner.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("contar como dueño (%s): %v", sql, err)
	}
	return n
}

func (e *env) ownerExec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.db.Owner.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("ejecutar como dueño (%s): %v", sql, err)
	}
}

// assertNothingLeft checks that a failed sign-up left no trace.
func (e *env) assertNothingLeft(t *testing.T, what string) {
	t.Helper()
	for _, table := range []string{"users", "organizations", "memberships", "sessions", "outbox_events"} {
		if n := e.ownerCount(t, "select count(*) from "+table); n != 0 {
			t.Fatalf("%s: quedaron %d filas en %s; un registro fallido no debe dejar nada", what, n, table)
		}
	}
}

func (e *env) attemptsOf(t *testing.T, key string) int {
	t.Helper()
	return e.ownerCount(t, `select count(*) from login_attempts where email = $1`, key)
}

func assertAppErr(t *testing.T, err error, kind apperr.Kind, code, what string) {
	t.Helper()
	ae, ok := errors.AsType[*apperr.Error](err)
	if !ok || ae == nil || ae.Kind != kind || ae.Code != code {
		t.Fatalf("%s: err = %v, se esperaba *apperr.Error %s con código %s", what, err, kind, code)
	}
}

func sha(raw string) []byte {
	h := sha256.Sum256([]byte(raw))
	return h[:]
}

func freshToken(t *testing.T) string {
	t.Helper()
	raw, _, err := domain.NewToken()
	if err != nil || len(raw) != 43 {
		t.Fatalf("NewToken = %q, %v", raw, err)
	}
	return raw
}

var linkRE = regexp.MustCompile(regexp.QuoteMeta(origin+"/restablecer?token=") + `([A-Za-z0-9_-]{43})`)

// requestReset asks for a reset of email and returns the token of the one
// new mail it must produce.
func (e *env) requestReset(t *testing.T, email string) (string, mail) {
	t.Helper()
	before := len(e.mailer.all())
	if err := e.svc.RequestPasswordReset(t.Context(), email); err != nil {
		t.Fatalf("RequestPasswordReset(%q): %v", email, err)
	}
	sent := e.mailer.all()
	if len(sent) != before+1 {
		t.Fatalf("RequestPasswordReset(%q) envió %d correos, se esperaba 1", email, len(sent)-before)
	}
	m := sent[len(sent)-1]
	found := linkRE.FindAllStringSubmatch(m.body, -1)
	if len(found) != 1 {
		t.Fatalf("el correo debe tener exactamente un enlace %s/restablecer?token=<43 caracteres>; tiene %d:\n%s", origin, len(found), m.body)
	}
	return found[0][1], m
}

// --------------------------------------------------------------- SignUp

// The plan's test, end to end. Catches a sign-up that forgets the user, the
// business, the owner membership, the organizacion.creada event or the
// session; that stores the email as typed; that ignores the injected clock
// or the TTL; or that stores the session token in clear.
func TestSignUp_CreatesEverythingAndAuthenticates(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	sess, err := e.svc.SignUp(ctx, signUpInput("  Ana@Mail.com "))
	if err != nil {
		t.Fatalf("SignUp: %v", err)
	}
	p := sess.Principal
	if p.UserID == uuid.Nil || p.OrganizationID == uuid.Nil || p.UserID == p.OrganizationID || p.Role != "owner" {
		t.Fatalf("Principal = %+v; se esperaba un usuario y un negocio nuevos (distintos) con rol owner", p)
	}
	if _, ok := domain.HashToken(sess.RawToken); !ok {
		t.Fatalf("RawToken %q no es un token de NewToken", sess.RawToken)
	}
	if want := start.Add(ttl); !sess.ExpiresAt.Equal(want) {
		t.Fatalf("ExpiresAt = %v, se esperaba Now()+SessionTTL = %v", sess.ExpiresAt, want)
	}
	e.mustAuthenticate(t, sess.RawToken, p, "Authenticate tras SignUp")

	u, err := e.users.GetByEmail(ctx, "ana@mail.com")
	if err != nil {
		t.Fatalf("el usuario no quedó con el correo normalizado ana@mail.com: %v", err)
	}
	if u.ID != p.UserID || u.Name != "Ana Torres" {
		t.Fatalf("usuario guardado = %+v, se esperaba el id %s y el nombre Ana Torres", u, p.UserID)
	}
	if !strings.HasPrefix(u.PasswordHash, "$argon2id$v=19$m=65536,t=2,p=2$") || strings.Contains(u.PasswordHash, password) {
		t.Fatalf("PasswordHash = %q, se esperaba un hash argon2id sin la contraseña en claro", u.PasswordHash)
	}
	o, err := e.orgs.Get(ctx, p.OrganizationID)
	if err != nil {
		t.Fatalf("Get del negocio creado: %v", err)
	}
	if o.Name != "Zapatería Lupita" || string(o.BusinessType) != "zapateria" || o.Timezone != "America/Lima" {
		t.Fatalf("negocio guardado = %+v; se esperaba Zapatería Lupita, zapateria, America/Lima", o)
	}
	ms, err := e.orgs.MembershipsOfUser(ctx, p.UserID)
	if err != nil || len(ms) != 1 || ms[0].OrganizationID != p.OrganizationID || ms[0].Role != "owner" || !ms[0].Available || !ms[0].InRotation {
		t.Fatalf("membresías del dueño = %+v, %v; se esperaba una, owner, disponible y en rotación", ms, err)
	}
	if n := e.ownerCount(t, `select count(*) from outbox_events where type = 'organizacion.creada' and organization_id = $1`, p.OrganizationID); n != 1 {
		t.Fatalf("outbox_events tiene %d eventos organizacion.creada del negocio, se esperaba 1", n)
	}

	if n := e.ownerCount(t, `select count(*) from sessions where token_hash = $1 and user_id = $2 and organization_id = $3 and expires_at = $4 and created_at = $5`,
		sha(sess.RawToken), p.UserID, p.OrganizationID, start.Add(ttl), start); n != 1 {
		t.Fatalf("sessions no tiene la fila (sha256(token), usuario, negocio, vence, creada) esperada: %d", n)
	}
	if n := e.ownerCount(t, `select count(*) from sessions`); n != 1 {
		t.Fatalf("sessions tiene %d filas, se esperaba 1", n)
	}
	if n := e.ownerCount(t, `select count(*) from sessions s where position($1 in s::text) > 0 or token_hash = $2::bytea`,
		sess.RawToken, []byte(sess.RawToken)); n != 0 {
		t.Fatalf("el token de sesión está guardado en claro (%d filas)", n)
	}
}

// The design's sign-up includes the timezone. Catches a SignUp that does not
// pass it to the organizations port.
func TestSignUp_StoresTheChosenTimezone(t *testing.T) {
	e := newEnv(t)
	in := signUpInput("ana@mail.com")
	in.Timezone = "America/Bogota"
	sess, err := e.svc.SignUp(t.Context(), in)
	if err != nil {
		t.Fatalf("SignUp con zona America/Bogota: %v", err)
	}
	o, err := e.orgs.Get(t.Context(), sess.Principal.OrganizationID)
	if err != nil || o.Timezone != "America/Bogota" {
		t.Fatalf("zona guardada = %q (%v), se esperaba America/Bogota", o.Timezone, err)
	}
}

// Review Focus 1. Catches a duplicate that comes out as 500 or with the
// users code, and a sign-up that creates the business outside the
// transaction (an orphan business, membership, event or session).
func TestSignUp_DuplicateEmailIsConflictAndLeavesNoOrphan(t *testing.T) {
	e := newEnv(t)
	e.signUp(t, "ana@mail.com")
	for _, email := range []string{" ANA@mail.com", "Ana@MAIL.com  "} {
		_, err := e.svc.SignUp(t.Context(), application.SignUpInput{
			BusinessName: "Bodega Otra", BusinessType: "bodega", OwnerName: "Otra Ana", Email: email, Password: claveDelDuplicado,
		})
		assertAppErr(t, err, apperr.KindConflict, "auth.email_taken", "SignUp duplicado con "+email)
	}
	for table, want := range map[string]int{"users": 1, "organizations": 1, "memberships": 1, "sessions": 1, "outbox_events": 1} {
		if n := e.ownerCount(t, "select count(*) from "+table); n != want {
			t.Fatalf("%s tiene %d filas tras los registros duplicados, se esperaba %d", table, n, want)
		}
	}
	// The first account keeps its password.
	e.login(t, "ana@mail.com", password)
	_, err := e.svc.Login(t.Context(), "ana@mail.com", claveDelDuplicado)
	assertAppErr(t, err, apperr.KindUnauthorized, "auth.invalid_credentials", "Login con la contraseña del registro duplicado")
}

// Validation errors of the other modules come back as they are, and the
// transaction leaves nothing (the user is created before the business, so
// a business error must roll the user back). The password is checked before
// hashing. Catches a user created outside the transaction, errors rewritten
// into another code, and a weak password that costs an argon2 hash.
func TestSignUp_InvalidInputIsReturnedAsIsAndLeavesNothing(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		why    string
		change func(in *application.SignUpInput)
		code   string
	}{
		{"nombre del negocio vacío", func(in *application.SignUpInput) { in.BusinessName = "  " }, "organization.name_invalid"},
		{"giro desconocido", func(in *application.SignUpInput) { in.BusinessType = "ferreteria" }, "organization.business_type_invalid"},
		{"zona horaria inválida", func(in *application.SignUpInput) { in.Timezone = "Marte/Olympus" }, "organization.timezone_invalid"},
		{"correo mal formado", func(in *application.SignUpInput) { in.Email = "ana" }, "user.email_invalid"},
		{"nombre del dueño vacío", func(in *application.SignUpInput) { in.OwnerName = " " }, "user.name_invalid"},
		{"contraseña de 7 runas", func(in *application.SignUpInput) { in.Password = "ñandú20" }, "auth.password_too_short"},
		{"contraseña de 129 runas", func(in *application.SignUpInput) { in.Password = strings.Repeat("ñ", 129) }, "auth.password_too_long"},
	}
	for _, c := range cases {
		t.Run(c.why, func(t *testing.T) {
			in := signUpInput("ana@mail.com")
			c.change(&in)
			hashesBefore, _ := e.hasher.counts()
			s, err := e.svc.SignUp(t.Context(), in)
			if err == nil {
				t.Fatalf("SignUp aceptado: %+v", s)
			}
			assertAppErr(t, err, apperr.KindInvalid, c.code, c.why)
			e.assertNothingLeft(t, c.why)
			if strings.HasPrefix(c.code, "auth.password") {
				if h, _ := e.hasher.counts(); h != hashesBefore {
					t.Fatalf("se calculó un hash (%d) para una contraseña que no pasa ValidatePassword", h-hashesBefore)
				}
			}
		})
	}
}

// The session is part of the sign-up transaction. Catches a session created
// after committing the user and the business: if it fails, they stay.
func TestSignUp_SessionFailureLeavesNothing(t *testing.T) {
	e := newEnv(t)
	errX := errors.New("falla al guardar la sesión")
	svc := e.with(func(d *application.Deps) { d.Sessions = failingSessions{SessionStore: d.Sessions, createErr: errX} })
	_, err := svc.SignUp(t.Context(), signUpInput("ana@mail.com"))
	if !errors.Is(err, errX) {
		t.Fatalf("SignUp = %v, se esperaba el error del almacén de sesiones", err)
	}
	e.assertNothingLeft(t, "SignUp con falla en la sesión")
}

// ----------------------------------------------------------------- Login

// Catches a Login that looks the email up as typed, hardcodes the
// principal, reuses the sign-up token, ignores the clock at login time, or
// closes the other sessions of the user.
func TestLogin_WithAnySpellingOfTheEmail_OpensANewSession(t *testing.T) {
	e := newEnv(t)
	up := e.signUp(t, "ana@mail.com")
	e.clock.Advance(time.Hour)
	in := e.login(t, "  ANA@Mail.com ", password)
	if in.Principal != up.Principal {
		t.Fatalf("Login.Principal = %+v, se esperaba %+v", in.Principal, up.Principal)
	}
	if in.RawToken == up.RawToken {
		t.Fatal("Login devolvió el mismo token que el registro")
	}
	if want := start.Add(time.Hour + ttl); !in.ExpiresAt.Equal(want) {
		t.Fatalf("ExpiresAt = %v, se esperaba Now()+SessionTTL = %v", in.ExpiresAt, want)
	}
	e.mustAuthenticate(t, in.RawToken, up.Principal, "sesión del Login")
	e.mustAuthenticate(t, up.RawToken, up.Principal, "sesión del registro tras el Login")
	if n := e.ownerCount(t, `select count(*) from sessions where token_hash = $1 and organization_id = $2`, sha(in.RawToken), up.Principal.OrganizationID); n != 1 {
		t.Fatalf("la sesión del Login no está guardada por su sha256 (%d filas)", n)
	}
}

// The plan's test, plus a malformed email. Catches messages or codes that
// tell an attacker which emails have an account.
func TestLogin_UnknownEmailAndWrongPasswordSameError(t *testing.T) {
	e := newEnv(t)
	e.signUp(t, "ana@mail.com")
	var msgs []string
	for _, c := range []struct{ why, email, pw string }{
		{"contraseña incorrecta", "ana@mail.com", "clave-incorrecta"},
		{"correo desconocido", "nadie@mail.com", password},
		{"correo mal formado", "ana", password},
	} {
		_, err := e.svc.Login(t.Context(), c.email, c.pw)
		assertAppErr(t, err, apperr.KindUnauthorized, "auth.invalid_credentials", c.why)
		ae, _ := errors.AsType[*apperr.Error](err)
		msgs = append(msgs, ae.Message)
	}
	if msgs[0] != msgs[1] || msgs[1] != msgs[2] {
		t.Fatalf("los mensajes difieren y revelan si el correo existe: %q", msgs)
	}
}

// An unknown or malformed email still costs one argon2id verification, with
// the same parameters as a real hash, so the response time does not reveal
// which emails exist; and it counts as a failed attempt. Catches an early
// return, a cheap or malformed dummy hash, and attempts not recorded for
// emails without an account.
func TestLogin_UnknownEmailStillVerifiesOnceAndRecordsAnAttempt(t *testing.T) {
	e := newEnv(t)
	up := e.signUp(t, "ana@mail.com")
	u, err := e.users.GetByID(t.Context(), up.Principal.UserID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if strings.Count(u.PasswordHash, "$") != 5 {
		t.Fatalf("PasswordHash = %q, se esperaba el formato PHC $argon2id$v=..$m=..,t=..,p=..$<sal>$<clave>", u.PasswordHash)
	}
	realParams := u.PasswordHash[:strings.LastIndex(u.PasswordHash[:strings.LastIndex(u.PasswordHash, "$")], "$")]

	for _, c := range []struct{ why, email, key string }{
		{"correo desconocido", "nadie@mail.com", "nadie@mail.com"},
		{"correo desconocido con mayúsculas", "  NADIE@Mail.com ", "nadie@mail.com"},
		{"correo mal formado", "ana", "ana"},
		{"contraseña incorrecta", "ana@mail.com", "ana@mail.com"},
	} {
		_, verifiesBefore := e.hasher.counts()
		attemptsBefore := e.attemptsOf(t, c.key)
		_, err := e.svc.Login(t.Context(), c.email, "clave-incorrecta")
		assertAppErr(t, err, apperr.KindUnauthorized, "auth.invalid_credentials", c.why)
		if _, v := e.hasher.counts(); v-verifiesBefore != 1 {
			t.Fatalf("%s: Verify se llamó %d veces, se esperaba exactamente 1", c.why, v-verifiesBefore)
		}
		if n := e.attemptsOf(t, c.key); n != attemptsBefore+1 {
			t.Fatalf("%s: login_attempts[%q] pasó de %d a %d, se esperaba un intento más", c.why, c.key, attemptsBefore, n)
		}
	}
	e.hasher.mu.Lock()
	defer e.hasher.mu.Unlock()
	if len(e.hasher.verifyErrs) != 0 {
		t.Fatalf("Verify devolvió errores (hash ficticio mal formado): %v", e.hasher.verifyErrs)
	}
	for _, h := range e.hasher.verified {
		if !strings.HasPrefix(h, realParams+"$") {
			t.Fatalf("se verificó contra %q, que no usa los parámetros de un hash real (%s)", h, realParams)
		}
	}
}

// The plan's test, with both edges of the 15-minute window. Catches a limit
// that is not applied when the password is right, a longer window, and a
// shorter one.
func TestLogin_RateLimitedAfterFiveFailures(t *testing.T) {
	e := newEnv(t)
	e.signUp(t, "ana@mail.com")
	for i := range 5 {
		_, err := e.svc.Login(t.Context(), "ana@mail.com", "mala-"+string(rune('a'+i)))
		assertAppErr(t, err, apperr.KindUnauthorized, "auth.invalid_credentials", "fallo previo al límite")
	}
	_, err := e.svc.Login(t.Context(), "ana@mail.com", password)
	assertAppErr(t, err, apperr.KindRateLimited, "auth.too_many_attempts", "6.º intento con la contraseña correcta")

	e.clock.Advance(15*time.Minute - time.Second)
	_, err = e.svc.Login(t.Context(), "ana@mail.com", password)
	assertAppErr(t, err, apperr.KindRateLimited, "auth.too_many_attempts", "a los 14:59 min de los fallos")

	e.clock.Advance(time.Second)
	e.login(t, "ana@mail.com", password)
}

// Catches an off-by-one (blocking at four) and a successful login that does
// not clear the attempts (four old plus four new would block a user who
// logged in between them).
func TestLogin_FourFailuresDoNotBlock_AndSuccessClearsThem(t *testing.T) {
	e := newEnv(t)
	e.signUp(t, "ana@mail.com")
	for round := range 2 {
		for range 4 {
			_, err := e.svc.Login(t.Context(), "ana@mail.com", "clave-incorrecta")
			assertAppErr(t, err, apperr.KindUnauthorized, "auth.invalid_credentials", "fallo")
		}
		e.login(t, "ana@mail.com", password)
		if n := e.attemptsOf(t, "ana@mail.com"); n != 0 {
			t.Fatalf("ronda %d: tras un ingreso correcto quedan %d intentos, se esperaba 0", round+1, n)
		}
	}
}

// Attempts are keyed by the trimmed, lower-cased email. Catches a key taken
// as typed: an attacker could get five more tries per spelling.
func TestLogin_RateLimitKeyIgnoresCaseAndSpaces(t *testing.T) {
	e := newEnv(t)
	e.signUp(t, "ana@mail.com")
	for _, spelling := range []string{"Ana@Mail.com", " ana@mail.com", "ANA@MAIL.COM ", "\tana@Mail.com", "ana@MAIL.com\n"} {
		_, err := e.svc.Login(t.Context(), spelling, "clave-incorrecta")
		assertAppErr(t, err, apperr.KindUnauthorized, "auth.invalid_credentials", "fallo con "+spelling)
	}
	_, err := e.svc.Login(t.Context(), "ana@mail.com", password)
	assertAppErr(t, err, apperr.KindRateLimited, "auth.too_many_attempts", "tras 5 fallos con distintas grafías")
	if n := e.attemptsOf(t, "ana@mail.com"); n != 5 {
		t.Fatalf("login_attempts[ana@mail.com] = %d, se esperaban los 5 intentos bajo la clave normalizada", n)
	}
}

// While blocked, Login neither verifies the password (no argon2 work for an
// attacker to trigger, no oracle) nor records more attempts (the block
// would never end under a steady attack). It also applies to emails without
// an account. Catches a check made after verifying, and a blocked attempt
// that still counts.
func TestLogin_WhenBlocked_DoesNotVerifyNorRecord(t *testing.T) {
	e := newEnv(t)
	e.signUp(t, "ana@mail.com")
	for _, key := range []string{"ana@mail.com", "nadie@mail.com"} {
		for range 5 {
			_, err := e.svc.Login(t.Context(), key, "clave-incorrecta")
			assertAppErr(t, err, apperr.KindUnauthorized, "auth.invalid_credentials", "fallo de "+key)
		}
		_, verifiesBefore := e.hasher.counts()
		for _, pw := range []string{password, "clave-incorrecta"} {
			_, err := e.svc.Login(t.Context(), key, pw)
			assertAppErr(t, err, apperr.KindRateLimited, "auth.too_many_attempts", "bloqueado: "+key)
		}
		if _, v := e.hasher.counts(); v != verifiesBefore {
			t.Fatalf("%s: estando bloqueado se verificó la contraseña %d veces", key, v-verifiesBefore)
		}
		if n := e.attemptsOf(t, key); n != 5 {
			t.Fatalf("%s: login_attempts = %d estando bloqueado, se esperaba que siguiera en 5", key, n)
		}
	}
}

// Catches a database failure turned into "wrong password": the user would
// be told their password is wrong (and get an attempt counted) while the
// system is down.
func TestLogin_UserPortFailureIsReturnedAsIs(t *testing.T) {
	e := newEnv(t)
	errDown := errors.New("la base de datos no responde")
	svc := e.with(func(d *application.Deps) { d.Users = failingUsers{UserPort: d.Users, err: errDown} })
	_, err := svc.Login(t.Context(), "ana@mail.com", password)
	if !errors.Is(err, errDown) {
		t.Fatalf("Login = %v, se esperaba el error del puerto de usuarios", err)
	}
	if k := apperr.KindOf(err); k != apperr.KindInternal {
		t.Fatalf("Login con la base caída devolvió kind %v, se esperaba internal", k)
	}
}

// ---------------------------------------------------------- Authenticate

// The plan's test, with the exact edge. Catches a session that never
// expires, one that lives a second longer (ExpiresAt is already expired),
// and the clock of the database used instead of the service's.
func TestAuthenticate_ExpiredSessionIsUnauthorized(t *testing.T) {
	e := newEnv(t)
	s := e.signUp(t, "ana@mail.com")
	e.clock.Advance(ttl - time.Second)
	e.mustAuthenticate(t, s.RawToken, s.Principal, "un segundo antes de vencer")
	e.clock.Advance(time.Second)
	e.assertAuthRequired(t, s.RawToken, "justo al vencer")
	e.clock.Advance(time.Second)
	e.assertAuthRequired(t, s.RawToken, "SessionTTL + 1 s")
}

// Catches a malformed token that reaches the database (or crashes), an
// unknown one reported as another error, and a lookup by something other
// than the exact token.
func TestAuthenticate_MalformedOrUnknownToken_IsAuthRequired(t *testing.T) {
	e := newEnv(t)
	s := e.signUp(t, "ana@mail.com")
	for _, c := range []struct{ why, raw string }{
		{"vacío", ""},
		{"corto", "abc"},
		{"con un carácter de más", s.RawToken + "x"},
		{"truncado", s.RawToken[:42]},
		{"con espacios", " " + s.RawToken + " "},
		{"bien formado pero desconocido", freshToken(t)},
		{"alfabeto estándar", strings.Repeat("+", 43)},
	} {
		e.assertAuthRequired(t, c.raw, c.why)
	}
}

// The role comes from the membership at authentication time, not from the
// session. Catches a role frozen at login (a demoted owner would keep owner
// powers for 30 days) or hardcoded as "owner".
func TestAuthenticate_RoleComesFromTheCurrentMembership(t *testing.T) {
	e := newEnv(t)
	s := e.signUp(t, "ana@mail.com")
	e.ownerExec(t, `update memberships set role = 'seller' where user_id = $1`, s.Principal.UserID)
	want := s.Principal
	want.Role = "seller"
	e.mustAuthenticate(t, s.RawToken, want, "tras cambiar el rol a seller")
	if in := e.login(t, "ana@mail.com", password); in.Principal != want {
		t.Fatalf("Login tras cambiar el rol: Principal = %+v, se esperaba %+v", in.Principal, want)
	}
}

// A user removed from the session's business loses the session, even if
// they still belong to another business. Catches a check of "any
// membership" instead of the session's organization, and no check at all.
func TestAuthenticate_AfterTheMembershipIsGone_IsAuthRequired(t *testing.T) {
	e := newEnv(t)
	s := e.signUp(t, "ana@mail.com")
	other := uuid.New()
	if err := e.m.InOrgTx(t.Context(), other, func(ctx context.Context) error {
		_, err := e.orgs.CreateOrganization(ctx, orgsapp.CreateInput{ID: other, Name: "Bodega Dos", BusinessType: "bodega", OwnerUserID: s.Principal.UserID})
		return err
	}); err != nil {
		t.Fatalf("crear un segundo negocio del mismo usuario: %v", err)
	}
	e.ownerExec(t, `delete from memberships where user_id = $1 and organization_id = $2`, s.Principal.UserID, s.Principal.OrganizationID)
	e.assertAuthRequired(t, s.RawToken, "sesión de un negocio del que ya no es miembro")
}

// ---------------------------------------------------------------- Logout

// The plan's test. Catches a Logout that does not delete the session, and
// one that closes every session of the user.
func TestLogout_InvalidatesSession(t *testing.T) {
	e := newEnv(t)
	up := e.signUp(t, "ana@mail.com")
	in := e.login(t, "ana@mail.com", password)
	if err := e.svc.Logout(t.Context(), up.RawToken); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	e.assertAuthRequired(t, up.RawToken, "tras Logout")
	if n := e.ownerCount(t, `select count(*) from sessions where token_hash = $1`, sha(up.RawToken)); n != 0 {
		t.Fatalf("la sesión cerrada sigue en la base (%d filas)", n)
	}
	e.mustAuthenticate(t, in.RawToken, up.Principal, "la otra sesión del usuario tras Logout")
}

// Logging out with a stale or forged cookie is not an error. Catches a
// Logout that fails on them, and one that deletes something else.
func TestLogout_UnknownOrMalformedToken_IsNilAndKeepsSessions(t *testing.T) {
	e := newEnv(t)
	s := e.signUp(t, "ana@mail.com")
	for _, raw := range []string{"", "abc", freshToken(t), s.RawToken + "x"} {
		if err := e.svc.Logout(t.Context(), raw); err != nil {
			t.Fatalf("Logout(%q) = %v, se esperaba nil", raw, err)
		}
	}
	e.mustAuthenticate(t, s.RawToken, s.Principal, "sesión tras Logout de tokens ajenos")
	if n := e.ownerCount(t, `select count(*) from sessions`); n != 1 {
		t.Fatalf("sessions tiene %d filas, se esperaba 1", n)
	}
}

// -------------------------------------------------------- password reset

// The plan's test. Catches a mailer that does not get the link, a link with
// another origin or path, a token stored in clear or not valid for one
// hour, a reset that keeps the old sessions open, a reusable token, and a
// second reset that changes the password again.
func TestPasswordReset_SingleUseAndRevokesSessions(t *testing.T) {
	e := newEnv(t)
	up := e.signUp(t, "ana@mail.com")
	in := e.login(t, "ana@mail.com", password)

	tok, m := e.requestReset(t, " ANA@Mail.com ")
	if m.to != "ana@mail.com" {
		t.Fatalf("correo enviado a %q, se esperaba ana@mail.com", m.to)
	}
	if strings.TrimSpace(m.subject) == "" {
		t.Fatal("el correo de recuperación no tiene asunto")
	}
	if !strings.Contains(m.body, origin+"/restablecer?token="+tok) {
		t.Fatalf("el cuerpo no contiene el enlace exacto:\n%s", m.body)
	}
	if n := e.ownerCount(t, `select count(*) from password_resets where token_hash = $1 and user_id = $2 and expires_at = $3 and used_at is null`,
		sha(tok), up.Principal.UserID, start.Add(time.Hour)); n != 1 {
		t.Fatalf("password_resets no tiene la fila (sha256(token), usuario, Now()+1h, sin usar) esperada: %d", n)
	}
	if n := e.ownerCount(t, `select count(*) from password_resets r where position($1 in r::text) > 0 or token_hash = $2::bytea`, tok, []byte(tok)); n != 0 {
		t.Fatalf("el token de recuperación está guardado en claro (%d filas)", n)
	}

	if err := e.svc.ResetPassword(t.Context(), tok, "nueva-clave-1"); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	e.assertAuthRequired(t, up.RawToken, "sesión del registro tras el cambio de contraseña")
	e.assertAuthRequired(t, in.RawToken, "sesión del ingreso tras el cambio de contraseña")
	if n := e.ownerCount(t, `select count(*) from sessions where user_id = $1`, up.Principal.UserID); n != 0 {
		t.Fatalf("quedan %d sesiones del usuario tras el cambio de contraseña", n)
	}

	err := e.svc.ResetPassword(t.Context(), tok, "otra-clave-22")
	assertAppErr(t, err, apperr.KindInvalid, "auth.reset_invalid", "segundo uso del mismo token")

	_, err = e.svc.Login(t.Context(), "ana@mail.com", password)
	assertAppErr(t, err, apperr.KindUnauthorized, "auth.invalid_credentials", "Login con la contraseña anterior")
	_, err = e.svc.Login(t.Context(), "ana@mail.com", "otra-clave-22")
	assertAppErr(t, err, apperr.KindUnauthorized, "auth.invalid_credentials", "Login con la contraseña del segundo intento")
	e.login(t, "ana@mail.com", "nueva-clave-1")
}

// The plan's test, plus a malformed email. Catches a mail sent to an
// unknown address, an error that reveals whether the account exists, and a
// token stored for nobody.
func TestRequestPasswordReset_UnknownEmailSendsNothing(t *testing.T) {
	e := newEnv(t)
	e.signUp(t, "ana@mail.com")
	for _, email := range []string{"nadie@mail.com", "ana", ""} {
		if err := e.svc.RequestPasswordReset(t.Context(), email); err != nil {
			t.Fatalf("RequestPasswordReset(%q) = %v, se esperaba nil", email, err)
		}
	}
	if sent := e.mailer.all(); len(sent) != 0 {
		t.Fatalf("se enviaron %d correos para correos sin cuenta: %+v", len(sent), sent)
	}
	if n := e.ownerCount(t, `select count(*) from password_resets`); n != 0 {
		t.Fatalf("password_resets tiene %d filas para correos sin cuenta", n)
	}
}

// ValidatePassword runs before the token is consumed. Catches a weak
// password that burns the link (the user would have to ask for another) or
// closes the sessions.
func TestResetPassword_WeakPasswordDoesNotConsumeTheToken(t *testing.T) {
	e := newEnv(t)
	s := e.signUp(t, "ana@mail.com")
	tok, _ := e.requestReset(t, "ana@mail.com")
	err := e.svc.ResetPassword(t.Context(), tok, "corta")
	assertAppErr(t, err, apperr.KindInvalid, "auth.password_too_short", "contraseña nueva corta")
	err = e.svc.ResetPassword(t.Context(), tok, strings.Repeat("ñ", 129))
	assertAppErr(t, err, apperr.KindInvalid, "auth.password_too_long", "contraseña nueva larga")
	e.mustAuthenticate(t, s.RawToken, s.Principal, "sesión tras intentos con contraseñas débiles")
	if err := e.svc.ResetPassword(t.Context(), tok, "nueva-clave-1"); err != nil {
		t.Fatalf("ResetPassword con una contraseña válida tras las débiles: %v", err)
	}
	e.login(t, "ana@mail.com", "nueva-clave-1")
}

// The link lasts one hour, measured with the service clock. Catches a
// token that never expires, one that lasts longer, and an expired token
// that still changes the password.
func TestResetPassword_ExpiredToken_IsResetInvalid(t *testing.T) {
	e := newEnv(t)
	s := e.signUp(t, "ana@mail.com")
	tok, _ := e.requestReset(t, "ana@mail.com")
	e.clock.Advance(time.Hour)
	err := e.svc.ResetPassword(t.Context(), tok, "nueva-clave-1")
	assertAppErr(t, err, apperr.KindInvalid, "auth.reset_invalid", "token con una hora exacta")
	e.mustAuthenticate(t, s.RawToken, s.Principal, "sesión tras un token vencido")
	e.login(t, "ana@mail.com", password)

	tok2, _ := e.requestReset(t, "ana@mail.com")
	e.clock.Advance(time.Hour - time.Second)
	if err := e.svc.ResetPassword(t.Context(), tok2, "nueva-clave-1"); err != nil {
		t.Fatalf("ResetPassword a los 59:59 min: %v", err)
	}
}

// Catches a malformed or invented token that changes something or comes
// out as another error.
func TestResetPassword_MalformedOrUnknownToken_IsResetInvalid(t *testing.T) {
	e := newEnv(t)
	s := e.signUp(t, "ana@mail.com")
	for _, raw := range []string{"", "abc", freshToken(t), s.RawToken} {
		err := e.svc.ResetPassword(t.Context(), raw, "nueva-clave-1")
		assertAppErr(t, err, apperr.KindInvalid, "auth.reset_invalid", "token "+raw)
	}
	e.mustAuthenticate(t, s.RawToken, s.Principal, "sesión tras tokens inválidos")
	e.login(t, "ana@mail.com", password)
}

// A user locked out by failed attempts who resets the password can log in
// at once. Catches a reset that leaves the attempts in place.
func TestResetPassword_ClearsLoginAttempts(t *testing.T) {
	e := newEnv(t)
	e.signUp(t, "ana@mail.com")
	for range 5 {
		_, err := e.svc.Login(t.Context(), "ana@mail.com", "clave-incorrecta")
		assertAppErr(t, err, apperr.KindUnauthorized, "auth.invalid_credentials", "fallo")
	}
	_, err := e.svc.Login(t.Context(), "ana@mail.com", password)
	assertAppErr(t, err, apperr.KindRateLimited, "auth.too_many_attempts", "bloqueado antes del cambio")

	tok, _ := e.requestReset(t, "ana@mail.com")
	if err := e.svc.ResetPassword(t.Context(), tok, "nueva-clave-1"); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	if n := e.attemptsOf(t, "ana@mail.com"); n != 0 {
		t.Fatalf("quedan %d intentos tras el cambio de contraseña", n)
	}
	e.login(t, "ana@mail.com", "nueva-clave-1")
}

// The four steps of a reset share one transaction. Catches a reset that
// consumes the token or changes the password and then fails to close the
// sessions, leaving a used link and possibly an attacker's session open.
func TestResetPassword_IsAtomic(t *testing.T) {
	e := newEnv(t)
	s := e.signUp(t, "ana@mail.com")
	tok, _ := e.requestReset(t, "ana@mail.com")
	errX := errors.New("falla al cerrar las sesiones")
	broken := e.with(func(d *application.Deps) {
		d.Sessions = failingSessions{SessionStore: d.Sessions, deleteAllErr: errX}
	})
	if err := broken.ResetPassword(t.Context(), tok, "nueva-clave-1"); !errors.Is(err, errX) {
		t.Fatalf("ResetPassword = %v, se esperaba el error al cerrar las sesiones", err)
	}
	if n := e.ownerCount(t, `select count(*) from password_resets where used_at is null`); n != 1 {
		t.Fatalf("el token quedó consumido tras una falla (%d sin usar)", n)
	}
	e.mustAuthenticate(t, s.RawToken, s.Principal, "sesión tras el cambio fallido")
	e.login(t, "ana@mail.com", password)
	if err := e.svc.ResetPassword(t.Context(), tok, "nueva-clave-1"); err != nil {
		t.Fatalf("ResetPassword tras la falla: %v; el token debía seguir sirviendo", err)
	}
}
