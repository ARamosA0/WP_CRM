package adversarial_test

import (
	"net/http"
	"strings"
	"testing"
)

// Tarea 15: "Cuerpo de 2 MiB". DecodeJSON acepta hasta 1 MiB (Tarea 5) y
// el contrato OpenAPI lista request.too_large entre los 400. Un cuerpo de
// 2 MiB en cada ruta que lee JSON es 400 request.too_large y no crea nada,
// tanto si el exceso está dentro de un campo como si es relleno después de
// un JSON válido.
func TestAdv_TwoMiBBody_IsTooLarge(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, _ := e.signup(t, signupBody("grande@mail.pe"))
	const twoMiB = 2 << 20
	big := strings.Repeat("a", twoMiB)
	for _, c := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/auth/signup", `{"business_name":"` + big + `","business_type":"bodega","owner_name":"X","email":"x@mail.pe","password":"` + goodPass + `"}`},
		{http.MethodPost, "/api/auth/signup", toJSON(t, signupBody("relleno@mail.pe")) + strings.Repeat(" ", twoMiB)},
		{http.MethodPost, "/api/auth/login", `{"email":"grande@mail.pe","password":"` + big + `"}`},
		{http.MethodPost, "/api/auth/login", `{"email":"grande@mail.pe","password":"` + goodPass + `"}` + strings.Repeat("\n", twoMiB)},
		{http.MethodPost, "/api/auth/password-reset/request", `{"email":"` + big + `@mail.pe"}`},
		{http.MethodPost, "/api/auth/password-reset/confirm", `{"token":"` + big + `","password":"otra-clave-1"}`},
		{http.MethodPut, "/api/organization/hours", `{"monday":[` + strings.Repeat(`{"open":"09:00","close":"10:00"},`, twoMiB/32) + `{"open":"11:00","close":"12:00"}]}`},
		{http.MethodPut, "/api/organization/hours", `{}` + strings.Repeat("\t", twoMiB)},
	} {
		if len(c.body) < twoMiB {
			t.Fatalf("cuerpo de %d bytes", len(c.body))
		}
		rec := e.do(c.method, c.path, c.body, withCookie(raw))
		expect(t, c.method+" "+c.path+" con 2 MiB", rec, http.StatusBadRequest, "request.too_large")
	}
	expectTotals(t, e, 1)
	if n := e.count(t, `select count(*) from sessions`); n != 1 {
		t.Errorf("un cuerpo de 2 MiB abrió una sesión: %d sesiones", n)
	}
	if len(e.mailer.all()) != 0 {
		t.Errorf("un cuerpo de 2 MiB envió un correo")
	}
	_, h := e.getOrganization(t, raw)
	if len(h["monday"]) != 1 || h["monday"][0]["open"] != "09:00" {
		t.Errorf("un cuerpo de 2 MiB cambió el horario: %v", h["monday"])
	}
}

