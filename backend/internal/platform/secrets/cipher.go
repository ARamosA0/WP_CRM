// Package secrets encrypts the secrets kept in the database, such as the
// access tokens of Meta, with AES-256-GCM. Each secret is bound to its
// business: the organization id is the additional data, so a secret copied
// to another business's row does not open.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// KeySize is the size in bytes of the key: AES-256.
const KeySize = 32

// ErrCannotOpen is returned when a sealed secret does not open: another
// key, another business, or altered bytes.
var ErrCannotOpen = errors.New("el secreto no se puede descifrar")

// Cipher seals and opens secrets with one key.
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher returns a Cipher for key, which must be KeySize bytes.
func NewCipher(key []byte) (*Cipher, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("la clave de cifrado debe tener %d bytes, tiene %d", KeySize, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("preparar el cifrado: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("preparar el cifrado: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// Seal encrypts plaintext for org. The result is a random nonce followed by
// the ciphertext.
func (c *Cipher) Seal(plaintext []byte, org uuid.UUID) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize(), c.aead.NonceSize()+len(plaintext)+c.aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generar el nonce: %w", err)
	}
	return c.aead.Seal(nonce, nonce, plaintext, org[:]), nil
}

// Open decrypts sealed, which Seal returned for org.
func (c *Cipher) Open(sealed []byte, org uuid.UUID) ([]byte, error) {
	n := c.aead.NonceSize()
	if len(sealed) < n {
		return nil, ErrCannotOpen
	}
	plaintext, err := c.aead.Open(nil, sealed[:n], sealed[n:], org[:])
	if err != nil {
		return nil, ErrCannotOpen
	}
	return plaintext, nil
}
