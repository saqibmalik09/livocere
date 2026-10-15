// Package tokens issues and verifies PASETO v4.public access tokens.
//
// Verification needs only the Ed25519 public key — the edge/gateway verifies
// locally in microseconds with zero database round trips. Revocation between
// expiries is handled by the refresh-token family plus the cached grants
// engine (bans and permission changes land there), never a per-request DB
// lookup.
package tokens

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	paseto "aidanwoods.dev/go-paseto"
)

// AccessTTL is the access-token lifetime.
//
// Default is 72 hours: the bearer is also what the embedded game pages and
// long broadcasts hold, and a 10-minute token logged those out mid-session.
// Override with AUTH_ACCESS_TTL (Go duration, e.g. "72h" or "10m") without a
// code change; anything under a minute or unparsable keeps the default. The
// refresh token (AUTH_REFRESH_TTL, 72 days sliding) still owns the session
// itself — this only sets how often the app has to silently renew.
var AccessTTL = loadAccessTTL()

// DefaultAccessTTL is what AccessTTL falls back to without an override.
const DefaultAccessTTL = 72 * time.Hour

func loadAccessTTL() time.Duration {
	if v := strings.TrimSpace(os.Getenv("AUTH_ACCESS_TTL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d >= time.Minute {
			return d
		}
		slog.Warn("AUTH_ACCESS_TTL invalid; using 72h default", "value", v)
	}
	return DefaultAccessTTL
}

// Claims are the verified contents of an access token.
type Claims struct {
	UserID   int64
	DeviceID int64
	Cell     int
	IssuedAt time.Time
	Expires  time.Time
}

// Issuer signs access tokens with an Ed25519 secret key.
type Issuer struct {
	key paseto.V4AsymmetricSecretKey
}

// Verifier checks access tokens with the corresponding public key.
type Verifier struct {
	key paseto.V4AsymmetricPublicKey
}

// NewSeed returns a fresh 32-byte hex seed for key generation.
func NewSeed() (string, error) {
	seed := make([]byte, 32)
	if _, err := rand.Read(seed); err != nil {
		return "", err
	}
	return hex.EncodeToString(seed), nil
}

// NewIssuer builds an issuer from a 32-byte hex seed.
func NewIssuer(seedHex string) (*Issuer, error) {
	seed, err := hex.DecodeString(seedHex)
	if err != nil || len(seed) != 32 {
		return nil, errors.New("tokens: seed must be 32 bytes of hex")
	}
	key, err := paseto.NewV4AsymmetricSecretKeyFromSeed(hex.EncodeToString(seed))
	if err != nil {
		return nil, fmt.Errorf("tokens: bad seed: %w", err)
	}
	return &Issuer{key: key}, nil
}

// PublicHex returns the hex public key for distribution to gateways.
func (i *Issuer) PublicHex() string {
	return i.key.Public().ExportHex()
}

// Verifier derives the matching verifier without redistributing the seed.
func (i *Issuer) Verifier() *Verifier {
	return &Verifier{key: i.key.Public()}
}

// NewVerifier builds a verifier from a hex-encoded Ed25519 public key.
func NewVerifier(publicHex string) (*Verifier, error) {
	key, err := paseto.NewV4AsymmetricPublicKeyFromHex(publicHex)
	if err != nil {
		return nil, fmt.Errorf("tokens: bad public key: %w", err)
	}
	return &Verifier{key: key}, nil
}

// Issue signs an access token for a user session on a device.
func (i *Issuer) Issue(userID, deviceID int64, cell int, now time.Time) (string, error) {
	t := paseto.NewToken()
	t.SetIssuedAt(now)
	t.SetNotBefore(now)
	t.SetExpiration(now.Add(AccessTTL))
	t.SetSubject(strconv.FormatInt(userID, 10))
	if err := t.Set("did", strconv.FormatInt(deviceID, 10)); err != nil {
		return "", err
	}
	if err := t.Set("cell", strconv.Itoa(cell)); err != nil {
		return "", err
	}
	return t.V4Sign(i.key, nil), nil
}

// Verify checks signature and expiry, returning the claims.
func (v *Verifier) Verify(token string) (Claims, error) {
	parser := paseto.NewParser()
	parser.AddRule(paseto.NotExpired())
	parsed, err := parser.ParseV4Public(v.key, token, nil)
	if err != nil {
		return Claims{}, fmt.Errorf("tokens: %w", err)
	}
	sub, err := parsed.GetSubject()
	if err != nil {
		return Claims{}, errors.New("tokens: missing subject")
	}
	userID, err := strconv.ParseInt(sub, 10, 64)
	if err != nil {
		return Claims{}, errors.New("tokens: bad subject")
	}
	var didStr, cellStr string
	if err := parsed.Get("did", &didStr); err != nil {
		return Claims{}, errors.New("tokens: missing device")
	}
	deviceID, err := strconv.ParseInt(didStr, 10, 64)
	if err != nil {
		return Claims{}, errors.New("tokens: bad device")
	}
	if err := parsed.Get("cell", &cellStr); err != nil {
		return Claims{}, errors.New("tokens: missing cell")
	}
	cell, err := strconv.Atoi(cellStr)
	if err != nil {
		return Claims{}, errors.New("tokens: bad cell")
	}
	iat, _ := parsed.GetIssuedAt()
	exp, _ := parsed.GetExpiration()
	return Claims{UserID: userID, DeviceID: deviceID, Cell: cell, IssuedAt: iat, Expires: exp}, nil
}
