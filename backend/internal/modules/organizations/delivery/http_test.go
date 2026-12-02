package delivery_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/delivery"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
)

// The handlers are driven with httptest over the real application.Service,
// built on in-memory fakes of the repository, the transaction runner and
// the publisher.

// ---------------------------------------------------------------- fakes

// scopeKey marks the context of a fake transaction with its organization.
type scopeKey struct{}

func scopeOf(ctx context.Context) uuid.UUID {
	org, _ := ctx.Value(scopeKey{}).(uuid.UUID)
	return org
}

// fakeTx runs fn at once with the organization in the context, and counts
// every call so a test can tell whether the service ran at all.
type fakeTx struct{ calls int }

func (f *fakeTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	f.calls++
	return fn(ctx)
}

func (f *fakeTx) InOrgTx(ctx context.Context, org uuid.UUID, fn func(ctx context.Context) error) error {
	f.calls++
	if org == uuid.Nil {
		return errors.New("fakeTx: InOrgTx sin negocio")
	}
	return fn(context.WithValue(ctx, scopeKey{}, org))
}

// fakeRepo keeps organizations in memory and mimics RLS: an organization is
// visible and writable only inside a transaction scoped to it.
type fakeRepo struct {
	orgs           map[uuid.UUID]domain.Organization
	calls, updates int
}

func notFound() error { return apperr.NotFound("organization.not_found", "No encontramos el negocio.") }

func (r *fakeRepo) Create(context.Context, domain.Organization) error {
	r.calls++
	return errors.New("fakeRepo: Create no se usa en HTTP")
}

func (r *fakeRepo) Get(ctx context.Context, id uuid.UUID) (domain.Organization, error) {
	r.calls++
	o, ok := r.orgs[id]
	if !ok || scopeOf(ctx) != id {
		return domain.Organization{}, notFound()
	}
	o.Hours = cloneHours(o.Hours)
	return o, nil
}

func (r *fakeRepo) UpdateHours(ctx context.Context, id uuid.UUID, h domain.BusinessHours) error {
	r.calls++
	o, ok := r.orgs[id]
	if !ok || scopeOf(ctx) != id {
		return notFound()
	}
	r.updates++
	o.Hours = cloneHours(h)
	r.orgs[id] = o
	return nil
}

func (r *fakeRepo) AddMember(context.Context, domain.Membership) error {
	r.calls++
	return errors.New("fakeRepo: AddMember no se usa en HTTP")
}

func (r *fakeRepo) MembershipsOfUser(context.Context, uuid.UUID) ([]domain.Membership, error) {
	r.calls++
	return nil, nil
}

func cloneHours(h domain.BusinessHours) domain.BusinessHours {
	out := domain.BusinessHours{}
	for d, ivs := range h {
		out[d] = slices.Clone(ivs)
	}
	return out
}

type nopPub struct{}

func (nopPub) Publish(context.Context, ...events.Event) error { return nil }

// ---------------------------------------------------------------- harness

type harness struct {
	repo *fakeRepo
	txr  *fakeTx
	h    http.Handler
}

// withPrincipal is a requireSession that lets every request in as p.
func withPrincipal(p authctx.Principal) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authctx.With(r.Context(), p)))
		})
	}
}

func newHarness(requireSession func(http.Handler) http.Handler, orgs ...domain.Organization) harness {
	repo := &fakeRepo{orgs: map[uuid.UUID]domain.Organization{}}
	for _, o := range orgs {
		o.Hours = cloneHours(o.Hours)
		repo.orgs[o.ID] = o
	}
	txr := &fakeTx{}
	svc := application.NewService(repo, txr, nopPub{}, time.Now)
	srv := httpserver.New(slog.New(slog.DiscardHandler))
	delivery.Register(srv, svc, requireSession)
	return harness{repo: repo, txr: txr, h: srv.Handler()}
}

func (h harness) do(method, path, body string) *httptest.ResponseRecorder {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, r)
	return rec
}

func owner(org uuid.UUID) authctx.Principal {
	return authctx.Principal{UserID: uuid.New(), OrganizationID: org, Role: "owner"}
}

func mustOrg(t *testing.T, name string) domain.Organization {
	t.Helper()
	o, err := domain.NewOrganization(uuid.New(), name, domain.BusinessTypeBodega, "", time.Now())
	if err != nil {
		t.Fatalf("NewOrganization(%q): %v", name, err)
	}
	return o
}

var dayKeys = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

