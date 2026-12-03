package adversarial_test

import (
	"net/http"
	"strings"
	"testing"
)

// Review Focus 1 del plan: "Correos con mayúsculas o espacios
// ("  Ana@Mail.COM ") deben identificar la misma cuenta al registrarse y al
// ingresar. Un registro duplicado devuelve 409 auth.email_taken, nunca 500,
// y no deja un negocio huérfano". Se prueba con espacios ASCII y Unicode
// (tab, salto de línea, NBSP, espacio ideográfico) en los extremos.
func TestAdv_EmailCaseAndSpaces_SameAccountOnSignupAndLogin(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, p := e.signup(t, signupBody("  Ana@Mail.COM "))
	if p.User.Email != "ana@mail.com" {
		t.Fatalf("correo guardado = %q, se esperaba ana@mail.com", p.User.Email)
	}
	for _, dup := range []string{
		"ana@mail.com",
		"ANA@MAIL.COM",
		"\tAna@Mail.Com\n",
		"\u00a0ana@MAIL.com\u3000",
		"\r\n ana@mail.COM \r\n",
	} {
		rec := e.do(http.MethodPost, "/api/auth/signup", toJSON(t, signupBody(dup)))
		expect(t, "signup duplicado "+strings.TrimSpace(dup), rec, http.StatusConflict, "auth.email_taken")
	}
	expectTotals(t, e, 1)

	for _, variant := range []string{"ana@mail.com", "ANA@mail.com  ", "\u00a0Ana@Mail.Com", "\tana@mail.com\n"} {
		rec := e.login(t, variant, goodPass)
		if rec.Code != http.StatusOK {
			t.Errorf("login %q = %d %s, se esperaba 200", variant, rec.Code, rec.Body)
			continue
		}
		if got := decodeProfile(t, rec); got.User.ID != p.User.ID || got.Organization.ID != p.Organization.ID {
			t.Errorf("login %q entró a otra cuenta: %+v", variant, got)
		}
	}
}

// Tarea 15: "Correos con Unicode". Las mayúsculas no ASCII (É, Ñ) también
// se pasan a minúsculas (Tarea 12: NormalizeEmail "recorta y pasa a
// minúsculas"), así que identifican la misma cuenta.
func TestAdv_EmailUnicodeUppercase_SameAccount(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, p := e.signup(t, signupBody("JOSÉ.Ñandú@Correo.PE"))
	if p.User.Email != "josé.ñandú@correo.pe" {
		t.Fatalf("correo guardado = %q", p.User.Email)
	}
	rec := e.do(http.MethodPost, "/api/auth/signup", toJSON(t, signupBody("josé.ñANDÚ@correo.pe")))
	expect(t, "signup duplicado Unicode", rec, http.StatusConflict, "auth.email_taken")
	rec = e.login(t, "JOSÉ.ÑANDÚ@CORREO.PE", goodPass)
	if rec.Code != http.StatusOK || decodeProfile(t, rec).User.ID != p.User.ID {
		t.Fatalf("login Unicode en mayúsculas = %d %s", rec.Code, rec.Body)
	}
	expectTotals(t, e, 1)
}

// Tarea 15: "Correos con ... espacios internos". Un correo con espacios
// internos no es una dirección (OpenAPI: format: email) y no debe crear ni
// usuario ni negocio. Los saltos de línea y el NUL además abrirían la puerta
// a inyectar cabeceras en el correo de recuperación.
func TestAdv_EmailInternalSpacesAndControls_Rejected(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, bad := range []string{
		"ana maria@mail.com",
		"ana@mail .com",
		"ana\t@mail.com",
		"ana\u00a0maria@mail.com",
		"ana\u3000@mail.com",
		"ana@mail.com\r\nBcc: x@evil.example",
		"ana\r\n@mail.com",
		"ana\u0000@mail.com",
		"ana@@mail.com",
		"ana@mail",
		"@mail.com",
		strings.Repeat("a", 250) + "@x.pe",
	} {
		rec := e.do(http.MethodPost, "/api/auth/signup", toJSON(t, signupBody(bad)))
		expect(t, "signup "+strings.ReplaceAll(bad, "\u0000", "<NUL>"), rec, http.StatusBadRequest, "user.email_invalid")
	}
	expectTotals(t, e, 0)
}

// Tarea 12: longitud ≤ 254. En el borde exacto, 254 caracteres ASCII se
// aceptan (y sirven para ingresar) y 255 no; un correo con letras
// acentuadas de 254 bytes (132 runas) también se acepta.
func TestAdv_EmailLengthBoundary(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	domain := "@correo.pe" // 10 bytes
	ascii254 := strings.Repeat("a", 244) + domain
	ascii255 := strings.Repeat("a", 245) + domain
	accented := strings.Repeat("é", 122) + domain
	if len(ascii254) != 254 || len(ascii255) != 255 || len(accented) != 254 {
		t.Fatalf("len = %d, %d y %d", len(ascii254), len(ascii255), len(accented))
	}
	_, p := e.signup(t, signupBody(strings.ToUpper(ascii254)))
	if rec := e.login(t, ascii254, goodPass); rec.Code != http.StatusOK || decodeProfile(t, rec).User.ID != p.User.ID {
		t.Errorf("login con el correo de 254 = %d %s", rec.Code, rec.Body)
	}
	rec := e.do(http.MethodPost, "/api/auth/signup", toJSON(t, signupBody(ascii255)))
	expect(t, "correo de 255", rec, http.StatusBadRequest, "user.email_invalid")
	e.signup(t, signupBody(accented))
	expectTotals(t, e, 2)
}
