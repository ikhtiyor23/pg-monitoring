package queryhttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ikhtiyor23/pg-monitoring/internal/auth"
)

// A viewer's EXPLAIN ANALYZE must be refused before anything is parsed or any
// connection to the target is opened, which is why this test can run against a
// zero-value handlers with no store and no registry.
func TestExplainAnalyzeRequiresOperator(t *testing.T) {
	h := &handlers{}

	r := httptest.NewRequest("POST", "/1/explain",
		strings.NewReader(`{"query":"SELECT 1","analyze":true}`))
	r = r.WithContext(auth.ContextWithUser(r.Context(), auth.User{
		ID: 1, Email: "viewer@example.com", Role: auth.RoleViewer,
	}))

	w := httptest.NewRecorder()
	h.explain(w, r)

	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403 (body: %s)", w.Code, w.Body.String())
	}
}

// Plain EXPLAIN is a viewer action, so a viewer must get past the role check.
// It cannot succeed here — there is no registry — but it must not be a 403.
func TestPlainExplainAllowedForViewer(t *testing.T) {
	h := &handlers{}

	r := httptest.NewRequest("POST", "/1/explain",
		strings.NewReader(`{"query":"SELECT 1","analyze":false}`))
	r = r.WithContext(auth.ContextWithUser(r.Context(), auth.User{
		ID: 1, Email: "viewer@example.com", Role: auth.RoleViewer,
	}))

	w := httptest.NewRecorder()
	h.explain(w, r)

	if w.Code == http.StatusForbidden {
		t.Errorf("plain EXPLAIN was refused for a viewer: %s", w.Body.String())
	}
}