type intervalJSON struct {
	Open  string `json:"open"`
	Close string `json:"close"`
}

type orgJSON struct {
	ID           string                     `json:"id"`
	Name         string                     `json:"name"`
	BusinessType string                     `json:"business_type"`
	Timezone     string                     `json:"timezone"`
	Hours        map[string]json.RawMessage `json:"hours"`
}

// getOrg does GET /api/organization and decodes a 200 response.
func (h harness) getOrg(t *testing.T) orgJSON {
	t.Helper()
	rec := h.do(http.MethodGet, "/api/organization", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/organization = %d (%s), se esperaba 200", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q, se esperaba application/json", ct)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &top); err != nil {
		t.Fatalf("la respuesta no es un objeto JSON: %v (%s)", err, rec.Body)
	}
	for _, k := range []string{"id", "name", "business_type", "timezone", "hours"} {
		if _, ok := top[k]; !ok {
			t.Fatalf("falta la clave %q en la respuesta: %s", k, rec.Body)
		}
	}
	var o orgJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil {
		t.Fatalf("decodificar la respuesta: %v (%s)", err, rec.Body)
	}
	return o
}

// day returns the intervals of one day of hours. A closed day must be the
// JSON array [], never null or missing.
func day(t *testing.T, o orgJSON, key string) []intervalJSON {
	t.Helper()
	raw, ok := o.Hours[key]
	if !ok {
		t.Fatalf("hours no trae el día %q (claves: %v)", key, keysOf(o.Hours))
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) == 0 || trimmed[0] != '[' {
		t.Fatalf("hours.%s = %s, se esperaba una lista JSON", key, raw)
	}
	var ivs []intervalJSON
	if err := json.Unmarshal(raw, &ivs); err != nil {
		t.Fatalf("hours.%s no es una lista de {open, close}: %v (%s)", key, err, raw)
	}
	return ivs
}

// assertClosed checks that a closed day is encoded exactly as [].
func assertClosed(t *testing.T, o orgJSON, key string) {
	t.Helper()
	raw, ok := o.Hours[key]
	if !ok {
		t.Fatalf("hours no trae el día cerrado %q (claves: %v)", key, keysOf(o.Hours))
	}
	if got := string(bytes.TrimSpace(raw)); got != "[]" {
		t.Fatalf("hours.%s = %s, un día cerrado debe ser [] (nunca null)", key, got)
	}
}

func keysOf(m map[string]json.RawMessage) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

// errorCode checks the uniform error body and returns its code.
func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error == nil {
		t.Fatalf("el cuerpo del error no es {\"error\":{\"code\",\"message\"}}: %v (%s)", err, rec.Body)
	}
	if body.Error.Message == "" {
		t.Fatalf("el error %q llegó sin mensaje para el usuario", body.Error.Code)
	}
	return body.Error.Code
}

// ---------------------------------------------------------------------- GET

// The plan's test. Catches hours encoded as minutes or without zero
// padding, a missing day, and a closed day sent as null or left out.
func TestGetOrganization_ReturnsHoursAsHHMM(t *testing.T) {
	a := mustOrg(t, "Bodega Rosita")
	h := newHarness(withPrincipal(owner(a.ID)), a)

	o := h.getOrg(t)
	if o.ID != a.ID.String() || o.Name != "Bodega Rosita" || o.BusinessType != "bodega" || o.Timezone != "America/Lima" {
		t.Fatalf("GET /api/organization = {%s %q %q %q}; se esperaba {%s \"Bodega Rosita\" \"bodega\" \"America/Lima\"}",
			o.ID, o.Name, o.BusinessType, o.Timezone, a.ID)
	}
	if got := keysOf(o.Hours); !slices.Equal(got, slices.Sorted(slices.Values(dayKeys))) {
		t.Fatalf("días en hours = %v, se esperaban exactamente %v", got, dayKeys)
	}
	for _, k := range dayKeys[:6] {
		if got := day(t, o, k); !slices.Equal(got, []intervalJSON{{Open: "09:00", Close: "20:00"}}) {
			t.Fatalf("hours.%s = %+v, se esperaba [{09:00 20:00}]", k, got)
		}
	}
	assertClosed(t, o, "sunday")
}

