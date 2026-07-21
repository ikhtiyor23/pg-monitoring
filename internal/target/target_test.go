package target

import (
	"context"
	"net/url"
	"testing"
)

func TestDSNEscaping(t *testing.T) {
	tests := []struct {
		name     string
		host     string
		port     int
		dbname   string
		user     string
		password string
		sslmode  string
		wantUser string // expected password after unescaping
	}{
		{
			name:     "simple",
			host:     "localhost",
			port:     5432,
			dbname:   "postgres",
			user:     "admin",
			password: "secret",
			sslmode:  "disable",
			wantUser: "secret",
		},
		{
			name:     "special chars in password",
			host:     "db.example.com",
			port:     6432,
			dbname:   "app",
			user:     "svc",
			password: "p@ss:w/rd? #&=",
			sslmode:  "require",
			wantUser: "p@ss:w/rd? #&=",
		},
		{
			name:     "no sslmode",
			host:     "127.0.0.1",
			port:     5433,
			dbname:   "metrics",
			user:     "u",
			password: "x",
			sslmode:  "",
			wantUser: "x",
		},
		{
			name:     "verify-full sslmode",
			host:     "pg",
			port:     5432,
			dbname:   "d",
			user:     "user name",
			password: "pw",
			sslmode:  "verify-full",
			wantUser: "pw",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dsn := DSN(tt.host, tt.port, tt.dbname, tt.user, tt.password, tt.sslmode)

			u, err := url.Parse(dsn)
			if err != nil {
				t.Fatalf("DSN %q did not parse: %v", dsn, err)
			}
			if u.Scheme != "postgres" {
				t.Errorf("scheme = %q, want postgres", u.Scheme)
			}
			if got := u.Hostname(); got != tt.host {
				t.Errorf("host = %q, want %q", got, tt.host)
			}
			if got := u.Port(); got != "" && got != itoa(tt.port) {
				t.Errorf("port = %q, want %d", got, tt.port)
			}
			if got := u.User.Username(); got != tt.user {
				t.Errorf("user = %q, want %q", got, tt.user)
			}
			pw, _ := u.User.Password()
			if pw != tt.wantUser {
				t.Errorf("password = %q, want %q", pw, tt.wantUser)
			}
			if got := u.Query().Get("sslmode"); got != tt.sslmode {
				t.Errorf("sslmode = %q, want %q", got, tt.sslmode)
			}
			if u.Path != "/"+tt.dbname {
				t.Errorf("path = %q, want %q", u.Path, "/"+tt.dbname)
			}
		})
	}
}

func itoa(n int) string {
	// small helper to avoid importing strconv in the test
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func TestRegistryLoadDecryptAndCache(t *testing.T) {
	var loadCalls, decryptCalls int
	// DSN points at a port nothing listens on; pgxpool.New is lazy and does not
	// connect, so Get succeeds without a real database.
	load := func(ctx context.Context, id int64) (Target, error) {
		loadCalls++
		return Target{
			ID:          id,
			Host:        "127.0.0.1",
			Port:        1, // unroutable; never actually dialed
			DBName:      "d",
			Username:    "u",
			PasswordEnc: "ENC",
			SSLMode:     "disable",
		}, nil
	}
	decrypt := func(enc string) (string, error) {
		decryptCalls++
		if enc != "ENC" {
			t.Errorf("decrypt got %q, want ENC", enc)
		}
		return "plain", nil
	}

	reg := New(load, decrypt, DefaultPoolOptions())
	defer reg.CloseAll()

	ctx := context.Background()

	p1, err := reg.Get(ctx, 42)
	if err != nil {
		t.Fatalf("first Get: %v", err)
	}
	if p1 == nil {
		t.Fatal("first Get returned nil pool")
	}
	if loadCalls != 1 || decryptCalls != 1 {
		t.Fatalf("after first Get: loadCalls=%d decryptCalls=%d, want 1/1", loadCalls, decryptCalls)
	}

	// Second Get for the same id must hit the cache, not load/decrypt again.
	p2, err := reg.Get(ctx, 42)
	if err != nil {
		t.Fatalf("second Get: %v", err)
	}
	if p2 != p1 {
		t.Error("second Get returned a different pool; caching failed")
	}
	if loadCalls != 1 || decryptCalls != 1 {
		t.Fatalf("after cached Get: loadCalls=%d decryptCalls=%d, want 1/1", loadCalls, decryptCalls)
	}

	// Invalidate must evict, so the next Get re-loads.
	reg.Invalidate(42)
	if _, err := reg.Get(ctx, 42); err != nil {
		t.Fatalf("Get after Invalidate: %v", err)
	}
	if loadCalls != 2 || decryptCalls != 2 {
		t.Fatalf("after re-Get: loadCalls=%d decryptCalls=%d, want 2/2", loadCalls, decryptCalls)
	}
}

func TestRegistryInvalidateUnknownIsNoop(t *testing.T) {
	reg := New(
		func(ctx context.Context, id int64) (Target, error) { return Target{}, nil },
		func(enc string) (string, error) { return "", nil },
		DefaultPoolOptions(),
	)
	// Must not panic for an id that was never opened.
	reg.Invalidate(999)
}
