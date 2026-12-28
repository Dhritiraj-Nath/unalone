package notifications

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

const (
	maxDeviceTokenLength = 4096
	maxRequestBodyBytes  = 64 << 10 // 64 KiB
)

var allowedPlatforms = map[string]struct{}{
	"ios":     {},
	"android": {},
	"web":     {},
}

// sensitiveDataKeys are stripped from push payloads/logs to prevent leaking private venue details.
var sensitiveDataKeys = map[string]struct{}{
	"lat":           {},
	"lng":           {},
	"lon":           {},
	"latitude":      {},
	"longitude":     {},
	"coordinates":   {},
	"point":         {},
	"exact_venue":   {},
	"address":       {},
	"venue_address": {},
	"venue_notes":   {},
}

// DeviceStore persists user FCM device tokens.
type DeviceStore interface {
	SaveDevice(ctx context.Context, device domain.DeviceToken) (domain.DeviceToken, error)
	DeleteDevice(ctx context.Context, id, userID string) error
	ListDevicesByUser(ctx context.Context, userID string) ([]domain.DeviceToken, error)
}

// PushMessage represents a privacy-safe notification payload.
type PushMessage struct {
	Title    string            `json:"title"`
	Body     string            `json:"body"`
	Event    string            `json:"event"`
	MeetupID string            `json:"meetup_id,omitempty"`
	Data     map[string]string `json:"data,omitempty"`
}

// Notifier delivers push notifications (e.g., Firebase Cloud Messaging).
type Notifier interface {
	Send(ctx context.Context, tokens []domain.DeviceToken, msg PushMessage) error
}

// FCMStubNotifier is a pluggable development/test FCM implementation.
// It logs ONLY non-sensitive operational metadata and never logs device tokens,
// message contents, exact venue addresses, or coordinates.
type FCMStubNotifier struct {
	logger    *slog.Logger
	sentCount atomic.Int64
}

var _ Notifier = (*FCMStubNotifier)(nil)

// NewFCMStubNotifier constructs a safe logging FCM stub notifier.
func NewFCMStubNotifier(logger *slog.Logger) *FCMStubNotifier {
	if logger == nil {
		logger = slog.Default()
	}
	return &FCMStubNotifier{logger: logger}
}

// Send records and safely logs the notification dispatch without leaking private coordinates or tokens.
func (f *FCMStubNotifier) Send(_ context.Context, tokens []domain.DeviceToken, msg PushMessage) error {
	if len(tokens) == 0 {
		return nil
	}

	platformSet := make(map[string]struct{}, 3)
	for _, t := range tokens {
		if t.Platform != "" {
			platformSet[t.Platform] = struct{}{}
		}
	}
	platforms := make([]string, 0, len(platformSet))
	for p := range platformSet {
		platforms = append(platforms, p)
	}

	f.sentCount.Add(int64(len(tokens)))
	f.logger.Info("fcm stub push dispatched",
		"event", msg.Event,
		"meetup_id", msg.MeetupID,
		"token_count", len(tokens),
		"platforms", platforms,
	)
	return nil
}

// SentCount returns the total number of token deliveries recorded by the stub.
func (f *FCMStubNotifier) SentCount() int64 {
	return f.sentCount.Load()
}

// RegisterDeviceInput is the payload for POST /api/v1/devices.
type RegisterDeviceInput struct {
	Token    string `json:"token"`
	Platform string `json:"platform"`
}

// Service manages device token lifecycle and dispatches push notifications safely.
type Service struct {
	store    DeviceStore
	notifier Notifier
	logger   *slog.Logger
	now      func() time.Time
}

// NewService constructs a notifications Service.
func NewService(store DeviceStore, notifier Notifier, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	if notifier == nil {
		notifier = NewFCMStubNotifier(logger)
	}
	return &Service{
		store:    store,
		notifier: notifier,
		logger:   logger,
		now:      func() time.Time { return time.Now().UTC() },
	}
}

// RegisterDevice validates and stores an FCM device token for userID.
func (s *Service) RegisterDevice(ctx context.Context, userID string, input RegisterDeviceInput) (domain.DeviceToken, error) {
	userID = strings.TrimSpace(userID)
	token := strings.TrimSpace(input.Token)
	platform := strings.ToLower(strings.TrimSpace(input.Platform))

	if userID == "" {
		return domain.DeviceToken{}, domain.ErrUnauthorized
	}
	if token == "" || len(token) > maxDeviceTokenLength {
		return domain.DeviceToken{}, fmt.Errorf("%w: invalid device token", domain.ErrValidation)
	}
	if _, ok := allowedPlatforms[platform]; !ok {
		return domain.DeviceToken{}, fmt.Errorf("%w: platform must be ios, android, or web", domain.ErrValidation)
	}

	device := domain.DeviceToken{
		ID:        generateID("dev_"),
		UserID:    userID,
		Token:     token,
		Platform:  platform,
		CreatedAt: s.now(),
	}

	return s.store.SaveDevice(ctx, device)
}

// DeleteDevice removes a device token owned by userID.
func (s *Service) DeleteDevice(ctx context.Context, deviceID, userID string) error {
	deviceID = strings.TrimSpace(deviceID)
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return domain.ErrUnauthorized
	}
	if deviceID == "" {
		return fmt.Errorf("%w: device id is required", domain.ErrValidation)
	}
	return s.store.DeleteDevice(ctx, deviceID, userID)
}

