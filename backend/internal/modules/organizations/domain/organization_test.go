package domain_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/domain"
)

// Compile-level check of the Membership shape that Task 11 persists.
var _ = domain.Membership{
	OrganizationID: uuid.Nil,
	UserID:         uuid.Nil,
	Role:           domain.RoleSeller,
	Available:      true,
	InRotation:     false,
}

// newBodega calls NewOrganization with a valid type and the default timezone,
// so only the name decides the result.
func newBodega(name string) (domain.Organization, error) {
	return domain.NewOrganization(uuid.New(), name, "bodega", "", time.Now())
}

// ------------------------------------------------------- ParseBusinessType

func TestParseBusinessType_AcceptsTheFiveTypes(t *testing.T) {
	for _, s := range []string{"zapateria", "sastreria", "bodega", "tienda", "otro"} {
		got, err := domain.ParseBusinessType(s)
		if err != nil || got != domain.BusinessType(s) {
			t.Errorf("ParseBusinessType(%q) = %q, %v", s, got, err)
		}
	}
}

// The value must match exactly: no case folding, trimming or accents.
func TestParseBusinessType_RejectsAnythingElse(t *testing.T) {
	for _, s := range []string{"", "ferreteria", "Zapateria", "BODEGA", "zapatería", " bodega", "tienda "} {
		t.Run(strconv.Quote(s), func(t *testing.T) {
			got, err := domain.ParseBusinessType(s)
			if err == nil {
				t.Fatalf("ParseBusinessType(%q) = %q, se esperaba un error", s, got)
			}
			assertInvalid(t, err, "organization.business_type_invalid")
		})
	}
}

// --------------------------------------------------------- NewOrganization

func TestNewOrganization_TrimsNameAndDefaultsTimezone(t *testing.T) {
	o, err := domain.NewOrganization(uuid.New(), "  Zapatería Lupita  ", domain.BusinessType("zapateria"), "", time.Now())
	if err != nil || o.Name != "Zapatería Lupita" || o.Timezone != "America/Lima" {
		t.Fatalf("%+v %v", o, err)
	}
	if _, err := domain.NewOrganization(uuid.New(), "Z", "zapateria", "", time.Now()); err == nil {
		t.Fatal("nombre de 1 letra aceptado")
	}
	if _, err := domain.NewOrganization(uuid.New(), "Bodega", "bodega", "Marte/Olympus", time.Now()); err == nil {
		t.Fatal("tz inválida aceptada")
	}
}

// Names with multi-byte runes catch counting bytes instead of runes; names
// with surrounding spaces catch counting before trimming.
func TestNewOrganization_AcceptsNamesOf2To80Runes(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"2 letras", "Lu", "Lu"},
		{"80 eñes (160 bytes)", strings.Repeat("ñ", 80), strings.Repeat("ñ", 80)},
		{"80 emojis (320 bytes)", strings.Repeat("👟", 80), strings.Repeat("👟", 80)},
		{"80 letras con espacios alrededor", "  " + strings.Repeat("a", 80) + "  ", strings.Repeat("a", 80)},
		{"tabulador y salto de línea alrededor", "\tBodega Rosita\n", "Bodega Rosita"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o, err := newBodega(c.in)
			if err != nil {
				t.Fatalf("NewOrganization(%q) = %v", c.in, err)
			}
			if o.Name != c.want {
				t.Fatalf("Name = %q, se esperaba %q", o.Name, c.want)
			}
		})
	}
}

func TestNewOrganization_RejectsNamesOutside2To80Runes(t *testing.T) {
	cases := []struct {
		name, in string
	}{
		{"vacío", ""},
		{"solo espacios", "   "},
		{"solo tabuladores y saltos de línea", "\t\n \t"},
		{"1 eñe (2 bytes)", "ñ"},
		{"1 emoji (4 bytes)", "👟"},
		{"1 letra con espacios alrededor", "  Z  "},
		{"81 letras", strings.Repeat("a", 81)},
		{"81 eñes", strings.Repeat("ñ", 81)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o, err := newBodega(c.in)
			if err == nil {
				t.Fatalf("NewOrganization(%q) aceptado: %+v", c.in, o)
			}
			assertInvalid(t, err, "organization.name_invalid")
		})
	}
}

