package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

const (
	defaultAccessTTL  = 15 * time.Minute
	defaultRefreshTTL = 30 * 24 * time.Hour
	defaultBcryptCost = bcrypt.DefaultCost
	minPasswordLen    = 8
	maxPasswordBytes  = 72
	maxDisplayNameLen = 80
	minAgeYears       = 18
	maxAgeYears       = 130
	tokenTypeAccess   = "access"
	tokenTypeRefresh  = "refresh"
)

var _ domain.Authenticator = (*Service)(nil)

// Store defines the user persistence operations required by auth.
type Store interface {
	CreateUser(ctx context.Context, user domain.User) (domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
	GetUserByID(ctx context.Context, id string) (domain.User, error)
}

// RefreshTokenStore persists active refresh token hashes for rotation and revocation.
type RefreshTokenStore interface {
	SaveRefreshToken(ctx context.Context, tokenHash, userID string, expiresAt time.Time) error
	ConsumeRefreshToken(ctx context.Context, tokenHash string) (userID string, err error)
	RevokeRefreshToken(ctx context.Context, tokenHash string) error
	RevokeAllUserTokens(ctx context.Context, userID string) error
}

// Config configures the auth service.
type Config struct {
	TokenSecret  string
	AccessTTL    time.Duration
	RefreshTTL   time.Duration
	BcryptCost   int
	RefreshStore RefreshTokenStore
	Now          func() time.Time
}

// RegisterInput contains validated fields for creating a new adult user account.
type RegisterInput struct {
	Email       string   `json:"email"`
	Password    string   `json:"password"`
	DisplayName string   `json:"display_name"`
	DateOfBirth string   `json:"date_of_birth"` // YYYY-MM-DD
	Bio         string   `json:"bio,omitempty"`
	Languages   []string `json:"languages,omitempty"`
}

// LoginInput contains credentials for user login.
type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// TokenPair represents an issued access/refresh token pair.
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
}

// AuthResult is returned on register and login.
type AuthResult struct {
	User   domain.User `json:"user"`
	Tokens TokenPair   `json:"tokens"`
}

type tokenHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type tokenClaims struct {
	Sub  string          `json:"sub"`
	Role domain.UserRole `json:"role"`
	Typ  string          `json:"typ"`
	JTI  string          `json:"jti"`
	Iat  int64           `json:"iat"`
	Exp  int64           `json:"exp"`
}

// Service implements authentication, token signing/rotation, and 18+ verification.
type Service struct {
	store        Store
	refreshStore RefreshTokenStore
	secret       []byte
	accessTTL    time.Duration
	refreshTTL   time.Duration
	bcryptCost   int
	now          func() time.Time
}

// NewService creates an auth Service with sensible defaults for TTLs and token storage.
func NewService(store Store, cfg Config) (*Service, error) {
	if store == nil {
		return nil, fmt.Errorf("%w: auth store is required", domain.ErrValidation)
	}
	if len(cfg.TokenSecret) == 0 {
		return nil, fmt.Errorf("%w: token secret is required", domain.ErrValidation)
	}
	accessTTL := cfg.AccessTTL
	if accessTTL <= 0 {
		accessTTL = defaultAccessTTL
	}
	refreshTTL := cfg.RefreshTTL
	if refreshTTL <= 0 {
		refreshTTL = defaultRefreshTTL
	}
	bcryptCost := cfg.BcryptCost
	if bcryptCost == 0 {
		bcryptCost = defaultBcryptCost
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	refreshStore := cfg.RefreshStore
	if refreshStore == nil {
		mem := NewMemoryRefreshTokenStore()
		mem.now = nowFn
		refreshStore = mem
	}
	return &Service{
		store:        store,
		refreshStore: refreshStore,
		secret:       []byte(cfg.TokenSecret),
		accessTTL:    accessTTL,
		refreshTTL:   refreshTTL,
		bcryptCost:   bcryptCost,
		now:          nowFn,
	}, nil
}

// VerifyAdultAge strictly validates a YYYY-MM-DD date of birth and rejects users under 18.
func VerifyAdultAge(dob string, now time.Time) error {
	trimmed := strings.TrimSpace(dob)
	if len(trimmed) != len("2006-01-02") {
		return fmt.Errorf("%w: date_of_birth must use YYYY-MM-DD format", domain.ErrValidation)
	}
	birth, err := time.Parse("2006-01-02", trimmed)
	if err != nil || birth.Format("2006-01-02") != trimmed {
		return fmt.Errorf("%w: invalid date_of_birth", domain.ErrValidation)
	}

	nowUTC := now.UTC()
	today := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC)
	if birth.After(today) {
		return fmt.Errorf("%w: date_of_birth cannot be in the future", domain.ErrValidation)
	}

	age := today.Year() - birth.Year()
	if today.Month() < birth.Month() || (today.Month() == birth.Month() && today.Day() < birth.Day()) {
		age--
	}
	if age > maxAgeYears {
		return fmt.Errorf("%w: invalid date_of_birth", domain.ErrValidation)
	}
	if age < minAgeYears {
		return domain.ErrUnderage
	}
	return nil
}

