package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// now is the service clock in every test; it has microseconds, the
// precision of timestamptz, so it must come back exactly from PostgreSQL.
var now = time.Date(2026, 12, 2, 15, 4, 5, 123456000, time.UTC)

func clock() time.Time { return now }

// ---------------------------------------------------------------- fakes

// scopeKey marks the context of a fake transaction with its organization
// (uuid.Nil: a transaction without one).
type scopeKey struct{}

func scopeOf(ctx context.Context) (org uuid.UUID, inTx bool) {
	org, inTx = ctx.Value(scopeKey{}).(uuid.UUID)
	return org, inTx
}

// fakeTx is a tx.Runner that runs fn at once. Like database.TxManager, it
// carries the organization in the context, joins an outer transaction and
// refuses a nested InOrgTx for another organization. It records the
// organization of each outermost InOrgTx.
type fakeTx struct {
	orgCalls []uuid.UUID
}

func (f *fakeTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := scopeOf(ctx); ok {
		return fn(ctx)
	}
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
	f.orgCalls = append(f.orgCalls, org)
	return fn(context.WithValue(ctx, scopeKey{}, org))
}

// fakeRepo keeps organizations and memberships in memory and mimics RLS:
// an organization is visible and writable only inside a transaction scoped
// to it.
type fakeRepo struct {
	orgs                   map[uuid.UUID]domain.Organization
	members                []domain.Membership
	creates, updates, adds int
}

func newFakeRepo(orgs ...domain.Organization) *fakeRepo {
	r := &fakeRepo{orgs: map[uuid.UUID]domain.Organization{}}
	for _, o := range orgs {
		r.orgs[o.ID] = cloneOrg(o)
	}
	return r
}

func errNotFound() error {
	return apperr.NotFound("organization.not_found", "No encontramos el negocio.")
}

func (r *fakeRepo) Create(ctx context.Context, o domain.Organization) error {
	if org, _ := scopeOf(ctx); org != o.ID {
		return errors.New("fakeRepo: RLS rechaza crear un negocio fuera del negocio de la transacción")
	}
	r.creates++
	r.orgs[o.ID] = cloneOrg(o)
	return nil
}

func (r *fakeRepo) Get(ctx context.Context, id uuid.UUID) (domain.Organization, error) {
	o, ok := r.orgs[id]
	if org, _ := scopeOf(ctx); !ok || org != id {
		return domain.Organization{}, errNotFound()
	}
	return cloneOrg(o), nil
}

func (r *fakeRepo) UpdateHours(ctx context.Context, id uuid.UUID, h domain.BusinessHours) error {
	o, ok := r.orgs[id]
	if org, _ := scopeOf(ctx); !ok || org != id {
		return errNotFound()
	}
	r.updates++
	o.Hours = cloneHours(h)
	r.orgs[id] = o
	return nil
}

func (r *fakeRepo) AddMember(ctx context.Context, m domain.Membership) error {
	if org, _ := scopeOf(ctx); org != m.OrganizationID {
		return errors.New("fakeRepo: RLS rechaza una membresía de otro negocio")
	}
	r.adds++
	r.members = append(r.members, m)
	return nil
}

func (r *fakeRepo) MembershipsOfUser(_ context.Context, userID uuid.UUID) ([]domain.Membership, error) {
	var out []domain.Membership
	for _, m := range r.members {
		if m.UserID == userID {
			out = append(out, m)
		}
	}
	return out, nil
}

func cloneHours(h domain.BusinessHours) domain.BusinessHours {
	out := domain.BusinessHours{}
	for d, ivs := range h {
		out[d] = slices.Clone(ivs)
	}
	return out
}

func cloneOrg(o domain.Organization) domain.Organization {
	o.Hours = cloneHours(o.Hours)
	return o
}

// fakePub records the published events and, like the outbox, refuses to
// publish outside a transaction.
type fakePub struct{ evs []events.Event }