// NotifyUsers sends a privacy-sanitized push message to all registered devices for userIDs.
func (s *Service) NotifyUsers(ctx context.Context, userIDs []string, msg PushMessage) error {
	seen := make(map[string]struct{}, len(userIDs))
	var tokens []domain.DeviceToken
	for _, userID := range userIDs {
		uid := strings.TrimSpace(userID)
		if uid == "" {
			continue
		}
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}

		userTokens, err := s.store.ListDevicesByUser(ctx, uid)
		if err != nil {
			return err
		}
		tokens = append(tokens, userTokens...)
	}

	if len(tokens) == 0 {
		return nil
	}

	sanitized := msg
	sanitized.Data = sanitizeData(msg.Data)

	return s.notifier.Send(ctx, tokens, sanitized)
}

// NotifyEvent converts a domain real-time event into a safe push notification (no exact coordinates).
func (s *Service) NotifyEvent(ctx context.Context, recipientIDs []string, event domain.Event) error {
	title, body := summarizeEvent(event.Type)
	return s.NotifyUsers(ctx, recipientIDs, PushMessage{
		Title:    title,
		Body:     body,
		Event:    event.Type,
		MeetupID: event.MeetupID,
		Data: map[string]string{
			"event":     event.Type,
			"meetup_id": event.MeetupID,
		},
	})
}

func summarizeEvent(eventType string) (title, body string) {
	switch eventType {
	case domain.EventJoinRequestCreated:
		return "New join request", "Someone requested to join your meetup."
	case domain.EventJoinRequestAccepted:
		return "Request accepted", "You can now view meetup details and join the chat."
	case domain.EventJoinRequestRejected:
		return "Request update", "Your join request was not accepted."
	case domain.EventParticipantJoined:
		return "New participant", "Someone joined your meetup."
	case domain.EventParticipantLeft:
		return "Participant left", "A participant left the meetup."
	case domain.EventMeetupClosed:
		return "Meetup closed", "The host closed this meetup. Chat history remains read-only."
	case domain.EventChatMessageCreated:
		return "New message", "You have a new message in your meetup chat."
	default:
		return "Unalone update", "Open the app to see the latest meetup update."
	}
}

func sanitizeData(data map[string]string) map[string]string {
	if len(data) == 0 {
		return nil
	}
	clean := make(map[string]string, len(data))
	for k, v := range data {
		if _, forbidden := sensitiveDataKeys[strings.ToLower(strings.TrimSpace(k))]; forbidden {
			continue
		}
		clean[k] = v
	}
	if len(clean) == 0 {
		return nil
	}
	return clean
}

// Handler exposes HTTP endpoints for FCM device token management.
type Handler struct {
	service *Service
	auth    domain.Authenticator
	logger  *slog.Logger
}

// NewHandler constructs a notifications HTTP handler.
func NewHandler(service *Service, auth domain.Authenticator, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		service: service,
		auth:    auth,
		logger:  logger,
	}
}

// RegisterRoutes mounts device token endpoints onto mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/devices", h.RegisterDevice)
	mux.HandleFunc("DELETE /api/v1/devices/{id}", h.DeleteDevice)
}

// RegisterDevice handles POST /api/v1/devices.
func (h *Handler) RegisterDevice(w http.ResponseWriter, r *http.Request) {
	userID, err := h.authenticateBearer(r)
	if err != nil {
		writeJSONError(w, http.StatusUnauthorized, domain.ErrUnauthorized.Error())
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	var input RegisterDeviceInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil && !errors.Is(err, io.EOF) {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	device, err := h.service.RegisterDevice(r.Context(), userID, input)
	if err != nil {
		h.handleError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, device)
}

// DeleteDevice handles DELETE /api/v1/devices/{id}.
func (h *Handler) DeleteDevice(w http.ResponseWriter, r *http.Request) {
	userID, err := h.authenticateBearer(r)
	if err != nil {
		writeJSONError(w, http.StatusUnauthorized, domain.ErrUnauthorized.Error())
		return
	}

	deviceID := strings.TrimSpace(r.PathValue("id"))
	if deviceID == "" {
		writeJSONError(w, http.StatusBadRequest, "device id is required")
		return
	}

	if err := h.service.DeleteDevice(r.Context(), deviceID, userID); err != nil {
		h.handleError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) authenticateBearer(r *http.Request) (string, error) {
	parts := strings.SplitN(strings.TrimSpace(r.Header.Get("Authorization")), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", domain.ErrUnauthorized
	}
	token := strings.TrimSpace(parts[1])
	if token == "" {
		return "", domain.ErrUnauthorized
	}
	userID, _, err := h.auth.VerifyAccessToken(token)
	if err != nil || strings.TrimSpace(userID) == "" {
		return "", domain.ErrUnauthorized
	}
	return userID, nil
}

func (h *Handler) handleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		writeJSONError(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, domain.ErrForbidden):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, domain.ErrNotFound):
		writeJSONError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrValidation):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	default:
		h.logger.Error("unexpected notifications handler error", "error", err)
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

func generateID(prefix string) string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%s%d", prefix, time.Now().UnixNano())
	}
	return prefix + hex.EncodeToString(b[:])
}
