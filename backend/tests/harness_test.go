package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/bcrypt"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/auth"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/chat"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/db"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/meetups"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/notifications"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/participants"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/requests"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/safety"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/users"
)

// memoryAdapters mirrors backend/cmd/api/adapters.go so tests exercise the exact
// same MemoryStore <-> module adapter wiring used by the API server.
type memoryAdapters struct {
	s *db.MemoryStore
}

var (
	_ auth.Store                = (*memoryAdapters)(nil)
	_ users.Store               = (*memoryAdapters)(nil)
	_ users.MeetupCloser        = (*memoryAdapters)(nil)
	_ participants.Store        = (*memoryAdapters)(nil)
	_ requests.Store            = (*memoryAdapters)(nil)
	_ meetups.Store             = (*memoryAdapters)(nil)
	_ chat.MessageStore         = (*memoryAdapters)(nil)
	_ notifications.DeviceStore = (*memoryAdapters)(nil)
	_ safety.Store              = (*memoryAdapters)(nil)
)

// --- auth.Store / users.Store ---

func (a *memoryAdapters) CreateUser(ctx context.Context, u domain.User) (domain.User, error) {
	return a.s.CreateUser(ctx, u)
}

func (a *memoryAdapters) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	return a.s.GetUserByEmail(ctx, email)
}

func (a *memoryAdapters) GetUserByID(ctx context.Context, id string) (domain.User, error) {
	return a.s.GetUserByID(ctx, id)
}

func (a *memoryAdapters) UpdateUser(ctx context.Context, u domain.User) (domain.User, error) {
	return a.s.UpdateUser(ctx, u.ID, u.DisplayName, u.Bio, u.Languages)
}

func (a *memoryAdapters) DeleteUser(ctx context.Context, id string) error {
	_, err := a.s.DeleteUserCascade(ctx, id)
	return err
}

func (a *memoryAdapters) CloseActiveMeetupsByCreator(ctx context.Context, creatorID string) error {
	list, err := a.s.ListMeetupsForUser(ctx, creatorID)
	if err != nil {
		return err
	}
	for _, m := range list {
		if m.CreatorID == creatorID && m.Status == domain.MeetupActive {
			if _, _, err := a.s.CloseMeetup(ctx, m.ID, creatorID); err != nil {
				return err
			}
		}
	}
	return nil
}

// --- meetups.Store / participants.Store ---

func (a *memoryAdapters) CreateMeetup(ctx context.Context, m domain.Meetup, _ domain.MeetupParticipant) (domain.Meetup, error) {
	return a.s.CreateMeetup(ctx, m)
}

func (a *memoryAdapters) GetMeetup(ctx context.Context, id string) (domain.Meetup, error) {
	return a.s.GetMeetup(ctx, id)
}

func (a *memoryAdapters) UpdateMeetup(ctx context.Context, m domain.Meetup) (domain.Meetup, error) {
	title := m.Title
	desc := m.Description
	cat := m.ActivityCategory
	maxCap := m.MaxCapacity
	pubLoc := m.PublicLocation
	exact := m.ExactVenue
	langs := m.Languages
	return a.s.UpdateMeetup(ctx, m.ID, m.CreatorID, db.MeetupUpdate{
		Title:            &title,
		Description:      &desc,
		ActivityCategory: &cat,
		MaxCapacity:      &maxCap,
		Languages:        &langs,
		StartTime:        m.StartTime,
		PublicLocation:   &pubLoc,
		ExactVenue:       &exact,
	})
}

func (a *memoryAdapters) ListNearbyActiveMeetups(ctx context.Context, lng, lat, radiusKm float64, category string, limit int) ([]domain.Meetup, error) {
	return a.s.ListMeetups(ctx, db.MeetupFilter{
		Status:            domain.MeetupActive,
		Category:          category,
		HasGeo:            radiusKm > 0,
		Lng:               lng,
		Lat:               lat,
		MaxDistanceMeters: radiusKm * 1000,
		Limit:             limit,
	})
}

