// Package audithttp exposes the read side of the audit trail. Unlike the other
// handler packages it is mounted at the top level rather than under a target,
// because the trail outlives the targets it describes: an entry for a target
// that has since been deleted must still be readable.
//
// The router passed to RegisterAudit is assumed to be already wrapped with
// authentication middleware.
package audithttp

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/ikhtiyor23/pg-monitoring/internal/httputil"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
)

// RegisterAudit mounts the audit reader onto r using relative routes.
func RegisterAudit(r chi.Router, s *store.Store) {
	h := &handlers{s: s}
	r.Get("/", h.list)
}

type handlers struct {
	s *store.Store
}

// list returns the most recent entries, newest first. ?target=<id> narrows to
// one target; ?limit=<n> caps the page (the store clamps it).
func (h *handlers) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	var targetID *int64
	if v := q.Get("target"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			httputil.WriteErr(w, http.StatusBadRequest, "invalid target")
			return
		}
		targetID = &id
	}

	limit := 0 // 0 means "store default"
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			httputil.WriteErr(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = n
	}

	entries, err := h.s.ListAudit(r.Context(), targetID, limit)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, entries)
}
