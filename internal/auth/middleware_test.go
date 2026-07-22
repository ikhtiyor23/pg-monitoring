package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ikhtiyor23/pg-monitoring/internal/store"
)

// fakeLookup is a UserLookup backed by a map, so the middleware can be tested
// without a database.
type fakeLookup struct {
	roles map[string]string
}

func (f *fakeLookup) LookupUser(_ context.Context, email string) (int64, string, error) {
	role, ok := f.roles[email]
	if !ok {
		return 0, "", store.ErrUserNotFound
	}
	return 42, role, nil
}

// okHandler records the principal it saw and returns 200.
func okHandler(seen *User) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, ok := UserFromContext(r.Context()); ok {
			*seen = u
		}
		w.WriteHeader(http.StatusOK)
	})
}

func requestWithToken(t *testing.T, secret []byte, email string) *http.Request {
	t.Helper()
	tok, err := IssueToken(secret, email, time.Hour)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	r := httptest.NewRequest("GET", "/api/targets", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	return r
}

func TestRequireAuthPopulatesTheUser(t *testing.T) {
	secret := []byte("test-secret")
	lookup := &fakeLookup{roles: map[string]string{"op@example.com": "operator"}}

	var seen User
	h := RequireAuth(secret, lookup)(okHandler(&seen))

	w := httptest.NewRecorder()
	h.ServeHTTP(w, requestWithToken(t, secret, "op@example.com"))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if seen.ID != 42 || seen.Email != "op@example.com" || seen.Role != RoleOperator {
		t.Errorf("context user = %+v, want {42 op@example.com operator}", seen)
	}
}

func TestRequireAuthRejectsAUserDeletedSinceLogin(t *testing.T) {
	secret := []byte("test-secret")
	lookup := &fakeLookup{roles: map[string]string{}}

	h := RequireAuth(secret, lookup)(okHandler(&User{}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, requestWithToken(t, secret, "ghost@example.com"))

	// The token is valid; the account is gone. That is a 401, not a 403: the
	// caller has no identity at all any more.
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
}

func TestRequireAuthRejectsAnUnparseableRole(t *testing.T) {
	secret := []byte("test-secret")
	// A corrupted or legacy database row holds a role value the code does not
	// recognize. RequireAuth must fail closed and deny the request rather than
	// granting some default level of access.
	lookup := &fakeLookup{roles: map[string]string{"corrupted@example.com": "not-a-role"}}

	var seen User
	h := RequireAuth(secret, lookup)(okHandler(&seen))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, requestWithToken(t, secret, "corrupted@example.com"))

	// The token is valid and the account exists, but its role is unrecognized.
	// That is a 401: we cannot authenticate a principal with no valid role.
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
	// Verify the handler was not called.
	if seen.Email != "" {
		t.Errorf("handler was called with %+v, should not have been called", seen)
	}
}

func TestRequireRoleGates(t *testing.T) {
	secret := []byte("test-secret")
	lookup := &fakeLookup{roles: map[string]string{
		"viewer@example.com":   "viewer",
		"operator@example.com": "operator",
		"admin@example.com":    "admin",
	}}

	tests := []struct {
		email string
		min   Role
		want  int
	}{
		{"viewer@example.com", RoleViewer, http.StatusOK},
		{"viewer@example.com", RoleOperator, http.StatusForbidden},
		{"viewer@example.com", RoleAdmin, http.StatusForbidden},
		{"operator@example.com", RoleOperator, http.StatusOK},
		{"operator@example.com", RoleAdmin, http.StatusForbidden},
		{"admin@example.com", RoleAdmin, http.StatusOK},
	}
	for _, tt := range tests {
		var seen User
		h := RequireAuth(secret, lookup)(RequireRole(tt.min)(okHandler(&seen)))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, requestWithToken(t, secret, tt.email))
		if w.Code != tt.want {
			t.Errorf("%s against %s: status = %d, want %d", tt.email, tt.min, w.Code, tt.want)
		}
	}
}

func TestRequireRoleWithoutRequireAuthIsForbidden(t *testing.T) {
	// A wiring mistake — RequireRole mounted on a group that is not behind
	// RequireAuth — must deny rather than let the request through with the
	// zero-value role.
	h := RequireRole(RoleViewer)(okHandler(&User{}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/targets", nil))
	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", w.Code)
	}
}
