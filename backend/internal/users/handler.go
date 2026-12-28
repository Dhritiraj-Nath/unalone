package users

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/auth"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

// Handler exposes HTTP endpoints for user profiles and account deletion.
type Handler struct {
	service *Service
}

// NewHandler creates a users HTTP handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes mounts authenticated user endpoints onto mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, authMW func(http.Handler) http.Handler) {
	wrap := func(fn http.HandlerFunc) http.Handler {
		if authMW != nil {
			return authMW(fn)
		}
		return fn
	}
	mux.Handle("GET /api/v1/users/me", wrap(h.handleGetMe))
	mux.Handle("PATCH /api/v1/users/me", wrap(h.handleUpdateMe))
	mux.Handle("DELETE /api/v1/users/me", wrap(h.handleDeleteMe))
	mux.Handle("GET /api/v1/users/{id}", wrap(h.handleGetByID))
}

func (h *Handler) handleGetMe(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	user, err := h.service.GetMe(r.Context(), caller.UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *Handler) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	var req UpdateProfileInput
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	user, err := h.service.UpdateMe(r.Context(), caller.UserID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (h *Handler) handleDeleteMe(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	if err := h.service.DeleteMe(r.Context(), caller.UserID); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *Handler) handleGetByID(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	targetID := r.PathValue("id")
	profile, err := h.service.GetPublicProfile(r.Context(), caller.UserID, targetID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	code := "internal_error"
	msg := "internal server error"

	switch {
	case errors.Is(err, domain.ErrValidation):
		status = http.StatusBadRequest
		code = "validation_error"
		msg = err.Error()
	case errors.Is(err, domain.ErrUnauthorized):
		status = http.StatusUnauthorized
		code = "unauthorized"
		msg = err.Error()
	case errors.Is(err, domain.ErrBlocked):
		status = http.StatusForbidden
		code = "blocked"
		msg = err.Error()
	case errors.Is(err, domain.ErrForbidden):
		status = http.StatusForbidden
		code = "forbidden"
		msg = err.Error()
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
		code = "not_found"
		msg = err.Error()
	case errors.Is(err, domain.ErrConflict):
		status = http.StatusConflict
		code = "conflict"
		msg = err.Error()
	}

	writeJSON(w, status, map[string]string{
		"code":  code,
		"error": msg,
	})
}
