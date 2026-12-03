package adversarial_test

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// otherChar returns a base64url character different from c that keeps
// the two low bits, so a lenient decoder would still accept it.
func otherChar(c byte) byte {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	i := strings.IndexByte(alphabet, c)
	return alphabet[(i+4)%64]
}

// Tarea 15: "Cookie de sesión de otro usuario manipulada" y Review Focus 5:
// "Una cookie vencida, inventada o cerrada devuelve 401". Se toma la cookie
// real de B y se altera de muchas formas; ninguna variante debe entrar (ni
// como B ni como A) en /api/auth/me ni en /api/organization. La cookie
// intacta de B solo ve el negocio de B.
func TestAdv_TamperedCookieOfOtherUser_Is401(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rawA, pA := e.signup(t, signupBody("a@mail.pe"))
	fB := signupBody("b@mail.pe")
	fB["business_name"] = "Sastrería Beto"
	fB["business_type"] = "sastreria"
	rawB, pB := e.signup(t, fB)

	sum := sha256.Sum256([]byte(rawB))
	stored, _ := base64.RawURLEncoding.DecodeString(rawB)
	last := len(rawB) - 1
	variants := map[string]string{
		"último carácter cambiado":    rawB[:last] + string(otherChar(rawB[last])),
		"bits sobrantes del final":    rawB[:last] + string(rawB[last]^1),
		"primer carácter cambiado":    string(otherChar(rawB[0])) + rawB[1:],
		"truncada":                    rawB[:last],
		"un carácter extra":           rawB + "A",
		"con relleno =":               rawB + "=",
		"en mayúsculas":               strings.ToUpper(rawB),
		"base64 estándar":             base64.RawStdEncoding.EncodeToString(stored) + "x",
		"hash SHA-256 en base64url":   base64.RawURLEncoding.EncodeToString(sum[:]),
		"hash SHA-256 en hex":         hex.EncodeToString(sum[:]),
		"cookie de A con sufijo de B": rawA[:20] + rawB[20:],
		"vacía":                       "",
	}
	for name, v := range variants {
		if v == rawB {
			continue // a variant that happens to equal the token is not an attack
		}
		for _, path := range []string{"/api/auth/me", "/api/organization"} {
			rec := e.do(http.MethodGet, path, "", withCookie(v))
			expect(t, name+" "+path, rec, http.StatusUnauthorized, "auth.required")
		}
	}
	// A cookie header with a forged session first and B's afterwards is not
	// a way to authenticate as anyone else than B or nobody.
	rec := e.do(http.MethodGet, "/api/auth/me", "", withRawCookieHeader(cookieName+"="+variants["truncada"]+"; "+cookieName+"="+rawB))
	if rec.Code == http.StatusOK && decodeProfile(t, rec).User.ID != pB.User.ID {
		t.Errorf("dos cookies: entró como %s", decodeProfile(t, rec).User.ID)
	}

	// Cerrar sesión con una cookie manipulada no cierra la sesión de B.
	for name, v := range variants {
		if v == rawB {
			continue
		}
		expect(t, "logout con "+name, e.do(http.MethodPost, "/api/auth/logout", "", withCookie(v)),
			http.StatusUnauthorized, "auth.required")
	}

	recB := e.do(http.MethodGet, "/api/auth/me", "", withCookie(rawB))
	if recB.Code != http.StatusOK {
		t.Fatalf("cookie intacta de B = %d", recB.Code)
	}
	if got := decodeProfile(t, recB); got.User.ID != pB.User.ID || got.Organization.ID != pB.Organization.ID || got.Organization.ID == pA.Organization.ID {
		t.Errorf("B ve %+v", got)
	}
	org, _ := e.getOrganization(t, rawB)
	if org["id"] != pB.Organization.ID || org["name"] != "Sastrería Beto" {
		t.Errorf("GET /api/organization con la cookie de B = %v", org)
	}
}