func (a *memoryAdapters) CloseMeetup(ctx context.Context, meetupID string, _ time.Time) (domain.Meetup, error) {
	m, _, err := a.s.ForceCloseMeetup(ctx, meetupID)
	return m, err
}

func (a *memoryAdapters) RecordConfirmation(ctx context.Context, conf domain.MeetupConfirmation) (domain.Meetup, error) {
	m, _, err := a.s.ConfirmMeetup(ctx, conf.MeetupID, conf.CreatorID)
	return m, err
}

func (a *memoryAdapters) IsMember(ctx context.Context, meetupID, userID string) (bool, error) {
	return a.s.IsMember(ctx, meetupID, userID)
}

func (a *memoryAdapters) ListParticipants(ctx context.Context, meetupID string) ([]domain.MeetupParticipant, error) {
	return a.s.ListParticipants(ctx, meetupID)
}

func (a *memoryAdapters) JoinAtomic(ctx context.Context, meetupID, userID string, _ time.Time) (domain.Meetup, domain.MeetupParticipant, error) {
	return a.s.JoinMeetupAtomic(ctx, meetupID, userID)
}

func (a *memoryAdapters) LeaveAtomic(ctx context.Context, meetupID, userID string) (domain.Meetup, error) {
	return a.s.LeaveMeetup(ctx, meetupID, userID)
}

// --- requests.Store ---

func (a *memoryAdapters) CreateJoinRequest(ctx context.Context, req domain.JoinRequest) (domain.JoinRequest, error) {
	return a.s.CreateJoinRequest(ctx, req.MeetupID, req.UserID, req.Message)
}

func (a *memoryAdapters) GetJoinRequest(ctx context.Context, requestID string) (domain.JoinRequest, error) {
	return a.s.GetJoinRequest(ctx, requestID)
}

func (a *memoryAdapters) ListJoinRequestsByMeetup(ctx context.Context, meetupID string) ([]domain.JoinRequest, error) {
	return a.s.ListJoinRequestsForMeetup(ctx, meetupID, "")
}

func (a *memoryAdapters) AcceptRequestAtomic(ctx context.Context, requestID string, _ time.Time) (domain.JoinRequest, domain.Meetup, domain.MeetupParticipant, error) {
	req, err := a.s.GetJoinRequest(ctx, requestID)
	if err != nil {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, err
	}
	m, err := a.s.GetMeetup(ctx, req.MeetupID)
	if err != nil {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, err
	}
	return a.s.AcceptJoinRequest(ctx, requestID, m.CreatorID)
}

func (a *memoryAdapters) UpdateRequestStatus(ctx context.Context, requestID string, expected, next domain.RequestStatus, _ time.Time) (domain.JoinRequest, error) {
	req, err := a.s.GetJoinRequest(ctx, requestID)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	if req.Status != expected {
		return domain.JoinRequest{}, domain.ErrConflict
	}
	switch next {
	case domain.RequestRejected:
		m, err := a.s.GetMeetup(ctx, req.MeetupID)
		if err != nil {
			return domain.JoinRequest{}, err
		}
		return a.s.RejectJoinRequest(ctx, requestID, m.CreatorID)
	case domain.RequestCancelled:
		return a.s.CancelJoinRequest(ctx, requestID, req.UserID)
	default:
		return domain.JoinRequest{}, domain.ErrValidation
	}
}

// --- chat.MessageStore ---

func (a *memoryAdapters) SaveMessage(ctx context.Context, msg domain.Message) (domain.Message, error) {
	return a.s.CreateMessage(ctx, msg)
}

func (a *memoryAdapters) ListMessages(ctx context.Context, meetupID string, since *time.Time, limit int) ([]domain.Message, error) {
	msgs, err := a.s.ListMessages(ctx, meetupID, "", limit)
	if err != nil {
		return nil, err
	}
	if since == nil {
		return msgs, nil
	}
	out := make([]domain.Message, 0, len(msgs))
	for _, msg := range msgs {
		if msg.CreatedAt.After(*since) {
			out = append(out, msg)
		}
	}
	return out, nil
}

