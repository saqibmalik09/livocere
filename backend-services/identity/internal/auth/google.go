package auth

import (
	"context"
	"errors"
	"time"

	"google.golang.org/api/idtoken"
)

// googleVerifier validates Google ID tokens locally. The idtoken package
// caches Google's public certs, so the auth hot path makes no network call
// to Google — cert refresh happens rarely and off the critical moment.
type googleVerifier struct{}

// NewGoogleVerifier returns the production Google ID-token verifier.
func NewGoogleVerifier() GoogleVerifier { return googleVerifier{} }

func (googleVerifier) Verify(ctx context.Context, token string, audiences []string) (GoogleClaims, error) {
	// Bound the (rare) cert fetch so a Google outage cannot hang logins.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// Validate signature + expiry; audience is checked against our own list
	// below so multiple client IDs (Android, iOS, web) are all accepted.
	payload, err := idtoken.Validate(ctx, token, "")
	if err != nil {
		return GoogleClaims{}, err
	}
	if payload.Issuer != "accounts.google.com" && payload.Issuer != "https://accounts.google.com" {
		return GoogleClaims{}, errors.New("google: unexpected issuer")
	}
	allowed := false
	for _, aud := range audiences {
		if payload.Audience == aud {
			allowed = true
			break
		}
	}
	if !allowed {
		return GoogleClaims{}, errors.New("google: audience not allowed")
	}

	claims := GoogleClaims{UID: payload.Subject}
	if v, ok := payload.Claims["email"].(string); ok {
		claims.Email = v
	}
	switch v := payload.Claims["email_verified"].(type) {
	case bool:
		claims.EmailVerified = v
	case string:
		claims.EmailVerified = v == "true"
	}
	if v, ok := payload.Claims["name"].(string); ok {
		claims.Name = v
	}
	if claims.UID == "" {
		return GoogleClaims{}, errors.New("google: missing subject")
	}
	return claims, nil
}
