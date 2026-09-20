package password

import "testing"

func TestHashAndVerify(t *testing.T) {
	hash, err := Hash("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify("correct horse battery", hash); err != nil {
		t.Fatalf("verify should pass: %v", err)
	}
	if err := Verify("wrong password!", hash); err != ErrMismatch {
		t.Fatalf("want ErrMismatch, got %v", err)
	}
}

func TestPolicy(t *testing.T) {
	if _, err := Hash("short"); err != ErrPolicy {
		t.Fatalf("short password should fail policy, got %v", err)
	}
	if err := CheckPolicy(string(make([]byte, 200))); err != ErrPolicy {
		t.Fatal("oversized password should fail policy")
	}
}

func TestHashesAreSalted(t *testing.T) {
	a, _ := Hash("same password")
	b, _ := Hash("same password")
	if a == b {
		t.Fatal("two hashes of the same password must differ (salt)")
	}
}

func TestMalformedHash(t *testing.T) {
	if err := Verify("anything", "$bcrypt$nope"); err == nil {
		t.Fatal("malformed hash must not verify")
	}
}
