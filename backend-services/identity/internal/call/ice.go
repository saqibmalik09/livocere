package call

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"strconv"
	"time"
)

// IceServer is one entry the phone hands to its peer connection.
type IceServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

// IceConfig is STUN plus time-limited TURN credentials.
//
// TURN uses coturn's `use-auth-secret` scheme: the username is
// "<unix expiry>:<user id>" and the password is HMAC-SHA1 of it under the
// shared secret. Nothing is stored on the TURN side per user, so relays are
// stateless and any node in the fleet accepts any credential we minted.
type IceConfig struct {
	Servers []IceServer `json:"servers"`
	// TTL tells the client when to refresh (GET /v1/calls/ice) so a long call
	// can ICE-restart onto fresh credentials.
	TTLSeconds int `json:"ttl_seconds"`
	// ReconnectGraceSeconds is the one number both ends use for "Reconnecting…"
	// before giving up, so neither side hangs on longer than the other.
	ReconnectGraceSeconds int `json:"reconnect_grace_seconds"`
	// RelayOnly forces TURN for privacy (the peer never learns this phone's IP).
	RelayOnly bool `json:"relay_only"`
}

// turnConfig is the operator's coturn fleet.
type turnConfig struct {
	Host   string
	Secret string
	TTL    time.Duration
	// TLSPort is the turns: listener (443 or 5349); 0 disables it.
	TLSPort int
}

// iceFor mints one client's ICE list. userID is in the username so an abusive
// relay session can be traced to an account without logging media addresses.
func (s *Service) iceFor(userID int64, relayOnly bool) IceConfig {
	cfg := IceConfig{
		TTLSeconds:            int(s.turn.TTL / time.Second),
		ReconnectGraceSeconds: int(s.reconnectGrace / time.Second),
		RelayOnly:             relayOnly,
	}
	if len(s.stun) > 0 {
		cfg.Servers = append(cfg.Servers, IceServer{URLs: s.stun})
	}
	if s.turn.Host == "" || s.turn.Secret == "" {
		return cfg
	}
	expiry := time.Now().Add(s.turn.TTL).Unix()
	username := strconv.FormatInt(expiry, 10) + ":" + strconv.FormatInt(userID, 10)
	mac := hmac.New(sha1.New, []byte(s.turn.Secret))
	mac.Write([]byte(username))
	cred := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	urls := []string{
		"turn:" + s.turn.Host + ":3478?transport=udp",
		"turn:" + s.turn.Host + ":3478?transport=tcp",
	}
	if s.turn.TLSPort > 0 {
		urls = append(urls, "turns:"+s.turn.Host+":"+strconv.Itoa(s.turn.TLSPort)+"?transport=tcp")
	}
	cfg.Servers = append(cfg.Servers, IceServer{URLs: urls, Username: username, Credential: cred})
	return cfg
}
