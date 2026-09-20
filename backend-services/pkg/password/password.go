// Package password hashes and verifies passwords with Argon2id using
// OWASP-recommended parameters, encoded as PHC strings so parameters can be
// raised later without breaking existing hashes.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	memoryKiB   = 19 * 1024 // 19 MiB
	timeCost    = 2
	parallelism = 1
	saltLen     = 16
	keyLen      = 32

	// MinLength is the product password policy floor.
	MinLength = 8
	// MaxLength guards Argon2 cost from absurd inputs.
	MaxLength = 128
)

var (
	// ErrPolicy means the plaintext fails the length policy.
	ErrPolicy = errors.New("password: must be 8-128 characters")
	// ErrMismatch means verification failed.
	ErrMismatch = errors.New("password: mismatch")
)

// CheckPolicy validates plaintext against the product policy.
func CheckPolicy(plain string) error {
	if len(plain) < MinLength || len(plain) > MaxLength {
		return ErrPolicy
	}
	return nil
}

// Hash returns a PHC-encoded Argon2id hash.
func Hash(plain string) (string, error) {
	if err := CheckPolicy(plain); err != nil {
		return "", err
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("password: salt: %w", err)
	}
	key := argon2.IDKey([]byte(plain), salt, timeCost, memoryKiB, parallelism, keyLen)
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memoryKiB, timeCost, parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// Verify checks plaintext against a PHC-encoded hash in constant time.
func Verify(plain, encoded string) error {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return errors.New("password: malformed hash")
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return errors.New("password: malformed version")
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return errors.New("password: malformed params")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return errors.New("password: malformed salt")
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return errors.New("password: malformed key")
	}
	got := argon2.IDKey([]byte(plain), salt, t, m, p, uint32(len(want)))
	if subtle.ConstantTimeCompare(got, want) != 1 {
		return ErrMismatch
	}
	return nil
}
