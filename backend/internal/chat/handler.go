package chat

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
	"github.com/gorilla/websocket"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

// Handler exposes REST history/send endpoints and the authenticated /ws endpoint.
type Handler struct {
	service  *Service
	hub      *Hub
	auth     domain.Authenticator
	upgrader websocket.Upgrader
	logger   *slog.Logger
}

// NewHandler constructs a chat HTTP & WebSocket handler.
func NewHandler(service *Service, hub *Hub, auth domain.Authenticator, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		service: service,
		hub:     hub,
		auth:    auth,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			// Native mobile clients omit Origin; browser requests must match Host exactly.
			CheckOrigin: func(r *http.Request) bool {
				origin := r.Header.Get("Origin")
				if origin == "" {
					return true
				}
				u, err := url.Parse(origin)
				if err != nil || u.Host == "" {
					return false
				}
				return strings.EqualFold(u.Host, r.Host)
			},
		},
		logger: logger,
	}
}

// SetCheckOrigin overrides the WebSocket origin validator (useful for explicit web allowlists).
func (h *Handler) SetCheckOrigin(fn func(r *http.Request) bool) {
	if fn != nil {
		h.upgrader.CheckOrigin = fn
	}
}

// RegisterRoutes mounts chat REST and WebSocket routes onto mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/meetups/{id}/messages", h.ListMessages)
	mux.HandleFunc("POST /api/v1/meetups/{id}/messages", h.SendMessage)
	mux.HandleFunc("GET /ws", h.ServeWS)
}

type listMessagesResponse struct {
	MeetupID string           `json:"meetup_id"`
	Messages []domain.Message `json:"messages"`
}

// ListMessages handles GET /api/v1/meetups/{id}/messages for reconnect recovery and history.
func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	userID, err := h.authenticateBearer(r)
	if err != nil {
		writeError(w, domain.ErrUnauthorized)
		return
	}

	meetupID := strings.TrimSpace(r.PathValue("id"))
	if meetupID == "" {
		writeJSONError(w, http.StatusBadRequest, "meetup id is required")
		return
	}

	var since *time.Time
	if rawSince := strings.TrimSpace(r.URL.Query().Get("since")); rawSince != "" {
		parsed, err := time.Parse(time.RFC3339Nano, rawSince)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid since timestamp")
			return
		}
		utc := parsed.UTC()
		since = &utc
	}

	limit := DefaultHistoryLimit
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			writeJSONError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = parsed
	}

	messages, err := h.service.ListHistory(r.Context(), meetupID, userID, since, limit)
	if err != nil {
		h.handleServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, listMessagesResponse{
		MeetupID: meetupID,
		Messages: messages,
	})
}

// SendMessage handles POST /api/v1/meetups/{id}/messages.
func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	userID, err := h.authenticateBearer(r)
	if err != nil {
		writeError(w, domain.ErrUnauthorized)
		return
	}

	meetupID := strings.TrimSpace(r.PathValue("id"))
	if meetupID == "" {
		writeJSONError(w, http.StatusBadRequest, "meetup id is required")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	var input SendMessageInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil && !errors.Is(err, io.EOF) {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	msg, err := h.service.SendMessage(r.Context(), meetupID, userID, input)
	if err != nil {
		h.handleServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, msg)
}

// ServeWS handles GET /ws?token=...&meetup_id=...
// Authenticates the caller and verifies meetup membership BEFORE upgrading the connection.
func (h *Handler) ServeWS(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	if token == "" {
		token = extractBearerToken(r.Header.Get("Authorization"))
	}
	if token == "" {
		writeError(w, domain.ErrUnauthorized)
		return
	}

	userID, _, err := h.auth.VerifyAccessToken(token)
	if err != nil || strings.TrimSpace(userID) == "" {
		writeError(w, domain.ErrUnauthorized)
		return
	}

	meetupID := strings.TrimSpace(r.URL.Query().Get("meetup_id"))
	if meetupID == "" {
		writeJSONError(w, http.StatusBadRequest, "meetup_id is required")
		return
	}

	if _, err := h.service.AuthorizeSubscription(r.Context(), meetupID, userID); err != nil {
		h.handleServiceError(w, err)
		return
	}

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		h.logger.Warn("websocket upgrade failed", "meetup_id", meetupID, "error", err)
		return
	}

	client := h.hub.Subscribe(meetupID, userID, conn)
	if client == nil {
		_ = conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseServiceRestart, "server shutting down"),
			time.Now().Add(time.Second),
		)
		_ = conn.Close()
		return
	}

	go client.WritePump(defaultWriteTimeout, defaultPingPeriod)
	go client.ReadPump(h.hub, func(raw []byte) {
		var input SendMessageInput
		if err := json.Unmarshal(raw, &input); err != nil {
			h.sendWSError(client, "invalid message payload")
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := h.service.SendMessage(ctx, meetupID, userID, input); err != nil {
			h.sendWSError(client, err.Error())
		}
	}, defaultMaxMessageSize, defaultPongWait)
}

func (h *Handler) sendWSError(client *Client, msg string) {
	payload, err := json.Marshal(map[string]string{
		"type":  "error",
		"error": msg,
	})
	if err != nil {
		return
	}
	client.enqueue(payload)
}

func (h *Handler) authenticateBearer(r *http.Request) (string, error) {
	token := extractBearerToken(r.Header.Get("Authorization"))
	if token == "" {
		return "", domain.ErrUnauthorized
	}
	userID, _, err := h.auth.VerifyAccessToken(token)
	if err != nil || strings.TrimSpace(userID) == "" {
		return "", domain.ErrUnauthorized
	}
	return userID, nil
}

func extractBearerToken(header string) string {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

func (h *Handler) handleServiceError(w http.ResponseWriter, err error) {
	if errors.Is(err, domain.ErrUnauthorized) ||
		errors.Is(err, domain.ErrForbidden) ||
		errors.Is(err, domain.ErrBlocked) ||
		errors.Is(err, domain.ErrNotFound) ||
		errors.Is(err, domain.ErrMeetupClosed) ||
		errors.Is(err, domain.ErrConflict) ||
		errors.Is(err, domain.ErrValidation) ||
		errors.Is(err, domain.ErrRateLimited) {
		writeError(w, err)
		return
	}
	h.logger.Error("unexpected chat handler error", "error", err)
	writeJSONError(w, http.StatusInternalServerError, "internal server error")
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		writeJSONError(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, domain.ErrForbidden):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, domain.ErrBlocked):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, domain.ErrNotFound):
		writeJSONError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrMeetupClosed):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, domain.ErrConflict):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, domain.ErrValidation):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrRateLimited):
		writeJSONError(w, http.StatusTooManyRequests, err.Error())
	default:
		writeJSONError(w, http.StatusInternalServerError, "internal server error")
	}
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