func (a *memoryAdapters) DeleteMessagesByUser(ctx context.Context, userID string) error {
	return a.s.DeleteMessagesByUser(ctx, userID)
}

// --- notifications.DeviceStore ---

func (a *memoryAdapters) SaveDevice(ctx context.Context, device domain.DeviceToken) (domain.DeviceToken, error) {
	return a.s.RegisterDeviceToken(ctx, device)
}

func (a *memoryAdapters) DeleteDevice(ctx context.Context, id, userID string) error {
	list, err := a.s.ListDeviceTokensForUser(ctx, userID)
	if err != nil {
		return err
	}
	for _, dt := range list {
		if dt.ID == id {
			return a.s.RemoveDeviceToken(ctx, dt.Token)
		}
	}
	return domain.ErrNotFound
}

func (a *memoryAdapters) ListDevicesByUser(ctx context.Context, userID string) ([]domain.DeviceToken, error) {
	return a.s.ListDeviceTokensForUser(ctx, userID)
}

// --- safety.Store ---

func (a *memoryAdapters) AddBlock(ctx context.Context, block domain.Block) error {
	_, err := a.s.BlockUser(ctx, block.BlockerID, block.BlockedID)
	return err
}

func (a *memoryAdapters) RemoveBlock(ctx context.Context, blockerID, blockedID string) error {
	err := a.s.UnblockUser(ctx, blockerID, blockedID)
	if err == domain.ErrNotFound {
		return nil
	}
	return err
}

func (a *memoryAdapters) IsBlockedBetween(ctx context.Context, userA, userB string) (bool, error) {
	return a.s.IsBlockedBetween(ctx, userA, userB)
}

func (a *memoryAdapters) BlockedUserIDsFor(ctx context.Context, userID string) ([]string, error) {
	return a.s.BlockedUserIDsFor(ctx, userID)
}

func (a *memoryAdapters) CreateReport(ctx context.Context, report domain.Report) error {
	_, err := a.s.CreateReport(ctx, report)
	return err
}

func (a *memoryAdapters) ListReports(ctx context.Context, filter safety.ReportFilter) ([]domain.Report, error) {
	all, err := a.s.ListReports(ctx, filter.Status)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Report, 0, len(all))
	for _, r := range all {
		if filter.TargetType != "" && !strings.EqualFold(r.TargetType, filter.TargetType) {
			continue
		}
		if filter.TargetID != "" && r.TargetID != filter.TargetID {
			continue
		}
		out = append(out, r)
	}
	if filter.Offset >= len(out) {
		return []domain.Report{}, nil
	}
	out = out[filter.Offset:]
	if filter.Limit > 0 && len(out) > filter.Limit {
		out = out[:filter.Limit]
	}
	return out, nil
}

func (a *memoryAdapters) GetReport(ctx context.Context, reportID string) (domain.Report, error) {
	return a.s.GetReport(ctx, reportID)
}

func (a *memoryAdapters) UpdateReport(ctx context.Context, report domain.Report) error {
	_, err := a.s.UpdateReportStatus(ctx, report.ID, report.Status, report.ReviewedBy, report.ModeratorNotes)
	return err
}

// --- Recording publisher & notifier for privacy/event assertions ---

type publishedEvent struct {
	Channel string
	Event   domain.Event
}

type recordingPublisher struct {
	mu     sync.Mutex
	events []publishedEvent
}

func (p *recordingPublisher) Publish(_ context.Context, channel string, event domain.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, publishedEvent{Channel: channel, Event: event})
	return nil
}

func (p *recordingPublisher) Events() []publishedEvent {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]publishedEvent, len(p.events))
	copy(out, p.events)
	return out
}