func (p *fakePub) Publish(ctx context.Context, evs ...events.Event) error {
	if _, ok := scopeOf(ctx); !ok {
		return errors.New("fakePub: publicar requiere una transacción")
	}
	p.evs = append(p.evs, evs...)
	return nil
}

type unit struct {
	svc  *application.Service
	repo *fakeRepo
	txr  *fakeTx
	pub  *fakePub
}

func newUnit(orgs ...domain.Organization) unit {
	u := unit{repo: newFakeRepo(orgs...), txr: &fakeTx{}, pub: &fakePub{}}
	u.svc = application.NewService(u.repo, u.txr, u.pub, clock)
	return u
}

// ---------------------------------------------------------------- helpers

func mustOrg(t *testing.T, name string) domain.Organization {
	t.Helper()
	o, err := domain.NewOrganization(uuid.New(), name, domain.BusinessTypeBodega, "", now)
	if err != nil {
		t.Fatalf("NewOrganization(%q): %v", name, err)
	}
	return o
}

func diffHours(got, want domain.BusinessHours) string {
	for d := time.Sunday; d <= time.Saturday; d++ {
		if !slices.Equal(got[d], want[d]) {
			return fmt.Sprintf("%s: se obtuvo %v, se esperaba %v", d, got[d], want[d])
		}
	}
	return ""
}

func assertAppErr(t *testing.T, err error, kind apperr.Kind, code, what string) {
	t.Helper()
	ae, ok := errors.AsType[*apperr.Error](err)
	if !ok || ae == nil || ae.Kind != kind || ae.Code != code {
		t.Fatalf("%s: err = %v, se esperaba *apperr.Error %s con código %s", what, err, kind, code)
	}
}

// assertCreatedEvent checks the single organizacion.creada event of org.
func assertCreatedEvent(t *testing.T, typ string, org uuid.UUID, payload []byte, wantOrg uuid.UUID, wantName, wantType string) {
	t.Helper()
	if typ != "organizacion.creada" {
		t.Fatalf("tipo del evento = %q, se esperaba organizacion.creada", typ)
	}
	if org != wantOrg {
		t.Fatalf("OrganizationID del evento = %s, se esperaba %s", org, wantOrg)
	}
	var p map[string]any
	if err := json.Unmarshal(payload, &p); err != nil {
		t.Fatalf("el contenido del evento no es un objeto JSON: %v (%s)", err, payload)
	}
	want := map[string]any{"organization_id": wantOrg.String(), "name": wantName, "business_type": wantType}
	for k, v := range want {
		if p[k] != v {
			t.Fatalf("contenido del evento[%q] = %v, se esperaba %v (contenido: %s)", k, p[k], v, payload)
		}
	}
}

// ------------------------------------------------------- CreateOrganization

// Unit version of the plan's CreateOrganization test (it runs under -short).
// Catches a service that forgets the owner membership or its flags, uses
// the untrimmed name, ignores the injected clock, or publishes zero, two or
// a malformed event.
func TestCreateOrganization_SavesOrgOwnerAndOneEvent(t *testing.T) {
	u := newUnit()
	id, owner := uuid.New(), uuid.New()
	var got domain.Organization
	err := u.txr.InOrgTx(t.Context(), id, func(ctx context.Context) error {
		var err error
		got, err = u.svc.CreateOrganization(ctx, application.CreateInput{
			ID: id, Name: "  Bodega Rosita  ", BusinessType: "bodega", OwnerUserID: owner,
		})
		return err
	})
	if err != nil {
		t.Fatalf("CreateOrganization dentro de InOrgTx(id): %v", err)
	}
	if got.ID != id || got.Name != "Bodega Rosita" || got.BusinessType != domain.BusinessTypeBodega || got.Timezone != "America/Lima" {
		t.Fatalf("negocio devuelto = %+v; se esperaba id %s, nombre recortado, giro bodega y zona America/Lima", got, id)
	}
	if !got.CreatedAt.Equal(now) {
		t.Fatalf("CreatedAt = %v, se esperaba la hora del reloj inyectado %v", got.CreatedAt, now)
	}
	if d := diffHours(got.Hours, domain.DefaultHours()); d != "" {
		t.Fatalf("el negocio nuevo no tiene el horario por defecto: %s", d)
	}

	saved, ok := u.repo.orgs[id]
	if !ok || u.repo.creates != 1 || saved.Name != "Bodega Rosita" || !saved.CreatedAt.Equal(now) {
		t.Fatalf("repo.Create: %d llamadas, guardado %+v; se esperaba 1 con el negocio %s", u.repo.creates, saved, id)
	}
	wantM := []domain.Membership{{OrganizationID: id, UserID: owner, Role: domain.RoleOwner, Available: true, InRotation: true}}
	if !slices.Equal(u.repo.members, wantM) {
		t.Fatalf("membresías guardadas = %+v, se esperaba %+v", u.repo.members, wantM)
	}

	if len(u.pub.evs) != 1 {
		t.Fatalf("se publicaron %d eventos, se esperaba exactamente 1", len(u.pub.evs))
	}
	ev := u.pub.evs[0]
	if err := ev.Validate(); err != nil {
		t.Fatalf("el evento publicado no es válido: %v", err)
	}
	assertCreatedEvent(t, ev.Type, ev.OrganizationID, ev.Payload, id, "Bodega Rosita", "bodega")
}

