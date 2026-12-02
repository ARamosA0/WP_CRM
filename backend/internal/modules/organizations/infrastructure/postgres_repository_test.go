package infrastructure_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// Every test runs as the application role (testkit's App pool: no superuser,
// no BYPASSRLS), so row-level security really applies. The Owner pool is a
// superuser and is used only to look at what was actually written.

type env struct {
	db   *testkit.DB
	m    *database.TxManager
	repo *infrastructure.PostgresRepository
}

func setup(t *testing.T) env {
	t.Helper()
	db := testkit.NewPostgres(t)
	m := database.NewTxManager(db.App)
	return env{db: db, m: m, repo: infrastructure.NewPostgresRepository(m)}
}

// createdAt has microseconds, the precision of timestamptz, so it must come
// back exactly.
var createdAt = time.Date(2026, 12, 2, 15, 4, 5, 123456000, time.UTC)

func newOrg(t *testing.T, name string) domain.Organization {
	t.Helper()
	o, err := domain.NewOrganization(uuid.New(), name, domain.BusinessTypeZapateria, "", createdAt)
	if err != nil {
		t.Fatalf("NewOrganization(%q): %v", name, err)
	}
	return o
}

// richHours has several intervals in a day, an interval that closes at 24:00,
// a day that is explicitly empty and days that are missing (closed).
func richHours(t *testing.T) domain.BusinessHours {
	t.Helper()
	h := domain.BusinessHours{
		time.Monday:   {{Open: 9 * 60, Close: 13 * 60}, {Open: 15 * 60, Close: 20 * 60}},
		time.Tuesday:  {},
		time.Friday:   {{Open: 18 * 60, Close: 24 * 60}},
		time.Saturday: {{Open: 0, Close: 2 * 60}, {Open: 10 * 60, Close: 14 * 60}, {Open: 20*60 + 30, Close: 24 * 60}},
	}
	if err := h.Validate(); err != nil {
		t.Fatalf("el horario de prueba no es válido: %v", err)
	}
	return h
}

// diffHours compares two schedules day by day; a missing day and an empty
// day are the same (closed). It returns "" when they are equal.
func diffHours(got, want domain.BusinessHours) string {
	for d := range got {
		if d < time.Sunday || d > time.Saturday {
			return fmt.Sprintf("día fuera de rango en el resultado: %d", d)
		}
	}
	for d := time.Sunday; d <= time.Saturday; d++ {
		if !slices.Equal(got[d], want[d]) {
			return fmt.Sprintf("%s: se obtuvo %v, se esperaba %v", d, got[d], want[d])
		}
	}
	return ""
}

func assertSameOrg(t *testing.T, got, want domain.Organization) {
	t.Helper()
	if got.ID != want.ID || got.Name != want.Name || got.BusinessType != want.BusinessType || got.Timezone != want.Timezone {
		t.Fatalf("negocio leído = {%s %q %q %q}, se esperaba {%s %q %q %q}",
			got.ID, got.Name, got.BusinessType, got.Timezone, want.ID, want.Name, want.BusinessType, want.Timezone)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) {
		t.Fatalf("CreatedAt leído = %v, se esperaba %v", got.CreatedAt, want.CreatedAt)
	}
	if d := diffHours(got.Hours, want.Hours); d != "" {
		t.Fatalf("horario leído distinto del guardado: %s", d)
	}
}

func assertNotFound(t *testing.T, err error, what string) {
	t.Helper()
	ae, ok := errors.AsType[*apperr.Error](err)
	if !ok || ae == nil || ae.Kind != apperr.KindNotFound || ae.Code != "organization.not_found" {
		t.Fatalf("%s: err = %v, se esperaba *apperr.Error not_found con código organization.not_found", what, err)
	}
}

// inScope runs fn in InOrgTx(org), or in InTx when org is uuid.Nil.
func (e env) inScope(t *testing.T, org uuid.UUID, fn func(ctx context.Context) error) error {
	t.Helper()
	if org == uuid.Nil {
		return e.m.InTx(t.Context(), fn)
	}
	return e.m.InOrgTx(t.Context(), org, fn)
}

// create commits o inside its own InOrgTx(o.ID), as sign-up does.
func (e env) create(t *testing.T, o domain.Organization) {
	t.Helper()
	if err := e.m.InOrgTx(t.Context(), o.ID, func(ctx context.Context) error { return e.repo.Create(ctx, o) }); err != nil {
		t.Fatalf("Create(%q) dentro de su propio InOrgTx: %v", o.Name, err)
	}
}

