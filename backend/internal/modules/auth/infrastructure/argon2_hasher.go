// Package infrastructure implements the auth ports: the argon2id password
// hasher and the PostgreSQL stores of sessions, login attempts and password
// resets.
package infrastructure

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// The argon2id parameters of new hashes. Verify reads them from each hash,
// so they can change without invalidating stored passwords.
const (
	argonTime    = 2
	argonMemory  = 64 * 1024 // KiB
	argonThreads = 2
	argonKeyLen  = 32
	argonSaltLen = 16
)

var errMalformedHash = errors.New("hash de contraseña con formato inválido")

// Argon2Hasher hashes passwords with argon2id in PHC string format:
// $argon2id$v=19$m=65536,t=2,p=2$<salt>$<key>, base64 without padding.
type Argon2Hasher struct{}

// NewArgon2Hasher returns an Argon2Hasher.
func NewArgon2Hasher() *Argon2Hasher {
	return &Argon2Hasher{}
}

// Hash returns the PHC string of p with a new random salt.
func (h *Argon2Hasher) Hash(p string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generar la sal: %w", err)
	}
	key := argon2.IDKey([]byte(p), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// Verify reports whether p matches hash, comparing in constant time. A wrong
// password is (false, nil); a hash that is not argon2id PHC is an error.
func (h *Argon2Hasher) Verify(p, hash string) (bool, error) {
	ph, err := parsePHC(hash)
	if err != nil {
		return false, err
	}
	key := argon2.IDKey([]byte(p), ph.salt, ph.time, ph.memory, ph.threads, ph.keyLen)
	return subtle.ConstantTimeCompare(key, ph.key) == 1, nil
}

// maxKeyLen bounds the key of a stored hash; real ones have argonKeyLen.
const maxKeyLen = 1024

type phcHash struct {
	memory, time, keyLen uint32
	threads              uint8
	salt, key            []byte
}

func parsePHC(s string) (phcHash, error) {
	parts := strings.Split(s, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return phcHash{}, errMalformedHash
	}
	var ph phcHash
	params := strings.Split(parts[3], ",")
	if len(params) != 3 {
		return phcHash{}, errMalformedHash
	}
	var errM, errT, errP error
	ph.memory, errM = param32(params[0], "m=")
	ph.time, errT = param32(params[1], "t=")
	ph.threads, errP = param8(params[2], "p=")
	if errM != nil || errT != nil || errP != nil || ph.memory == 0 || ph.time == 0 || ph.threads == 0 {
		return phcHash{}, errMalformedHash
	}
	var err error
	if ph.salt, err = base64.RawStdEncoding.Strict().DecodeString(parts[4]); err != nil || len(ph.salt) == 0 {
		return phcHash{}, errMalformedHash
	}
	if ph.key, err = base64.RawStdEncoding.Strict().DecodeString(parts[5]); err != nil || len(ph.key) == 0 {
		return phcHash{}, errMalformedHash
	}
	n := len(ph.key)
	if n > maxKeyLen {
		return phcHash{}, errMalformedHash
	}
	ph.keyLen = uint32(n)
	return ph, nil
}

// param32 parses s as prefix followed by a decimal uint32.
func param32(s, prefix string) (uint32, error) {
	n, err := param(s, prefix)
	if err != nil || n > math.MaxUint32 {
		return 0, errMalformedHash
	}
	return uint32(n), nil
}

// param8 parses s as prefix followed by a decimal uint8.
func param8(s, prefix string) (uint8, error) {
	n, err := param(s, prefix)
	if err != nil || n > math.MaxUint8 {
		return 0, errMalformedHash
	}
	return uint8(n), nil
}

func param(s, prefix string) (uint64, error) {
	v, ok := strings.CutPrefix(s, prefix)
	if !ok {
		return 0, errMalformedHash
	}
	return strconv.ParseUint(v, 10, 64)
}