// Catches a midnight close printed as "00:00" (or "1440"), intervals out of
// order or dropped, and minutes without zero padding.
func TestGetOrganization_EncodesMidnightCloseAndSeveralIntervals(t *testing.T) {
	a := mustOrg(t, "Bodega Rosita")
	a.Hours = domain.BusinessHours{
		time.Monday: {{Open: 8 * 60, Close: 12*60 + 5}, {Open: 14 * 60, Close: 19*60 + 45}},
		time.Friday: {{Open: 18 * 60, Close: 24 * 60}},
	}
	h := newHarness(withPrincipal(owner(a.ID)), a)

	o := h.getOrg(t)
	if got, want := day(t, o, "monday"), []intervalJSON{{"08:00", "12:05"}, {"14:00", "19:45"}}; !slices.Equal(got, want) {
		t.Fatalf("hours.monday = %+v, se esperaba %+v", got, want)
	}
	if got, want := day(t, o, "friday"), []intervalJSON{{"18:00", "24:00"}}; !slices.Equal(got, want) {
		t.Fatalf("hours.friday = %+v, se esperaba %+v (cierre a medianoche = 24:00)", got, want)
	}
	for _, k := range []string{"tuesday", "wednesday", "thursday", "saturday", "sunday"} {
		assertClosed(t, o, k)
	}
}

// Review Focus 2 over HTTP: catches a handler that reads an organization
// other than the session's (a fixed one, the first one, or one taken from
// the request).
func TestGetOrganization_IsThePrincipalsOrganization(t *testing.T) {
	a, b := mustOrg(t, "Bodega A"), mustOrg(t, "Bodega B")
	for _, want := range []domain.Organization{a, b} {
		h := newHarness(withPrincipal(owner(want.ID)), a, b)
		if o := h.getOrg(t); o.ID != want.ID.String() || o.Name != want.Name {
			t.Fatalf("con la sesión de %s, GET devolvió %s (%q)", want.Name, o.ID, o.Name)
		}
	}
}

// ---------------------------------------------------------------------- PUT

// Catches a PUT that merges with the old schedule (missing days must end up
// closed), drops the 24:00 close, answers 200 with a body, or saves into
// another organization.
func TestPutHours_AsOwner_Is204AndGetShowsNewHours(t *testing.T) {
	a, b := mustOrg(t, "Bodega A"), mustOrg(t, "Bodega B")
	h := newHarness(withPrincipal(owner(a.ID)), a, b)

	rec := h.do(http.MethodPut, "/api/organization/hours",
		`{"monday":[{"open":"08:00","close":"12:30"},{"open":"14:00","close":"24:00"}],"sunday":[{"open":"10:00","close":"13:00"}]}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("PUT /api/organization/hours = %d (%s), se esperaba 204", rec.Code, rec.Body)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("una respuesta 204 no lleva cuerpo, llegó %q", rec.Body)
	}

	want := domain.BusinessHours{
		time.Monday: {{Open: 8 * 60, Close: 12*60 + 30}, {Open: 14 * 60, Close: 24 * 60}},
		time.Sunday: {{Open: 10 * 60, Close: 13 * 60}},
	}
	saved := h.repo.orgs[a.ID].Hours
	for d := time.Sunday; d <= time.Saturday; d++ {
		if !slices.Equal(saved[d], want[d]) {
			t.Fatalf("horario guardado %s = %v, se esperaba %v", d, saved[d], want[d])
		}
	}
	if got := h.repo.orgs[b.ID].Hours[time.Monday]; !slices.Equal(got, []domain.Interval{{Open: 9 * 60, Close: 20 * 60}}) {
		t.Fatalf("el horario de B cambió: lunes = %v", got)
	}

	o := h.getOrg(t)
	if got, w := day(t, o, "monday"), []intervalJSON{{"08:00", "12:30"}, {"14:00", "24:00"}}; !slices.Equal(got, w) {
		t.Fatalf("GET tras PUT: hours.monday = %+v, se esperaba %+v", got, w)
	}
	if got, w := day(t, o, "sunday"), []intervalJSON{{"10:00", "13:00"}}; !slices.Equal(got, w) {
		t.Fatalf("GET tras PUT: hours.sunday = %+v, se esperaba %+v", got, w)
	}
	for _, k := range []string{"tuesday", "wednesday", "thursday", "friday", "saturday"} {
		assertClosed(t, o, k)
	}
}

// The plan's test. Catches a handler that saves hours for any session role.
func TestPutHours_AsSeller_Is403(t *testing.T) {
	a := mustOrg(t, "Bodega A")
	seller := authctx.Principal{UserID: uuid.New(), OrganizationID: a.ID, Role: "seller"}
	h := newHarness(withPrincipal(seller), a)

	rec := h.do(http.MethodPut, "/api/organization/hours", `{"monday":[{"open":"08:00","close":"12:00"}]}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("PUT como vendedor = %d (%s), se esperaba 403", rec.Code, rec.Body)
	}
	if code := errorCode(t, rec); code != "organization.owner_only" {
		t.Fatalf("código = %q, se esperaba organization.owner_only", code)
	}
	if h.repo.updates != 0 {
		t.Fatalf("se guardó el horario %d veces con la sesión de un vendedor", h.repo.updates)
	}
}

