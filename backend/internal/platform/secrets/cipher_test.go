package secrets_test

import (
	"bytes"
	"crypto/rand"
	"testing"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/secrets"
)

func newKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	return key
}

func newCipher(t *testing.T, key []byte) *secrets.Cipher {
	t.Helper()
	c, err := secrets.NewCipher(key)
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	return c
}

func TestCipher_OpensWhatItSealedForTheSameBusiness(t *testing.T) {
	c := newCipher(t, newKey(t))
	org := uuid.New()
	token := []byte("EAAG-token-de-acceso-de-meta")

	sealed, err := c.Seal(token, org)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if bytes.Contains(sealed, token) {
		t.Fatalf("sealed %q contains the token in clear", sealed)
	}
	got, err := c.Open(sealed, org)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !bytes.Equal(got, token) {
		t.Fatalf("Open = %q, want %q", got, token)
	}
}

func TestCipher_SealingTwiceGivesDifferentCiphertexts(t *testing.T) {
	c := newCipher(t, newKey(t))
	org := uuid.New()
	a, _ := c.Seal([]byte("mismo-token"), org)
	b, _ := c.Seal([]byte("mismo-token"), org)
	if bytes.Equal(a, b) {
		t.Fatal("two seals of the same token are equal: the nonce is not random")
	}
}

// A token copied to another business's row, altered, or read with another
// key must not open.
func TestCipher_DoesNotOpenForAnotherBusinessTamperedOrOtherKey(t *testing.T) {
	key := newKey(t)
	c := newCipher(t, key)
	org := uuid.New()
	sealed, err := c.Seal([]byte("EAAG-token-de-acceso-de-meta"), org)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := c.Open(sealed, uuid.New()); err == nil {
		t.Error("Open with another business succeeded")
	}
	tampered := bytes.Clone(sealed)
	tampered[len(tampered)-1] ^= 1
	if _, err := c.Open(tampered, org); err == nil {
		t.Error("Open of a tampered token succeeded")
	}
	if _, err := c.Open(sealed[:5], org); err == nil {
		t.Error("Open of a truncated token succeeded")
	}
	if _, err := newCipher(t, newKey(t)).Open(sealed, org); err == nil {
		t.Error("Open with another key succeeded")
	}
}

// AES-256 needs a 32-byte key; anything else is a configuration mistake.
func TestNewCipher_RejectsKeysThatAreNot32Bytes(t *testing.T) {
	for _, n := range []int{0, 16, 31, 33} {
		if _, err := secrets.NewCipher(make([]byte, n)); err == nil {
			t.Errorf("NewCipher accepted a %d-byte key", n)
		}
	}
}