// Register creates a new user account after validating credentials and 18+ eligibility.
func (s *Service) Register(ctx context.Context, input RegisterInput) (AuthResult, error) {
	email, err := normalizeEmail(input.Email)
	if err != nil {
		return AuthResult{}, err
	}
	if err := validatePassword(input.Password); err != nil {
		return AuthResult{}, err
	}
	displayName := strings.TrimSpace(input.DisplayName)
	if displayName == "" || utf8.RuneCountInString(displayName) > maxDisplayNameLen {
		return AuthResult{}, fmt.Errorf("%w: display_name is required and must be at most %d characters", domain.ErrValidation, maxDisplayNameLen)
	}
	now := s.now().UTC()
	if err := VerifyAdultAge(input.DateOfBirth, now); err != nil {
		return AuthResult{}, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), s.bcryptCost)
	if err != nil {
		return AuthResult{}, fmt.Errorf("hash password: %w", err)
	}
	id, err := newID("usr_")
	if err != nil {
		return AuthResult{}, fmt.Errorf("generate user id: %w", err)
	}

	user := domain.User{
		ID:           id,
		Email:        email,
		PasswordHash: string(hash),
		DisplayName:  displayName,
		Bio:          strings.TrimSpace(input.Bio),
		Languages:    cleanLanguages(input.Languages),
		DateOfBirth:  strings.TrimSpace(input.DateOfBirth),
		Role:         domain.RoleUser,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	created, err := s.store.CreateUser(ctx, user)
	if err != nil {
		return AuthResult{}, err
	}
	tokens, err := s.issueTokenPair(ctx, created.ID, created.Role, now)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{User: created, Tokens: tokens}, nil
}

// Login authenticates an existing non-deleted user and issues a fresh token pair.
func (s *Service) Login(ctx context.Context, input LoginInput) (AuthResult, error) {
	email, err := normalizeEmail(input.Email)
	if err != nil {
		return AuthResult{}, domain.ErrUnauthorized
	}
	if input.Password == "" {
		return AuthResult{}, domain.ErrUnauthorized
	}

	user, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return AuthResult{}, domain.ErrUnauthorized
		}
		return AuthResult{}, err
	}
	if user.Deleted {
		return AuthResult{}, domain.ErrUnauthorized
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)); err != nil {
		return AuthResult{}, domain.ErrUnauthorized
	}

	tokens, err := s.issueTokenPair(ctx, user.ID, user.Role, s.now().UTC())
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{User: user, Tokens: tokens}, nil
}

// Refresh rotates a valid single-use refresh token for a new access/refresh token pair.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (TokenPair, error) {
	claims, err := s.verifyToken(refreshToken, tokenTypeRefresh)
	if err != nil {
		return TokenPair{}, domain.ErrUnauthorized
	}
	tokenHash := hashToken(refreshToken)
	userID, err := s.refreshStore.ConsumeRefreshToken(ctx, tokenHash)
	if err != nil || userID != claims.Sub {
		return TokenPair{}, domain.ErrUnauthorized
	}

	user, err := s.store.GetUserByID(ctx, userID)
	if err != nil || user.Deleted {
		return TokenPair{}, domain.ErrUnauthorized
	}

	return s.issueTokenPair(ctx, user.ID, user.Role, s.now().UTC())
}

// Logout revokes the supplied refresh token idempotently.
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	trimmed := strings.TrimSpace(refreshToken)
	if trimmed == "" {
		return nil
	}
	return s.refreshStore.RevokeRefreshToken(ctx, hashToken(trimmed))
}

// RevokeAllUserTokens revokes all active refresh tokens owned by userID.
func (s *Service) RevokeAllUserTokens(ctx context.Context, userID string) error {
	if strings.TrimSpace(userID) == "" {
		return nil
	}
	return s.refreshStore.RevokeAllUserTokens(ctx, userID)
}

// VerifyAccessToken validates an HMAC-SHA256 access token and returns caller identity.
func (s *Service) VerifyAccessToken(token string) (string, domain.UserRole, error) {
	claims, err := s.verifyToken(token, tokenTypeAccess)
	if err != nil {
		return "", "", domain.ErrUnauthorized
	}
	return claims.Sub, claims.Role, nil
}

func (s *Service) issueTokenPair(ctx context.Context, userID string, role domain.UserRole, now time.Time) (TokenPair, error) {
	accessToken, err := s.signToken(userID, role, tokenTypeAccess, now, s.accessTTL)
	if err != nil {
		return TokenPair{}, err
	}
	refreshToken, err := s.signToken(userID, role, tokenTypeRefresh, now, s.refreshTTL)
	if err != nil {
		return TokenPair{}, err
	}
	if err := s.refreshStore.SaveRefreshToken(ctx, hashToken(refreshToken), userID, now.Add(s.refreshTTL)); err != nil {
		return TokenPair{}, fmt.Errorf("store refresh token: %w", err)
	}
	return TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.accessTTL.Seconds()),
	}, nil
}

