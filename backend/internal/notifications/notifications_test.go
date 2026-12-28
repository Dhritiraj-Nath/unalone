package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

type fakeDeviceStore struct {
	mu      sync.Mutex
	devices map[string]domain.DeviceToken
}

func newFakeDeviceStore() *fakeDeviceStore {
	return &fakeDeviceStore{devices: make(map[string]domain.DeviceToken)}
}

func (s *fakeDeviceStore) SaveDevice(_ context.Context, device domain.DeviceToken) (domain.DeviceToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.devices[device.ID] = device
	return device, nil
}

func (s *fakeDeviceStore) DeleteDevice(_ context.Context, id, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dev, ok := s.devices[id]
	if !ok {
		return domain.ErrNotFound
	}
	if dev.UserID != userID {
		return domain.ErrForbidden
	}
	delete(s.devices, id)
	return nil
}

func (s *fakeDeviceStore) ListDevicesByUser(_ context.Context, userID string) ([]domain.DeviceToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.DeviceToken
	for _, dev := range s.devices {
		if dev.UserID == userID {
			out = append(out, dev)
		}
	}
	return out, nil
}

type fakeAuth struct {
	tokens map[string]string
}

func (a fakeAuth) VerifyAccessToken(token string) (string, domain.UserRole, error) {
	uid, ok := a.tokens[token]
	if !ok {
		return "", "", domain.ErrUnauthorized
	}
	return uid, domain.RoleUser, nil
}

type captureNotifier struct {
	mu       sync.Mutex
	lastMsg  PushMessage
	lastToks []domain.DeviceToken
}

func (c *captureNotifier) Send(_ context.Context, tokens []domain.DeviceToken, msg PushMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastToks = append([]domain.DeviceToken(nil), tokens...)
	c.lastMsg = msg
	return nil
}

func TestDeviceEndpointsRegisterAndDelete(t *testing.T) {
	store := newFakeDeviceStore()
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	stub := NewFCMStubNotifier(logger)
	svc := NewService(store, stub, logger)
	handler := NewHandler(svc, fakeAuth{tokens: map[string]string{
		"tok-u1": "user-1",
		"tok-u2": "user-2",
	}}, logger)

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)

	// Unauthenticated POST rejected.
	unauthReq := httptest.NewRequest(http.MethodPost, "/api/v1/devices", bytes.NewBufferString(`{"token":"abc","platform":"ios"}`))
	unauthRec := httptest.NewRecorder()
	mux.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", unauthRec.Code)
	}

	// Invalid platform rejected.
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/devices", bytes.NewBufferString(`{"token":"abc","platform":"symbian"}`))
	badReq.Header.Set("Authorization", "Bearer tok-u1")
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid platform, got %d", badRec.Code)
	}

	// Valid registration.
	regReq := httptest.NewRequest(http.MethodPost, "/api/v1/devices", bytes.NewBufferString(`{"token":"fcm-secret-token-123","platform":"IOS"}`))
	regReq.Header.Set("Authorization", "Bearer tok-u1")
	regRec := httptest.NewRecorder()
	mux.ServeHTTP(regRec, regReq)
	if regRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", regRec.Code, regRec.Body.String())
	}

	var created domain.DeviceToken
	if err := json.NewDecoder(regRec.Body).Decode(&created); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if created.ID == "" || created.UserID != "user-1" || created.Platform != "ios" {
		t.Fatalf("unexpected device token: %+v", created)
	}

	// Dispatch via FCM stub and verify logs NEVER leak raw token or coordinates.
	if err := svc.NotifyEvent(context.Background(), []string{"user-1"}, domain.Event{
		Type:     domain.EventChatMessageCreated,
		MeetupID: "meetup-99",
	}); err != nil {
		t.Fatalf("NotifyEvent failed: %v", err)
	}
	if stub.SentCount() != 1 {
		t.Fatalf("expected stub sentCount=1, got %d", stub.SentCount())
	}
	logged := logBuf.String()
	if strings.Contains(logged, "fcm-secret-token-123") {
		t.Fatalf("FCM stub must never log raw device token, got: %s", logged)
	}

	// Another user cannot delete user-1's device.
	otherDelReq := httptest.NewRequest(http.MethodDelete, "/api/v1/devices/"+created.ID, nil)
	otherDelReq.Header.Set("Authorization", "Bearer tok-u2")
	otherDelRec := httptest.NewRecorder()
	mux.ServeHTTP(otherDelRec, otherDelReq)
	if otherDelRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for deleting another user's device, got %d", otherDelRec.Code)
	}

	// Owner can delete their device.
	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/devices/"+created.ID, nil)
	delReq.Header.Set("Authorization", "Bearer tok-u1")
	delRec := httptest.NewRecorder()
	mux.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 No Content, got %d", delRec.Code)
	}

	// Deleting again returns 404.
	delAgainReq := httptest.NewRequest(http.MethodDelete, "/api/v1/devices/"+created.ID, nil)
	delAgainReq.Header.Set("Authorization", "Bearer tok-u1")
	delAgainRec := httptest.NewRecorder()
	mux.ServeHTTP(delAgainRec, delAgainReq)
	if delAgainRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting missing device, got %d", delAgainRec.Code)
	}
}

func TestNotifyUsersStripsPrivateLocationFields(t *testing.T) {
	store := newFakeDeviceStore()
	capNotif := &captureNotifier{}
	svc := NewService(store, capNotif, nil)

	if _, err := svc.RegisterDevice(context.Background(), "user-1", RegisterDeviceInput{
		Token:    "tok-device-a",
		Platform: "android",
	}); err != nil {
		t.Fatalf("RegisterDevice failed: %v", err)
	}

	err := svc.NotifyUsers(context.Background(), []string{"user-1", "user-1"}, PushMessage{
		Title:    "Update",
		Body:     "Check the app",
		Event:    domain.EventMeetupUpdated,
		MeetupID: "m-1",
		Data: map[string]string{
			"meetup_id":   "m-1",
			"lat":         "12.9716",
			"lng":         "77.5946",
			"coordinates": "[77.5946,12.9716]",
			"exact_venue": "Secret Table 4",
			"address":     "42 Private Lane",
		},
	})
	if err != nil {
		t.Fatalf("NotifyUsers failed: %v", err)
	}

	if len(capNotif.lastToks) != 1 {
		t.Fatalf("expected duplicate user IDs to be deduplicated to 1 token, got %d", len(capNotif.lastToks))
	}
	if _, exists := capNotif.lastMsg.Data["meetup_id"]; !exists {
		t.Fatal("expected safe meetup_id field to remain")
	}
	for _, forbidden := range []string{"lat", "lng", "coordinates", "exact_venue", "address"} {
		if _, exists := capNotif.lastMsg.Data[forbidden]; exists {
			t.Fatalf("expected sensitive key %q to be stripped from push payload", forbidden)
		}
	}
}
