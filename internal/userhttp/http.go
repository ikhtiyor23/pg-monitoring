// Package userhttp exposes admin-only user management. It is mounted at
// /api/users by the router, which is also where the admin role requirement is
// applied, so every handler here can assume an admin caller.
package userhttp

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/ikhtiyor23/pg-monitoring/internal/auth"
	"github.com/ikhtiyor23/pg-monitoring/internal/httputil"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
)

// minPasswordLength is the shortest password an admin may set for someone
// else. bcrypt happily hashes anything; the limit is about the account, not
// the algorithm.
const minPasswordLength = 8

// RegisterUsers mounts the user handlers onto r using relative routes. The
// caller owns the mount prefix, authentication and the admin role gate.
func RegisterUsers(r chi.Router, s *store.Store) {
	h := &handlers{s: s}
	r.Get("/", h.list)
	r.Post("/", h.create)
	r.Put("/{id}", h.update)
	r.Delete("/{id}", h.delete)
}

type handlers struct {
	s *store.Store
}

func (h *handlers) list(w http.ResponseWriter, r *http.Request) {
	users, err := h.s.ListUsers(r.Context())
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, users)
}

func (h *handlers) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if !httputil.DecodeJSON(w, r, &body) {
		return
	}
	body.Email = strings.TrimSpace(body.Email)
	if err := validateCreate(body.Email, body.Password, body.Role); err != nil {
		httputil.WriteErr(w, http.StatusBadRequest, err.Error())
		return
	}

	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, "could not hash password")
		return
	}
	id, err := h.s.CreateUser(r.Context(), body.Email, hash, body.Role)
	if err != nil {
		writeStoreErr(w, err)
		return
	}

	// Re-read the row to include the database-generated created_at timestamp.
	// If the re-read fails (unlikely since we just committed), fall back to
	// a partial response: the user was genuinely created, and 500 would invite
	// the admin to retry and hit a 409 for an email that now exists.
	user, _, err := h.s.GetUserByEmail(r.Context(), body.Email)
	if err == nil {
		httputil.WriteJSON(w, http.StatusCreated, user)
		return
	}
	httputil.WriteJSON(w, http.StatusCreated, store.User{
		ID: id, Email: body.Email, Role: body.Role,
	})
}

func (h *handlers) update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var body struct {
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	if !httputil.DecodeJSON(w, r, &body) {
		return
	}
	if _, ok := auth.ParseRole(body.Role); !ok {
		httputil.WriteErr(w, http.StatusBadRequest, errBadRole.Error())
		return
	}
	// An empty password means "leave it alone"; a short one is a mistake worth
	// reporting rather than silently ignoring.
	if body.Password != "" && len(body.Password) < minPasswordLength {
		httputil.WriteErr(w, http.StatusBadRequest, errShortPassword.Error())
		return
	}

	hash := ""
	if body.Password != "" {
		var err error
		if hash, err = auth.HashPassword(body.Password); err != nil {
			httputil.WriteErr(w, http.StatusInternalServerError, "could not hash password")
			return
		}
	}
	if err := h.s.UpdateUser(r.Context(), id, body.Role, hash); err != nil {
		writeStoreErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	actor, _ := auth.UserFromContext(r.Context())
	if err := h.s.DeleteUser(r.Context(), id, actor.ID); err != nil {
		writeStoreErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var (
	errBadEmail      = errors.New("email is required")
	errShortPassword = errors.New("password must be at least 8 characters")
	errBadRole       = errors.New("role must be one of admin, operator, viewer")
)

// validateCreate checks a new user's fields before any hashing or SQL happens.
func validateCreate(email, password, role string) error {
	if email == "" || !strings.Contains(email, "@") {
		return errBadEmail
	}
	if len(password) < minPasswordLength {
		return errShortPassword
	}
	if _, ok := auth.ParseRole(role); !ok {
		return errBadRole
	}
	return nil
}

// writeStoreErr maps the store's sentinel errors onto status codes. The
// last-admin and self-delete rules are conflicts, not bad requests: the body
// was well formed and would be valid against a different set of rows.
func writeStoreErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrUserNotFound):
		httputil.WriteErr(w, http.StatusNotFound, "user not found")
	case errors.Is(err, store.ErrEmailTaken):
		httputil.WriteErr(w, http.StatusConflict, "that email is already registered")
	case errors.Is(err, store.ErrLastAdmin):
		httputil.WriteErr(w, http.StatusConflict, "this installation must keep at least one admin")
	case errors.Is(err, store.ErrSelfDelete):
		httputil.WriteErr(w, http.StatusConflict, "you cannot delete your own account")
	default:
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
	}
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httputil.WriteErr(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}
