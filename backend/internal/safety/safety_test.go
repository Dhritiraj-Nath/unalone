package safety

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

// memoryStore is a thread-safe in-memory Store used for unit tests.
type memoryStore struct {
	mu      sync.RWMutex
	blocks  map[string]domain.Block
	reports map[string]domain.Report
}

func newMemoryStore() *memoryStore {
	return &memoryStore{
		blocks:  make(map[string]domain.Block),
		reports: make(map[string]domain.Report),
	}
}

func blockKey(blockerID, blockedID string) string {
	return blockerID + "\x00" + blockedID
}

func (m *memoryStore) AddBlock(_ context.Context, block domain.Block) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := blockKey(block.BlockerID, block.BlockedID)
	if _, exists := m.blocks[k]; exists {
		return nil // idempotent on duplicate (blocker_id, blocked_id)
	}
	m.blocks[k] = block
	return nil
}

func (m *memoryStore) RemoveBlock(_ context.Context, blockerID, blockedID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.blocks, blockKey(blockerID, blockedID))
	return nil
}

func (m *memoryStore) IsBlockedBetween(_ context.Context, userA, userB string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, ok := m.blocks[blockKey(userA, userB)]; ok {
		return true, nil
	}
	if _, ok := m.blocks[blockKey(userB, userA)]; ok {
		return true, nil
	}
	return false, nil
}

func (m *memoryStore) BlockedUserIDsFor(_ context.Context, userID string) ([]string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	seen := make(map[string]struct{})
	for _, b := range m.blocks {
		if b.BlockerID == userID {
			seen[b.BlockedID] = struct{}{}
		} else if b.BlockedID == userID {
			seen[b.BlockerID] = struct{}{}
		}
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids, nil
}

func (m *memoryStore) CreateReport(_ context.Context, report domain.Report) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reports[report.ID] = report
	return nil
}

