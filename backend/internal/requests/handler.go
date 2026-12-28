package requests

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/auth"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

// Handler exposes HTTP endpoints for approval-based join requests.
type Handler struct {
	service *Service
}

// NewHandler creates a join requests HTTP handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes mounts authenticated join request endpoints onto mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, authMW func(http.Handler) http.Handler) {
	wrap := func(fn http.HandlerFunc) http.Handler {
		if authMW != nil {
			return authMW(fn)
		}
		return fn
	}
	mux.Handle("GET /api/v1/meetups/{id}/requests", wrap(h.handleListByMeetup))
	mux.Handle("POST /api/v1/meetups/{id}/requests", wrap(h.handleCreate))
	mux.Handle("POST /api/v1/requests/{id}/accept", wrap(h.handleAccept))
	mux.Handle("POST /api/v1/requests/{id}/reject", wrap(h.handleReject))
	mux.Handle("POST /api/v1/requests/{id}/cancel", wrap(h.handleCancel))
}

func (h *Handler) handleListByMeetup(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	meetupID := r.PathValue("id")
	statusFilter := r.URL.Query().Get("status")
	items, err := h.service.ListByMeetup(r.Context(), meetupID, caller.UserID, statusFilter)
	if err != nil {
		writeError(w, err)
		return
	}
	if items == nil {
		items = []domain.JoinRequest{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"requests": items})
}

func (h *Handler) handleCreate(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	meetupID := r.PathValue("id")
	var req struct {
		Message string `json:"message,omitempty"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, domain.ErrValidation)
			return
		}
	}
	created, err := h.service.Create(r.Context(), meetupID, caller.UserID, req.Message)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) handleAccept(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	res, err := h.service.Accept(r.Context(), r.PathValue("id"), caller.UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) handleReject(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	updated, err := h.service.Reject(r.Context(), r.PathValue("id"), caller.UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) handleCancel(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	updated, err := h.service.Cancel(r.Context(), r.PathValue("id"), caller.UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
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
	case errors.Is(err, domain.ErrMeetupFull):
		status = http.StatusConflict
		code = "meetup_full"
		msg = err.Error()
	case errors.Is(err, domain.ErrMeetupClosed):
		status = http.StatusConflict
		code = "meetup_closed"
		msg = err.Error()
	case errors.Is(err, domain.ErrAlreadyMember):
		status = http.StatusConflict
		code = "already_member"
		msg = err.Error()
	case errors.Is(err, domain.ErrDuplicateRequest):
		status = http.StatusConflict
		code = "duplicate_request"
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
