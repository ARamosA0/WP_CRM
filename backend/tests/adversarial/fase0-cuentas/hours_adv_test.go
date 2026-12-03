package adversarial_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

func codeOf(err error) string {
	if ae, ok := errors.AsType[*apperr.Error](err); ok && ae != nil {
		return ae.Code
	}
	return ""
}

// Tarea 15: "Horarios con 24:01 o -1". Tarea 10: Clock va de 0 a 1440 y
// Validate devuelve organization.hours_invalid si Open >= Close o
// Close > 1440. Por HTTP, cada hora fuera de rango o mal escrita es 400
// (contrato: Clock con el patrón HH:MM de 00:00 a 24:00) y el horario
// guardado no cambia; los casos que llegan a Validate llevan
// organization.hours_invalid.
func TestAdv_PutHours_RejectsOutOfRangeClocks(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, _ := e.signup(t, signupBody("horario@mail.pe"))
	for _, iv := range [][2]string{
		{"09:00", "24:01"},
		{"-1", "10:00"},
		{"09:00", "-1"},
		{"-01:00", "10:00"},
		{"24:00", "24:00"},
		{"24:00", "24:01"},
		{"23:00", "24:60"},
		{"25:00", "26:00"},
		{"09:00", "99:99"},
		{"9:00", "10:00"},
		{"09:5", "10:00"},
		{"\uff10\uff19:00", "10:00"}, // dígitos de ancho completo
		{"09:00 ", "10:00"},
		{"09h00", "10:00"},
		{"", "10:00"},
		{"10:00", "09:00"},
		{"20:00", "02:00"}, // cruza la medianoche
		{"00:00", "00:00"},
	} {
		body := `{"monday":[{"open":"` + iv[0] + `","close":"` + iv[1] + `"}]}`
		rec := e.do(http.MethodPut, "/api/organization/hours", body, withCookie(raw))
		if c := errCode(rec); rec.Code != http.StatusBadRequest || (c != "organization.hours_invalid" && c != "request.invalid_json") {
			t.Errorf("PUT %s–%s = %d %s, se esperaba 400", iv[0], iv[1], rec.Code, rec.Body)
		}
	}
	for _, iv := range [][2]string{
		{"09:00", "24:01"}, {"24:00", "24:00"}, {"10:00", "09:00"}, {"20:00", "02:00"}, {"00:00", "00:00"},
	} {
		body := `{"monday":[{"open":"` + iv[0] + `","close":"` + iv[1] + `"}]}`
		rec := e.do(http.MethodPut, "/api/organization/hours", body, withCookie(raw))
		expect(t, "PUT "+iv[0]+"–"+iv[1], rec, http.StatusBadRequest, "organization.hours_invalid")
	}
	for _, body := range []string{
		`{"monday":[{"open":540,"close":1200}]}`,
		`{"monday":[{"open":"09:00","close":"20:00","extra":1}]}`,
		`{"monday":{"open":"09:00","close":"20:00"}}`,
		`[]`,
	} {
		rec := e.do(http.MethodPut, "/api/organization/hours", body, withCookie(raw))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("PUT %s = %d %s, se esperaba 400", body, rec.Code, rec.Body)
		}
	}
	for _, c := range []struct{ body, code string }{
		{`{"Monday":[{"open":"09:00","close":"10:00"}]}`, ""},
		{`{"mond\u0430y":[{"open":"09:00","close":"10:00"}]}`, ""},
		{`{"monday":[{"open":"09:00"}]}`, ""},
		{`{"monday":[{"open":"09:00","close":"13:00"},{"open":"12:59","close":"15:00"}]}`, "organization.hours_overlap"},
		{`{"monday":[{"open":"09:00","close":"10:00"},{"open":"09:00","close":"10:00"}]}`, "organization.hours_overlap"},
		{`{"monday":[{"open":"00:00","close":"01:00"},{"open":"02:00","close":"03:00"},{"open":"04:00","close":"05:00"},{"open":"06:00","close":"07:00"}]}`, "organization.hours_too_many"},
	} {
		rec := e.do(http.MethodPut, "/api/organization/hours", c.body, withCookie(raw))
		if c.code == "" { // día desconocido o intervalo incompleto: 400, con cualquier código
			if rec.Code != http.StatusBadRequest {
				t.Errorf("PUT %s = %d %s, se esperaba 400", c.body, rec.Code, rec.Body)
			}
			continue
		}
		expect(t, "PUT "+c.body, rec, http.StatusBadRequest, c.code)
	}
	_, h := e.getOrganization(t, raw)
	for _, d := range []string{"monday", "tuesday", "saturday"} {
		if len(h[d]) != 1 || h[d][0]["open"] != "09:00" || h[d][0]["close"] != "20:00" {
			t.Errorf("%s cambió tras peticiones inválidas: %v", d, h[d])
		}
	}
}

