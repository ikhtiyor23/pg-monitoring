package authhttp

import (
	"net/http/httptest"
	"testing"
)

func TestClientKeyStripsPort(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		want       string
	}{
		// The whole point: two attempts from one client arrive on different
		// ephemeral ports and must land in the same throttle bucket.
		{"ipv4 with port", "203.0.113.7:54321", "203.0.113.7"},
		{"same ip other port", "203.0.113.7:54322", "203.0.113.7"},
		{"ipv6 with port", "[2001:db8::1]:443", "2001:db8::1"},
		// RealIP rewrites RemoteAddr to a bare address; keep it usable.
		{"bare address", "203.0.113.7", "203.0.113.7"},
		{"empty", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/login", nil)
			r.RemoteAddr = tt.remoteAddr
			if got := clientKey(r); got != tt.want {
				t.Errorf("clientKey(%q) = %q, want %q", tt.remoteAddr, got, tt.want)
			}
		})
	}
}

func TestClientKeyGroupsPortsTogether(t *testing.T) {
	a := httptest.NewRequest("POST", "/login", nil)
	a.RemoteAddr = "198.51.100.4:1111"
	b := httptest.NewRequest("POST", "/login", nil)
	b.RemoteAddr = "198.51.100.4:2222"

	if clientKey(a) != clientKey(b) {
		t.Errorf("same client on two ports produced different keys: %q vs %q",
			clientKey(a), clientKey(b))
	}
}
