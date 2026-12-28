package safety

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

const maxRequestBodyBytes = 64 << 10 // 64 KiB

// Handler exposes HTTP endpoints for user blocks, report submission, and moderator review.
type Handler struct {
	svc     *Service
	auth    domain.Authenticator
	limiter *RateLimiter
}

// NewHandler creates a safety HTTP Handler.
// limiter may be nil to disable per-handler rate limiting.
func NewHandler(svc *Service, auth domain.Authenticator, limiter *RateLimiter) *Handler {
	return &Handler{
		svc:     svc,
		auth:    auth,
		limiter: limiter,
	}
}

// RegisterRoutes mounts the safety and moderator report-review endpoints onto mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/users/{id}/block", h.BlockUser)
	mux.HandleFunc("DELETE /api/v1/users/{id}/block", h.UnblockUser)
	mux.HandleFunc("POST /api/v1/reports", h.SubmitReport)
	mux.HandleFunc("GET /api/v1/admin/reports", h.ListReports)
	mux.HandleFunc("GET /api/v1/admin/reports/{id}", h.GetReport)
	mux.HandleFunc("PATCH /api/v1/admin/reports/{id}", h.ReviewReport)
}

// BlockUser handles POST /api/v1/users/{id}/block.
func (h *Handler) BlockUser(w http.ResponseWriter, r *http.Request) {
	callerID, _, err := h.authenticate(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if !h.allow(w, RouteDefault, callerID) {
		return
	}

	targetID := r.PathValue("id")
	block, err := h.svc.BlockUser(r.Context(), callerID, targetID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, block)
}

// UnblockUser handles DELETE /api/v1/users/{id}/block.
func (h *Handler) UnblockUser(w http.ResponseWriter, r *http.Request) {
	callerID, _, err := h.authenticate(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if !h.allow(w, RouteDefault, callerID) {
		return
	}

	targetID := r.PathValue("id")
	if err := h.svc.UnblockUser(r.Context(), callerID, targetID); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// SubmitReport handles POST /api/v1/reports.
func (h *Handler) SubmitReport(w http.ResponseWriter, r *http.Request) {
	callerID, _, err := h.authenticate(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if !h.allow(w, RouteReports, callerID) {
		return
	}

	var in SubmitReportInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeDecodeError(w, err)
		return
	}

	report, err := h.svc.SubmitReport(r.Context(), callerID, in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, report)
}

// ListReports handles GET /api/v1/admin/reports (moderators only).
func (h *Handler) ListReports(w http.ResponseWriter, r *http.Request) {
	callerID, role, err := h.authenticate(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if !h.allow(w, RouteDefault, callerID) {
		return
	}

	q := r.URL.Query()
	filter := ReportFilter{
		Status:     domain.ReportStatus(q.Get("status")),
		TargetType: q.Get("target_type"),
		TargetID:   q.Get("target_id"),
	}
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, fmt.Errorf("%w: limit must be an integer", domain.ErrValidation))
			return
		}
		filter.Limit = limit
	}
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		offset, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, fmt.Errorf("%w: offset must be an integer", domain.ErrValidation))
			return
		}
		filter.Offset = offset
	}

	reports, err := h.svc.ListReports(r.Context(), callerID, role, filter)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": reports})
}

// GetReport handles GET /api/v1/admin/reports/{id} (moderators only).
func (h *Handler) GetReport(w http.ResponseWriter, r *http.Request) {
	callerID, role, err := h.authenticate(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if !h.allow(w, RouteDefault, callerID) {
		return
	}

	reportID := r.PathValue("id")
	report, err := h.svc.GetReport(r.Context(), callerID, role, reportID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

// ReviewReport handles PATCH /api/v1/admin/reports/{id} (moderators only).
func (h *Handler) ReviewReport(w http.ResponseWriter, r *http.Request) {
	callerID, role, err := h.authenticate(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if !h.allow(w, RouteDefault, callerID) {
		return
	}

	var in ReviewReportInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeDecodeError(w, err)
		return
	}

	reportID := r.PathValue("id")
	report, err := h.svc.ReviewReport(r.Context(), callerID, role, reportID, in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) authenticate(r *http.Request) (string, domain.UserRole, error) {
	if h.auth == nil {
		return "", "", domain.ErrUnauthorized
	}
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", "", domain.ErrUnauthorized
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "", "", domain.ErrUnauthorized
	}

	userID, role, err := h.auth.VerifyAccessToken(token)
	if err != nil {
		return "", "", domain.ErrUnauthorized
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return "", "", domain.ErrUnauthorized
	}
	return userID, role, nil
}

func (h *Handler) allow(w http.ResponseWriter, class RouteClass, key string) bool {
	if h.limiter == nil {
		return true
	}
	res := h.limiter.Allow(class, key)
	writeRateLimitHeaders(w, res)
	if !res.Allowed {
		writeRateLimitExceeded(w, res)
		return false
	}
	return true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	// Ensure no unexpected trailing JSON tokens follow the object.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("%w: request body must contain a single JSON object", domain.ErrValidation)
	}
	return nil
}

func writeDecodeError(w http.ResponseWriter, err error) {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body too large"})
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	msg := "internal server error"

	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		status = http.StatusUnauthorized
		msg = err.Error()
	case errors.Is(err, domain.ErrForbidden), errors.Is(err, domain.ErrBlocked):
		status = http.StatusForbidden
		msg = err.Error()
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
		msg = err.Error()
	case errors.Is(err, domain.ErrConflict):
		status = http.StatusConflict
		msg = err.Error()
	case errors.Is(err, domain.ErrValidation):
		status = http.StatusBadRequest
		msg = err.Error()
	case errors.Is(err, domain.ErrRateLimited):
		status = http.StatusTooManyRequests
		msg = err.Error()
	}

	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