type recordingNotifier struct {
	mu   sync.Mutex
	sent []notifications.PushMessage
}

func (n *recordingNotifier) Send(_ context.Context, _ []domain.DeviceToken, msg notifications.PushMessage) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sent = append(n.sent, msg)
	return nil
}

func (n *recordingNotifier) Messages() []notifications.PushMessage {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]notifications.PushMessage, len(n.sent))
	copy(out, n.sent)
	return out
}

// --- Full-stack test environment ---

type testEnv struct {
	t            *testing.T
	store        *db.MemoryStore
	adapter      *memoryAdapters
	publisher    *recordingPublisher
	notifier     *recordingNotifier
	auth         *auth.Service
	users        *users.Service
	meetups      *meetups.Service
	requests     *requests.Service
	participants *participants.Service
	chat         *chat.Service
	hub          *chat.Hub
	notifs       *notifications.Service
	safety       *safety.Service
	server       *httptest.Server
	clockMu      sync.Mutex
	clockNow     time.Time
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()

	mem := db.NewMemoryStore()
	adapter := &memoryAdapters{s: mem}
	publisher := &recordingPublisher{}
	notifier := &recordingNotifier{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	env := &testEnv{
		t:         t,
		store:     mem,
		adapter:   adapter,
		publisher: publisher,
		notifier:  notifier,
		clockNow:  time.Now().UTC(),
	}
	nowFn := func() time.Time {
		env.clockMu.Lock()
		defer env.clockMu.Unlock()
		return env.clockNow
	}

	authSvc, err := auth.NewService(adapter, auth.Config{
		TokenSecret: "unalone-release-acceptance-test-secret",
		BcryptCost:  bcrypt.MinCost,
		Now:         nowFn,
	})
	if err != nil {
		t.Fatalf("auth.NewService: %v", err)
	}
	authMW := auth.Middleware(authSvc)

	safetySvc := safety.NewService(adapter, logger).WithClock(nowFn)
	participantsSvc, err := participants.NewService(adapter, participants.Options{
		Blocks: safetySvc,
		Events: publisher,
		Now:    nowFn,
	})
	if err != nil {
		t.Fatalf("participants.NewService: %v", err)
	}
	meetupsSvc, err := meetups.NewService(adapter, meetups.Options{
		Participants: participantsSvc,
		Blocks:       safetySvc,
		Events:       publisher,
		Now:          nowFn,
	})
	if err != nil {
		t.Fatalf("meetups.NewService: %v", err)
	}
	requestsSvc, err := requests.NewService(adapter, requests.Options{
		Blocks: safetySvc,
		Events: publisher,
		Now:    nowFn,
	})
	if err != nil {
		t.Fatalf("requests.NewService: %v", err)
	}

	hub := chat.NewHub(publisher)
	hub.SetLogger(logger)
	chatSvc := chat.NewService(adapter, meetupsSvc, safetySvc, hub, publisher)
	chatSvc.SetLogger(logger)

	notifSvc := notifications.NewService(adapter, notifier, logger)
	usersSvc, err := users.NewService(adapter, users.Options{
		MeetupCloser:   adapter,
		MessageRemover: chatSvc,
		Blocks:         safetySvc,
		TokenRevoker:   authSvc,
		Now:            nowFn,
	})
	if err != nil {
		t.Fatalf("users.NewService: %v", err)
	}

	limiter := safety.NewRateLimiter(safety.DefaultRateLimitRules())
	mux := http.NewServeMux()
	auth.NewHandler(authSvc).RegisterRoutes(mux)
	users.NewHandler(usersSvc).RegisterRoutes(mux, authMW)
	meetups.NewHandler(meetupsSvc).RegisterRoutes(mux, authMW)
	requests.NewHandler(requestsSvc).RegisterRoutes(mux, authMW)
	chat.NewHandler(chatSvc, hub, authSvc, logger).RegisterRoutes(mux)
	notifications.NewHandler(notifSvc, authSvc, logger).RegisterRoutes(mux)
	safety.NewHandler(safetySvc, authSvc, limiter).RegisterRoutes(mux)

	server := httptest.NewServer(mux)
	t.Cleanup(func() {
		hub.Close()
		server.Close()
	})

	env.auth = authSvc
	env.users = usersSvc
	env.meetups = meetupsSvc
	env.requests = requestsSvc
	env.participants = participantsSvc
	env.chat = chatSvc
	env.hub = hub
	env.notifs = notifSvc
	env.safety = safetySvc
	env.server = server
	return env
}

func (e *testEnv) setNow(ts time.Time) {
	e.clockMu.Lock()
	defer e.clockMu.Unlock()
	e.clockNow = ts.UTC()
}

func (e *testEnv) advanceNow(d time.Duration) {
	e.clockMu.Lock()
	defer e.clockMu.Unlock()
	e.clockNow = e.clockNow.Add(d)
}

func (e *testEnv) registerUser(label string) auth.AuthResult {
	e.t.Helper()
	res, err := e.auth.Register(context.Background(), auth.RegisterInput{
		Email:       fmt.Sprintf("%s@example.com", label),
		Password:    "StrongPass!123",
		DisplayName: label,
		DateOfBirth: "1995-06-15",
		Languages:   []string{"English"},
	})
	if err != nil {
		e.t.Fatalf("registerUser(%q): %v", label, err)
	}
	return res
}

func (e *testEnv) createModerator(label string) auth.AuthResult {
	e.t.Helper()
	password := "ModStrongPass!123"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		e.t.Fatalf("bcrypt: %v", err)
	}
	email := fmt.Sprintf("%s@example.com", label)
	_, err = e.store.CreateUser(context.Background(), domain.User{
		ID:           "mod_" + label,
		Email:        email,
		PasswordHash: string(hash),
		DisplayName:  label,
		DateOfBirth:  "1990-01-01",
		Role:         domain.RoleModerator,
	})
	if err != nil {
		e.t.Fatalf("store.CreateUser moderator: %v", err)
	}
	res, err := e.auth.Login(context.Background(), auth.LoginInput{
		Email:    email,
		Password: password,
	})
	if err != nil {
		e.t.Fatalf("login moderator: %v", err)
	}
	return res
}