// Catches a service that writes the organization (or the membership, or the
// event) before validating the input.
func TestCreateOrganization_InvalidInput_WritesAndPublishesNothing(t *testing.T) {
	cases := []struct {
		name string
		in   application.CreateInput
		code string
	}{
		{"nombre de una letra", application.CreateInput{Name: "B", BusinessType: "bodega"}, "organization.name_invalid"},
		{"giro desconocido", application.CreateInput{Name: "Ferretería Pepe", BusinessType: "ferreteria"}, "organization.business_type_invalid"},
		{"zona horaria inválida", application.CreateInput{Name: "Bodega Rosita", BusinessType: "bodega", Timezone: "Marte/Olympus"}, "organization.timezone_invalid"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := newUnit()
			c.in.ID, c.in.OwnerUserID = uuid.New(), uuid.New()
			err := u.txr.InOrgTx(t.Context(), c.in.ID, func(ctx context.Context) error {
				_, err := u.svc.CreateOrganization(ctx, c.in)
				return err
			})
			assertAppErr(t, err, apperr.KindInvalid, c.code, "CreateOrganization("+c.name+")")
			if u.repo.creates != 0 || u.repo.adds != 0 || len(u.pub.evs) != 0 {
				t.Fatalf("con datos inválidos se escribió algo: %d negocios, %d membresías, %d eventos",
					u.repo.creates, u.repo.adds, len(u.pub.evs))
			}
		})
	}
}

// ---------------------------------------------------------------------- Get

// Catches a Get that does not open InOrgTx(orgID) itself: under RLS it
// would see nothing (the fake answers not_found outside the scope).
func TestGet_RunsInTheOrgScope(t *testing.T) {
	a, b := mustOrg(t, "Bodega A"), mustOrg(t, "Bodega B")
	u := newUnit(a, b)

	got, err := u.svc.Get(t.Context(), b.ID)
	if err != nil {
		t.Fatalf("Get(B) sin transacción previa: %v", err)
	}
	if got.ID != b.ID || got.Name != "Bodega B" {
		t.Fatalf("Get(B) = %+v, se esperaba el negocio B", got)
	}
	if !slices.Equal(u.txr.orgCalls, []uuid.UUID{b.ID}) {
		t.Fatalf("InOrgTx abiertos = %v, se esperaba uno solo para B", u.txr.orgCalls)
	}

	_, err = u.svc.Get(t.Context(), uuid.New())
	assertAppErr(t, err, apperr.KindNotFound, "organization.not_found", "Get de un negocio que no existe")
}

// -------------------------------------------------------------- UpdateHours

