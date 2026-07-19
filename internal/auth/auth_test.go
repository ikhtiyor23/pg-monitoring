package auth

import (
	"testing"
	"time"
)

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("s3cret-pw")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !CheckPassword(hash, "s3cret-pw") {
		t.Error("CheckPassword returned false for the correct password")
	}
	if CheckPassword(hash, "wrong-pw") {
		t.Error("CheckPassword returned true for a wrong password")
	}
}

func TestIssueParseRoundTrip(t *testing.T) {
	secret := []byte("test-secret")
	tok, err := IssueToken(secret, "user@example.com", time.Hour)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	email, err := ParseToken(secret, tok)
	if err != nil {
		t.Fatalf("ParseToken: %v", err)
	}
	if email != "user@example.com" {
		t.Errorf("email = %q, want %q", email, "user@example.com")
	}
}

func TestExpiredTokenRejected(t *testing.T) {
	secret := []byte("test-secret")
	tok, err := IssueToken(secret, "user@example.com", -time.Minute)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	if _, err := ParseToken(secret, tok); err == nil {
		t.Error("ParseToken accepted an expired token")
	}
}

func TestTamperedTokenRejected(t *testing.T) {
	secret := []byte("test-secret")
	tok, err := IssueToken(secret, "user@example.com", time.Hour)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	// Flip the last character of the signature.
	b := []byte(tok)
	if b[len(b)-1] == 'A' {
		b[len(b)-1] = 'B'
	} else {
		b[len(b)-1] = 'A'
	}
	if _, err := ParseToken(secret, string(b)); err == nil {
		t.Error("ParseToken accepted a tampered token")
	}
}

func TestWrongSecretRejected(t *testing.T) {
	tok, err := IssueToken([]byte("secret-one"), "user@example.com", time.Hour)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	if _, err := ParseToken([]byte("secret-two"), tok); err == nil {
		t.Error("ParseToken accepted a token signed with a different secret")
	}
}