// get reads id with the visibility of scope (uuid.Nil: no organization).
func (e env) get(t *testing.T, scope, id uuid.UUID) (domain.Organization, error) {
	t.Helper()
	var o domain.Organization
	err := e.inScope(t, scope, func(ctx context.Context) error {
		var err error
		o, err = e.repo.Get(ctx, id)
		return err
	})
	return o, err
}

// addMember commits m inside InOrgTx(m.OrganizationID).
func (e env) addMember(t *testing.T, m domain.Membership) {
	t.Helper()
	if err := e.m.InOrgTx(t.Context(), m.OrganizationID, func(ctx context.Context) error { return e.repo.AddMember(ctx, m) }); err != nil {
		t.Fatalf("AddMember(%+v) dentro de InOrgTx de su negocio: %v", m, err)
	}
}

// ownerCount runs a count(*) as the superuser, which RLS does not filter.
func (e env) ownerCount(t *testing.T, sql string, args ...any) int {
	t.Helper()
	n := -1
	if err := e.db.Owner.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("contar como dueño (%s): %v", sql, err)
	}
	return n
}

// countIn runs a count(*) as the application role in scope.
func (e env) countIn(t *testing.T, scope uuid.UUID, sql string, args ...any) int {
	t.Helper()
	n := -1
	err := e.inScope(t, scope, func(ctx context.Context) error {
		return e.m.Q(ctx).QueryRow(ctx, sql, args...).Scan(&n)
	})
	if err != nil {
		t.Fatalf("contar como la app (%s): %v", sql, err)
	}
	return n
}

func sortMemberships(ms []domain.Membership) {
	slices.SortFunc(ms, func(a, b domain.Membership) int {
		return strings.Compare(a.OrganizationID.String(), b.OrganizationID.String())
	})
}

// ------------------------------------------------------------- organizations

// Catches a Create or Get that drops or mangles a column: name with
// accents, business type, a non-default timezone, the creation time and a
// schedule with several intervals per day and a 24:00 close.
func TestCreate_ThenGet_RoundTripsEveryField(t *testing.T) {
	e := setup(t)
	o, err := domain.NewOrganization(uuid.New(), "Sastrería Ñuñoa", domain.BusinessTypeSastreria, "America/Bogota", createdAt)
	if err != nil {
		t.Fatal(err)
	}
	o.Hours = richHours(t)
	e.create(t, o)

	got, err := e.get(t, o.ID, o.ID)
	if err != nil {
		t.Fatalf("Get del propio negocio: %v", err)
	}
	assertSameOrg(t, got, o)
}

// Review Focus 2 (fuga entre negocios): a business must not read another
// one. Catches a repository that filters by nothing, or a table without the
// RLS policy id = app_current_org().
func TestGet_FromAnotherOrg_IsNotFound(t *testing.T) {
	e := setup(t)
	a, b := newOrg(t, "Bodega A"), newOrg(t, "Bodega B")
	e.create(t, a)
	e.create(t, b)

	// Control: A exists and its own scope sees it, so the not_found below is
	// about visibility and not about a missing row.
	if got, err := e.get(t, a.ID, a.ID); err != nil || got.Name != "Bodega A" {
		t.Fatalf("Get(A) dentro de InOrgTx(A) = %q, %v; se esperaba Bodega A", got.Name, err)
	}

	got, err := e.get(t, b.ID, a.ID)
	if err == nil {
		t.Fatalf("Get(A) dentro de InOrgTx(B) devolvió %q: B ve los datos de A", got.Name)
	}
	assertNotFound(t, err, "Get(A) dentro de InOrgTx(B)")
}

// Catches a Get that, without an organization set, sees every row instead of
// none, and a Get that turns "no rows" into a zero Organization or a 500.
func TestGet_WithoutOrgOrMissing_IsNotFound(t *testing.T) {
	e := setup(t)
	a := newOrg(t, "Bodega A")
	e.create(t, a)

	_, err := e.get(t, uuid.Nil, a.ID)
	assertNotFound(t, err, "Get(A) en InTx sin negocio")

	missing := uuid.New()
	_, err = e.get(t, missing, missing)
	assertNotFound(t, err, "Get de un negocio que no existe, dentro de su propio InOrgTx")
}