// Review Focus 3 y Tarea 10: un intervalo que termina a las 24:00 se
// acepta, se devuelve como "24:00" y los intervalos contiguos [a,b) y [b,c)
// no se cruzan. Tres intervalos por día es el máximo permitido.
func TestAdv_PutHours_MidnightAndContiguousIntervalsRoundTrip(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, _ := e.signup(t, signupBody("noche@mail.pe"))
	body := `{"friday":[{"open":"18:00","close":"24:00"}],` +
		`"saturday":[{"open":"00:00","close":"02:00"},{"open":"02:00","close":"12:00"},{"open":"12:00","close":"24:00"}]}`
	if rec := e.do(http.MethodPut, "/api/organization/hours", body, withCookie(raw)); rec.Code != http.StatusNoContent {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	_, h := e.getOrganization(t, raw)
	if len(h["friday"]) != 1 || h["friday"][0]["close"] != "24:00" {
		t.Errorf("viernes = %v", h["friday"])
	}
	if len(h["saturday"]) != 3 || h["saturday"][2]["close"] != "24:00" {
		t.Errorf("sábado = %v", h["saturday"])
	}
	for _, d := range []string{"monday", "sunday"} {
		if h[d] == nil || len(h[d]) != 0 {
			t.Errorf("%s debería ser [] (cerrado): %v", d, h[d])
		}
	}
}

// Tarea 11: "un seller recibe organization.owner_only (403)". El rol se lee
// en cada petición, así que degradar al dueño a vendedor corta el permiso
// en su sesión abierta.
func TestAdv_PutHours_AsSellerIsForbiddenEvenWithOpenSession(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, p := e.signup(t, signupBody("vendedor@mail.pe"))
	if _, err := e.db.Owner.Exec(t.Context(), `update memberships set role = 'seller' where user_id = $1`, p.User.ID); err != nil {
		t.Fatal(err)
	}
	rec := e.do(http.MethodPut, "/api/organization/hours", `{}`, withCookie(raw))
	expect(t, "PUT hours como seller", rec, http.StatusForbidden, "organization.owner_only")
	_, h := e.getOrganization(t, raw)
	if len(h["monday"]) != 1 {
		t.Errorf("un seller cambió el horario: %v", h)
	}
}

// Tarea 15: "Horarios con 24:01 o -1", en el dominio. ParseClock y Validate
// rechazan los valores fuera de 0..1440 con organization.hours_invalid.
func TestAdv_Domain_ClockAndValidateBounds(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"24:01", "-1", "-0:01", "24:00\n", "+9:00", "0x:10", "1440", "\u0669\u0669:00"} {
		if _, err := domain.ParseClock(s); codeOf(err) != "organization.hours_invalid" {
			t.Errorf("ParseClock(%q) err = %v", s, err)
		}
	}
	if c, err := domain.ParseClock("24:00"); err != nil || c != 1440 {
		t.Errorf("ParseClock(24:00) = %d, %v", c, err)
	}
	for name, h := range map[string]domain.BusinessHours{
		"open -1":           {time.Monday: {{Open: -1, Close: 60}}},
		"close 1441":        {time.Monday: {{Open: 600, Close: 1441}}},
		"open 1440":         {time.Monday: {{Open: 1440, Close: 1440}}},
		"negativo y vacío":  {time.Monday: {{Open: -60, Close: -1}}},
		"open > close":      {time.Monday: {{Open: 700, Close: 600}}},
		"segundo inválido":  {time.Monday: {{Open: 60, Close: 120}, {Open: 1430, Close: 1441}}},
		"otro día inválido": {time.Monday: {{Open: 60, Close: 120}}, time.Sunday: {{Open: -1, Close: 10}}},
	} {
		if err := h.Validate(); codeOf(err) != "organization.hours_invalid" {
			t.Errorf("%s: Validate = %v", name, err)
		}
	}
}

// Review Focus 3: "Un instante en UTC se evalúa en hora de Lima". Un
// instante del martes en UTC que en Lima todavía es lunes se evalúa como
// lunes; a las 24:00 de Lima ya es martes. En una zona con horario de
// verano (America/New_York) el reloj de pared manda: en el salto de
// primavera la hora 02:xx no existe y en el retroceso de otoño 01:30 ocurre
// dos veces, ambas abiertas.
func TestAdv_Domain_IsOpenAtAcrossMidnightAndDST(t *testing.T) {
	t.Parallel()
	lima, err := time.LoadLocation("America/Lima")
	if err != nil {
		t.Fatal(err)
	}
	h := domain.BusinessHours{time.Monday: {{Open: 18 * 60, Close: 1440}}}
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		at   string
		open bool
	}{
		{"2026-12-01T04:59:59.999Z", true}, // lunes 23:59:59.999 en Lima
		{"2026-12-01T05:00:00Z", false},    // martes 00:00 en Lima
		{"2026-11-30T23:00:00Z", true},     // lunes 18:00 en Lima
		{"2026-11-30T22:59:59Z", false},    // lunes 17:59 en Lima
	} {
		if got := h.IsOpenAt(at(c.at), lima); got != c.open {
			t.Errorf("%s: abierto=%v, se esperaba %v", c.at, got, c.open)
		}
		if got := h.IsOpenAt(at(c.at), nil); got != c.open {
			t.Errorf("%s con zona nil: abierto=%v, se esperaba %v", c.at, got, c.open)
		}
	}

	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	spring := domain.BusinessHours{time.Sunday: {{Open: 60, Close: 180}}} // 01:00–03:00
	for _, c := range []struct {
		at   string
		open bool
	}{
		{"2026-03-08T06:59:00Z", true},  // 01:59 EST
		{"2026-03-08T07:00:00Z", false}, // 03:00 EDT (02:00 no existe)
	} {
		if got := spring.IsOpenAt(at(c.at), ny); got != c.open {
			t.Errorf("primavera %s: abierto=%v, se esperaba %v", c.at, got, c.open)
		}
	}
	fall := domain.BusinessHours{time.Sunday: {{Open: 60, Close: 120}}} // 01:00–02:00
	for _, c := range []struct {
		at   string
		open bool
	}{
		{"2026-11-01T05:30:00Z", true},  // 01:30 EDT
		{"2026-11-01T06:30:00Z", true},  // 01:30 EST (segunda vez)
		{"2026-11-01T07:00:00Z", false}, // 02:00 EST
	} {
		if got := fall.IsOpenAt(at(c.at), ny); got != c.open {
			t.Errorf("otoño %s: abierto=%v, se esperaba %v", c.at, got, c.open)
		}
	}
}