// Review Focus 5 y Tarea 12: "Sesión vencida o desconocida: auth.required".
// Un segundo antes del TTL la sesión sirve; un segundo después, no, también
// para cambiar el horario.
func TestAdv_SessionExpiryBoundary(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, _ := e.signup(t, signupBody("ttl@mail.pe"))
	e.clock.Advance(sessionTTL - time.Second)
	if rec := e.do(http.MethodGet, "/api/auth/me", "", withCookie(raw)); rec.Code != http.StatusOK {
		t.Fatalf("1 s antes del vencimiento = %d", rec.Code)
	}
	e.clock.Advance(2 * time.Second)
	expect(t, "me 1 s después del vencimiento", e.do(http.MethodGet, "/api/auth/me", "", withCookie(raw)),
		http.StatusUnauthorized, "auth.required")
	expect(t, "PUT hours con sesión vencida",
		e.do(http.MethodPut, "/api/organization/hours", `{}`, withCookie(raw)),
		http.StatusUnauthorized, "auth.required")
	_, h := e.getOrganizationOwner(t)
	if len(h["monday"]) != 1 {
		t.Errorf("una sesión vencida cambió el horario: %v", h)
	}
}

// Review Focus 5: una sesión cerrada devuelve 401, también para cerrarla
// otra vez y para escribir.
func TestAdv_LoggedOutSession_Is401Everywhere(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, _ := e.signup(t, signupBody("salir@mail.pe"))
	rec := e.do(http.MethodPost, "/api/auth/logout", "", withCookie(raw))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout = %d %s", rec.Code, rec.Body)
	}
	expect(t, "me tras logout", e.do(http.MethodGet, "/api/auth/me", "", withCookie(raw)), http.StatusUnauthorized, "auth.required")
	expect(t, "org tras logout", e.do(http.MethodGet, "/api/organization", "", withCookie(raw)), http.StatusUnauthorized, "auth.required")
	expect(t, "logout repetido", e.do(http.MethodPost, "/api/auth/logout", "", withCookie(raw)), http.StatusUnauthorized, "auth.required")
	expect(t, "PUT hours tras logout", e.do(http.MethodPut, "/api/organization/hours", `{}`, withCookie(raw)),
		http.StatusUnauthorized, "auth.required")
	if n := e.count(t, `select count(*) from sessions`); n != 0 {
		t.Errorf("quedan %d sesiones", n)
	}
}

// Tarea 12: "Al usarlo [el token de recuperación] se cierran todas las
// sesiones del usuario": las de todos sus dispositivos, no solo una.
func TestAdv_PasswordResetClosesEverySession(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw1, _ := e.signup(t, signupBody("multi@mail.pe"))
	rec := e.login(t, "multi@mail.pe", goodPass)
	raw2 := sessionCookie(t, rec)
	rec = e.login(t, "MULTI@mail.pe", goodPass)
	raw3 := sessionCookie(t, rec)
	if rec := e.do(http.MethodPost, "/api/auth/password-reset/request", `{"email":"multi@mail.pe"}`); rec.Code != http.StatusAccepted {
		t.Fatalf("reset = %d", rec.Code)
	}
	tok := resetToken(t, e, "multi@mail.pe")
	if rec := e.do(http.MethodPost, "/api/auth/password-reset/confirm",
		confirmJSON(tok, "otra-clave-9")); rec.Code != http.StatusNoContent {
		t.Fatalf("confirm = %d %s", rec.Code, rec.Body)
	}
	for i, raw := range []string{raw1, raw2, raw3} {
		expect(t, "sesión "+string(rune('1'+i))+" tras el cambio", e.do(http.MethodGet, "/api/auth/me", "", withCookie(raw)),
			http.StatusUnauthorized, "auth.required")
	}
}

// Tarea 12: el token de recuperación vale 1 h. A los 59 min sirve; pasada
// la hora es auth.reset_invalid y la contraseña no cambia.
func TestAdv_ResetTokenExpiresAfterOneHour(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.signup(t, signupBody("hora@mail.pe"))
	e.signup(t, signupBody("hora2@mail.pe"))
	for _, email := range []string{"hora@mail.pe", "hora2@mail.pe"} {
		if rec := e.do(http.MethodPost, "/api/auth/password-reset/request", toJSON(t, map[string]string{"email": email})); rec.Code != http.StatusAccepted {
			t.Fatalf("reset = %d", rec.Code)
		}
	}
	sent := e.mailer.all()
	if len(sent) != 2 {
		t.Fatalf("%d correos", len(sent))
	}
	tok1, tok2 := tokenFromMail(t, sent[0]), tokenFromMail(t, sent[1])
	e.clock.Advance(59 * time.Minute)
	if rec := e.do(http.MethodPost, "/api/auth/password-reset/confirm",
		confirmJSON(tok1, "clave-a-tiempo")); rec.Code != http.StatusNoContent {
		t.Errorf("a los 59 min = %d %s", rec.Code, rec.Body)
	}
	e.clock.Advance(time.Minute + time.Second)
	expect(t, "pasada 1 h", e.do(http.MethodPost, "/api/auth/password-reset/confirm",
		confirmJSON(tok2, "clave-tarde-1")), http.StatusBadRequest, "auth.reset_invalid")
	if rec := e.login(t, sent[1].to, goodPass); rec.Code != http.StatusOK {
		t.Errorf("la clave original de %s ya no sirve: %d", sent[1].to, rec.Code)
	}
}