// Review Focus 2: inserting a business with an id other than the
// transaction's organization must fail (RLS WITH CHECK id = app_current_org()),
// and so must inserting without an organization.
func TestCreate_ForAnotherOrgOrWithoutOrg_IsRejected(t *testing.T) {
	e := setup(t)
	x := newOrg(t, "Negocio X")
	y := uuid.New()

	err := e.inScope(t, y, func(ctx context.Context) error { return e.repo.Create(ctx, x) })
	if err == nil {
		t.Fatal("Create(X) dentro de InOrgTx(Y) = nil; la política RLS debió rechazarlo")
	}
	err = e.inScope(t, uuid.Nil, func(ctx context.Context) error { return e.repo.Create(ctx, x) })
	if err == nil {
		t.Fatal("Create(X) en InTx sin negocio = nil; la política RLS debió rechazarlo")
	}
	if n := e.ownerCount(t, `select count(*) from organizations where id = $1`, x.ID); n != 0 {
		t.Fatalf("quedaron %d filas de X en organizations tras los intentos rechazados", n)
	}
}

// Review Focus 2 at the table level: catches RLS emulated only in the
// repository's SQL (for example "where id = $1 and id = app_current_org()")
// with the table itself left open to any query of the app role.
func TestOrganizationsTable_RLSShowsOnlyTheCurrentOrg(t *testing.T) {
	e := setup(t)
	a, b := newOrg(t, "Bodega A"), newOrg(t, "Bodega B")
	e.create(t, a)
	e.create(t, b)

	if n := e.ownerCount(t, `select count(*) from organizations`); n != 2 {
		t.Fatalf("el dueño ve %d negocios, se esperaban 2 (control)", n)
	}
	if n := e.countIn(t, uuid.Nil, `select count(*) from organizations`); n != 0 {
		t.Fatalf("sin negocio fijado la app ve %d negocios, se esperaban 0", n)
	}
	if n := e.countIn(t, a.ID, `select count(*) from organizations`); n != 1 {
		t.Fatalf("dentro de InOrgTx(A) la app ve %d negocios, se esperaba 1", n)
	}
	if n := e.countIn(t, a.ID, `select count(*) from organizations where id = $1`, b.ID); n != 0 {
		t.Fatalf("dentro de InOrgTx(A) la app ve la fila de B (%d)", n)
	}
}

// Catches an UpdateHours that loses intervals, the 24:00 close or the order,
// that touches other columns, or that merges with the old schedule instead
// of replacing it.
func TestUpdateHours_ReplacesAndRoundTripsExactly(t *testing.T) {
	e := setup(t)
	a := newOrg(t, "Zapatería Lupita")
	e.create(t, a)

	want := a
	want.Hours = richHours(t)
	if err := e.inScope(t, a.ID, func(ctx context.Context) error { return e.repo.UpdateHours(ctx, a.ID, want.Hours) }); err != nil {
		t.Fatalf("UpdateHours dentro de InOrgTx(A): %v", err)
	}
	got, err := e.get(t, a.ID, a.ID)
	if err != nil {
		t.Fatalf("Get tras UpdateHours: %v", err)
	}
	assertSameOrg(t, got, want)

	// A second update with only Sunday must leave every other day closed.
	want.Hours = domain.BusinessHours{time.Sunday: {{Open: 10 * 60, Close: 13 * 60}}}
	if err := e.inScope(t, a.ID, func(ctx context.Context) error { return e.repo.UpdateHours(ctx, a.ID, want.Hours) }); err != nil {
		t.Fatalf("segundo UpdateHours: %v", err)
	}
	got, err = e.get(t, a.ID, a.ID)
	if err != nil {
		t.Fatalf("Get tras el segundo UpdateHours: %v", err)
	}
	assertSameOrg(t, got, want)
}

