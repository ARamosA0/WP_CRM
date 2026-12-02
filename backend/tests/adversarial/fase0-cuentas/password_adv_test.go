package adversarial_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// Tarea 15: "Contraseñas de 128 emojis". Tarea 12: ValidatePassword cuenta
// runas: 128 emojis (512 bytes) es el máximo permitido y 129 es
// auth.password_too_long. La contraseña debe funcionar entera al ingresar:
// sin el último emoji ya no es la misma.
func TestAdv_Password128Emojis_SignupLoginAndLimit(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	emojis128 := strings.Repeat("\U0001F600", 128)
	f := signupBody("emoji@mail.pe")
	f["password"] = emojis128
	_, p := e.signup(t, f)

	rec := e.login(t, "emoji@mail.pe", emojis128)
	if rec.Code != http.StatusOK || decodeProfile(t, rec).User.ID != p.User.ID {
		t.Fatalf("login con 128 emojis = %d %s", rec.Code, rec.Body)
	}
	expect(t, "login con 127 emojis", e.login(t, "emoji@mail.pe", strings.Repeat("\U0001F600", 127)),
		http.StatusUnauthorized, "auth.invalid_credentials")
	// Mismo número de bytes (512) pero otro emoji al final.
	expect(t, "login con otro emoji al final",
		e.login(t, "emoji@mail.pe", strings.Repeat("\U0001F600", 127)+"\U0001F601"),
		http.StatusUnauthorized, "auth.invalid_credentials")

	f2 := signupBody("emoji2@mail.pe")
	f2["password"] = strings.Repeat("\U0001F600", 129)
	expect(t, "signup con 129 emojis", e.do(http.MethodPost, "/api/auth/signup", toJSON(t, f2)),
		http.StatusBadRequest, "auth.password_too_long")

	// Emojis compuestos: 64 banderas son 128 runas (válida); una familia
	// con ZWJ son 7 runas, así que 7 caracteres visibles no llegan a 8.
	f3 := signupBody("banderas@mail.pe")
	f3["password"] = strings.Repeat("\U0001F1F5\U0001F1EA", 64)
	e.signup(t, f3)
	f4 := signupBody("familia@mail.pe")
	f4["password"] = "\U0001F468\u200d\U0001F469\u200d\U0001F467\u200d\U0001F466"
	expect(t, "signup con una familia ZWJ (7 runas)", e.do(http.MethodPost, "/api/auth/signup", toJSON(t, f4)),
		http.StatusBadRequest, "auth.password_too_short")
	expectTotals(t, e, 2)
}

// Tarea 12 y Tarea 15: también al restablecer, 129 emojis es
// auth.password_too_long y 128 emojis es una contraseña válida; el token
// es de un solo uso y la nueva contraseña de 128 emojis sirve para entrar.
func TestAdv_ResetWith128And129Emojis(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.signup(t, signupBody("reset@mail.pe"))
	rec := e.do(http.MethodPost, "/api/auth/password-reset/request", `{"email":"  RESET@Mail.PE "}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("reset request = %d %s", rec.Code, rec.Body)
	}
	tok := resetToken(t, e, "reset@mail.pe")

	confirm := func(pass string) *httptest.ResponseRecorder {
		return e.do(http.MethodPost, "/api/auth/password-reset/confirm",
			toJSON(t, map[string]string{"token": tok, "password": pass}))
	}
	expect(t, "confirm con 129 emojis", confirm(strings.Repeat("\U0001F600", 129)), http.StatusBadRequest, "auth.password_too_long")
	// Un enlace nuevo, por si el intento anterior consumió el primero.
	if rec := e.do(http.MethodPost, "/api/auth/password-reset/request", `{"email":"reset@mail.pe"}`); rec.Code != http.StatusAccepted {
		t.Fatalf("segundo reset request = %d", rec.Code)
	}
	sent := e.mailer.all()
	tok = tokenFromMail(t, sent[len(sent)-1])
	if rec := confirm(strings.Repeat("\U0001F600", 128)); rec.Code != http.StatusNoContent {
		t.Fatalf("confirm con 128 emojis = %d %s", rec.Code, rec.Body)
	}
	expect(t, "segundo uso del token", confirm(strings.Repeat("\U0001F601", 128)), http.StatusBadRequest, "auth.reset_invalid")
	if rec := e.login(t, "reset@mail.pe", strings.Repeat("\U0001F600", 128)); rec.Code != http.StatusOK {
		t.Fatalf("login con la nueva clave = %d %s", rec.Code, rec.Body)
	}
}

// resetToken extracts the token of the only recovery mail sent so far,
// checking that it was sent to the normalized address.
func resetToken(t *testing.T, e *env, to string) string {
	t.Helper()
	sent := e.mailer.all()
	if len(sent) != 1 {
		t.Fatalf("se enviaron %d correos, se esperaba 1", len(sent))
	}
	if sent[0].to != to {
		t.Fatalf("correo enviado a %q, se esperaba %q", sent[0].to, to)
	}
	return tokenFromMail(t, sent[0])
}

func tokenFromMail(t *testing.T, m mail) string {
	t.Helper()
	i := strings.Index(m.body, appOrigin+"/restablecer?token=")
	if i < 0 {
		t.Fatalf("el correo no trae el enlace con el origen de la app: %q", m.body)
	}
	line, _, _ := strings.Cut(m.body[i:], "\n")
	u, err := url.Parse(strings.TrimSpace(line))
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("token")
}
