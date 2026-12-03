package adversarial_test

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Tarea 12: "5 fallos por correo en 15 min → auth.too_many_attempts (429),
// aunque la contraseña sea correcta" y Review Focus 1: las variantes de
// mayúsculas y espacios son el mismo correo, así que comparten el límite.
// Con 14:59 de espera sigue bloqueado; pasados los 15 minutos, entra.
func TestAdv_LoginLimit_SharedAcrossEmailVariantsAndWindow(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.signup(t, signupBody("ana@mail.pe"))
	for _, v := range []string{"ana@mail.pe", "ANA@mail.pe", " Ana@Mail.PE", "ana@MAIL.pe\t", "\u00a0ANA@MAIL.PE"} {
		expect(t, "fallo con "+v, e.login(t, v, "mala-clave-1"), http.StatusUnauthorized, "auth.invalid_credentials")
	}
	for _, v := range []string{"ana@mail.pe", "  ANA@MAIL.PE  "} {
		expect(t, "correcta tras 5 fallos con "+v, e.login(t, v, goodPass), http.StatusTooManyRequests, "auth.too_many_attempts")
	}
	e.clock.Advance(15*time.Minute - time.Second)
	expect(t, "correcta a los 14:59", e.login(t, "ana@mail.pe", goodPass), http.StatusTooManyRequests, "auth.too_many_attempts")
	e.clock.Advance(2 * time.Second)
	if rec := e.login(t, "ana@mail.pe", goodPass); rec.Code != http.StatusOK {
		t.Errorf("correcta a los 15:01 = %d %s", rec.Code, rec.Body)
	}
}

// Tarea 12: "correo inexistente y contraseña incorrecta devuelven el mismo
// error". También un correo mal formado o con Unicode raro (el signo
// Kelvin se pasa a "k"): ninguno revela nada ni es 500.
func TestAdv_LoginFailures_AreIndistinguishable(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.signup(t, signupBody("existe@mail.pe"))
	want := ""
	for _, c := range []struct{ email, pass string }{
		{"existe@mail.pe", "mala-clave-1"},
		{"noexiste@mail.pe", "mala-clave-1"},
		{"noexiste@mail.pe", goodPass},
		{"\u212aelvin@mail.pe", goodPass},
		{"existe@mail.pe", ""},
		{"no-es-un-correo", goodPass},
		{"existe@mail.pe\r\nBcc: x@evil.example", goodPass},
		{"", ""},
	} {
		rec := e.login(t, c.email, c.pass)
		if rec.Code != http.StatusUnauthorized || errCode(rec) != "auth.invalid_credentials" {
			t.Errorf("login %q/%q = %d %s", c.email, c.pass, rec.Code, rec.Body)
			continue
		}
		if want == "" {
			want = rec.Body.String()
		} else if rec.Body.String() != want {
			t.Errorf("respuesta distinta para %q: %s vs %s", c.email, rec.Body, want)
		}
	}
}

// incompressible returns n hexadecimal characters with no repetition that
// compression could shrink.
func incompressible(n int) string {
	var b strings.Builder
	seed := sha256.Sum256([]byte("adversarial"))
	for b.Len() < n {
		seed = sha256.Sum256(seed[:])
		b.WriteString(hex.EncodeToString(seed[:]))
	}
	return b.String()[:n]
}

// Tarea 12: "correo inexistente y contraseña incorrecta devuelven el mismo
// error, auth.invalid_credentials (401)". Un correo que no existe porque es
// demasiado largo (3 KB, bajo el límite de 1 MiB del cuerpo) o porque trae
// un NUL debe recibir ese mismo 401, igual que uno de 300 bytes, y nunca un
// 500.
func TestAdv_LoginWithOversizedOrNULEmail_IsInvalidCredentials(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.signup(t, signupBody("existe@mail.pe"))
	for name, email := range map[string]string{
		"correo de 300 bytes":        incompressible(292) + "@mail.pe",
		"correo de 3 KB":             incompressible(3000) + "@mail.pe",
		"correo con NUL":             "existe\x00@mail.pe",
		"correo real seguido de NUL": "existe@mail.pe\x00",
	} {
		expect(t, "login con "+name, e.login(t, email, goodPass), http.StatusUnauthorized, "auth.invalid_credentials")
	}
	// La cuenta real no se ve afectada.
	if rec := e.login(t, "existe@mail.pe", goodPass); rec.Code != http.StatusOK {
		t.Errorf("login real = %d %s", rec.Code, rec.Body)
	}
}
