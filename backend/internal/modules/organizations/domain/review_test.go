package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/domain"
)

// isOpenAtNilLocation calls h.IsOpenAt(at, nil) and turns a panic into a test
// failure that names the instant.
func isOpenAtNilLocation(t *testing.T, h domain.BusinessHours, at time.Time) (open bool) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("IsOpenAt(%s, nil) entró en pánico: %v; una zona nil debe significar America/Lima", at.Format(time.RFC3339), r)
		}
	}()
	return h.IsOpenAt(at, nil)
}

// A nil location is the product's default zone, America/Lima. The instants
// marked "difiere" read differently in UTC, so treating nil as UTC fails.
// time.Local is moved away from Lima during the test (this machine runs in
// Lima), so treating nil as time.Local fails too.
func TestIsOpenAt_NilLocationMeansLima(t *testing.T) {
	saved := time.Local
	time.Local = location(t, "Asia/Tokyo")
	t.Cleanup(func() { time.Local = saved })

	h, loc := domain.DefaultHours(), lima(t)
	cases := []struct {
		at   string
		open bool
	}{
		{"2026-11-30T08:59:00-05:00", false}, // lunes 08:59 en Lima (difiere: en UTC son las 13:59, abierto)
		{"2026-11-30T09:00:00-05:00", true},  // lunes 09:00 en Lima
		{"2026-11-30T20:00:00-05:00", false}, // lunes 20:00 en Lima
		{"2026-12-02T00:30:00Z", true},       // martes 19:30 en Lima (difiere: en UTC es miércoles 00:30, cerrado)
		{"2026-12-01T13:59:00Z", false},      // martes 08:59 en Lima (difiere: en UTC son las 13:59, abierto)
		{"2026-12-06T00:30:00Z", true},       // sábado 19:30 en Lima (difiere: en UTC ya es domingo, cerrado)
		{"2026-12-06T12:00:00-05:00", false}, // domingo 12:00 en Lima
	}
	differs := 0
	for _, c := range cases {
		at := instant(t, c.at)
		if h.IsOpenAt(at, time.UTC) != c.open {
			differs++
		}
		withLima := h.IsOpenAt(at, loc)
		withNil := isOpenAtNilLocation(t, h, at)
		if withNil != withLima || withNil != c.open {
			t.Errorf("%s: IsOpenAt(nil)=%v, IsOpenAt(America/Lima)=%v; se esperaba %v en ambos", c.at, withNil, withLima, c.open)
		}
	}
	if differs == 0 {
		t.Fatal("prueba mal escrita: ningún instante se lee distinto en UTC y en Lima")
	}
}

// "Local" loads (it is time.Local) but depends on the server's timezone, so
// it is not a valid business timezone. "UTC" is a real zone and stays valid.
func TestNewOrganization_RejectsLocalTimezone(t *testing.T) {
	o, err := domain.NewOrganization(uuid.New(), "Bodega Rosita", "bodega", "Local", time.Now())
	if err == nil {
		t.Fatalf("tz \"Local\" aceptada (depende de la zona del servidor): %+v", o)
	}
	assertInvalid(t, err, "organization.timezone_invalid")

	o, err = domain.NewOrganization(uuid.New(), "Bodega Rosita", "bodega", "UTC", time.Now())
	if err != nil {
		t.Fatalf("tz \"UTC\" rechazada: %v", err)
	}
	if o.Timezone != "UTC" {
		t.Fatalf("Timezone = %q, se esperaba %q", o.Timezone, "UTC")
	}
}
