package domain_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/domain"
)

const urlAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

func mustNewToken(t *testing.T) (string, []byte) {
	t.Helper()
	raw, hash, err := domain.NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	return raw, hash
}

// Catches a token that is not 32 bytes of base64url without padding (std
// alphabet with '+' and '/', padding '=', hex, a shorter secret) and a hash
// that is not the SHA-256 of the text the client receives.
func TestNewToken_Is32BytesInBase64URLAndHashIsSHA256OfTheText(t *testing.T) {
	raw, hash := mustNewToken(t)
	if len(raw) != 43 {
		t.Fatalf("len(raw) = %d (%q), se esperaba 43", len(raw), raw)
	}
	if i := strings.IndexFunc(raw, func(r rune) bool { return !strings.ContainsRune(urlAlphabet, r) }); i >= 0 {
		t.Fatalf("raw %q tiene %q, fuera del alfabeto base64url sin relleno", raw, raw[i])
	}
	secret, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(secret) != 32 {
		t.Fatalf("raw %q decodifica a %d bytes (%v), se esperaban 32", raw, len(secret), err)
	}
	want := sha256.Sum256([]byte(raw))
	if !bytes.Equal(hash, want[:]) {
		t.Fatalf("hash = %x, se esperaba sha256(raw) = %x", hash, want)
	}
}

// Catches a token that is not random (a constant, a counter, a time-based
// seed shared by calls made in the same instant).
func TestNewToken_IsUnique(t *testing.T) {
	const n = 2000
	raws := make(map[string]bool, n)
	hashes := make(map[string]bool, n)
	for range n {
		raw, hash := mustNewToken(t)
		if raws[raw] || hashes[string(hash)] {
			t.Fatalf("token repetido tras %d llamadas: %q", len(raws), raw)
		}
		raws[raw], hashes[string(hash)] = true, true
	}
}

// Catches a HashToken that hashes something other than the text (the
// decoded bytes, for example), so the stored hash would never match.
func TestHashToken_AcceptsNewTokenOutputAndMatchesItsHash(t *testing.T) {
	for range 50 {
		raw, hash := mustNewToken(t)
		got, ok := domain.HashToken(raw)
		if !ok {
			t.Fatalf("HashToken(%q) rechazó un token de NewToken", raw)
		}
		if !bytes.Equal(got, hash) {
			t.Fatalf("HashToken(%q) = %x, NewToken dio %x", raw, got, hash)
		}
	}
}

// A fixed, known token: the hash is the SHA-256 of its text.
func TestHashToken_IsSHA256OfTheText(t *testing.T) {
	raw := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0xfb, 0xff, 0x01, 0x7e}, 8))
	if len(raw) != 43 || !strings.ContainsAny(raw, "-_") {
		t.Fatalf("prueba mal escrita: raw = %q", raw)
	}
	got, ok := domain.HashToken(raw)
	want := sha256.Sum256([]byte(raw))
	if !ok || !bytes.Equal(got, want[:]) {
		t.Fatalf("HashToken(%q) = %x, %v; se esperaba %x, true", raw, got, ok, want)
	}
}

// Anything that NewToken cannot have produced is rejected before touching
// the database. Catches a check on length alone, a decoder that accepts the
// std alphabet, padding or surrounding spaces, and one that accepts other
// lengths of secret.
func TestHashToken_RejectsMalformed(t *testing.T) {
	raw, hash := mustNewToken(t)
	if len(raw) != 43 {
		t.Fatalf("NewToken = %q; se necesita un token de 43 caracteres para armar los casos", raw)
	}
	b16 := base64.RawURLEncoding.EncodeToString(make([]byte, 16))
	b33 := base64.RawURLEncoding.EncodeToString(make([]byte, 33))
	cases := []struct{ why, in string }{
		{"vacío", ""},
		{"corto", "abc"},
		{"42 caracteres", raw[:42]},
		{"44 caracteres", raw + "A"},
		{"con relleno '='", base64.URLEncoding.EncodeToString(make([]byte, 32))},
		{"alfabeto estándar ('+')", strings.Repeat("+", 43)},
		{"alfabeto estándar ('/')", "/" + raw[1:]},
		{"carácter inválido '.'", "." + raw[1:]},
		{"espacio al inicio", " " + raw[1:]},
		{"espacios alrededor", " " + raw + " "},
		{"salto de línea al final", raw[:42] + "\n"},
		{"no ASCII", "ñ" + raw[2:]},
		{"secreto de 16 bytes", b16},
		{"secreto de 33 bytes", b33},
		{"el hash en hexadecimal", hex.EncodeToString(hash)},
	}
	for _, c := range cases {
		t.Run(c.why, func(t *testing.T) {
			if _, ok := domain.HashToken(c.in); ok {
				t.Fatalf("HashToken(%q) aceptado; no es un token de NewToken", c.in)
			}
		})
	}
}
