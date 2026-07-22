//go:build integration

package api_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ikhtiyor23/pg-monitoring/internal/api"
	"github.com/ikhtiyor23/pg-monitoring/internal/auth"
	"github.com/ikhtiyor23/pg-monitoring/internal/crypto"
	"github.com/ikhtiyor23/pg-monitoring/internal/selfstat"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/target"
	"github.com/ikhtiyor23/pg-monitoring/internal/testsupport"
)

var jwtSecret = []byte("integration-test-secret")

// newTestAPI brings up a migrated store and the real router over it.
func newTestAPI(t *testing.T) (http.Handler, *store.Store) {
	t.Helper()
	ctx := context.Background()

	st, err := store.Open(ctx, testsupport.StartTimescale(t))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	cipher, err := crypto.New([]byte(strings.Repeat("k", 32)))
	if err != nil {
		t.Fatalf("crypto.New: %v", err)
	}
	// Same wiring as cmd/api/main.go, minus the CORS origins and the metrics
	// listener, neither of which this test exercises.
	registry := target.New(st.GetTarget, cipher.Decrypt, target.PoolOptions{})
	t.Cleanup(registry.CloseAll)

	h := api.NewRouter(api.Deps{
		Store:     st,
		Cipher:    cipher,
		Registry:  registry,
		JWTSecret: jwtSecret,
		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		Stats:     selfstat.NewRegistry(),
	})
	return h, st
}

// tokenFor creates a user with the given role and returns a bearer token.
func tokenFor(t *testing.T, st *store.Store, email, role string) string {
	t.Helper()
	hash, err := auth.HashPassword("integration-pw")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if _, err := st.CreateUser(context.Background(), email, hash, role); err != nil {
		t.Fatalf("CreateUser %s: %v", email, err)
	}
	tok, err := auth.IssueToken(jwtSecret, email, time.Hour)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	return tok
}

func do(t *testing.T, h http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	r := httptest.NewRequest(method, path, rdr)
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestRolesGateWrites(t *testing.T) {
	h, st := newTestAPI(t)

	viewer := tokenFor(t, st, "viewer@example.com", "viewer")
	operator := tokenFor(t, st, "operator@example.com", "operator")
	admin := tokenFor(t, st, "admin@example.com", "admin")

	tests := []struct {
		name   string
		method string
		path   string
		token  string
		body   string
		want   int
	}{
		// Reads are open to everyone who is signed in.
		{"viewer lists targets", "GET", "/api/targets", viewer, "", http.StatusOK},

		// Target CRUD is admin-only. A viewer and an operator are refused
		// before the handler runs, so the 403 does not depend on the body.
		{"viewer creates a target", "POST", "/api/targets", viewer, `{"name":"x"}`, http.StatusForbidden},
		{"operator creates a target", "POST", "/api/targets", operator, `{"name":"x"}`, http.StatusForbidden},
		{"viewer updates a target", "PUT", "/api/targets/1", viewer, `{"name":"x"}`, http.StatusForbidden},
		{"operator updates a target", "PUT", "/api/targets/1", operator, `{"name":"x"}`, http.StatusForbidden},
		{"viewer deletes a target", "DELETE", "/api/targets/1", viewer, "", http.StatusForbidden},
		{"operator deletes a target", "DELETE", "/api/targets/1", operator, "", http.StatusForbidden},
		{"viewer tests an existing target", "POST", "/api/targets/1/test", viewer, "", http.StatusForbidden},
		{"operator tests an existing target", "POST", "/api/targets/1/test", operator, "", http.StatusForbidden},
		{"viewer tests an unsaved target", "POST", "/api/targets/test", viewer, `{"host":"x"}`, http.StatusForbidden},
		{"operator tests an unsaved target", "POST", "/api/targets/test", operator, `{"host":"x"}`, http.StatusForbidden},

		// Terminating a backend is operator-and-above. Target 1 does not
		// exist, so an authorised caller gets past the role gate and fails
		// later — anything other than 403 proves the gate let them through.
		{"viewer terminates", "POST", "/api/targets/1/sessions/123/terminate", viewer, "", http.StatusForbidden},
		{"viewer cancels", "POST", "/api/targets/1/sessions/123/cancel", viewer, "", http.StatusForbidden},
		{"viewer resets statements", "POST", "/api/targets/1/statements/reset", viewer, "", http.StatusForbidden},

		// EXPLAIN ANALYZE is refused for a viewer by the handler's own check.
		{"viewer explains with analyze", "POST", "/api/targets/1/explain", viewer,
			`{"query":"SELECT 1","analyze":true}`, http.StatusForbidden},

		// User management is admin-only.
		{"viewer lists users", "GET", "/api/users", viewer, "", http.StatusForbidden},
		{"operator lists users", "GET", "/api/users", operator, "", http.StatusForbidden},
		{"admin lists users", "GET", "/api/users", admin, "", http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := do(t, h, tt.method, tt.path, tt.token, tt.body)
			if w.Code != tt.want {
				t.Errorf("%s %s = %d, want %d (body: %s)",
					tt.method, tt.path, w.Code, tt.want, w.Body.String())
			}
		})
	}
}

