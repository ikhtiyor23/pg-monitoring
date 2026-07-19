package crypto

import (
	"crypto/rand"
	"io"
	"testing"
)

func newKey(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, k); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	c, err := New(newKey(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"", "hunter2", "postgres://u:p@host:5432/db"} {
		enc, err := c.Encrypt(secret)
		if err != nil {
			t.Fatalf("encrypt: %v", err)
		}
		if enc == secret && secret != "" {
			t.Fatal("ciphertext equals plaintext")
		}
		dec, err := c.Decrypt(enc)
		if err != nil {
			t.Fatalf("decrypt: %v", err)
		}
		if dec != secret {
			t.Fatalf("round trip mismatch: got %q want %q", dec, secret)
		}
	}
}

func TestEncryptNonceUnique(t *testing.T) {
	c, _ := New(newKey(t))
	a, _ := c.Encrypt("same")
	b, _ := c.Encrypt("same")
	if a == b {
		t.Fatal("nonce reuse: identical ciphertext for identical plaintext")
	}
}

func TestNewRejectsBadKey(t *testing.T) {
	if _, err := New(make([]byte, 16)); err == nil {
		t.Fatal("expected error for 16-byte key")
	}
}

func TestDecryptRejectsTampered(t *testing.T) {
	c, _ := New(newKey(t))
	enc, _ := c.Encrypt("secret")
	// Flip a byte in the middle.
	b := []byte(enc)
	b[len(b)/2] ^= 0x01
	if _, err := c.Decrypt(string(b)); err == nil {
		t.Fatal("expected auth failure on tampered ciphertext")
	}
}