// Tarea 10 y Tarea 12: un registro inválido (giro, zona, nombre del
// negocio, nombre del dueño o correo) es 400 con su código y, como todo va
// en una transacción, no deja usuario, negocio, membresía, sesión ni
// evento. Después, el mismo correo se puede registrar bien.
func TestAdv_SignupInvalidFields_AreClientErrorsWithoutOrphans(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	with := func(k, v string) map[string]string {
		f := signupBody("huerfano@mail.pe")
		f[k] = v
		return f
	}
	for _, c := range []struct {
		fields map[string]string
		code   string
	}{
		{with("business_type", "Zapateria"), "organization.business_type_invalid"},
		{with("business_type", "zapatería"), "organization.business_type_invalid"},
		{with("business_type", " bodega "), "organization.business_type_invalid"},
		{with("business_type", ""), "organization.business_type_invalid"},
		{with("business_type", "bodega\u200b"), "organization.business_type_invalid"},
		{with("timezone", "Local"), "organization.timezone_invalid"},
		{with("timezone", "Marte/Olympus"), "organization.timezone_invalid"},
		{with("timezone", "../../../../etc/passwd"), "organization.timezone_invalid"},
		{with("timezone", "/usr/share/zoneinfo/America/Lima"), "organization.timezone_invalid"},
		{with("timezone", "America/Lima "), "organization.timezone_invalid"},
		{with("timezone", "america/lima"), "organization.timezone_invalid"},
		{with("business_name", "Z"), "organization.name_invalid"},
		{with("business_name", "  Z \u3000"), "organization.name_invalid"},
		{with("business_name", strings.Repeat("\U0001F3EA", 81)), "organization.name_invalid"},
		{with("business_name", strings.Repeat("ñ", 81)), "organization.name_invalid"},
		{with("owner_name", "   "), "user.name_invalid"},
		{with("owner_name", ""), "user.name_invalid"},
		{with("owner_name", strings.Repeat("\U0001F600", 81)), "user.name_invalid"},
		{with("email", "huerfano@mail"), "user.email_invalid"},
		{with("password", "1234567"), "auth.password_too_short"},
		{with("password", strings.Repeat("ñ", 129)), "auth.password_too_long"},
	} {
		rec := e.do(http.MethodPost, "/api/auth/signup", toJSON(t, c.fields))
		expect(t, "signup "+c.code, rec, http.StatusBadRequest, c.code)
	}
	for _, body := range []string{
		`{"business_name":"Bodega","business_type":"bodega","owner_name":"Ana","email":"huerfano@mail.pe","password":"` + goodPass + `","role":"owner"}`,
		`{"business_name":"Bodega","business_type":"bodega","owner_name":"Ana","email":"huerfano@mail.pe","password":"` + goodPass + `","role":"admin"}`,
		`{"business_name":"Bodega","business_type":"bodega","owner_name":"Ana","email":"huerfano@mail.pe","password":"` + goodPass + `"} {}`,
		`{"business_name":["Bodega"],"business_type":"bodega","owner_name":"Ana","email":"huerfano@mail.pe","password":"` + goodPass + `"}`,
		`null`,
		``,
	} {
		rec := e.do(http.MethodPost, "/api/auth/signup", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("signup %s = %d %s, se esperaba 400", body, rec.Code, rec.Body)
		}
	}
	expectTotals(t, e, 0)
	if n := e.count(t, `select count(*) from sessions`); n != 0 {
		t.Errorf("quedaron %d sesiones", n)
	}
	e.signup(t, signupBody("huerfano@mail.pe"))
	expectTotals(t, e, 1)
}

// Emojis y Unicode en los nombres (Tarea 10: 2 a 80 runas; Tarea 12: el
// nombre del dueño de 1 a 80): 80 emojis se aceptan, se recortan los
// espacios Unicode de los extremos y se devuelven intactos. La zona
// horaria elegida se guarda tal cual.
func TestAdv_SignupEmojiNamesAndTimezoneRoundTrip(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := signupBody("emoji-nombre@mail.pe")
	f["business_name"] = "\u3000" + strings.Repeat("\U0001F3EA", 80) + "\u00a0"
	f["owner_name"] = " " + strings.Repeat("\U0001F469\U0001F3FD", 40) + "\t"
	f["timezone"] = "Asia/Kathmandu"
	raw, p := e.signup(t, f)
	if p.Organization.Name != strings.Repeat("\U0001F3EA", 80) {
		t.Errorf("nombre del negocio = %q", p.Organization.Name)
	}
	if p.User.Name != strings.Repeat("\U0001F469\U0001F3FD", 40) {
		t.Errorf("nombre del dueño = %q", p.User.Name)
	}
	org, _ := e.getOrganization(t, raw)
	if org["timezone"] != "Asia/Kathmandu" || org["name"] != p.Organization.Name {
		t.Errorf("GET /api/organization = %v", org)
	}
	var payload string
	if err := e.db.Owner.QueryRow(t.Context(),
		`select payload->>'name' from outbox_events where type = 'organizacion.creada'`).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if payload != p.Organization.Name {
		t.Errorf("el evento organizacion.creada lleva el nombre %q", payload)
	}
}
