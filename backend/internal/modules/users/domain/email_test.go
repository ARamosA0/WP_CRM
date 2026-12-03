package domain_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/users/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

// assertInvalid checks that err is an *apperr.Error of KindInvalid with code.
func assertInvalid(t *testing.T, err error, code string) {
	t.Helper()
	ae, ok := errors.AsType[*apperr.Error](err)
	if !ok || ae == nil {
		t.Fatalf("err = %v, se esperaba un *apperr.Error con código %q", err, code)
	}
	if ae.Code != code || ae.Kind != apperr.KindInvalid {
		t.Fatalf("err = %q (kind %v), se esperaba %q (kind invalid)", ae.Code, ae.Kind, code)
	}
}

// --------------------------------------------------------- NormalizeEmail

// The plan's test. Catches an email that is not trimmed or lower-cased (the
// same person would get two accounts) and the basic malformed shapes.
func TestNormalizeEmail(t *testing.T) {
	if got, err := domain.NormalizeEmail("  Ana@Mail.COM "); err != nil || got != "ana@mail.com" {
		t.Fatalf("%q %v", got, err)
	}
	for _, bad := range []string{"", "ana", "ana@", "@mail.com", "a@b", "a@@b.com", strings.Repeat("a", 250) + "@x.pe"} {
		if _, err := domain.NormalizeEmail(bad); err == nil {
			t.Errorf("%q aceptado", bad)
		}
	}
}

// Catches a normalization that only lower-cases ASCII, only trims spaces
// (not tabs or line breaks) or rewrites the parts it should keep (dots,
// plus signs, subdomains).
func TestNormalizeEmail_AcceptsAndNormalizes(t *testing.T) {
	cases := []struct{ in, want string }{
		{"ana@mail.com", "ana@mail.com"},
		{"  Ana@Mail.COM ", "ana@mail.com"},
		{"\tANA@MAIL.COM\r\n", "ana@mail.com"},
		{"Ana.Torres+Tienda@Sub.Mail.Com.PE", "ana.torres+tienda@sub.mail.com.pe"},
		{"José@Correo.PE", "josé@correo.pe"},
		{"a@b.c", "a@b.c"},
	}
	for _, c := range cases {
		t.Run(strconv.Quote(c.in), func(t *testing.T) {
			got, err := domain.NormalizeEmail(c.in)
			if err != nil {
				t.Fatalf("NormalizeEmail(%q): %v; se esperaba %q", c.in, err, c.want)
			}
			if got != c.want {
				t.Fatalf("NormalizeEmail(%q) = %q, se esperaba %q", c.in, got, c.want)
			}
		})
	}
}

// Every rule of the decision, one case each. Catches a check that accepts
// two '@', a domain without '.', or whitespace and control characters
// inside the address (which could later end up in a mail header).
func TestNormalizeEmail_RejectsMalformed(t *testing.T) {
	cases := []struct{ why, in string }{
		{"vacío", ""},
		{"solo espacios", "   "},
		{"sin @", "ana.mail.com"},
		{"sin parte local", "@mail.com"},
		{"sin dominio", "ana@"},
		{"dominio sin punto", "ana@mail"},
		{"dos @ seguidas", "a@@b.com"},
		{"dos @ separadas", "ana@mail.com@x.pe"},
		{"espacio en la parte local", "ana maria@mail.com"},
		{"espacio en el dominio", "ana@mail .com"},
		{"tabulador dentro", "ana\t@mail.com"},
		{"salto de línea dentro", "ana\n@mail.com"},
		{"inyección de cabecera", "ana@mail.com\r\nBcc: espia@evil.pe"},
		{"espacio no separable dentro", "ana@ mail.com"},
		{"NUL al final (no es espacio)", "ana@mail.com\x00"},
		{"carácter de control DEL", "ana\x7f@mail.com"},
	}
	for _, c := range cases {
		t.Run(c.why, func(t *testing.T) {
			got, err := domain.NormalizeEmail(c.in)
			if err == nil {
				t.Fatalf("NormalizeEmail(%q) = %q, se esperaba user.email_invalid", c.in, got)
			}
			assertInvalid(t, err, "user.email_invalid")
		})
	}
}