func (m *memoryStore) ListReports(_ context.Context, filter ReportFilter) ([]domain.Report, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []domain.Report
	for _, r := range m.reports {
		if filter.Status != "" && r.Status != filter.Status {
			continue
		}
		if filter.TargetType != "" && r.TargetType != filter.TargetType {
			continue
		}
		if filter.TargetID != "" && r.TargetID != filter.TargetID {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if filter.Offset >= len(out) {
		return []domain.Report{}, nil
	}
	out = out[filter.Offset:]
	if filter.Limit > 0 && len(out) > filter.Limit {
		out = out[:filter.Limit]
	}
	return out, nil
}

func (m *memoryStore) GetReport(_ context.Context, reportID string) (domain.Report, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.reports[reportID]
	if !ok {
		return domain.Report{}, domain.ErrNotFound
	}
	return r, nil
}

func (m *memoryStore) UpdateReport(_ context.Context, report domain.Report) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.reports[report.ID]; !ok {
		return domain.ErrNotFound
	}
	m.reports[report.ID] = report
	return nil
}

type fakeAuth struct {
	tokens map[string]struct {
		userID string
		role   domain.UserRole
	}
}

func (f fakeAuth) VerifyAccessToken(token string) (string, domain.UserRole, error) {
	entry, ok := f.tokens[token]
	if !ok {
		return "", "", domain.ErrUnauthorized
	}
	return entry.userID, entry.role, nil
}

func newTestServer(t *testing.T) (*Service, *RateLimiter, *http.ServeMux, *bytes.Buffer) {
	t.Helper()
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	store := newMemoryStore()
	svc := NewService(store, logger)
	limiter := NewRateLimiter(map[RouteClass]RateLimitRule{
		RouteReports: {Limit: 2, Window: time.Minute},
		RouteDefault: {Limit: 50, Window: time.Minute},
	})
	auth := fakeAuth{
		tokens: map[string]struct {
			userID string
			role   domain.UserRole
		}{
			"tok-alice": {userID: "user-alice", role: domain.RoleUser},
			"tok-bob":   {userID: "user-bob", role: domain.RoleUser},
			"tok-mod":   {userID: "mod-1", role: domain.RoleModerator},
		},
	}
	mux := http.NewServeMux()
	NewHandler(svc, auth, limiter).RegisterRoutes(mux)
	return svc, limiter, mux, &logBuf
}

func TestBilateralBlocksAndUnblock(t *testing.T) {
	ctx := context.Background()
	svc, _, _, logBuf := newTestServer(t)

	// Self-block is rejected.
	if _, err := svc.BlockUser(ctx, "user-alice", "user-alice"); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for self-block, got %v", err)
	}

	// Alice blocks Bob.
	block, err := svc.BlockUser(ctx, "user-alice", "user-bob")
	if err != nil {
		t.Fatalf("BlockUser failed: %v", err)
	}
	if block.BlockerID != "user-alice" || block.BlockedID != "user-bob" || block.ID == "" {
		t.Fatalf("unexpected block record: %+v", block)
	}

	// Duplicate block is idempotent.
	if _, err := svc.BlockUser(ctx, "user-alice", "user-bob"); err != nil {
		t.Fatalf("expected idempotent duplicate BlockUser, got %v", err)
	}

	// Bilateral enforcement: both directions report blocked.
	for _, pair := range [][2]string{{"user-alice", "user-bob"}, {"user-bob", "user-alice"}} {
		blocked, err := svc.IsBlockedBetween(ctx, pair[0], pair[1])
		if err != nil {
			t.Fatalf("IsBlockedBetween(%s, %s) failed: %v", pair[0], pair[1], err)
		}
		if !blocked {
			t.Fatalf("expected IsBlockedBetween(%s, %s) to be true", pair[0], pair[1])
		}
	}

	// Unrelated user is unaffected.
	blocked, err := svc.IsBlockedBetween(ctx, "user-alice", "user-carol")
	if err != nil || blocked {
		t.Fatalf("expected alice & carol not blocked, got blocked=%v err=%v", blocked, err)
	}

	// BlockedUserIDsFor returns bilateral counterpart for both users.
	aliceBlocked, err := svc.BlockedUserIDsFor(ctx, "user-alice")
	if err != nil || !slices.Equal(aliceBlocked, []string{"user-bob"}) {
		t.Fatalf("unexpected BlockedUserIDsFor(alice): %v, err=%v", aliceBlocked, err)
	}
	bobBlocked, err := svc.BlockedUserIDsFor(ctx, "user-bob")
	if err != nil || !slices.Equal(bobBlocked, []string{"user-alice"}) {
		t.Fatalf("unexpected BlockedUserIDsFor(bob): %v, err=%v", bobBlocked, err)
	}

	// If Bob also blocks Alice, Alice unblocking Bob leaves Bob's block intact.
	if _, err := svc.BlockUser(ctx, "user-bob", "user-alice"); err != nil {
		t.Fatalf("reverse BlockUser failed: %v", err)
	}
	if err := svc.UnblockUser(ctx, "user-alice", "user-bob"); err != nil {
		t.Fatalf("UnblockUser failed: %v", err)
	}
	stillBlocked, err := svc.IsBlockedBetween(ctx, "user-alice", "user-bob")
	if err != nil || !stillBlocked {
		t.Fatalf("expected reverse block to stay active, got blocked=%v err=%v", stillBlocked, err)
	}

	// Removing reverse block clears the bilateral block.
	if err := svc.UnblockUser(ctx, "user-bob", "user-alice"); err != nil {
		t.Fatalf("reverse UnblockUser failed: %v", err)
	}
	nowBlocked, err := svc.IsBlockedBetween(ctx, "user-alice", "user-bob")
	if err != nil || nowBlocked {
		t.Fatalf("expected unblocked after both blocks removed, got blocked=%v err=%v", nowBlocked, err)
	}

	logs := logBuf.String()
	if !strings.Contains(logs, "safety.block_added") || !strings.Contains(logs, "safety.block_removed") {
		t.Fatalf("expected block audit logs, got: %s", logs)
	}
}

