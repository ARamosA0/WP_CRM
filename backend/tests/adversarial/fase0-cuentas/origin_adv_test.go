package adversarial_test

import (
	"net/http"
	"testing"
)

// mutating are the routes that change data, with a well-formed body.
func mutating(t *testing.T) []struct{ method, path, body string } {
	t.Helper()
	return []struct{ method, path, body string }{
		{http.MethodPost, "/api/auth/signup", toJSON(t, signupBody("csrf@mail.pe"))},
		{http.MethodPost, "/api/auth/login", `{"email":"dueno@mail.pe","password":"` + goodPass + `"}`},
		{http.MethodPost, "/api/auth/logout", ``},
		{http.MethodPost, "/api/auth/password-reset/request", `{"email":"dueno@mail.pe"}`},
		{http.MethodPost, "/api/auth/password-reset/confirm", `{"token":"x","password":"otra-clave-1"}`},
		{http.MethodPut, "/api/organization/hours", `{}`},
	}
}

// Tarea 15: "Origin con mayúsculas o una barra final" y Review Focus 5:
// "Una petición que modifica datos con un Origin ajeno devuelve 403
// auth.bad_origin". Tarea 13: RequireSameOrigin "exige que Origin sea igual
// a publicOrigin". Ninguna variante debe pasar, ni siquiera con una sesión
// válida, y nada debe cambiar.
func TestAdv_OriginVariants_AreForbidden(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, _ := e.signup(t, signupBody("dueno@mail.pe"))
	variants := map[string][]string{
		"mayúsculas":                {"HTTPS://APP.EXAMPLE.PE"},
		"host en mayúsculas":        {"https://APP.example.pe"},
		"barra final":               {"https://app.example.pe/"},
		"con ruta":                  {"https://app.example.pe/api"},
		"puerto por defecto":        {"https://app.example.pe:443"},
		"http en vez de https":      {"http://app.example.pe"},
		"subdominio atacante":       {"https://app.example.pe.evil.example"},
		"prefijo":                   {"https://evil-app.example.pe"},
		"null":                      {"null"},
		"vacío":                     {""},
		"espacio delante":           {" https://app.example.pe"},
		"espacio detrás":            {"https://app.example.pe "},
		"dos Origin, ajeno primero": {"https://evil.example", appOrigin},
		"lista en un Origin":        {appOrigin + ", https://evil.example"},
		"sin Origin":                {},
	}
	for name, origins := range variants {
		for _, r := range mutating(t) {
			rec := e.do(r.method, r.path, r.body, withCookie(raw), withOrigins(origins...))
			expect(t, name+" "+r.method+" "+r.path, rec, http.StatusForbidden, "auth.bad_origin")
		}
	}
	if n := e.count(t, `select count(*) from users`); n != 1 {
		t.Errorf("se crearon usuarios con un Origin ajeno: %d", n)
	}
	if len(e.mailer.all()) != 0 {
		t.Errorf("se enviaron correos con un Origin ajeno")
	}
	if rec := e.do(http.MethodGet, "/api/auth/me", "", withCookie(raw)); rec.Code != http.StatusOK {
		t.Errorf("la sesión se cerró con un logout de Origin ajeno: %d", rec.Code)
	}
	_, h := e.getOrganization(t, raw)
	if len(h["monday"]) != 1 {
		t.Errorf("el horario cambió con un Origin ajeno: %v", h)
	}
}

// El control de Origin no se puede esquivar con variantes de la ruta que el
// enrutador interno igual resuelva a una ruta que modifica datos. Con un
// Origin ajeno, ninguna debe registrar a nadie.
func TestAdv_OriginCheck_CannotBeBypassedWithPathVariants(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	body := toJSON(t, signupBody("ruta@mail.pe"))
	for _, path := range []string{
		"/%61pi/auth/signup",
		"/api/auth/%73ignup",
		"/api%2Fauth/signup",
		"/api/auth/signup/",
		"/API/auth/signup",
		"//api/auth/signup",
		"/api/./auth/signup",
		"/x/../api/auth/signup",
		"/api/auth/signup?x=1",
		"/api/auth/signup#frag",
	} {
		rec := e.do(http.MethodPost, path, body, withOrigins("https://evil.example"))
		if rec.Code >= 200 && rec.Code < 300 {
			t.Errorf("POST %s con Origin ajeno = %d", path, rec.Code)
		}
	}
	// Métodos en minúsculas o inventados no llegan a una ruta que escribe.
	for _, m := range []string{"post", "Post", "PoSt", "PATCH", "PROPFIND"} {
		rec := e.do(m, "/api/auth/signup", body, withOrigins("https://evil.example"))
		if rec.Code >= 200 && rec.Code < 300 {
			t.Errorf("%s /api/auth/signup con Origin ajeno = %d", m, rec.Code)
		}
	}
	if n := e.count(t, `select count(*) from users`); n != 0 {
		t.Errorf("se registraron %d usuarios esquivando el Origin", n)
	}
}

// Tarea 13: con el Origin correcto, un cuerpo que no es JSON (lo que puede
// mandar un formulario HTML) es 415 request.unsupported_media_type.
func TestAdv_SimpleRequestContentTypes_Are415(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	body := toJSON(t, signupBody("form@mail.pe"))
	for _, ct := range []string{"text/plain", "text/plain; charset=utf-8", "application/x-www-form-urlencoded",
		"multipart/form-data; boundary=x", "", "json"} {
		rec := e.do(http.MethodPost, "/api/auth/signup", body, withContentType(ct))
		expect(t, "Content-Type "+ct, rec, http.StatusUnsupportedMediaType, "request.unsupported_media_type")
	}
	if n := e.count(t, `select count(*) from users`); n != 0 {
		t.Errorf("se registraron %d usuarios sin JSON", n)
	}
}
