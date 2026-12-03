package infrastructure_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/infrastructure"
)

var _ application.Hasher = (*infrastructure.Argon2Hasher)(nil)

// phc matches the exact format and parameters of the decision; the salt and
// the key are in base64 std without padding.
var phc = regexp.MustCompile(`^\$argon2id\$v=19\$m=65536,t=2,p=2\$([A-Za-z0-9+/]+)\$([A-Za-z0-9+/]+)$`)

func mustHash(t *testing.T, h *infrastructure.Argon2Hasher, p string) string {
	t.Helper()
	got, err := h.Hash(p)
	if err != nil {
		t.Fatalf("Hash(%q): %v", p, err)
	}
	return got
}

// verify calls Verify and turns a panic (argon2 panics on impossible
// parameters) into a test failure.
func verify(t *testing.T, h *infrastructure.Argon2Hasher, p, hash string) (ok bool, err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Verify(%q, %q) entró en pánico: %v; un hash mal formado debe dar un error", p, hash, r)
		}
	}()
	return h.Verify(p, hash)
}

// encodePHC builds an argon2id PHC string with any parameters, as another
// configuration (or an older version of this one) would have stored it.
func encodePHC(p string, salt []byte, time, memory uint32, threads uint8, keyLen uint32) string {
	key := argon2.IDKey([]byte(p), salt, time, memory, threads, keyLen)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", memory, time, threads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

// The hash is real argon2id with the decided parameters: recomputing it
// with golang.org/x/crypto/argon2 from the salt in the string gives the same
// key. Catches argon2i instead of argon2id, other parameters than the ones
// written in the string, a salt or key of another size, padding or the url
// alphabet in the base64 parts, and a password stored in clear.
func TestArgon2Hasher_HashIsArgon2idPHCWithTheDecidedParameters(t *testing.T) {
	h := infrastructure.NewArgon2Hasher()
	const p = "ñandú2026"
	got := mustHash(t, h, p)
	m := phc.FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("Hash = %q, se esperaba $argon2id$v=19$m=65536,t=2,p=2$<sal>$<clave> en base64 estándar sin relleno", got)
	}
	salt, err := base64.RawStdEncoding.DecodeString(m[1])
	if err != nil || len(salt) != 16 {
		t.Fatalf("sal %q: %d bytes (%v), se esperaban 16", m[1], len(salt), err)
	}
	key, err := base64.RawStdEncoding.DecodeString(m[2])
	if err != nil || len(key) != 32 {
		t.Fatalf("clave %q: %d bytes (%v), se esperaban 32", m[2], len(key), err)
	}
	if want := argon2.IDKey([]byte(p), salt, 2, 65536, 2, 32); !bytes.Equal(key, want) {
		t.Fatal("la clave no es argon2id(contraseña, sal, t=2, m=65536, p=2, 32 bytes)")
	}
	if strings.Contains(got, p) {
		t.Fatalf("el hash %q contiene la contraseña en claro", got)
	}
}

// Catches a fixed or reused salt: two users with the same password would
// have the same hash.
func TestArgon2Hasher_SamePasswordGivesDifferentHashes(t *testing.T) {
	h := infrastructure.NewArgon2Hasher()
	a, b := mustHash(t, h, "ñandú2026"), mustHash(t, h, "ñandú2026")
	if a == b {
		t.Fatalf("dos hashes de la misma contraseña son iguales: %q", a)
	}
	ma, mb := phc.FindStringSubmatch(a), phc.FindStringSubmatch(b)
	if ma == nil || mb == nil || ma[1] == mb[1] {
		t.Fatalf("la sal se repite o el formato no es el esperado: %q / %q", a, b)
	}
}

// Catches a Verify that always says yes, compares the wrong thing, or turns
// a wrong password into an error (the service would answer 500 instead of
// 401).
func TestArgon2Hasher_VerifyRightAndWrongPassword(t *testing.T) {
	h := infrastructure.NewArgon2Hasher()
	hash := mustHash(t, h, "ñandú2026")
	if ok, err := verify(t, h, "ñandú2026", hash); err != nil || !ok {
		t.Fatalf("Verify(contraseña correcta) = %v, %v; se esperaba true, nil", ok, err)
	}
	for _, wrong := range []string{"ñandu2026", "ñandú2027", "Ñandú2026", "ñandú2026 ", "", "ñandú202"} {
		if ok, err := verify(t, h, wrong, hash); err != nil || ok {
			t.Errorf("Verify(%q) = %v, %v; se esperaba false, nil", wrong, ok, err)
		}
	}
}