// emailOfLen returns a valid address of exactly n bytes.
func emailOfLen(t *testing.T, n int) string {
	t.Helper()
	const domainPart = "@x.pe"
	e := strings.Repeat("a", n-len(domainPart)) + domainPart
	if len(e) != n {
		t.Fatalf("prueba mal escrita: el correo mide %d bytes, se esperaba %d", len(e), n)
	}
	return e
}

// 254 is the limit after normalizing. Catches an off-by-one at the limit and
// a length measured before trimming (surrounding spaces must not count).
func TestNormalizeEmail_LengthLimitIs254AfterTrimming(t *testing.T) {
	e254 := emailOfLen(t, 254)
	for _, in := range []string{e254, "   " + e254 + "   ", strings.ToUpper(e254)} {
		got, err := domain.NormalizeEmail(in)
		if err != nil || got != e254 {
			t.Errorf("NormalizeEmail(%d bytes, %d tras recortar) = %q, %v; se esperaba aceptarlo", len(in), len(strings.TrimSpace(in)), got, err)
		}
	}
	_, err := domain.NormalizeEmail(emailOfLen(t, 255))
	if err == nil {
		t.Fatal("correo de 255 bytes aceptado; el límite es 254")
	}
	assertInvalid(t, err, "user.email_invalid")
}

// ----------------------------------------------------------------- NewUser

var now = time.Date(2026, 12, 2, 15, 4, 5, 123456000, time.UTC)

const storedHash = "$argon2id$hash"

// Catches a NewUser that stores the email as typed (a second account for
// the same person), keeps the spaces of the name, or drops the ID, hash or
// time it was given.
func TestNewUser_NormalizesEmailAndTrimsName(t *testing.T) {
	id := uuid.New()
	u, err := domain.NewUser(id, "  Ana@Mail.COM ", "  Ana Torres \t", storedHash, now)
	if err != nil {
		t.Fatalf("NewUser con datos válidos: %v", err)
	}
	want := domain.User{ID: id, Email: "ana@mail.com", Name: "Ana Torres", PasswordHash: storedHash, CreatedAt: now}
	if u.ID != want.ID || u.Email != want.Email || u.Name != want.Name || u.PasswordHash != want.PasswordHash || !u.CreatedAt.Equal(want.CreatedAt) {
		t.Fatalf("NewUser = %+v\nse esperaba %+v", u, want)
	}
}

func TestNewUser_InvalidEmail_IsEmailInvalid(t *testing.T) {
	_, err := domain.NewUser(uuid.New(), "ana", "Ana Torres", "hash", now)
	assertInvalid(t, err, "user.email_invalid")
}

// Multi-byte names catch counting bytes instead of runes; names with spaces
// around catch counting before trimming.
func TestNewUser_NameMustHave1To80RunesAfterTrimming(t *testing.T) {
	ok := []struct{ why, in, want string }{
		{"1 letra", "A", "A"},
		{"80 eñes (160 bytes)", strings.Repeat("ñ", 80), strings.Repeat("ñ", 80)},
		{"80 letras con espacios alrededor", "  " + strings.Repeat("a", 80) + "  ", strings.Repeat("a", 80)},
	}
	for _, c := range ok {
		t.Run(c.why, func(t *testing.T) {
			u, err := domain.NewUser(uuid.New(), "ana@mail.com", c.in, "hash", now)
			if err != nil {
				t.Fatalf("NewUser(nombre %q): %v; se esperaba aceptarlo", c.in, err)
			}
			if u.Name != c.want {
				t.Fatalf("Name = %q, se esperaba %q", u.Name, c.want)
			}
		})
	}
	bad := []struct{ why, in string }{
		{"vacío", ""},
		{"solo espacios", " \t "},
		{"81 eñes", strings.Repeat("ñ", 81)},
		{"81 letras", strings.Repeat("a", 81)},
	}
	for _, c := range bad {
		t.Run(c.why, func(t *testing.T) {
			u, err := domain.NewUser(uuid.New(), "ana@mail.com", c.in, "hash", now)
			if err == nil {
				t.Fatalf("NewUser(nombre %q) = %+v, se esperaba user.name_invalid", c.in, u)
			}
			assertInvalid(t, err, "user.name_invalid")
		})
	}
}