// Catches an UpdateHours that does not open InOrgTx(p.OrganizationID), or
// that writes to an organization other than the principal's.
func TestUpdateHours_AsOwner_SavesInThePrincipalsOrg(t *testing.T) {
	a, b := mustOrg(t, "Bodega A"), mustOrg(t, "Bodega B")
	u := newUnit(a, b)
	p := authctx.Principal{UserID: uuid.New(), OrganizationID: a.ID, Role: "owner"}
	h := domain.BusinessHours{
		time.Monday: {{Open: 8 * 60, Close: 12 * 60}, {Open: 14 * 60, Close: 18 * 60}},
		time.Friday: {{Open: 18 * 60, Close: 24 * 60}},
	}

	if err := u.svc.UpdateHours(t.Context(), p, h); err != nil {
		t.Fatalf("UpdateHours como dueño: %v", err)
	}
	if u.repo.updates != 1 {
		t.Fatalf("repo.UpdateHours se llamó %d veces, se esperaba 1", u.repo.updates)
	}
	if d := diffHours(u.repo.orgs[a.ID].Hours, h); d != "" {
		t.Fatalf("horario guardado de A distinto del pedido: %s", d)
	}
	if d := diffHours(u.repo.orgs[b.ID].Hours, domain.DefaultHours()); d != "" {
		t.Fatalf("el horario de B cambió: %s", d)
	}
	if !slices.Equal(u.txr.orgCalls, []uuid.UUID{a.ID}) {
		t.Fatalf("InOrgTx abiertos = %v, se esperaba uno solo para el negocio del principal", u.txr.orgCalls)
	}
}

// Catches a role check that only rejects "seller" (fail-open): an empty,
// misspelled or unknown role must be refused too.
func TestUpdateHours_NotOwner_IsOwnerOnlyAndChangesNothing(t *testing.T) {
	for _, role := range []string{"seller", "", "Owner", "admin"} {
		t.Run(fmt.Sprintf("rol %q", role), func(t *testing.T) {
			a := mustOrg(t, "Bodega A")
			u := newUnit(a)
			p := authctx.Principal{UserID: uuid.New(), OrganizationID: a.ID, Role: role}
			h := domain.BusinessHours{time.Sunday: {{Open: 0, Close: 24 * 60}}}

			err := u.svc.UpdateHours(t.Context(), p, h)
			assertAppErr(t, err, apperr.KindForbidden, "organization.owner_only", "UpdateHours con rol "+role)
			if u.repo.updates != 0 {
				t.Fatalf("repo.UpdateHours se llamó %d veces para un rol que no es dueño", u.repo.updates)
			}
			if d := diffHours(u.repo.orgs[a.ID].Hours, domain.DefaultHours()); d != "" {
				t.Fatalf("el horario cambió sin permiso: %s", d)
			}
		})
	}
}

// Catches an UpdateHours that saves hours without calling Validate.
func TestUpdateHours_InvalidHours_ReturnsTheValidateErrorAndChangesNothing(t *testing.T) {
	cases := map[string]domain.BusinessHours{
		"organization.hours_invalid":  {time.Monday: {{Open: 10 * 60, Close: 9 * 60}}},
		"organization.hours_overlap":  {time.Monday: {{Open: 9 * 60, Close: 13 * 60}, {Open: 12 * 60, Close: 15 * 60}}},
		"organization.hours_too_many": {time.Monday: {{Open: 0, Close: 60}, {Open: 60, Close: 120}, {Open: 120, Close: 180}, {Open: 180, Close: 240}}},
	}
	for _, code := range slices.Sorted(maps.Keys(cases)) {
		t.Run(code, func(t *testing.T) {
			a := mustOrg(t, "Bodega A")
			u := newUnit(a)
			p := authctx.Principal{UserID: uuid.New(), OrganizationID: a.ID, Role: "owner"}

			err := u.svc.UpdateHours(t.Context(), p, cases[code])
			assertAppErr(t, err, apperr.KindInvalid, code, "UpdateHours con horario inválido")
			if u.repo.updates != 0 {
				t.Fatalf("repo.UpdateHours se llamó %d veces con un horario inválido", u.repo.updates)
			}
		})
	}
}

