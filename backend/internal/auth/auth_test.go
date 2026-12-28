package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

type fakeUserStore struct {
	mu      sync.Mutex
	byID    map[string]domain.User
	byEmail map[string]string
}

func newFakeUserStore() *fakeUserStore {
	return &fakeUserStore{
		byID:    make(map[string]domain.User),
		byEmail: make(map[string]string),
	}
}

func (f *fakeUserStore) CreateUser(_ context.Context, user domain.User) (domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.byEmail[user.Email]; exists {
		return domain.User{}, domain.ErrConflict
	}
	f.byID[user.ID] = user
	f.byEmail[user.Email] = user.ID
	return user, nil
}

func (f *fakeUserStore) GetUserByEmail(_ context.Context, email string) (domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.byEmail[email]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return f.byID[id], nil
}

func (f *fakeUserStore) GetUserByID(_ context.Context, id string) (domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.byID[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return u, nil
}

func TestVerifyAdultAge(t *testing.T) {
	now := time.Date(2026, 2, 28, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name    string
		dob     string
		wantErr error
	}{
		{"turns 18 today", "2008-02-28", nil},
		{"older adult", "1995-07-14", nil},
		{"turns 18 tomorrow", "2008-03-01", domain.ErrUnderage},
		{"leap day not yet 18 on feb 28", "2008-02-29", domain.ErrUnderage},
		{"clearly underage", "2012-01-01", domain.ErrUnderage},
		{"future date", "2027-01-01", domain.ErrValidation},
		{"bad format", "28-02-2000", domain.ErrValidation},
		{"invalid calendar date", "2000-02-30", domain.ErrValidation},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := VerifyAdultAge(tc.dob, now)
			if tc.wantErr == nil && err != nil {
				t.Fatalf("expected nil error, got %v", err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestRegisterLoginRefreshLogout(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	svc, err := NewService(newFakeUserStore(), Config{
		TokenSecret: "test-secret-key-for-unit-tests",
		AccessTTL:   15 * time.Minute,
		RefreshTTL:  24 * time.Hour,
		BcryptCost:  bcrypt.MinCost,
		Now:         func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	ctx := context.Background()

	// Underage registration must fail with ErrUnderage.
	_, err = svc.Register(ctx, RegisterInput{
		Email:       "kid@example.com",
		Password:    "password123",
		DisplayName: "Kid",
		DateOfBirth: "2010-01-01",
	})
	if !errors.Is(err, domain.ErrUnderage) {
		t.Fatalf("expected ErrUnderage, got %v", err)
	}

	// Adult registration succeeds and normalizes email.
	reg, err := svc.Register(ctx, RegisterInput{
		Email:       "Alice@Example.COM",
		Password:    "supersecret1",
		DisplayName: "Alice",
		DateOfBirth: "1998-05-20",
	})
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if reg.User.Email != "alice@example.com" {
		t.Fatalf("expected normalized email, got %q", reg.User.Email)
	}

	// Duplicate email fails.
	_, err = svc.Register(ctx, RegisterInput{
		Email:       "alice@example.com",
		Password:    "supersecret1",
		DisplayName: "Alice 2",
		DateOfBirth: "1998-05-20",
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}

	// Access token verifies; refresh token must NOT verify as access token.
	uid, role, err := svc.VerifyAccessToken(reg.Tokens.AccessToken)
	if err != nil || uid != reg.User.ID || role != domain.RoleUser {
		t.Fatalf("VerifyAccessToken failed: uid=%q role=%q err=%v", uid, role, err)
	}
	if _, _, err := svc.VerifyAccessToken(reg.Tokens.RefreshToken); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected refresh token rejected as access token, got %v", err)
	}

	// Wrong password fails login.
	if _, err := svc.Login(ctx, LoginInput{Email: "alice@example.com", Password: "wrongpassword"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized on wrong password, got %v", err)
	}

	// Valid login succeeds.
	logged, err := svc.Login(ctx, LoginInput{Email: "alice@example.com", Password: "supersecret1"})
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}

	// Refresh rotates token once; replaying old refresh token fails.
	rotated, err := svc.Refresh(ctx, logged.Tokens.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh failed: %v", err)
	}
	if _, err := svc.Refresh(ctx, logged.Tokens.RefreshToken); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected replayed refresh token to fail, got %v", err)
	}

	// Logout revokes the new refresh token.
	if err := svc.Logout(ctx, rotated.RefreshToken); err != nil {
		t.Fatalf("Logout failed: %v", err)
	}
	if _, err := svc.Refresh(ctx, rotated.RefreshToken); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected revoked refresh token to fail, got %v", err)
	}

	// Expired access token is rejected.
	now = now.Add(20 * time.Minute)
	if _, _, err := svc.VerifyAccessToken(rotated.AccessToken); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expected expired access token to fail, got %v", err)
	}
}

func TestMiddlewareAndHandlers(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	svc, err := NewService(newFakeUserStore(), Config{
		TokenSecret: "handler-test-secret",
		BcryptCost:  bcrypt.MinCost,
		Now:         func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	mux := http.NewServeMux()
	NewHandler(svc).RegisterRoutes(mux)
	mux.Handle("GET /protected", Middleware(svc)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := CurrentUser(r.Context())
		if !ok {
			t.Fatal("expected user identity in context")
		}
		writeJSON(w, http.StatusOK, map[string]string{"user_id": id.UserID, "role": string(id.Role)})
	})))

	// Register underage via HTTP -> 403.
	body, _ := json.Marshal(RegisterInput{
		Email:       "minor@example.com",
		Password:    "password123",
		DisplayName: "Minor",
		DateOfBirth: "2011-05-05",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for underage registration, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Register adult via HTTP -> 201.
	body, _ = json.Marshal(RegisterInput{
		Email:       "bob@example.com",
		Password:    "password123",
		DisplayName: "Bob",
		DateOfBirth: "1990-01-15",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(body))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d (%s)", rec.Code, rec.Body.String())
	}
	var res AuthResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	// Missing header -> 401.
	req = httptest.NewRequest(http.MethodGet, "/protected", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// Valid Bearer token -> 200.
	req = httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+res.Tokens.AccessToken)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid token, got %d (%s)", rec.Code, rec.Body.String())
	}
}