// Review Focus 2: a business must not change another one's hours. Catches an
// UPDATE that ignores how many rows it touched and reports success after
// RLS filtered the row out.
func TestUpdateHours_NotVisible_IsNotFoundAndChangesNothing(t *testing.T) {
	e := setup(t)
	a := newOrg(t, "Bodega A")
	e.create(t, a)
	h := domain.BusinessHours{time.Monday: {{Open: 0, Close: 24 * 60}}}

	err := e.inScope(t, uuid.New(), func(ctx context.Context) error { return e.repo.UpdateHours(ctx, a.ID, h) })
	assertNotFound(t, err, "UpdateHours(A) dentro de InOrgTx(B)")
	err = e.inScope(t, uuid.Nil, func(ctx context.Context) error { return e.repo.UpdateHours(ctx, a.ID, h) })
	assertNotFound(t, err, "UpdateHours(A) en InTx sin negocio")
	missing := uuid.New()
	err = e.inScope(t, missing, func(ctx context.Context) error { return e.repo.UpdateHours(ctx, missing, h) })
	assertNotFound(t, err, "UpdateHours de un negocio que no existe")

	got, err := e.get(t, a.ID, a.ID)
	if err != nil {
		t.Fatalf("Get(A) dentro de InOrgTx(A): %v", err)
	}
	if d := diffHours(got.Hours, domain.DefaultHours()); d != "" {
		t.Fatalf("el horario de A cambió por un UpdateHours rechazado: %s", d)
	}
}

// ---------------------------------------------------------------- memberships

// The login case: no organization is set yet. Catches a MembershipsOfUser
// that reads the RLS-protected table directly (it would see nothing), that
// returns other users' rows, or that leaves Role, Available or InRotation
// empty (each membership below has a different combination).
func TestMembershipsOfUser_WithoutOrg_ListsEveryOrgOfTheUser(t *testing.T) {
	e := setup(t)
	a, b, c := newOrg(t, "Bodega A"), newOrg(t, "Bodega B"), newOrg(t, "Bodega C")
	for _, o := range []domain.Organization{a, b, c} {
		e.create(t, o)
	}
	u, v := uuid.New(), uuid.New()
	want := []domain.Membership{
		{OrganizationID: a.ID, UserID: u, Role: domain.RoleOwner, Available: true, InRotation: false},
		{OrganizationID: b.ID, UserID: u, Role: domain.RoleSeller, Available: false, InRotation: true},
	}
	for _, m := range want {
		e.addMember(t, m)
	}
	e.addMember(t, domain.Membership{OrganizationID: a.ID, UserID: v, Role: domain.RoleSeller, Available: true, InRotation: true})
	e.addMember(t, domain.Membership{OrganizationID: c.ID, UserID: v, Role: domain.RoleOwner, Available: true, InRotation: true})

	var got []domain.Membership
	err := e.inScope(t, uuid.Nil, func(ctx context.Context) error {
		var err error
		got, err = e.repo.MembershipsOfUser(ctx, u)
		return err
	})
	if err != nil {
		t.Fatalf("MembershipsOfUser en InTx sin negocio: %v", err)
	}
	sortMemberships(got)
	sortMemberships(want)
	if !slices.Equal(got, want) {
		t.Fatalf("MembershipsOfUser(u) sin negocio = %+v\nse esperaba %+v", got, want)
	}

	var none []domain.Membership
	err = e.inScope(t, uuid.Nil, func(ctx context.Context) error {
		var err error
		none, err = e.repo.MembershipsOfUser(ctx, uuid.New())
		return err
	})
	if err != nil || len(none) != 0 {
		t.Fatalf("MembershipsOfUser de un usuario sin negocios = %+v, %v; se esperaba vacío y sin error", none, err)
	}
}

// Review Focus 2 for memberships: catches a memberships table without
// app_enable_tenant_rls, and an AddMember that can write into another
// business.
func TestMemberships_RLSIsolatesOrgs(t *testing.T) {
	e := setup(t)
	a, b := newOrg(t, "Bodega A"), newOrg(t, "Bodega B")
	e.create(t, a)
	e.create(t, b)
	e.addMember(t, domain.Membership{OrganizationID: a.ID, UserID: uuid.New(), Role: domain.RoleOwner, Available: true, InRotation: true})
	e.addMember(t, domain.Membership{OrganizationID: b.ID, UserID: uuid.New(), Role: domain.RoleOwner, Available: true, InRotation: true})

	if n := e.ownerCount(t, `select count(*) from memberships`); n != 2 {
		t.Fatalf("el dueño ve %d membresías, se esperaban 2 (control)", n)
	}
	if n := e.countIn(t, b.ID, `select count(*) from memberships`); n != 1 {
		t.Fatalf("dentro de InOrgTx(B) se ven %d membresías, se esperaba solo la de B", n)
	}
	if n := e.countIn(t, b.ID, `select count(*) from memberships where organization_id = $1`, a.ID); n != 0 {
		t.Fatalf("dentro de InOrgTx(B) se ven %d membresías de A", n)
	}
	if n := e.countIn(t, uuid.Nil, `select count(*) from memberships`); n != 0 {
		t.Fatalf("sin negocio fijado se ven %d membresías, se esperaban 0", n)
	}

	w := uuid.New()
	err := e.inScope(t, b.ID, func(ctx context.Context) error {
		return e.repo.AddMember(ctx, domain.Membership{OrganizationID: a.ID, UserID: w, Role: domain.RoleOwner, Available: true, InRotation: true})
	})
	if err == nil {
		t.Fatal("AddMember para A dentro de InOrgTx(B) = nil; la política RLS debió rechazarlo")
	}
	if n := e.ownerCount(t, `select count(*) from memberships where organization_id = $1 and user_id = $2`, a.ID, w); n != 0 {
		t.Fatalf("quedó %d membresía de A escrita desde B", n)
	}
}

