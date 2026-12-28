package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
	"github.com/gorilla/websocket"
)

// --- In-memory test doubles ---

type fakeMessageStore struct {
	mu          sync.Mutex
	messages    []domain.Message
	saveErr     error
	saveCount   int
	onSave      func()
	deletedUser string
}

func (s *fakeMessageStore) SaveMessage(_ context.Context, msg domain.Message) (domain.Message, error) {
	if s.onSave != nil {
		s.onSave()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saveErr != nil {
		return domain.Message{}, s.saveErr
	}
	s.messages = append(s.messages, msg)
	s.saveCount++
	return msg, nil
}

func (s *fakeMessageStore) ListMessages(_ context.Context, meetupID string, since *time.Time, limit int) ([]domain.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []domain.Message
	for _, m := range s.messages {
		if m.MeetupID != meetupID {
			continue
		}
		if since != nil && !m.CreatedAt.After(*since) {
			continue
		}
		out = append(out, m)
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

func (s *fakeMessageStore) DeleteMessagesByUser(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deletedUser = userID
	kept := s.messages[:0]
	for _, m := range s.messages {
		if m.SenderID != userID {
			kept = append(kept, m)
		}
	}
	s.messages = kept
	return nil
}

type fakeMemberships struct {
	mu      sync.RWMutex
	meetups map[string]domain.Meetup
	members map[string]map[string]bool // meetupID -> userID -> accepted member
}

func newFakeMemberships() *fakeMemberships {
	return &fakeMemberships{
		meetups: make(map[string]domain.Meetup),
		members: make(map[string]map[string]bool),
	}
}

func (m *fakeMemberships) addMeetup(mu domain.Meetup, memberIDs ...string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.meetups[mu.ID] = mu
	m.members[mu.ID] = make(map[string]bool)
	m.members[mu.ID][mu.CreatorID] = true
	for _, id := range memberIDs {
		m.members[mu.ID][id] = true
	}
}

func (m *fakeMemberships) GetMeetup(_ context.Context, meetupID string) (domain.Meetup, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	mu, ok := m.meetups[meetupID]
	if !ok {
		return domain.Meetup{}, domain.ErrNotFound
	}
	return mu, nil
}

func (m *fakeMemberships) IsMember(_ context.Context, meetupID, userID string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.members[meetupID][userID], nil
}

type fakeBlocks struct {
	mu    sync.RWMutex
	pairs map[string]map[string]bool
}

func newFakeBlocks() *fakeBlocks {
	return &fakeBlocks{pairs: make(map[string]map[string]bool)}
}

func (b *fakeBlocks) block(a, c string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pairs[a] == nil {
		b.pairs[a] = make(map[string]bool)
	}
	if b.pairs[c] == nil {
		b.pairs[c] = make(map[string]bool)
	}
	b.pairs[a][c] = true
	b.pairs[c][a] = true
}

func (b *fakeBlocks) IsBlockedBetween(_ context.Context, userA, userB string) (bool, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.pairs[userA][userB], nil
}

func (b *fakeBlocks) BlockedUserIDsFor(_ context.Context, userID string) ([]string, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	var ids []string
	for id, blocked := range b.pairs[userID] {
		if blocked {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

type fakePublisher struct {
	mu     sync.Mutex
	events []publishedEvent
	onPub  func()
}

type publishedEvent struct {
	channel string
	event   domain.Event
}

func (p *fakePublisher) Publish(_ context.Context, channel string, event domain.Event) error {
	if p.onPub != nil {
		p.onPub()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, publishedEvent{channel: channel, event: event})
	return nil
}

func (p *fakePublisher) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.events)
}

type fakeAuth struct {
	tokens map[string]string // token -> userID
}

func (a fakeAuth) VerifyAccessToken(token string) (string, domain.UserRole, error) {
	uid, ok := a.tokens[token]
	if !ok {
		return "", "", domain.ErrUnauthorized
	}
	return uid, domain.RoleUser, nil
}

// --- Tests ---

func newTestEnv() (*fakeMessageStore, *fakeMemberships, *fakeBlocks, *Hub, *fakePublisher, *Service, *Handler) {
	store := &fakeMessageStore{}
	memberships := newFakeMemberships()
	blocks := newFakeBlocks()
	pub := &fakePublisher{}
	hub := NewHub(pub)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub.SetLogger(logger)

	svc := NewService(store, memberships, blocks, hub, pub)
	svc.SetLogger(logger)

	auth := fakeAuth{tokens: map[string]string{
		"tok-creator":  "creator-1",
		"tok-member":   "member-1",
		"tok-member2":  "member-2",
		"tok-pending":  "pending-1",
		"tok-rejected": "rejected-1",
		"tok-outsider": "outsider-1",
		"tok-blocked":  "blocked-1",
	}}
	handler := NewHandler(svc, hub, auth, logger)
	return store, memberships, blocks, hub, pub, svc, handler
}

func TestMembershipEnforcementAndPendingRejectedDenied(t *testing.T) {
	_, memberships, _, hub, pub, svc, _ := newTestEnv()
	defer hub.Close()

	memberships.addMeetup(domain.Meetup{
		ID:        "m-1",
		CreatorID: "creator-1",
		Status:    domain.MeetupActive,
	}, "member-1")

	deniedUsers := []string{"outsider-1", "pending-1", "rejected-1"}
	for _, uid := range deniedUsers {
		if _, err := svc.SendMessage(context.Background(), "m-1", uid, SendMessageInput{
			Type: domain.MessageText,
			Body: "hello",
		}); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("expected ErrForbidden for SendMessage by %s, got %v", uid, err)
		}

		if _, err := svc.ListHistory(context.Background(), "m-1", uid, nil, 50); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("expected ErrForbidden for ListHistory by %s, got %v", uid, err)
		}
	}

	if pub.count() != 0 {
		t.Fatalf("expected no published events for denied sends, got %d", pub.count())
	}
}

func TestClosedMeetupReadOnlyHistoryAllowedSendRejected(t *testing.T) {
	_, memberships, _, hub, _, svc, _ := newTestEnv()
	defer hub.Close()

	memberships.addMeetup(domain.Meetup{
		ID:        "m-closed",
		CreatorID: "creator-1",
		Status:    domain.MeetupActive,
	}, "member-1")

	saved, err := svc.SendMessage(context.Background(), "m-closed", "member-1", SendMessageInput{
		Type: domain.MessageText,
		Body: "See you at the cafe!",
	})
	if err != nil {
		t.Fatalf("SendMessage on active meetup failed: %v", err)
	}

	// Transition meetup to closed.
	memberships.mu.Lock()
	mu := memberships.meetups["m-closed"]
	mu.Status = domain.MeetupClosed
	memberships.meetups["m-closed"] = mu
	memberships.mu.Unlock()

	// Member cannot send new messages on a closed meetup.
	if _, err := svc.SendMessage(context.Background(), "m-closed", "member-1", SendMessageInput{
		Type: domain.MessageText,
		Body: "Are we still on?",
	}); !errors.Is(err, domain.ErrMeetupClosed) {
		t.Fatalf("expected ErrMeetupClosed on closed meetup send, got %v", err)
	}

	// Creator also cannot send on a closed meetup.
	if _, err := svc.SendMessage(context.Background(), "m-closed", "creator-1", SendMessageInput{
		Type:      domain.MessageSticker,
		StickerID: "wave",
	}); !errors.Is(err, domain.ErrMeetupClosed) {
		t.Fatalf("expected ErrMeetupClosed on closed meetup sticker send, got %v", err)
	}

	// Members KEEP read-only access to chat history.
	history, err := svc.ListHistory(context.Background(), "m-closed", "member-1", nil, 50)
	if err != nil {
		t.Fatalf("ListHistory on closed meetup should succeed for member, got %v", err)
	}
	if len(history) != 1 || history[0].ID != saved.ID {
		t.Fatalf("expected 1 persisted message %s, got %+v", saved.ID, history)
	}

	// Non-members remain forbidden even when meetup is closed.
	if _, err := svc.ListHistory(context.Background(), "m-closed", "outsider-1", nil, 50); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden for non-member on closed meetup history, got %v", err)
	}
}

func TestStickerValidationAndPersistenceOrder(t *testing.T) {
	store, memberships, _, hub, pub, svc, _ := newTestEnv()
	defer hub.Close()

	memberships.addMeetup(domain.Meetup{
		ID:        "m-stickers",
		CreatorID: "creator-1",
		Status:    domain.MeetupActive,
	}, "member-1")

	var order []string
	var orderMu sync.Mutex
	store.onSave = func() {
		orderMu.Lock()
		order = append(order, "save")
		orderMu.Unlock()
	}
	pub.onPub = func() {
		orderMu.Lock()
		order = append(order, "publish")
		orderMu.Unlock()
	}

	// Valid approved stickers.
	validStickers := []string{"wave", "on_my_way", "here", "chai", "shy", "thanks"}
	for _, sID := range validStickers {
		msg, err := svc.SendMessage(context.Background(), "m-stickers", "member-1", SendMessageInput{
			Type:      domain.MessageSticker,
			StickerID: sID,
		})
		if err != nil {
			t.Fatalf("expected sticker %q to be valid, got %v", sID, err)
		}
		if msg.Type != domain.MessageSticker || msg.StickerID != sID {
			t.Fatalf("unexpected saved sticker message: %+v", msg)
		}
	}

	// Verify persist happened strictly before publish every single time and no double publish occurred.
	if pub.count() != len(validStickers) {
		t.Fatalf("expected %d published events (exactly once per send), got %d", len(validStickers), pub.count())
	}
	for i := 0; i < len(order); i += 2 {
		if order[i] != "save" || order[i+1] != "publish" {
			t.Fatalf("expected save before publish at index %d, got order=%v", i, order)
		}
	}

	// Invalid stickers & malformed payloads.
	invalidInputs := []SendMessageInput{
		{Type: domain.MessageSticker, StickerID: "unknown_sticker"},
		{Type: domain.MessageSticker, StickerID: ""},
		{Type: domain.MessageSticker, StickerID: "wave", Body: "extra text"},
		{Type: domain.MessageText, Body: "   "},
		{Type: domain.MessageText, Body: "hi", StickerID: "wave"},
		{Type: domain.MessageText, Body: strings.Repeat("a", MaxMessageLength+1)},
		{Type: domain.MessageType("video"), Body: "nope"},
	}
	for _, in := range invalidInputs {
		if _, err := svc.SendMessage(context.Background(), "m-stickers", "member-1", in); !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("expected ErrValidation for input %+v, got %v", in, err)
		}
	}

	// If DB save fails, NO event is published.
	store.saveErr = errors.New("db unavailable")
	beforePub := pub.count()
	if _, err := svc.SendMessage(context.Background(), "m-stickers", "member-1", SendMessageInput{
		Type: domain.MessageText,
		Body: "should not broadcast",
	}); err == nil {
		t.Fatal("expected save error")
	}
	if pub.count() != beforePub {
		t.Fatalf("expected no publish on DB failure, count changed from %d to %d", beforePub, pub.count())
	}
}