// §7.7: "Autorización en la api, además de RLS". Una sesión cuya fila
// apunta a otro negocio (por un error o una manipulación de la tabla global
// sessions) no da acceso a ese negocio, porque el usuario no es miembro.
// Y quitar la membresía corta la sesión abierta.
func TestAdv_SessionRowPointingToForeignBusiness_Is401(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rawA, _ := e.signup(t, signupBody("a@mail.pe"))
	_, pB := e.signup(t, signupBody("b@mail.pe"))
	sum := sha256.Sum256([]byte(rawA))
	if _, err := e.db.Owner.Exec(t.Context(), `update sessions set organization_id = $1 where token_hash = $2`,
		pB.Organization.ID, sum[:]); err != nil {
		t.Fatal(err)
	}
	expect(t, "me con la sesión desviada", e.do(http.MethodGet, "/api/auth/me", "", withCookie(rawA)), http.StatusUnauthorized, "auth.required")
	expect(t, "org con la sesión desviada", e.do(http.MethodGet, "/api/organization", "", withCookie(rawA)), http.StatusUnauthorized, "auth.required")
	expect(t, "PUT hours con la sesión desviada", e.do(http.MethodPut, "/api/organization/hours", `{}`, withCookie(rawA)),
		http.StatusUnauthorized, "auth.required")

	raw2, p2 := e.signup(t, signupBody("c@mail.pe"))
	if _, err := e.db.Owner.Exec(t.Context(), `delete from memberships where user_id = $1`, p2.User.ID); err != nil {
		t.Fatal(err)
	}
	expect(t, "me sin membresía", e.do(http.MethodGet, "/api/auth/me", "", withCookie(raw2)), http.StatusUnauthorized, "auth.required")
}

// getOrganizationOwner reads the hours of the only business as the owner
// role, without a session.
func (e *env) getOrganizationOwner(t *testing.T) (string, hoursJSON) {
	t.Helper()
	var id, hours string
	if err := e.db.Owner.QueryRow(t.Context(), `select id::text, hours::text from organizations`).Scan(&id, &hours); err != nil {
		t.Fatal(err)
	}
	var h map[string][]map[string]int
	if err := json.Unmarshal([]byte(hours), &h); err != nil {
		t.Fatal(err)
	}
	out := hoursJSON{}
	for d, ivs := range h {
		for range ivs {
			out[d] = append(out[d], map[string]string{})
		}
	}
	return id, out
}

// Restricciones globales del plan: "Cookie de sesión wacrm_session:
// HttpOnly, SameSite=Lax, Secure configurable (por defecto true), Path /,
// duración SESSION_TTL". También en el login (no solo en el registro), y el
// logout la borra con los mismos atributos (contrato: Max-Age=0).
func TestAdv_LoginAndLogoutCookieAttributes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.signup(t, signupBody("cookie@mail.pe"))
	rec := e.login(t, "  COOKIE@mail.pe ", goodPass)
	if rec.Code != http.StatusOK {
		t.Fatalf("login = %d %s", rec.Code, rec.Body)
	}
	var c *http.Cookie
	for _, k := range rec.Result().Cookies() {
		if k.Name == cookieName {
			c = k
		}
	}
	if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" ||
		c.MaxAge != int(sessionTTL.Seconds()) {
		t.Fatalf("cookie del login = %+v (Set-Cookie %q)", c, rec.Header().Values("Set-Cookie"))
	}
	out := e.do(http.MethodPost, "/api/auth/logout", "", withCookie(c.Value))
	if out.Code != http.StatusNoContent {
		t.Fatalf("logout = %d", out.Code)
	}
	set := strings.Join(out.Header().Values("Set-Cookie"), "\n")
	for _, part := range []string{cookieName + "=;", "Path=/", "Max-Age=0", "HttpOnly", "SameSite=Lax", "Secure"} {
		if !strings.Contains(set, part) {
			t.Errorf("Set-Cookie del logout %q no tiene %q", set, part)
		}
	}
}