func (s *Service) signToken(userID string, role domain.UserRole, typ string, now time.Time, ttl time.Duration) (string, error) {
	jti, err := newID("")
	if err != nil {
		return "", fmt.Errorf("generate token id: %w", err)
	}
	headerBytes, err := json.Marshal(tokenHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", err
	}
	claimsBytes, err := json.Marshal(tokenClaims{
		Sub:  userID,
		Role: role,
		Typ:  typ,
		JTI:  jti,
		Iat:  now.Unix(),
		Exp:  now.Add(ttl).Unix(),
	})
	if err != nil {
		return "", err
	}

	encodedHeader := base64.RawURLEncoding.EncodeToString(headerBytes)
	encodedClaims := base64.RawURLEncoding.EncodeToString(claimsBytes)
	signingInput := encodedHeader + "." + encodedClaims
	sig := s.computeMAC(signingInput)
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func (s *Service) verifyToken(token, expectedTyp string) (tokenClaims, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return tokenClaims{}, domain.ErrUnauthorized
	}
	signingInput := parts[0] + "." + parts[1]
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return tokenClaims{}, domain.ErrUnauthorized
	}
	expectedSig := s.computeMAC(signingInput)
	if !hmac.Equal(sig, expectedSig) {
		return tokenClaims{}, domain.ErrUnauthorized
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return tokenClaims{}, domain.ErrUnauthorized
	}
	var hdr tokenHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil || hdr.Alg != "HS256" || hdr.Typ != "JWT" {
		return tokenClaims{}, domain.ErrUnauthorized
	}

	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return tokenClaims{}, domain.ErrUnauthorized
	}
	var claims tokenClaims
	if err := json.Unmarshal(claimsBytes, &claims); err != nil {
		return tokenClaims{}, domain.ErrUnauthorized
	}
	if claims.Typ != expectedTyp || claims.Sub == "" {
		return tokenClaims{}, domain.ErrUnauthorized
	}
	if claims.Exp <= s.now().UTC().Unix() {
		return tokenClaims{}, domain.ErrUnauthorized
	}
	return claims, nil
}

func (s *Service) computeMAC(signingInput string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(signingInput))
	return mac.Sum(nil)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func normalizeEmail(raw string) (string, error) {
	trimmed := strings.TrimSpace(strings.ToLower(raw))
	if trimmed == "" {
		return "", fmt.Errorf("%w: email is required", domain.ErrValidation)
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address != trimmed || addr.Name != "" {
		return "", fmt.Errorf("%w: invalid email address", domain.ErrValidation)
	}
	at := strings.LastIndexByte(trimmed, '@')
	if at <= 0 || !strings.Contains(trimmed[at+1:], ".") {
		return "", fmt.Errorf("%w: invalid email address", domain.ErrValidation)
	}
	return trimmed, nil
}

func validatePassword(pw string) error {
	if utf8.RuneCountInString(pw) < minPasswordLen {
		return fmt.Errorf("%w: password must be at least %d characters", domain.ErrValidation, minPasswordLen)
	}
	if len(pw) > maxPasswordBytes {
		return fmt.Errorf("%w: password must be at most %d bytes", domain.ErrValidation, maxPasswordBytes)
	}
	return nil
}

func cleanLanguages(langs []string) []string {
	if len(langs) == 0 {
		return nil
	}
	out := make([]string, 0, len(langs))
	for _, l := range langs {
		t := strings.TrimSpace(l)
		if t != "" {
			out = append(out, t)
		}
		if len(out) >= 10 {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func newID(prefix string) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b), nil
}

type storedRefreshToken struct {
	userID    string
	expiresAt time.Time
}

// MemoryRefreshTokenStore is a concurrency-safe in-memory RefreshTokenStore
// suitable for local development and unit tests.
type MemoryRefreshTokenStore struct {
	mu     sync.Mutex
	tokens map[string]storedRefreshToken
	now    func() time.Time
}

// NewMemoryRefreshTokenStore returns a new MemoryRefreshTokenStore.
func NewMemoryRefreshTokenStore() *MemoryRefreshTokenStore {
	return &MemoryRefreshTokenStore{
		tokens: make(map[string]storedRefreshToken),
		now:    func() time.Time { return time.Now().UTC() },
	}
}

func (m *MemoryRefreshTokenStore) SaveRefreshToken(_ context.Context, tokenHash, userID string, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens[tokenHash] = storedRefreshToken{userID: userID, expiresAt: expiresAt}
	return nil
}

func (m *MemoryRefreshTokenStore) ConsumeRefreshToken(_ context.Context, tokenHash string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.tokens[tokenHash]
	if !ok {
		return "", domain.ErrUnauthorized
	}
	delete(m.tokens, tokenHash)
	if !entry.expiresAt.After(m.now().UTC()) {
		return "", domain.ErrUnauthorized
	}
	return entry.userID, nil
}

func (m *MemoryRefreshTokenStore) RevokeRefreshToken(_ context.Context, tokenHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tokens, tokenHash)
	return nil
}

func (m *MemoryRefreshTokenStore) RevokeAllUserTokens(_ context.Context, userID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, v := range m.tokens {
		if v.userID == userID {
			delete(m.tokens, k)
		}
	}
	return nil
}