func TestBlockHTTPHandlers(t *testing.T) {
	_, _, mux, _ := newTestServer(t)

	// Unauthenticated block fails with 401.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/users/user-bob/block", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Self-block fails with 400.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/users/user-alice/block", nil)
	req.Header.Set("Authorization", "Bearer tok-alice")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for self-block, got %d", rec.Code)
	}

	// Valid block returns 201.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/users/user-bob/block", nil)
	req.Header.Set("Authorization", "Bearer tok-alice")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// Unblock returns 204.
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/users/user-bob/block", nil)
	req.Header.Set("Authorization", "Bearer tok-alice")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestReportsModerationAndAuditPrivacy(t *testing.T) {
	_, _, mux, logBuf := newTestServer(t)

	// User submits a report; sensitive free-text must not leak into audit logs.
	sensitiveNote := "12.9716,77.5946 secret venue door code 9999"
	body := `{"target_type":"user","target_id":"user-bob","reason":"harassment","details":"` + sensitiveNote + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reports", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer tok-alice")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 submitting report, got %d: %s", rec.Code, rec.Body.String())
	}

	var created domain.Report
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if created.Status != domain.ReportOpen {
		t.Fatalf("expected unverified report status %q, got %q", domain.ReportOpen, created.Status)
	}
	if created.ReporterID != "user-alice" || created.ReviewedBy != "" || created.ModeratorNotes != "" {
		t.Fatalf("unexpected initial report fields: %+v", created)
	}

	// Attempt to spoof status on submit is rejected (unknown field).
	spoof := `{"target_type":"user","target_id":"user-bob","reason":"spam","status":"resolved"}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/reports", strings.NewReader(spoof))
	req.Header.Set("Authorization", "Bearer tok-alice")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when attempting to set status on report submit, got %d", rec.Code)
	}

	// Non-moderator gets 403 on all /admin/reports* endpoints.
	adminChecks := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/admin/reports", ""},
		{http.MethodGet, "/api/v1/admin/reports/" + created.ID, ""},
		{http.MethodPatch, "/api/v1/admin/reports/" + created.ID, `{"status":"resolved","moderator_notes":"checked"}`},
	}
	for _, tc := range adminChecks {
		var rdr *strings.Reader
		if tc.body != "" {
			rdr = strings.NewReader(tc.body)
		} else {
			rdr = strings.NewReader("")
		}
		// Unauthenticated -> 401.
		req = httptest.NewRequest(tc.method, tc.path, rdr)
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s unauthenticated: expected 401, got %d", tc.method, tc.path, rec.Code)
		}

		// Regular user -> 403.
		if tc.body != "" {
			rdr = strings.NewReader(tc.body)
		} else {
			rdr = strings.NewReader("")
		}
		req = httptest.NewRequest(tc.method, tc.path, rdr)
		req.Header.Set("Authorization", "Bearer tok-alice")
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s as regular user: expected 403, got %d", tc.method, tc.path, rec.Code)
		}
	}

	// Moderator lists reports -> 200.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/reports?status=open", nil)
	req.Header.Set("Authorization", "Bearer tok-mod")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 listing reports as moderator, got %d: %s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Reports []domain.Report `json:"reports"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if len(listResp.Reports) != 1 || listResp.Reports[0].ID != created.ID {
		t.Fatalf("unexpected report list: %+v", listResp.Reports)
	}

	// Moderator gets report -> 200.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/reports/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer tok-mod")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 getting report as moderator, got %d: %s", rec.Code, rec.Body.String())
	}

	// Moderator gets missing report -> 404.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/reports/rpt_missing", nil)
	req.Header.Set("Authorization", "Bearer tok-mod")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing report, got %d", rec.Code)
	}

	// Moderator reviews report -> 200, updates status, notes, reviewed_by.
	modNote := "reviewed context; venue coords 12.9716,77.5946 redacted"
	patchBody := `{"status":"dismissed","moderator_notes":"` + modNote + `"}`
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/admin/reports/"+created.ID, strings.NewReader(patchBody))
	req.Header.Set("Authorization", "Bearer tok-mod")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 reviewing report as moderator, got %d: %s", rec.Code, rec.Body.String())
	}
	var updated domain.Report
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode updated report: %v", err)
	}
	if updated.Status != domain.ReportDismissed || updated.ReviewedBy != "mod-1" || updated.ModeratorNotes != modNote {
		t.Fatalf("unexpected reviewed report: %+v", updated)
	}

	// Verify audit logs contain actions but NEVER sensitive details, moderator notes, or coordinates.
	logs := logBuf.String()
	for _, want := range []string{"safety.report_submitted", "safety.report_review_denied", "safety.reports_listed", "safety.report_viewed", "safety.report_reviewed"} {
		if !strings.Contains(logs, want) {
			t.Fatalf("expected audit log event %q, logs: %s", want, logs)
		}
	}
	for _, forbidden := range []string{"12.9716", "77.5946", "door code 9999", "redacted"} {
		if strings.Contains(logs, forbidden) {
			t.Fatalf("audit logs leaked sensitive value %q: %s", forbidden, logs)
		}
	}
}