// The plan's test, plus every way the body can be wrong. Catches a handler
// that turns a parse failure into a 500, ignores an unknown day, accepts
// "9:00" or "25:00", treats a missing close as 00:00, or skips Validate.
func TestPutHours_InvalidBody_Is400WithCode(t *testing.T) {
	const (
		invalid = "organization.hours_invalid"
		badJSON = "request.invalid_json"
	)
	cases := []struct {
		name, body string
		codes      []string // accepted codes
	}{
		{"cierra antes de abrir", `{"monday":[{"open":"10:00","close":"09:00"}]}`, []string{invalid}},
		{"horarios que se cruzan", `{"monday":[{"open":"09:00","close":"13:00"},{"open":"12:00","close":"15:00"}]}`, []string{"organization.hours_overlap"}},
		{"más de 3 horarios", `{"monday":[{"open":"00:00","close":"01:00"},{"open":"01:00","close":"02:00"},{"open":"02:00","close":"03:00"},{"open":"03:00","close":"04:00"}]}`, []string{"organization.hours_too_many"}},
		{"día desconocido", `{"lunes":[{"open":"09:00","close":"13:00"}]}`, []string{invalid}},
		{"hora sin cero inicial", `{"monday":[{"open":"9:00","close":"13:00"}]}`, []string{invalid}},
		{"hora 25:00", `{"monday":[{"open":"09:00","close":"25:00"}]}`, []string{invalid}},
		{"hora 24:01", `{"monday":[{"open":"09:00","close":"24:01"}]}`, []string{invalid}},
		{"falta el cierre", `{"monday":[{"open":"09:00"}]}`, []string{invalid}},
		{"JSON cortado", `{"monday":[`, []string{badJSON}},
		// Well-formed JSON with the wrong shape: DecodeJSON's code or the
		// hours code are both fine; a 500 or a 2xx is not.
		{"día que no es lista", `{"monday":"09:00-20:00"}`, []string{badJSON, invalid}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := mustOrg(t, "Bodega A")
			h := newHarness(withPrincipal(owner(a.ID)), a)

			rec := h.do(http.MethodPut, "/api/organization/hours", c.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("PUT %s = %d (%s), se esperaba 400", c.body, rec.Code, rec.Body)
			}
			if code := errorCode(t, rec); !slices.Contains(c.codes, code) {
				t.Fatalf("PUT %s: código = %q, se esperaba uno de %v", c.body, code, c.codes)
			}
			if h.repo.updates != 0 {
				t.Fatalf("PUT %s guardó el horario pese al error", c.body)
			}
		})
	}
}

// ------------------------------------------------------------------ session

// Catches a route registered without requireSession, or one that calls the
// service before (or despite) the session check.
func TestRoutes_RejectedSession_BlocksBothRoutes(t *testing.T) {
	a := mustOrg(t, "Bodega A")
	deny := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			httpserver.WriteError(w, slog.New(slog.DiscardHandler), apperr.Unauthorized("auth.required", "Inicia sesión para continuar."))
		})
	}
	h := newHarness(deny, a)

	for _, r := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/organization", ""},
		{http.MethodPut, "/api/organization/hours", `{"monday":[{"open":"08:00","close":"12:00"}]}`},
	} {
		rec := h.do(r.method, r.path, r.body)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s con la sesión rechazada = %d (%s), se esperaba 401", r.method, r.path, rec.Code, rec.Body)
		}
		if code := errorCode(t, rec); code != "auth.required" {
			t.Fatalf("%s %s: código = %q, se esperaba el de requireSession (auth.required)", r.method, r.path, code)
		}
	}
	if h.txr.calls != 0 || h.repo.calls != 0 {
		t.Fatalf("con la sesión rechazada el servicio corrió igual: %d transacciones, %d llamadas al repositorio", h.txr.calls, h.repo.calls)
	}
}