// app_user_memberships is the only door through RLS at login, so it must be
// callable by the app role and must answer only for the user asked about.
// Catches a missing GRANT EXECUTE and a function that ignores p_user.
func TestAppUserMemberships_ExecutableByAppAndOnlyForThatUser(t *testing.T) {
	e := setup(t)
	a, b := newOrg(t, "Bodega A"), newOrg(t, "Bodega B")
	e.create(t, a)
	e.create(t, b)
	u, v := uuid.New(), uuid.New()
	e.addMember(t, domain.Membership{OrganizationID: a.ID, UserID: u, Role: domain.RoleOwner, Available: true, InRotation: true})
	e.addMember(t, domain.Membership{OrganizationID: b.ID, UserID: u, Role: domain.RoleSeller, Available: true, InRotation: true})
	e.addMember(t, domain.Membership{OrganizationID: a.ID, UserID: v, Role: domain.RoleSeller, Available: true, InRotation: true})

	rowsOf := func(user uuid.UUID) []string {
		t.Helper()
		// Plain App pool: no transaction and no organization, as at login.
		rows, err := e.db.App.Query(t.Context(),
			`select organization_id::text || ':' || role from app_user_memberships($1)`, user)
		if err != nil {
			t.Fatalf("app_user_memberships como la app: %v", err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("app_user_memberships como la app: %v", err)
		}
		// Sorted here, not with ORDER BY: the database collation need not
		// match Go's byte order.
		slices.Sort(out)
		return out
	}

	wantU := []string{a.ID.String() + ":owner", b.ID.String() + ":seller"}
	slices.Sort(wantU)
	if got := rowsOf(u); !slices.Equal(got, wantU) {
		t.Fatalf("app_user_memberships(u) = %v, se esperaba %v", got, wantU)
	}
	if got := rowsOf(v); !slices.Equal(got, []string{a.ID.String() + ":seller"}) {
		t.Fatalf("app_user_memberships(v) = %v, se esperaba solo la membresía de v en A", got)
	}
	if got := rowsOf(uuid.New()); len(got) != 0 {
		t.Fatalf("app_user_memberships(desconocido) = %v, se esperaba vacío", got)
	}
}

// A SECURITY DEFINER function without a fixed search_path can be hijacked by
// objects that shadow the ones it uses. Catches a migration that forgets
// SECURITY DEFINER (the function would then see nothing through RLS) or
// SET search_path.
func TestAppUserMemberships_IsSecurityDefinerWithFixedSearchPath(t *testing.T) {
	e := setup(t)
	var secdef bool
	var config []string
	err := e.db.Owner.QueryRow(t.Context(), `
		select p.prosecdef, coalesce(p.proconfig, '{}')
		from pg_proc p join pg_namespace n on n.oid = p.pronamespace
		where n.nspname = 'public' and p.proname = 'app_user_memberships'`).Scan(&secdef, &config)
	if err != nil {
		t.Fatalf("buscar la función app_user_memberships: %v", err)
	}
	if !secdef {
		t.Fatal("app_user_memberships no es SECURITY DEFINER")
	}
	fixed := slices.ContainsFunc(config, func(c string) bool {
		v, ok := strings.CutPrefix(c, "search_path=")
		return ok && strings.Contains(v, "public")
	})
	if !fixed {
		t.Fatalf("app_user_memberships no fija search_path (proconfig = %v)", config)
	}
}