// -------------------------------------------------------- MembershipsOfUser

// Catches a MembershipsOfUser that returns nothing or other users' rows.
func TestMembershipsOfUser_ReturnsOnlyThatUsersMemberships(t *testing.T) {
	u := newUnit()
	usr, other := uuid.New(), uuid.New()
	a, b := uuid.New(), uuid.New()
	u.repo.members = []domain.Membership{
		{OrganizationID: a, UserID: usr, Role: domain.RoleOwner, Available: true, InRotation: false},
		{OrganizationID: a, UserID: other, Role: domain.RoleSeller, Available: true, InRotation: true},
		{OrganizationID: b, UserID: usr, Role: domain.RoleSeller, Available: false, InRotation: true},
	}
	got, err := u.svc.MembershipsOfUser(t.Context(), usr)
	if err != nil {
		t.Fatalf("MembershipsOfUser: %v", err)
	}
	want := []domain.Membership{u.repo.members[0], u.repo.members[2]}
	byOrg := func(x, y domain.Membership) int {
		return strings.Compare(x.OrganizationID.String(), y.OrganizationID.String())
	}
	slices.SortFunc(got, byOrg)
	slices.SortFunc(want, byOrg)
	if !slices.Equal(got, want) {
		t.Fatalf("MembershipsOfUser = %+v\nse esperaba %+v", got, want)
	}
}

// -------------------------------------------------------------- integration

type integ struct {
	db   *testkit.DB
	m    *database.TxManager
	repo *infrastructure.PostgresRepository
	svc  *application.Service
}

func newInteg(t *testing.T) integ {
	t.Helper()
	db := testkit.NewPostgres(t)
	m := database.NewTxManager(db.App)
	repo := infrastructure.NewPostgresRepository(m)
	return integ{db: db, m: m, repo: repo, svc: application.NewService(repo, m, eventbus.NewPublisher(m), clock)}
}

func (e integ) ownerCount(t *testing.T, sql string, args ...any) int {
	t.Helper()
	n := -1
	if err := e.db.Owner.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("contar como dueño (%s): %v", sql, err)
	}
	return n
}

// The plan's test, end to end on PostgreSQL with RLS: real TxManager, real
// repository and the real outbox publisher. Catches anything that works
// with fakes but not with the database: the owner membership not visible to
// MembershipsOfUser at login, the event not written in the outbox (or
// written for another organization), or Get not opening its own InOrgTx.
func TestCreateOrganization_PersistsOwnerAndPublishesEvent(t *testing.T) {
	e := newInteg(t)
	ctx := t.Context()
	id, owner := uuid.New(), uuid.New()

	err := e.m.InOrgTx(ctx, id, func(ctx context.Context) error {
		_, err := e.svc.CreateOrganization(ctx, application.CreateInput{
			ID: id, Name: "  Bodega Rosita  ", BusinessType: "bodega", OwnerUserID: owner,
		})
		return err
	})
	if err != nil {
		t.Fatalf("CreateOrganization dentro de InOrgTx(id): %v", err)
	}

	o, err := e.svc.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get del negocio recién creado: %v", err)
	}
	if o.ID != id || o.Name != "Bodega Rosita" || o.BusinessType != domain.BusinessTypeBodega || o.Timezone != "America/Lima" {
		t.Fatalf("negocio leído = %+v; se esperaba Bodega Rosita, bodega, America/Lima", o)
	}
	if !o.CreatedAt.Equal(now) {
		t.Fatalf("CreatedAt leído = %v, se esperaba %v", o.CreatedAt, now)
	}
	if d := diffHours(o.Hours, domain.DefaultHours()); d != "" {
		t.Fatalf("el negocio nuevo no quedó con el horario por defecto: %s", d)
	}

	ms, err := e.svc.MembershipsOfUser(ctx, owner)
	if err != nil {
		t.Fatalf("MembershipsOfUser(dueño) sin negocio fijado: %v", err)
	}
	wantM := []domain.Membership{{OrganizationID: id, UserID: owner, Role: domain.RoleOwner, Available: true, InRotation: true}}
	if !slices.Equal(ms, wantM) {
		t.Fatalf("MembershipsOfUser(dueño) = %+v, se esperaba %+v", ms, wantM)
	}

	rows, err := e.db.Owner.Query(ctx, `select type, coalesce(organization_id::text, ''), payload::text from outbox_events order by seq`)
	if err != nil {
		t.Fatalf("leer outbox_events: %v", err)
	}
	type row struct{ typ, org, payload string }
	var out []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.typ, &r.org, &r.payload); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("leer outbox_events: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("outbox_events tiene %d eventos (%+v), se esperaba exactamente 1", len(out), out)
	}
	org, err := uuid.Parse(out[0].org)
	if err != nil {
		t.Fatalf("organization_id del evento en el outbox = %q: %v", out[0].org, err)
	}
	assertCreatedEvent(t, out[0].typ, org, []byte(out[0].payload), id, "Bodega Rosita", "bodega")
}