func TestOperatorPassesTheRoleGate(t *testing.T) {
	h, st := newTestAPI(t)
	operator := tokenFor(t, st, "operator@example.com", "operator")

	// Target 1 does not exist, so none of these can succeed — but each must
	// fail for that reason rather than on the role, which is the whole
	// point: a suite that only checks refusals cannot detect an
	// operator-gated route that was mounted on the wrong router (i.e. never
	// gated at all), since an ungated route would also let the operator
	// through and this assertion would not notice. Asserting "not 403" here
	// pins that the gate itself is present and passable.
	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"terminate", "POST", "/api/targets/1/sessions/123/terminate", ""},
		{"cancel", "POST", "/api/targets/1/sessions/123/cancel", ""},
		{"reset statements", "POST", "/api/targets/1/statements/reset", ""},
		{"explain with analyze", "POST", "/api/targets/1/explain", `{"query":"SELECT 1","analyze":true}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := do(t, h, tt.method, tt.path, operator, tt.body)
			if w.Code == http.StatusForbidden {
				t.Errorf("operator was refused by the role gate: %s", w.Body.String())
			}
		})
	}
}

// TestAdminPassesTheTargetGates checks the allow side of the five admin-gated
// target routes. None of these can succeed: target 1 does not exist for the
// update/delete/test-existing routes, and the create/test-unsaved routes
// point at unreachable credentials. The only thing pinned here is that an
// admin gets past the role gate — anything other than 403 proves that.
func TestAdminPassesTheTargetGates(t *testing.T) {
	h, st := newTestAPI(t)
	admin := tokenFor(t, st, "admin@example.com", "admin")

	// Order matters: "create" is last so that, when it runs, it does not
	// hand target id 1 to the earlier subtests and invalidate the "target
	// does not exist" premise they rely on.
	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"update", "PUT", "/api/targets/1", `{"name":"x"}`},
		{"delete", "DELETE", "/api/targets/1", ""},
		{"test existing", "POST", "/api/targets/1/test", ""},
		{"test unsaved", "POST", "/api/targets/test", `{"host":"x"}`},
		{"create", "POST", "/api/targets", `{"name":"x"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := do(t, h, tt.method, tt.path, admin, tt.body)
			if w.Code == http.StatusForbidden {
				t.Errorf("admin was refused by the role gate: %s", w.Body.String())
			}
		})
	}
}

func TestDemotionTakesEffectWithoutANewToken(t *testing.T) {
	h, st := newTestAPI(t)
	// A second admin, so demoting the first is allowed.
	tokenFor(t, st, "other-admin@example.com", "admin")
	token := tokenFor(t, st, "demoted@example.com", "admin")

	if w := do(t, h, "GET", "/api/users", token, ""); w.Code != http.StatusOK {
		t.Fatalf("admin listing users = %d, want 200", w.Code)
	}

	var id int64
	if err := st.Pool.QueryRow(context.Background(),
		`SELECT id FROM app_users WHERE email = 'demoted@example.com'`).Scan(&id); err != nil {
		t.Fatalf("look up the user: %v", err)
	}
	if err := st.UpdateUser(context.Background(), id, "viewer", ""); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}

	// Same token, no re-login.
	if w := do(t, h, "GET", "/api/users", token, ""); w.Code != http.StatusForbidden {
		t.Errorf("after demotion = %d, want 403", w.Code)
	}
}
