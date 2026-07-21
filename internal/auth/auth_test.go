package auth

import (
	"strings"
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
	// Flip the FIRST character of the signature segment. The last character
	// must not be used: an HS256 signature is 32 bytes, which base64url-encodes
	// to 43 characters whose final character carries only 4 significant bits.
	// Flipping its two low padding bits leaves the decoded signature bytes
	// identical, so the token still verifies and the test would pass vacuously.
	dot := strings.LastIndexByte(tok, '.')
	if dot < 0 || dot == len(tok)-1 {
		t.Fatalf("IssueToken produced a token with no signature segment: %q", tok)
	}
	b := []byte(tok)
	if b[dot+1] == 'A' {
		b[dot+1] = 'B'
	} else {
		b[dot+1] = 'A'
	}
	if string(b) == tok {
		t.Fatal("tampering did not change the token")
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
