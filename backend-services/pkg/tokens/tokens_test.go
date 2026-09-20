package tokens

import (
	"testing"
	"time"
)

func TestIssueAndVerify(t *testing.T) {
	seed, err := NewSeed()
	if err != nil {
		t.Fatal(err)
	}
	issuer, err := NewIssuer(seed)
	if err != nil {
		t.Fatal(err)
	}
	token, err := issuer.Issue(12345, 678, 3, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	claims, err := issuer.Verifier().Verify(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != 12345 || claims.DeviceID != 678 || claims.Cell != 3 {
		t.Fatalf("claims mismatch: %+v", claims)
	}
}

func TestExpiredRejected(t *testing.T) {
	seed, _ := NewSeed()
	issuer, _ := NewIssuer(seed)
	token, _ := issuer.Issue(1, 1, 0, time.Now().Add(-time.Hour))
	if _, err := issuer.Verifier().Verify(token); err == nil {
		t.Fatal("expired token must be rejected")
	}
}

func TestWrongKeyRejected(t *testing.T) {
	seedA, _ := NewSeed()
	seedB, _ := NewSeed()
	issuerA, _ := NewIssuer(seedA)
	issuerB, _ := NewIssuer(seedB)
	token, _ := issuerA.Issue(1, 1, 0, time.Now())
	if _, err := issuerB.Verifier().Verify(token); err == nil {
		t.Fatal("token signed by A must not verify with B's key")
	}
}

func TestVerifierFromPublicHex(t *testing.T) {
	seed, _ := NewSeed()
	issuer, _ := NewIssuer(seed)
	verifier, err := NewVerifier(issuer.PublicHex())
	if err != nil {
		t.Fatal(err)
	}
	token, _ := issuer.Issue(9, 9, 1, time.Now())
	if _, err := verifier.Verify(token); err != nil {
		t.Fatalf("gateway-style verify failed: %v", err)
	}
}

func TestTamperedRejected(t *testing.T) {
	seed, _ := NewSeed()
	issuer, _ := NewIssuer(seed)
	token, _ := issuer.Issue(1, 1, 0, time.Now())
	tampered := token[:len(token)-4] + "AAAA"
	if _, err := issuer.Verifier().Verify(tampered); err == nil {
		t.Fatal("tampered token must be rejected")
	}
}