// Catches overwriting an explicit timezone with the default.
func TestNewOrganization_KeepsAValidTimezone(t *testing.T) {
	o, err := domain.NewOrganization(uuid.New(), "Sastrería Don Lucho", "sastreria", "America/Bogota", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if o.Timezone != "America/Bogota" {
		t.Fatalf("Timezone = %q, se esperaba %q", o.Timezone, "America/Bogota")
	}
}

func TestNewOrganization_RejectsUnknownTimezone(t *testing.T) {
	o, err := domain.NewOrganization(uuid.New(), "Bodega Rosita", "bodega", "Marte/Olympus", time.Now())
	if err == nil {
		t.Fatalf("tz inválida aceptada: %+v", o)
	}
	assertInvalid(t, err, "organization.timezone_invalid")
}

// A BusinessType converted from any string skips ParseBusinessType, so
// NewOrganization must check it too.
func TestNewOrganization_RejectsUnknownBusinessType(t *testing.T) {
	for _, bt := range []domain.BusinessType{"", "ferreteria", "Bodega"} {
		t.Run(strconv.Quote(string(bt)), func(t *testing.T) {
			o, err := domain.NewOrganization(uuid.New(), "Bodega Rosita", bt, "", time.Now())
			if err == nil {
				t.Fatalf("tipo %q aceptado: %+v", bt, o)
			}
			assertInvalid(t, err, "organization.business_type_invalid")
		})
	}
}

func TestNewOrganization_AcceptsEveryBusinessType(t *testing.T) {
	for _, bt := range []domain.BusinessType{"zapateria", "sastreria", "bodega", "tienda", "otro"} {
		o, err := domain.NewOrganization(uuid.New(), "Mi Negocio", bt, "", time.Now())
		if err != nil || o.BusinessType != bt {
			t.Errorf("tipo %q: BusinessType = %q, err = %v", bt, o.BusinessType, err)
		}
	}
}

func TestNewOrganization_KeepsIDAndCreatedAt(t *testing.T) {
	id := uuid.New()
	now := time.Date(2026, 11, 30, 10, 15, 0, 0, lima(t))
	o, err := domain.NewOrganization(id, "Tienda Doña Rosa", "tienda", "", now)
	if err != nil {
		t.Fatal(err)
	}
	if o.ID != id {
		t.Errorf("ID = %v, se esperaba %v", o.ID, id)
	}
	if !o.CreatedAt.Equal(now) {
		t.Errorf("CreatedAt = %v, se esperaba %v", o.CreatedAt, now)
	}
}

func TestNewOrganization_StartsWithDefaultHours(t *testing.T) {
	o, err := newBodega("Bodega Rosita")
	if err != nil {
		t.Fatal(err)
	}
	for d := time.Monday; d <= time.Saturday; d++ {
		if !slices.Equal(o.Hours[d], nineToEight) {
			t.Errorf("%v = %v, se esperaba %v", d, o.Hours[d], nineToEight)
		}
	}
	if len(o.Hours[time.Sunday]) != 0 {
		t.Errorf("domingo = %v, se esperaba cerrado", o.Hours[time.Sunday])
	}
}

// Catches sharing one hours value between organizations: editing one
// business's Monday would change every other business's.
func TestNewOrganization_HoursAreNotSharedBetweenOrganizations(t *testing.T) {
	a, err := newBodega("Bodega Rosita")
	if err != nil || len(a.Hours[time.Monday]) != 1 {
		t.Fatalf("%+v %v", a, err)
	}
	a.Hours[time.Monday][0].Close = 780
	a.Hours[time.Sunday] = []domain.Interval{{Open: 0, Close: 1440}}

	b, err := newBodega("Bodega Pepe")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(b.Hours[time.Monday], nineToEight) || len(b.Hours[time.Sunday]) != 0 {
		t.Fatalf("horario de otro negocio cambiado: %v", b.Hours)
	}
}

// ------------------------------------------------------------------- Roles

// The values are stored in memberships.role and compared as text in the
// session (authctx.Principal.Role): renaming them breaks existing rows.
func TestRole_ValuesAreTheStoredOnes(t *testing.T) {
	if domain.RoleOwner != "owner" || domain.RoleSeller != "seller" {
		t.Fatalf("roles = %q, %q; se esperaba \"owner\", \"seller\"", domain.RoleOwner, domain.RoleSeller)
	}
}