func defaultVenue() domain.ExactVenue {
	return domain.ExactVenue{
		Name:    "Secret Roastery Table 7",
		Address: "42B Private Lane, 100 Feet Road, Indiranagar",
		Notes:   "Ask for the corner booth behind the espresso bar",
		Point: domain.GeoPoint{
			Type:        "Point",
			Coordinates: []float64{77.641234, 12.971891},
		},
	}
}

func (e *testEnv) createMeetup(creatorID string, mode domain.MeetupMode, maxCap int) domain.MeetupView {
	e.t.Helper()
	view, err := e.meetups.Create(context.Background(), creatorID, meetups.CreateInput{
		Title:            "Evening Chai & Board Games",
		Description:      "Relaxed meetup for newcomers in the area.",
		ActivityCategory: "chai",
		Mode:             mode,
		MaxCapacity:      maxCap,
		Languages:        []string{"English"},
		AreaLabel:        "Indiranagar",
		ExactVenue:       defaultVenue(),
	})
	if err != nil {
		e.t.Fatalf("createMeetup: %v", err)
	}
	return view
}

func (e *testEnv) doJSON(method, path, accessToken string, body any) (*http.Response, []byte) {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		e.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("do request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		e.t.Fatalf("read body: %v", err)
	}
	return resp, data
}

func (e *testEnv) dialWS(meetupID, accessToken string) (*websocket.Conn, *http.Response, error) {
	wsURL := "ws" + strings.TrimPrefix(e.server.URL, "http") + "/ws?meetup_id=" + meetupID + "&token=" + accessToken
	return websocket.DefaultDialer.Dial(wsURL, nil)
}