func TestBlockCheckAndLiveBroadcastFiltering(t *testing.T) {
	_, memberships, blocks, hub, _, svc, _ := newTestEnv()
	defer hub.Close()

	memberships.addMeetup(domain.Meetup{
		ID:        "m-block",
		CreatorID: "creator-1",
		Status:    domain.MeetupActive,
	}, "member-1", "blocked-1")

	blocks.block("creator-1", "blocked-1")

	// Blocked user cannot send text OR stickers.
	if _, err := svc.SendMessage(context.Background(), "m-block", "blocked-1", SendMessageInput{
		Type: domain.MessageText,
		Body: "hi",
	}); !errors.Is(err, domain.ErrBlocked) {
		t.Fatalf("expected ErrBlocked for blocked text sender, got %v", err)
	}
	if _, err := svc.SendMessage(context.Background(), "m-block", "blocked-1", SendMessageInput{
		Type:      domain.MessageSticker,
		StickerID: "chai",
	}); !errors.Is(err, domain.ErrBlocked) {
		t.Fatalf("expected ErrBlocked for blocked sticker sender, got %v", err)
	}

	// Subscribe creator, unblocked member, and blocked user to room.
	creatorClient := hub.Subscribe("m-block", "creator-1", nil)
	memberClient := hub.Subscribe("m-block", "member-1", nil)
	blockedClient := hub.Subscribe("m-block", "blocked-1", nil)

	// Creator sends a message; member receives it, blocked user does NOT.
	if _, err := svc.SendMessage(context.Background(), "m-block", "creator-1", SendMessageInput{
		Type: domain.MessageText,
		Body: "Meeting near the fountain",
	}); err != nil {
		t.Fatalf("creator send failed: %v", err)
	}

	select {
	case raw := <-memberClient.Messages():
		var ev domain.Event
		if err := json.Unmarshal(raw, &ev); err != nil {
			t.Fatalf("failed to decode event: %v", err)
		}
		if ev.Type != domain.EventChatMessageCreated || ev.MeetupID != "m-block" {
			t.Fatalf("unexpected event: %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for member broadcast")
	}

	select {
	case raw := <-creatorClient.Messages():
		if len(raw) == 0 {
			t.Fatal("expected non-empty event for creator")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for creator broadcast")
	}

	select {
	case raw := <-blockedClient.Messages():
		t.Fatalf("blocked user must not receive broadcast, got %s", string(raw))
	default:
		// expected
	}

	// History also omits messages from blocked sender.
	history, err := svc.ListHistory(context.Background(), "m-block", "blocked-1", nil, 50)
	if err != nil {
		t.Fatalf("ListHistory failed: %v", err)
	}
	if len(history) != 0 {
		t.Fatalf("expected creator's message to be filtered for blocked user, got %+v", history)
	}
}

func TestAccountDeletionRemovesUserMessages(t *testing.T) {
	store, memberships, _, hub, _, svc, _ := newTestEnv()
	defer hub.Close()

	memberships.addMeetup(domain.Meetup{
		ID:        "m-del",
		CreatorID: "creator-1",
		Status:    domain.MeetupActive,
	}, "member-1")

	if _, err := svc.SendMessage(context.Background(), "m-del", "creator-1", SendMessageInput{
		Type: domain.MessageText,
		Body: "creator message",
	}); err != nil {
		t.Fatalf("creator send failed: %v", err)
	}
	if _, err := svc.SendMessage(context.Background(), "m-del", "member-1", SendMessageInput{
		Type: domain.MessageText,
		Body: "member message",
	}); err != nil {
		t.Fatalf("member send failed: %v", err)
	}

	var remover domain.UserMessageRemover = svc
	if err := remover.DeleteMessagesByUser(context.Background(), "member-1"); err != nil {
		t.Fatalf("DeleteMessagesByUser failed: %v", err)
	}

	if store.deletedUser != "member-1" {
		t.Fatalf("expected deletedUser=member-1, got %q", store.deletedUser)
	}

	history, err := svc.ListHistory(context.Background(), "m-del", "creator-1", nil, 50)
	if err != nil {
		t.Fatalf("ListHistory failed: %v", err)
	}
	if len(history) != 1 || history[0].SenderID != "creator-1" {
		t.Fatalf("expected only creator message to remain, got %+v", history)
	}
}

func TestHubBroadcastAndCreatorDisconnectKeepsMeetupActive(t *testing.T) {
	_, memberships, _, hub, pub, svc, handler := newTestEnv()
	defer hub.Close()

	memberships.addMeetup(domain.Meetup{
		ID:        "m-ws",
		CreatorID: "creator-1",
		Status:    domain.MeetupActive,
	}, "member-1")

	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	wsBase := "ws" + strings.TrimPrefix(server.URL, "http")

	// Unauthorized WS rejected before upgrade.
	resp, err := http.Get(server.URL + "/ws?token=bad&meetup_id=m-ws")
	if err != nil {
		t.Fatalf("GET /ws failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad token, got %d", resp.StatusCode)
	}

	// Non-member WS rejected before upgrade.
	resp, err = http.Get(server.URL + "/ws?token=tok-outsider&meetup_id=m-ws")
	if err != nil {
		t.Fatalf("GET /ws outsider failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for outsider WS, got %d", resp.StatusCode)
	}

	// Creator and member connect successfully.
	creatorConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws?token=tok-creator&meetup_id=m-ws", nil)
	if err != nil {
		t.Fatalf("creator WS dial failed: %v", err)
	}
	memberConn, _, err := websocket.DefaultDialer.Dial(wsBase+"/ws?token=tok-member&meetup_id=m-ws", nil)
	if err != nil {
		t.Fatalf("member WS dial failed: %v", err)
	}
	defer func() { _ = memberConn.Close() }()

	// Wait until both connections are registered in the hub.
	joinDeadline := time.Now().Add(2 * time.Second)
	for hub.ClientCount("m-ws") < 2 && time.Now().Before(joinDeadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if hub.ClientCount("m-ws") != 2 {
		t.Fatalf("expected 2 subscribed clients before disconnect, got %d", hub.ClientCount("m-ws"))
	}

	// Disconnect creator; meetup MUST stay active.
	_ = creatorConn.Close()

	deadline := time.Now().Add(2 * time.Second)
	for hub.ClientCount("m-ws") > 1 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if hub.ClientCount("m-ws") != 1 {
		t.Fatalf("expected 1 remaining client after creator disconnect, got %d", hub.ClientCount("m-ws"))
	}

	mu, err := memberships.GetMeetup(context.Background(), "m-ws")
	if err != nil || mu.Status != domain.MeetupActive {
		t.Fatalf("creator disconnect must NEVER close meetup; status=%v err=%v", mu.Status, err)
	}

	// POST REST message broadcasts to remaining WS member & publishes event.
	body := `{"type":"text","body":"Hello via REST"}`
	req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/v1/meetups/m-ws/messages", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer tok-member")
	req.Header.Set("Content-Type", "application/json")
	postResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST message failed: %v", err)
	}
	defer func() { _ = postResp.Body.Close() }()
	if postResp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(postResp.Body)
		t.Fatalf("expected 201 Created, got %d: %s", postResp.StatusCode, string(raw))
	}

	_ = memberConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, wsPayload, err := memberConn.ReadMessage()
	if err != nil {
		t.Fatalf("member WS failed to receive broadcast: %v", err)
	}
	var ev domain.Event
	if err := json.Unmarshal(wsPayload, &ev); err != nil {
		t.Fatalf("invalid WS event JSON: %v", err)
	}
	if ev.Type != domain.EventChatMessageCreated || ev.MeetupID != "m-ws" {
		t.Fatalf("unexpected WS event: %+v", ev)
	}
	if pub.count() != 1 {
		t.Fatalf("expected 1 published transient event, got %d", pub.count())
	}

	// Verify reconnect history via GET /api/v1/meetups/{id}/messages.
	getReq, _ := http.NewRequest(http.MethodGet, server.URL+"/api/v1/meetups/m-ws/messages?limit=10", nil)
	getReq.Header.Set("Authorization", "Bearer tok-member")
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil {
		t.Fatalf("GET history failed: %v", err)
	}
	defer func() { _ = getResp.Body.Close() }()
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", getResp.StatusCode)
	}
	var listResp listMessagesResponse
	if err := json.NewDecoder(getResp.Body).Decode(&listResp); err != nil {
		t.Fatalf("failed to decode history response: %v", err)
	}
	if len(listResp.Messages) != 1 || listResp.Messages[0].Body != "Hello via REST" {
		t.Fatalf("unexpected history response: %+v", listResp)
	}

	// Verify direct Hub close unsubscribes everyone cleanly and rejects future subscriptions.
	_ = svc
	hub.Close()
	hub.Close() // idempotent
	if hub.ClientCount("m-ws") != 0 {
		t.Fatalf("expected 0 clients after hub.Close(), got %d", hub.ClientCount("m-ws"))
	}
	if c := hub.Subscribe("m-ws", "member-1", nil); c != nil {
		t.Fatal("expected nil client when subscribing to closed hub")
	}
}