func TestRateLimiterSlidingWindowAndHTTP(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	rl := NewRateLimiter(map[RouteClass]RateLimitRule{
		RouteAuth:     {Limit: 2, Window: 10 * time.Second},
		RouteReports:  {Limit: 2, Window: time.Minute},
		RouteMessages: {Limit: 3, Window: 10 * time.Second},
		RouteDefault:  {Limit: 5, Window: 10 * time.Second},
	}).WithClock(func() time.Time { return now })

	// First two auth calls succeed.
	if res := rl.Allow(RouteAuth, "10.0.0.1"); !res.Allowed || res.Remaining != 1 {
		t.Fatalf("expected first call allowed with remaining=1, got %+v", res)
	}
	now = now.Add(4 * time.Second)
	if res := rl.Allow(RouteAuth, "10.0.0.1"); !res.Allowed || res.Remaining != 0 {
		t.Fatalf("expected second call allowed with remaining=0, got %+v", res)
	}

	// Third call within window is denied.
	res := rl.Allow(RouteAuth, "10.0.0.1")
	if res.Allowed || res.RetryAfter <= 0 {
		t.Fatalf("expected third call denied with positive retryAfter, got %+v", res)
	}

	// Different key or route class is isolated.
	if !rl.Allow(RouteAuth, "10.0.0.2").Allowed {
		t.Fatal("expected different IP to be allowed")
	}
	if !rl.Allow(RouteMessages, "10.0.0.1").Allowed {
		t.Fatal("expected different route class to be allowed")
	}

	// Slide past the first hit (t=0 + 10s = t=10s); one slot frees up.
	now = now.Add(7 * time.Second) // t=11s
	if !rl.Allow(RouteAuth, "10.0.0.1").Allowed {
		t.Fatal("expected slot to free up after sliding window passed first hit")
	}
	// Still limited immediately after because t=4s hit is still inside the window.
	if rl.Allow(RouteAuth, "10.0.0.1").Allowed {
		t.Fatal("expected rate limit to remain enforced while second hit is in window")
	}

	// Middleware returns 429 with Retry-After header.
	mw := rl.Middleware(RouteReports, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/reports", nil)
		req.RemoteAddr = "192.0.2.10:54321"
		rec := httptest.NewRecorder()
		mw.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i+1, rec.Code)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reports", nil)
	req.RemoteAddr = "192.0.2.10:54321"
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" || rec.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Fatalf("expected Retry-After and X-RateLimit-Remaining=0 headers, got %v", rec.Header())
	}

	// Concurrent access safety check (verified under -race).
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			rl.Allow(RouteDefault, "shared-user")
			if id%2 == 0 {
				rl.Allow(RouteMessages, "other-user")
			}
		}(i)
	}
	wg.Wait()
}
