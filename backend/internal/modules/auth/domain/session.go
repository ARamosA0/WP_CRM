package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"time"

	"github.com/google/uuid"
)

const (
	// tokenBytes is the size of a token's secret.
	tokenBytes = 32
	// tokenLen is the length of a token: tokenBytes in unpadded base64url.
	tokenLen = 43
)

// tokenEncoding rejects non-canonical encodings, so each secret has exactly
// one valid token.
var tokenEncoding = base64.RawURLEncoding.Strict()

// NewToken returns a new secret token (32 random bytes in unpadded
// base64url) and its hash, the only thing that is stored.
func NewToken() (raw string, hash []byte, err error) {
	secret := make([]byte, tokenBytes)
	if _, err := rand.Read(secret); err != nil {
		return "", nil, err
	}
	raw = tokenEncoding.EncodeToString(secret)
	return raw, hashOf(raw), nil
}

// HashToken returns the hash of raw, the SHA-256 of its text, and false when
// raw is not a token NewToken could have produced.
func HashToken(raw string) (hash []byte, ok bool) {
	if len(raw) != tokenLen {
		return nil, false
	}
	if secret, err := tokenEncoding.DecodeString(raw); err != nil || len(secret) != tokenBytes {
		return nil, false
	}
	return hashOf(raw), true
}

func hashOf(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

// StoredSession is a session as stored: the hash of its token, never the
// token itself.
type StoredSession struct {
	TokenHash              []byte
	UserID, OrganizationID uuid.UUID
	ExpiresAt, CreatedAt   time.Time
}