// Verify reads t, m and p from the hash. Catches a Verify that recomputes
// with its own fixed parameters: hashes made with other settings (an older
// configuration, a cheaper one in tests) would stop matching and every
// existing user would be locked out after a change of parameters.
func TestArgon2Hasher_VerifyUsesTheParametersInTheHash(t *testing.T) {
	h := infrastructure.NewArgon2Hasher()
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		t.Fatal(err)
	}
	other := encodePHC("ñandú2026", salt, 1, 19456, 1, 32)
	if ok, err := verify(t, h, "ñandú2026", other); err != nil || !ok {
		t.Fatalf("Verify con un hash t=1,m=19456,p=1 = %v, %v; se esperaba true, nil", ok, err)
	}
	if ok, err := verify(t, h, "otra-clave", other); err != nil || ok {
		t.Fatalf("Verify(contraseña incorrecta) con otros parámetros = %v, %v; se esperaba false, nil", ok, err)
	}
}

// A hash that is not a valid argon2id PHC string is an error, never a
// "false" that would look like a wrong password, and never a panic (argon2
// panics with t=0 or p=0). Catches a lax parser that, for example, accepts
// argon2i, ignores the version or silently treats bad base64 as empty.
func TestArgon2Hasher_VerifyMalformedHashIsAnError(t *testing.T) {
	h := infrastructure.NewArgon2Hasher()
	good := mustHash(t, h, "ñandú2026")
	m := phc.FindStringSubmatch(good)
	if m == nil {
		t.Fatalf("Hash = %q, no tiene el formato PHC esperado", good)
	}
	salt, key := m[1], m[2]
	cases := []struct{ why, hash string }{
		{"vacío", ""},
		{"texto cualquiera", "no-es-un-hash"},
		{"contraseña en claro", "ñandú2026"},
		{"bcrypt", "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"},
		{"argon2i", "$argon2i$v=19$m=65536,t=2,p=2$" + salt + "$" + key},
		{"versión 16", "$argon2id$v=16$m=65536,t=2,p=2$" + salt + "$" + key},
		{"sin versión", "$argon2id$m=65536,t=2,p=2$" + salt + "$" + key},
		{"sin clave", "$argon2id$v=19$m=65536,t=2,p=2$" + salt},
		{"clave vacía", "$argon2id$v=19$m=65536,t=2,p=2$" + salt + "$"},
		{"sal vacía", "$argon2id$v=19$m=65536,t=2,p=2$$" + key},
		{"parámetros no numéricos", "$argon2id$v=19$m=muchos,t=2,p=2$" + salt + "$" + key},
		{"parámetros incompletos", "$argon2id$v=19$m=65536,t=2$" + salt + "$" + key},
		{"t=0 (argon2 entra en pánico)", "$argon2id$v=19$m=65536,t=0,p=2$" + salt + "$" + key},
		{"p=0 (argon2 entra en pánico)", "$argon2id$v=19$m=65536,t=2,p=0$" + salt + "$" + key},
		{"sal con base64 inválido", "$argon2id$v=19$m=65536,t=2,p=2$!!!!$" + key},
		{"clave con base64 inválido", "$argon2id$v=19$m=65536,t=2,p=2$" + salt + "$!!!!"},
		{"partes de más", good + "$extra"},
	}
	for _, c := range cases {
		t.Run(c.why, func(t *testing.T) {
			ok, err := verify(t, h, "ñandú2026", c.hash)
			if err == nil {
				t.Fatalf("Verify(%q) = %v, nil; se esperaba un error por hash mal formado", c.hash, ok)
			}
			if ok {
				t.Fatalf("Verify(%q) = true junto con un error", c.hash)
			}
		})
	}
}
