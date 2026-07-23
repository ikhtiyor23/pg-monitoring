// Package targethttp exposes CRUD and connectivity-test HTTP handlers for
// monitored targets. It assumes the router passed to RegisterTargets is already
// wrapped with authentication middleware by the caller.
package targethttp

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/ikhtiyor23/pg-monitoring/internal/auth"
	"github.com/ikhtiyor23/pg-monitoring/internal/crypto"
	"github.com/ikhtiyor23/pg-monitoring/internal/httputil"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/target"
)

// targetBody is the JSON request payload for create/update/test-unsaved.
type targetBody struct {
	Name              string `json:"name"`
	Host              string `json:"host"`
	Port              int    `json:"port"`
	DBName            string `json:"dbname"`
	Username          string `json:"username"`
	Password          string `json:"password"`
	SSLMode           string `json:"sslmode"`
	ScrapeIntervalSec int    `json:"scrape_interval_sec"`
	Enabled           bool   `json:"enabled"`
}

// toTarget copies the body's fields (excluding the password) into a Target.
func (b targetBody) toTarget() target.Target {
	return target.Target{
		Name:              b.Name,
		Host:              b.Host,
		Port:              b.Port,
		DBName:            b.DBName,
		Username:          b.Username,
		SSLMode:           b.SSLMode,
		ScrapeIntervalSec: b.ScrapeIntervalSec,
		Enabled:           b.Enabled,
	}
}

// testResult is the shared response shape for the connectivity endpoints.
type testResult struct {
	OK            bool   `json:"ok"`
	ServerVersion string `json:"server_version,omitempty"`
	Error         string `json:"error,omitempty"`
}

// targetWithStatus is a target plus the collector's view of it. Status is null
// for a target the collector has not attempted yet, which is different from a
// target that has been attempted and failed.
type targetWithStatus struct {
	target.Target
	Status *store.TargetStatus `json:"status"`
}

// RegisterTargets mounts the target handlers onto r using relative routes. The
// caller is responsible for authentication and for the mount prefix; the write
// routes add their own role requirement on top.
func RegisterTargets(r chi.Router, s *store.Store, c *crypto.Cipher, reg *target.Registry) {
	h := &handlers{s: s, c: c, reg: reg}

	r.Get("/", h.list)

	// Target CRUD is admin-only. The connectivity probes are grouped with it
	// because they take or use stored credentials and report whether a host is
	// reachable, which is not something a viewer needs.
	admin := r.With(auth.RequireRole(auth.RoleAdmin))
	admin.Post("/", h.create)
	admin.Put("/{id}", h.update)
	admin.Delete("/{id}", h.delete)
	admin.Post("/{id}/test", h.testExisting)
	admin.Post("/test", h.testUnsaved)
}

type handlers struct {
	s   *store.Store
	c   *crypto.Cipher
	reg *target.Registry
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httputil.WriteErr(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}

func (h *handlers) list(w http.ResponseWriter, r *http.Request) {
	targets, err := h.s.ListTargets(r.Context())
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	// One query for every status rather than one per target: the list is
	// rendered on every page load of the targets view.
	statuses, err := h.s.ListTargetStatus(r.Context())
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	out := make([]targetWithStatus, 0, len(targets))
	for _, t := range targets {
		row := targetWithStatus{Target: t}
		if st, ok := statuses[t.ID]; ok {
			s := st
			row.Status = &s
		}
		out = append(out, row)
	}
	httputil.WriteJSON(w, http.StatusOK, out)
}

func (h *handlers) create(w http.ResponseWriter, r *http.Request) {
	var body targetBody
	if !httputil.DecodeJSON(w, r, &body) {
		return
	}

	enc, err := h.c.Encrypt(body.Password)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, "encrypt password: "+err.Error())
		return
	}

	id, err := h.s.CreateTarget(r.Context(), body.toTarget(), enc)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	created, err := h.s.GetTarget(r.Context(), id)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, created)
}

func (h *handlers) update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	var body targetBody
	if !httputil.DecodeJSON(w, r, &body) {
		return
	}

	// Empty password means "keep existing"; only encrypt when one was supplied.
	var enc string
	if body.Password != "" {
		var err error
		enc, err = h.c.Encrypt(body.Password)
		if err != nil {
			httputil.WriteErr(w, http.StatusInternalServerError, "encrypt password: "+err.Error())
			return
		}
	}

	t := body.toTarget()
	t.ID = id
	if err := h.s.UpdateTarget(r.Context(), t, enc); err != nil {
		if errors.Is(err, store.ErrTargetNotFound) {
			httputil.WriteErr(w, http.StatusNotFound, "target not found")
			return
		}
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	h.reg.Invalidate(id)

	updated, err := h.s.GetTarget(r.Context(), id)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, updated)
}

func (h *handlers) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	if err := h.s.DeleteTarget(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrTargetNotFound) {
			httputil.WriteErr(w, http.StatusNotFound, "target not found")
			return
		}
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	h.reg.Invalidate(id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) testExisting(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	t, err := h.s.GetTarget(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrTargetNotFound) {
			httputil.WriteErr(w, http.StatusNotFound, "target not found")
			return
		}
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	password, err := h.c.Decrypt(t.PasswordEnc)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, "decrypt password: "+err.Error())
		return
	}

	dsn := target.DSN(t.Host, t.Port, t.DBName, t.Username, password, t.SSLMode)
	writeTestResult(w, r, dsn)
}

func (h *handlers) testUnsaved(w http.ResponseWriter, r *http.Request) {
	var body targetBody
	if !httputil.DecodeJSON(w, r, &body) {
		return
	}

	dsn := target.DSN(body.Host, body.Port, body.DBName, body.Username, body.Password, body.SSLMode)
	writeTestResult(w, r, dsn)
}

// writeTestResult runs TestConn against dsn and writes the {ok,...} response.
func writeTestResult(w http.ResponseWriter, r *http.Request, dsn string) {
	version, err := target.TestConn(r.Context(), dsn)
	if err != nil {
		httputil.WriteJSON(w, http.StatusOK, testResult{OK: false, Error: err.Error()})
		return
	}
	httputil.WriteJSON(w, http.StatusOK, testResult{OK: true, ServerVersion: version})
}
