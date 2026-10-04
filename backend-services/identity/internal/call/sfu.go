package call

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

// RoomGrant is what one identity may do in one room.
type RoomGrant struct {
	Room      string
	Identity  string // stable per user: the user id
	Name      string // display name the SFU echoes to others
	Publish   bool
	Subscribe bool
	// Hidden participants (recorders, moderators) are not listed to others.
	Hidden bool
	// Sources limits what a publisher may send ("camera", "microphone");
	// empty means every source. Enforced by the SFU, not the device.
	Sources []string
}

// RoomTokens mints join tokens for the media plane. This is the whole SFU
// surface the rest of the service sees: swapping the SFU is a new
// implementation of one method plus a deploy, never a protocol change.
type RoomTokens interface {
	// Token signs a grant valid for ttl. URL is where the phone connects.
	Token(g RoomGrant, ttl time.Duration) (token string, url string, err error)
}

// ErrSFUUnavailable is returned when no SFU is configured. One-to-one calls
// still work (they are peer to peer); group and live answer 503.
var ErrSFUUnavailable = errors.New("sfu: not configured")

// livekitTokens signs LiveKit access tokens: a compact JWS, HS256 under the
// API secret, with LiveKit's `video` grant claim. Done by hand because the
// token is ~40 lines and pulling the vendor SDK into identity would make its
// types visible above this file — the one thing the adapter exists to prevent.
type livekitTokens struct {
	url    string
	key    string
	secret []byte
}

func newLiveKit(url, key, secret string) RoomTokens {
	if url == "" || key == "" || secret == "" {
		return nil
	}
	return &livekitTokens{url: url, key: key, secret: []byte(secret)}
}

type lkVideoGrant struct {
	Room           string `json:"room"`
	RoomJoin       bool   `json:"roomJoin"`
	CanPublish     bool   `json:"canPublish"`
	CanSubscribe   bool   `json:"canSubscribe"`
	CanPublishData bool   `json:"canPublishData"`
	Hidden         bool   `json:"hidden,omitempty"`
	// CanPublishSources: LiveKit's per-source publish allow-list.
	CanPublishSources []string `json:"canPublishSources,omitempty"`
}

type lkClaims struct {
	Issuer    string       `json:"iss"`
	Subject   string       `json:"sub"`
	NotBefore int64        `json:"nbf"`
	Expires   int64        `json:"exp"`
	Name      string       `json:"name,omitempty"`
	Video     lkVideoGrant `json:"video"`
}

func (l *livekitTokens) Token(g RoomGrant, ttl time.Duration) (string, string, error) {
	if g.Room == "" || g.Identity == "" {
		return "", "", errors.New("sfu: room and identity are required")
	}
	now := time.Now()
	claims := lkClaims{
		Issuer: l.key, Subject: g.Identity, Name: g.Name,
		// A minute of skew tolerance: phone clocks drift and a token that is
		// "not yet valid" reads to the user as "call failed".
		NotBefore: now.Add(-time.Minute).Unix(),
		Expires:   now.Add(ttl).Unix(),
		Video: lkVideoGrant{
			Room: g.Room, RoomJoin: true,
			CanPublish: g.Publish, CanSubscribe: g.Subscribe, CanPublishData: g.Publish,
			Hidden: g.Hidden, CanPublishSources: g.Sources,
		},
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	body, err := json.Marshal(claims)
	if err != nil {
		return "", "", err
	}
	signing := header + "." + base64.RawURLEncoding.EncodeToString(body)
	mac := hmac.New(sha256.New, l.secret)
	mac.Write([]byte(signing))
	return signing + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), l.url, nil
}