// "Inside the caller's InOrgTx" means the caller's rollback undoes
// everything. Catches a service that opens an independent transaction (for
// example on a fresh context) and commits the business, its owner or the
// event on its own.
func TestCreateOrganization_CallerRollbackLeavesNothing(t *testing.T) {
	e := newInteg(t)
	id := uuid.New()
	errX := errors.New("falla posterior del registro")

	err := e.m.InOrgTx(t.Context(), id, func(ctx context.Context) error {
		if _, err := e.svc.CreateOrganization(ctx, application.CreateInput{
			ID: id, Name: "Bodega Rosita", BusinessType: "bodega", OwnerUserID: uuid.New(),
		}); err != nil {
			return err
		}
		return errX
	})
	// errX, and not an error of CreateOrganization, proves it ran fully
	// before the rollback.
	if !errors.Is(err, errX) {
		t.Fatalf("InOrgTx = %v, se esperaba el error posterior del llamador", err)
	}
	if n := e.ownerCount(t, `select count(*) from organizations where id = $1`, id); n != 0 {
		t.Fatalf("quedó el negocio (%d filas) tras deshacer la transacción del llamador", n)
	}
	if n := e.ownerCount(t, `select count(*) from memberships where organization_id = $1`, id); n != 0 {
		t.Fatalf("quedó la membresía del dueño (%d filas) tras deshacer la transacción", n)
	}
	if n := e.ownerCount(t, `select count(*) from outbox_events where organization_id = $1`, id); n != 0 {
		t.Fatalf("quedó el evento (%d filas) tras deshacer la transacción", n)
	}
}

// Catches an UpdateHours that does not open InOrgTx(p.OrganizationID): on
// the real database, RLS would hide the row and nothing would be saved.
func TestUpdateHours_AsOwner_PersistsThroughRLS(t *testing.T) {
	e := newInteg(t)
	id, owner := uuid.New(), uuid.New()
	err := e.m.InOrgTx(t.Context(), id, func(ctx context.Context) error {
		_, err := e.svc.CreateOrganization(ctx, application.CreateInput{ID: id, Name: "Bodega Rosita", BusinessType: "bodega", OwnerUserID: owner})
		return err
	})
	if err != nil {
		t.Fatalf("CreateOrganization: %v", err)
	}
	h := domain.BusinessHours{
		time.Monday:   {{Open: 8 * 60, Close: 12*60 + 30}, {Open: 14 * 60, Close: 24 * 60}},
		time.Saturday: {{Open: 10 * 60, Close: 14 * 60}},
	}
	p := authctx.Principal{UserID: owner, OrganizationID: id, Role: "owner"}
	if err := e.svc.UpdateHours(t.Context(), p, h); err != nil {
		t.Fatalf("UpdateHours como dueño: %v", err)
	}
	got, err := e.svc.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("Get tras UpdateHours: %v", err)
	}
	if d := diffHours(got.Hours, h); d != "" {
		t.Fatalf("el horario guardado no es el pedido: %s", d)
	}
}
