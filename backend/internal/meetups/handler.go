package meetups

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/auth"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

// Handler exposes HTTP endpoints for meetups and discovery.
type Handler struct {
	service *Service
}

// NewHandler creates a meetups HTTP handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// RegisterRoutes mounts authenticated meetup endpoints onto mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, authMW func(http.Handler) http.Handler) {
	wrap := func(fn http.HandlerFunc) http.Handler {
		if authMW != nil {
			return authMW(fn)
		}
		return fn
	}
	mux.Handle("POST /api/v1/meetups", wrap(h.handleCreate))
	mux.Handle("GET /api/v1/meetups/nearby", wrap(h.handleNearby))
	mux.Handle("GET /api/v1/meetups/{id}", wrap(h.handleGetByID))
	mux.Handle("PATCH /api/v1/meetups/{id}", wrap(h.handleUpdate))
	mux.Handle("POST /api/v1/meetups/{id}/close", wrap(h.handleClose))
	mux.Handle("POST /api/v1/meetups/{id}/confirm", wrap(h.handleConfirm))
	mux.Handle("POST /api/v1/meetups/{id}/join", wrap(h.handleJoin))
	mux.Handle("POST /api/v1/meetups/{id}/leave", wrap(h.handleLeave))
}

func (h *Handler) handleCreate(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	var req CreateInput
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	view, err := h.service.Create(r.Context(), caller.UserID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

func (h *Handler) handleNearby(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	q := r.URL.Query()
	latStr := q.Get("lat")
	lngStr := q.Get("lng")
	if latStr == "" || lngStr == "" {
		writeError(w, domain.ErrValidation)
		return
	}
	lat, err := strconv.ParseFloat(latStr, 64)
	if err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	lng, err := strconv.ParseFloat(lngStr, 64)
	if err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	var radiusKm float64
	if rs := q.Get("radius_km"); rs != "" {
		radiusKm, err = strconv.ParseFloat(rs, 64)
		if err != nil {
			writeError(w, domain.ErrValidation)
			return
		}
	}
	var limit int
	if ls := q.Get("limit"); ls != "" {
		limit, err = strconv.Atoi(ls)
		if err != nil {
			writeError(w, domain.ErrValidation)
			return
		}
	}

	items, err := h.service.Nearby(r.Context(), caller.UserID, NearbyQuery{
		Lng:      lng,
		Lat:      lat,
		RadiusKm: radiusKm,
		Category: q.Get("category"),
		Limit:    limit,
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"meetups": items})
}

func (h *Handler) handleGetByID(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	view, err := h.service.GetByID(r.Context(), r.PathValue("id"), caller.UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) handleUpdate(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	var req UpdateInput
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, domain.ErrValidation)
		return
	}
	view, err := h.service.Update(r.Context(), r.PathValue("id"), caller.UserID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) handleClose(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	view, err := h.service.Close(r.Context(), r.PathValue("id"), caller.UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) handleConfirm(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	view, err := h.service.Confirm(r.Context(), r.PathValue("id"), caller.UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (h *Handler) handleJoin(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	meetup, participant, err := h.service.JoinOpen(r.Context(), r.PathValue("id"), caller.UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"meetup":      meetup,
		"participant": participant,
	})
}

func (h *Handler) handleLeave(w http.ResponseWriter, r *http.Request) {
	caller, ok := auth.CurrentUser(r.Context())
	if !ok {
		writeError(w, domain.ErrUnauthorized)
		return
	}
	meetup, err := h.service.Leave(r.Context(), r.PathValue("id"), caller.UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"meetup": meetup,
	})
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
	case errors.Is(err, domain.ErrCreatorMustClose):
		status = http.StatusConflict
		code = "creator_must_close"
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
