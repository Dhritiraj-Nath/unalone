package db

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

// MeetupFilter narrows public meetup discovery. Geospatial filtering strictly uses
// PublicLocation.Point — ExactVenue is never read for discovery matching.
type MeetupFilter struct {
	Status            domain.MeetupStatus
	Category          string
	Language          string
	Mode              domain.MeetupMode
	ViewerID          string
	HasGeo            bool
	Lat               float64
	Lng               float64
	MaxDistanceMeters float64
	Limit             int
}

// MeetupUpdate describes mutable meetup fields applied by the creator.
type MeetupUpdate struct {
	Title            *string
	Description      *string
	ActivityCategory *string
	Mode             *domain.MeetupMode
	MaxCapacity      *int
	Languages        *[]string
	StartTime        *time.Time
	PublicLocation   *domain.ApproxLocation
	ExactVenue       *domain.ExactVenue
}

// MemoryStore is a concurrency-safe in-memory implementation of all 9 collections,
// enforcing Unalone's uniqueness, atomic capacity, idempotency, block, and cascade invariants
// for fast unit and race tests without requiring a running MongoDB instance.
type MemoryStore struct {
	mu sync.RWMutex

	users           map[string]domain.User
	usersByEmail    map[string]string
	meetups         map[string]domain.Meetup
	joinRequests    map[string]domain.JoinRequest
	pendingReqIndex map[string]string // meetupID\x00userID -> requestID
	participants    map[string]domain.MeetupParticipant
	messages        map[string][]domain.Message
	blocks          map[string]domain.Block // blockerID\x00blockedID -> Block
	reports         map[string]domain.Report
	confirmations   map[string][]domain.MeetupConfirmation
	deviceTokens    map[string]domain.DeviceToken // token -> DeviceToken
}

var (
	_ domain.BlockChecker       = (*MemoryStore)(nil)
	_ domain.MembershipChecker  = (*MemoryStore)(nil)
	_ domain.UserMessageRemover = (*MemoryStore)(nil)
)

// NewMemoryStore creates an empty, concurrency-safe in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		users:           make(map[string]domain.User),
		usersByEmail:    make(map[string]string),
		meetups:         make(map[string]domain.Meetup),
		joinRequests:    make(map[string]domain.JoinRequest),
		pendingReqIndex: make(map[string]string),
		participants:    make(map[string]domain.MeetupParticipant),
		messages:        make(map[string][]domain.Message),
		blocks:          make(map[string]domain.Block),
		reports:         make(map[string]domain.Report),
		confirmations:   make(map[string][]domain.MeetupConfirmation),
		deviceTokens:    make(map[string]domain.DeviceToken),
	}
}

func compositeKey(a, b string) string {
	return a + "\x00" + b
}

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("db: crypto/rand failed: %v", err))
	}
	return hex.EncodeToString(b[:])
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func cloneTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	cp := *t
	return &cp
}

func cloneGeoPoint(p domain.GeoPoint) domain.GeoPoint {
	return domain.GeoPoint{
		Type:        p.Type,
		Coordinates: slices.Clone(p.Coordinates),
	}
}

func cloneUser(u domain.User) domain.User {
	u.Languages = slices.Clone(u.Languages)
	return u
}

func cloneMeetup(m domain.Meetup) domain.Meetup {
	m.Languages = slices.Clone(m.Languages)
	m.StartTime = cloneTimePtr(m.StartTime)
	m.ClosedAt = cloneTimePtr(m.ClosedAt)
	m.PublicLocation.Point = cloneGeoPoint(m.PublicLocation.Point)
	m.ExactVenue.Point = cloneGeoPoint(m.ExactVenue.Point)
	return m
}

// --- Users ---

// CreateUser inserts a new user, enforcing unique normalized email.
func (s *MemoryStore) CreateUser(_ context.Context, u domain.User) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	email := normalizeEmail(u.Email)
	if email == "" {
		return domain.User{}, fmt.Errorf("email is required: %w", domain.ErrValidation)
	}
	if _, exists := s.usersByEmail[email]; exists {
		return domain.User{}, domain.ErrConflict
	}

	now := time.Now().UTC()
	if u.ID == "" {
		u.ID = newID()
	}
	if _, exists := s.users[u.ID]; exists {
		return domain.User{}, domain.ErrConflict
	}
	u.Email = email
	if u.Role == "" {
		u.Role = domain.RoleUser
	}
	u.Deleted = false
	if u.CreatedAt.IsZero() {
		u.CreatedAt = now
	}
	u.UpdatedAt = u.CreatedAt

	stored := cloneUser(u)
	s.users[stored.ID] = stored
	s.usersByEmail[email] = stored.ID
	return cloneUser(stored), nil
}

// GetUserByID returns an active (non-deleted) user by ID.
func (s *MemoryStore) GetUserByID(_ context.Context, userID string) (domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	u, ok := s.users[userID]
	if !ok || u.Deleted {
		return domain.User{}, domain.ErrNotFound
	}
	return cloneUser(u), nil
}

// GetUserByEmail returns an active (non-deleted) user by email.
func (s *MemoryStore) GetUserByEmail(_ context.Context, email string) (domain.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	id, ok := s.usersByEmail[normalizeEmail(email)]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	u, ok := s.users[id]
	if !ok || u.Deleted {
		return domain.User{}, domain.ErrNotFound
	}
	return cloneUser(u), nil
}

// UpdateUser updates mutable profile fields on an existing user.
func (s *MemoryStore) UpdateUser(_ context.Context, userID, displayName, bio string, languages []string) (domain.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.users[userID]
	if !ok || u.Deleted {
		return domain.User{}, domain.ErrNotFound
	}
	u.DisplayName = displayName
	u.Bio = bio
	u.Languages = slices.Clone(languages)
	u.UpdatedAt = time.Now().UTC()
	s.users[userID] = u
	return cloneUser(u), nil
}

// DeleteUserCascade closes all active meetups owned by userID first (expiring pending requests),
// removes the user's memberships (decrementing active meetup counts), cancels their outgoing
// pending requests, removes their messages, blocks, device tokens, and deletes the user profile.
func (s *MemoryStore) DeleteUserCascade(_ context.Context, userID string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.users[userID]
	if !ok {
		return nil, domain.ErrNotFound
	}

	now := time.Now().UTC()
	var closedMeetupIDs []string

	// 1. Close active meetups owned by the user first and expire pending join requests.
	for id, m := range s.meetups {
		if m.CreatorID == userID && m.Status == domain.MeetupActive {
			s.closeMeetupLocked(id, now)
			closedMeetupIDs = append(closedMeetupIDs, id)
		}
	}
	sort.Strings(closedMeetupIDs)

	// 2. Cancel outgoing pending join requests submitted by the user.
	for reqID, req := range s.joinRequests {
		if req.UserID == userID && req.Status == domain.RequestPending {
			req.Status = domain.RequestCancelled
			req.UpdatedAt = now
			s.joinRequests[reqID] = req
			delete(s.pendingReqIndex, compositeKey(req.MeetupID, req.UserID))
		}
	}

	// 3. Remove memberships for the deleted user and keep active meetup counts accurate.
	for pKey, p := range s.participants {
		if p.UserID == userID {
			if m, exists := s.meetups[p.MeetupID]; exists && m.Status == domain.MeetupActive && m.ParticipantCount > 0 {
				m.ParticipantCount--
				m.UpdatedAt = now
				s.meetups[p.MeetupID] = m
			}
			delete(s.participants, pKey)
		}
	}

	// 4. Delete all messages authored by the user.
	s.deleteMessagesByUserLocked(userID)

	// 5. Remove blocks involving the user in either direction.
	for bKey, b := range s.blocks {
		if b.BlockerID == userID || b.BlockedID == userID {
			delete(s.blocks, bKey)
		}
	}

	// 6. Remove push notification device tokens for the user.
	for tok, dt := range s.deviceTokens {
		if dt.UserID == userID {
			delete(s.deviceTokens, tok)
		}
	}

	// 7. Remove user profile and unique email index entry.
	delete(s.usersByEmail, normalizeEmail(u.Email))
	delete(s.users, userID)

	return closedMeetupIDs, nil
}

// --- Blocks ---

// BlockUser records a directed block from blockerID to blockedID (idempotent).
func (s *MemoryStore) BlockUser(_ context.Context, blockerID, blockedID string) (domain.Block, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if blockerID == "" || blockedID == "" || blockerID == blockedID {
		return domain.Block{}, fmt.Errorf("invalid block participants: %w", domain.ErrValidation)
	}

	key := compositeKey(blockerID, blockedID)
	if existing, ok := s.blocks[key]; ok {
		return existing, nil
	}

	b := domain.Block{
		ID:        newID(),
		BlockerID: blockerID,
		BlockedID: blockedID,
		CreatedAt: time.Now().UTC(),
	}
	s.blocks[key] = b
	return b, nil
}

// UnblockUser removes a block from blockerID to blockedID (idempotent).
func (s *MemoryStore) UnblockUser(_ context.Context, blockerID, blockedID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.blocks, compositeKey(blockerID, blockedID))
	return nil
}

// IsBlockedBetween reports whether a block exists in either direction between userA and userB.
func (s *MemoryStore) IsBlockedBetween(_ context.Context, userA, userB string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.isBlockedBetweenLocked(userA, userB), nil
}

func (s *MemoryStore) isBlockedBetweenLocked(userA, userB string) bool {
	if userA == "" || userB == "" || userA == userB {
		return false
	}
	if _, ok := s.blocks[compositeKey(userA, userB)]; ok {
		return true
	}
	_, ok := s.blocks[compositeKey(userB, userA)]
	return ok
}

// BlockedUserIDsFor returns all user IDs bilaterally blocked with userID.
func (s *MemoryStore) BlockedUserIDsFor(_ context.Context, userID string) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	seen := make(map[string]struct{})
	for _, b := range s.blocks {
		if b.BlockerID == userID {
			seen[b.BlockedID] = struct{}{}
		} else if b.BlockedID == userID {
			seen[b.BlockerID] = struct{}{}
		}
	}

	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

// ListBlocks returns all blocks initiated by blockerID.
func (s *MemoryStore) ListBlocks(_ context.Context, blockerID string) ([]domain.Block, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []domain.Block
	for _, b := range s.blocks {
		if b.BlockerID == blockerID {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// --- Meetups ---

// CreateMeetup atomically creates an active meetup and inserts its creator as participant #1.
func (s *MemoryStore) CreateMeetup(_ context.Context, m domain.Meetup) (domain.Meetup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if m.CreatorID == "" {
		return domain.Meetup{}, fmt.Errorf("creator_id is required: %w", domain.ErrValidation)
	}
	if m.MaxCapacity < 1 {
		return domain.Meetup{}, fmt.Errorf("max_capacity must be at least 1: %w", domain.ErrValidation)
	}
	if m.Mode == "" {
		m.Mode = domain.ModeOpen
	}
	if m.Mode != domain.ModeOpen && m.Mode != domain.ModeApproval {
		return domain.Meetup{}, fmt.Errorf("invalid meetup mode %q: %w", m.Mode, domain.ErrValidation)
	}

	now := time.Now().UTC()
	if m.ID == "" {
		m.ID = newID()
	}
	if _, exists := s.meetups[m.ID]; exists {
		return domain.Meetup{}, domain.ErrConflict
	}

	m.Status = domain.MeetupActive
	m.ParticipantCount = 1 // Creator invariant: creator always counts as 1.
	m.ClosedAt = nil
	if m.CreatedAt.IsZero() {
		m.CreatedAt = now
	}
	m.UpdatedAt = m.CreatedAt
	m.LastConfirmedAt = m.CreatedAt

	stored := cloneMeetup(m)
	s.meetups[stored.ID] = stored

	s.participants[compositeKey(stored.ID, stored.CreatorID)] = domain.MeetupParticipant{
		ID:       newID(),
		MeetupID: stored.ID,
		UserID:   stored.CreatorID,
		Role:     "creator",
		JoinedAt: stored.CreatedAt,
	}

	return cloneMeetup(stored), nil
}

// GetMeetup retrieves a meetup by ID.
func (s *MemoryStore) GetMeetup(_ context.Context, meetupID string) (domain.Meetup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	m, ok := s.meetups[meetupID]
	if !ok {
		return domain.Meetup{}, domain.ErrNotFound
	}
	return cloneMeetup(m), nil
}

// ListMeetups returns meetups matching filter, ordered newest first.
// Bilateral blocks with filter.ViewerID are excluded, and distance checks use PublicLocation only.
func (s *MemoryStore) ListMeetups(_ context.Context, filter MeetupFilter) ([]domain.Meetup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []domain.Meetup
	for _, m := range s.meetups {
		if filter.Status != "" && m.Status != filter.Status {
			continue
		}
		if filter.Category != "" && !strings.EqualFold(m.ActivityCategory, filter.Category) {
			continue
		}
		if filter.Mode != "" && m.Mode != filter.Mode {
			continue
		}
		if filter.Language != "" && !containsFold(m.Languages, filter.Language) {
			continue
		}
		if filter.ViewerID != "" && s.isBlockedBetweenLocked(filter.ViewerID, m.CreatorID) {
			continue
		}
		if filter.HasGeo && filter.MaxDistanceMeters > 0 {
			if len(m.PublicLocation.Point.Coordinates) != 2 {
				continue
			}
			// GeoJSON coordinate order is [lng, lat].
			dist := haversineMeters(
				filter.Lat, filter.Lng,
				m.PublicLocation.Point.Coordinates[1], m.PublicLocation.Point.Coordinates[0],
			)
			if dist > filter.MaxDistanceMeters {
				continue
			}
		}
		out = append(out, cloneMeetup(m))
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})

	if filter.Limit > 0 && len(out) > filter.Limit {
		out = out[:filter.Limit]
	}
	return out, nil
}

// UpdateMeetup updates mutable fields on an active meetup owned by actorID.
func (s *MemoryStore) UpdateMeetup(_ context.Context, meetupID, actorID string, upd MeetupUpdate) (domain.Meetup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	m, ok := s.meetups[meetupID]
	if !ok {
		return domain.Meetup{}, domain.ErrNotFound
	}
	if m.CreatorID != actorID {
		return domain.Meetup{}, domain.ErrForbidden
	}
	if m.Status != domain.MeetupActive {
		return domain.Meetup{}, domain.ErrMeetupClosed
	}
	if upd.MaxCapacity != nil {
		if *upd.MaxCapacity < 1 || *upd.MaxCapacity < m.ParticipantCount {
			return domain.Meetup{}, fmt.Errorf("max_capacity cannot be below current participant_count: %w", domain.ErrValidation)
		}
		m.MaxCapacity = *upd.MaxCapacity
	}
	if upd.Mode != nil {
		if *upd.Mode != domain.ModeOpen && *upd.Mode != domain.ModeApproval {
			return domain.Meetup{}, fmt.Errorf("invalid meetup mode %q: %w", *upd.Mode, domain.ErrValidation)
		}
		m.Mode = *upd.Mode
	}
	if upd.Title != nil {
		m.Title = *upd.Title
	}
	if upd.Description != nil {
		m.Description = *upd.Description
	}
	if upd.ActivityCategory != nil {
		m.ActivityCategory = *upd.ActivityCategory
	}
	if upd.Languages != nil {
		m.Languages = slices.Clone(*upd.Languages)
	}
	if upd.StartTime != nil {
		m.StartTime = cloneTimePtr(upd.StartTime)
	}
	if upd.PublicLocation != nil {
		loc := *upd.PublicLocation
		loc.Point = cloneGeoPoint(loc.Point)
		m.PublicLocation = loc
	}
	if upd.ExactVenue != nil {
		venue := *upd.ExactVenue
		venue.Point = cloneGeoPoint(venue.Point)
		m.ExactVenue = venue
	}
	m.UpdatedAt = time.Now().UTC()
	s.meetups[meetupID] = m
	return cloneMeetup(m), nil
}

// CloseMeetup closes a meetup owned by actorID and expires all pending join requests (idempotent).
func (s *MemoryStore) CloseMeetup(_ context.Context, meetupID, actorID string) (domain.Meetup, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	m, ok := s.meetups[meetupID]
	if !ok {
		return domain.Meetup{}, nil, domain.ErrNotFound
	}
	if m.CreatorID != actorID {
		return domain.Meetup{}, nil, domain.ErrForbidden
	}
	if m.Status == domain.MeetupClosed {
		return cloneMeetup(m), nil, nil
	}

	expiredIDs := s.closeMeetupLocked(meetupID, time.Now().UTC())
	return cloneMeetup(s.meetups[meetupID]), expiredIDs, nil
}

// ForceCloseMeetup closes a meetup for moderation/system workflows without requiring creator ownership (idempotent).
func (s *MemoryStore) ForceCloseMeetup(_ context.Context, meetupID string) (domain.Meetup, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	m, ok := s.meetups[meetupID]
	if !ok {
		return domain.Meetup{}, nil, domain.ErrNotFound
	}
	if m.Status == domain.MeetupClosed {
		return cloneMeetup(m), nil, nil
	}

	expiredIDs := s.closeMeetupLocked(meetupID, time.Now().UTC())
	return cloneMeetup(s.meetups[meetupID]), expiredIDs, nil
}

func (s *MemoryStore) closeMeetupLocked(meetupID string, now time.Time) []string {
	m := s.meetups[meetupID]
	m.Status = domain.MeetupClosed
	m.ClosedAt = &now
	m.UpdatedAt = now
	s.meetups[meetupID] = m

	var expiredIDs []string
	for reqID, req := range s.joinRequests {
		if req.MeetupID == meetupID && req.Status == domain.RequestPending {
			req.Status = domain.RequestExpired
			req.UpdatedAt = now
			s.joinRequests[reqID] = req
			delete(s.pendingReqIndex, compositeKey(req.MeetupID, req.UserID))
			expiredIDs = append(expiredIDs, reqID)
		}
	}
	sort.Strings(expiredIDs)
	return expiredIDs
}

// ConfirmMeetup records a creator reconfirmation timestamp for a long-running active meetup.
func (s *MemoryStore) ConfirmMeetup(_ context.Context, meetupID, creatorID string) (domain.Meetup, domain.MeetupConfirmation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	m, ok := s.meetups[meetupID]
	if !ok {
		return domain.Meetup{}, domain.MeetupConfirmation{}, domain.ErrNotFound
	}
	if m.CreatorID != creatorID {
		return domain.Meetup{}, domain.MeetupConfirmation{}, domain.ErrForbidden
	}
	if m.Status != domain.MeetupActive {
		return domain.Meetup{}, domain.MeetupConfirmation{}, domain.ErrMeetupClosed
	}

	now := time.Now().UTC()
	m.LastConfirmedAt = now
	m.UpdatedAt = now
	s.meetups[meetupID] = m

	conf := domain.MeetupConfirmation{
		ID:          newID(),
		MeetupID:    meetupID,
		CreatorID:   creatorID,
		ConfirmedAt: now,
	}
	s.confirmations[meetupID] = append(s.confirmations[meetupID], conf)

	return cloneMeetup(m), conf, nil
}

// ListConfirmations returns confirmations for a meetup ordered newest first.
func (s *MemoryStore) ListConfirmations(_ context.Context, meetupID string) ([]domain.MeetupConfirmation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	confs := s.confirmations[meetupID]
	out := slices.Clone(confs)
	sort.Slice(out, func(i, j int) bool {
		return out[i].ConfirmedAt.After(out[j].ConfirmedAt)
	})
	return out, nil
}

// --- Participants & Atomic Capacity ---

// JoinMeetupAtomic atomically joins an active open-mode meetup if capacity permits.
// Enforces status == active, bilateral blocks, unique membership, and participant_count < max_capacity.
func (s *MemoryStore) JoinMeetupAtomic(_ context.Context, meetupID, userID string) (domain.Meetup, domain.MeetupParticipant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	m, ok := s.meetups[meetupID]
	if !ok {
		return domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrNotFound
	}
	if m.Status != domain.MeetupActive {
		return domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrMeetupClosed
	}
	if m.Mode != domain.ModeOpen {
		return domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrForbidden
	}
	if s.isBlockedBetweenLocked(m.CreatorID, userID) {
		return domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrBlocked
	}

	pKey := compositeKey(meetupID, userID)
	if existing, already := s.participants[pKey]; already {
		return cloneMeetup(m), existing, domain.ErrAlreadyMember
	}
	if m.ParticipantCount >= m.MaxCapacity {
		return cloneMeetup(m), domain.MeetupParticipant{}, domain.ErrMeetupFull
	}

	now := time.Now().UTC()
	p := domain.MeetupParticipant{
		ID:       newID(),
		MeetupID: meetupID,
		UserID:   userID,
		Role:     "member",
		JoinedAt: now,
	}
	s.participants[pKey] = p
	m.ParticipantCount++
	m.UpdatedAt = now
	s.meetups[meetupID] = m

	return cloneMeetup(m), p, nil
}

// LeaveMeetup removes a participant from a meetup. Creators must close an active meetup before leaving.
func (s *MemoryStore) LeaveMeetup(_ context.Context, meetupID, userID string) (domain.Meetup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	m, ok := s.meetups[meetupID]
	if !ok {
		return domain.Meetup{}, domain.ErrNotFound
	}
	if m.CreatorID == userID && m.Status == domain.MeetupActive {
		return domain.Meetup{}, domain.ErrCreatorMustClose
	}

	pKey := compositeKey(meetupID, userID)
	if _, ok := s.participants[pKey]; !ok {
		return domain.Meetup{}, domain.ErrNotFound
	}

	delete(s.participants, pKey)
	if m.Status == domain.MeetupActive && m.ParticipantCount > 0 {
		m.ParticipantCount--
		m.UpdatedAt = time.Now().UTC()
		s.meetups[meetupID] = m
	}
	return cloneMeetup(m), nil
}

// IsMember reports whether userID is currently a participant in meetupID.
func (s *MemoryStore) IsMember(_ context.Context, meetupID, userID string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	_, ok := s.participants[compositeKey(meetupID, userID)]
	return ok, nil
}

// ListParticipants returns all current participants of a meetup ordered by JoinedAt ascending.
func (s *MemoryStore) ListParticipants(_ context.Context, meetupID string) ([]domain.MeetupParticipant, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []domain.MeetupParticipant
	for _, p := range s.participants {
		if p.MeetupID == meetupID {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].JoinedAt.Equal(out[j].JoinedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].JoinedAt.Before(out[j].JoinedAt)
	})
	return out, nil
}

// ListMeetupsForUser returns all meetups where userID is currently a participant, newest first.
func (s *MemoryStore) ListMeetupsForUser(_ context.Context, userID string) ([]domain.Meetup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []domain.Meetup
	for _, p := range s.participants {
		if p.UserID == userID {
			if m, ok := s.meetups[p.MeetupID]; ok {
				out = append(out, cloneMeetup(m))
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// --- Join Requests ---

// CreateJoinRequest creates a pending approval-mode join request.
// Enforces at most one pending request per (meetup_id, user_id), returning the existing request
// alongside domain.ErrDuplicateRequest on duplicate attempts.
func (s *MemoryStore) CreateJoinRequest(_ context.Context, meetupID, userID, message string) (domain.JoinRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	m, ok := s.meetups[meetupID]
	if !ok {
		return domain.JoinRequest{}, domain.ErrNotFound
	}
	if m.Status != domain.MeetupActive {
		return domain.JoinRequest{}, domain.ErrMeetupClosed
	}
	if m.Mode != domain.ModeApproval {
		return domain.JoinRequest{}, fmt.Errorf("meetup does not require approval: %w", domain.ErrValidation)
	}
	if s.isBlockedBetweenLocked(m.CreatorID, userID) {
		return domain.JoinRequest{}, domain.ErrBlocked
	}
	if _, already := s.participants[compositeKey(meetupID, userID)]; already {
		return domain.JoinRequest{}, domain.ErrAlreadyMember
	}

	key := compositeKey(meetupID, userID)
	if existingID, exists := s.pendingReqIndex[key]; exists {
		return s.joinRequests[existingID], domain.ErrDuplicateRequest
	}

	now := time.Now().UTC()
	req := domain.JoinRequest{
		ID:        newID(),
		MeetupID:  meetupID,
		UserID:    userID,
		Message:   message,
		Status:    domain.RequestPending,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.joinRequests[req.ID] = req
	s.pendingReqIndex[key] = req.ID
	return req, nil
}

// GetJoinRequest returns a join request by ID.
func (s *MemoryStore) GetJoinRequest(_ context.Context, requestID string) (domain.JoinRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	req, ok := s.joinRequests[requestID]
	if !ok {
		return domain.JoinRequest{}, domain.ErrNotFound
	}
	return req, nil
}

// ListJoinRequestsForMeetup lists join requests for a meetup (optionally filtered by status), oldest first.
func (s *MemoryStore) ListJoinRequestsForMeetup(_ context.Context, meetupID string, status domain.RequestStatus) ([]domain.JoinRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []domain.JoinRequest
	for _, req := range s.joinRequests {
		if req.MeetupID != meetupID {
			continue
		}
		if status != "" && req.Status != status {
			continue
		}
		out = append(out, req)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

// ListJoinRequestsForUser lists join requests submitted by userID, newest first.
func (s *MemoryStore) ListJoinRequestsForUser(_ context.Context, userID string) ([]domain.JoinRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []domain.JoinRequest
	for _, req := range s.joinRequests {
		if req.UserID == userID {
			out = append(out, req)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// AcceptJoinRequest atomically approves a pending request, checks capacity, inserts membership,
// and increments participant_count. Re-accepting an already-accepted request is idempotent.
func (s *MemoryStore) AcceptJoinRequest(_ context.Context, requestID, actorID string) (domain.JoinRequest, domain.Meetup, domain.MeetupParticipant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	req, ok := s.joinRequests[requestID]
	if !ok {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrNotFound
	}
	m, ok := s.meetups[req.MeetupID]
	if !ok {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrNotFound
	}
	if m.CreatorID != actorID {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrForbidden
	}

	pKey := compositeKey(req.MeetupID, req.UserID)
	if req.Status == domain.RequestAccepted {
		return req, cloneMeetup(m), s.participants[pKey], nil
	}
	if req.Status != domain.RequestPending {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrConflict
	}
	if m.Status != domain.MeetupActive {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrMeetupClosed
	}
	if s.isBlockedBetweenLocked(m.CreatorID, req.UserID) {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrBlocked
	}

	now := time.Now().UTC()
	if existing, already := s.participants[pKey]; already {
		req.Status = domain.RequestAccepted
		req.UpdatedAt = now
		s.joinRequests[requestID] = req
		delete(s.pendingReqIndex, pKey)
		return req, cloneMeetup(m), existing, nil
	}

	if m.ParticipantCount >= m.MaxCapacity {
		return req, cloneMeetup(m), domain.MeetupParticipant{}, domain.ErrMeetupFull
	}

	p := domain.MeetupParticipant{
		ID:       newID(),
		MeetupID: req.MeetupID,
		UserID:   req.UserID,
		Role:     "member",
		JoinedAt: now,
	}
	s.participants[pKey] = p
	m.ParticipantCount++
	m.UpdatedAt = now
	s.meetups[m.ID] = m

	req.Status = domain.RequestAccepted
	req.UpdatedAt = now
	s.joinRequests[requestID] = req
	delete(s.pendingReqIndex, pKey)

	return req, cloneMeetup(m), p, nil
}

// RejectJoinRequest marks a pending request as rejected (idempotent if already rejected).
func (s *MemoryStore) RejectJoinRequest(_ context.Context, requestID, actorID string) (domain.JoinRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	req, ok := s.joinRequests[requestID]
	if !ok {
		return domain.JoinRequest{}, domain.ErrNotFound
	}
	m, ok := s.meetups[req.MeetupID]
	if !ok {
		return domain.JoinRequest{}, domain.ErrNotFound
	}
	if m.CreatorID != actorID {
		return domain.JoinRequest{}, domain.ErrForbidden
	}
	if req.Status == domain.RequestRejected {
		return req, nil
	}
	if req.Status != domain.RequestPending {
		return domain.JoinRequest{}, domain.ErrConflict
	}

	req.Status = domain.RequestRejected
	req.UpdatedAt = time.Now().UTC()
	s.joinRequests[requestID] = req
	delete(s.pendingReqIndex, compositeKey(req.MeetupID, req.UserID))
	return req, nil
}

// CancelJoinRequest lets the requesting user cancel a pending request (idempotent if already cancelled).
func (s *MemoryStore) CancelJoinRequest(_ context.Context, requestID, actorID string) (domain.JoinRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	req, ok := s.joinRequests[requestID]
	if !ok {
		return domain.JoinRequest{}, domain.ErrNotFound
	}
	if req.UserID != actorID {
		return domain.JoinRequest{}, domain.ErrForbidden
	}
	if req.Status == domain.RequestCancelled {
		return req, nil
	}
	if req.Status != domain.RequestPending {
		return domain.JoinRequest{}, domain.ErrConflict
	}

	req.Status = domain.RequestCancelled
	req.UpdatedAt = time.Now().UTC()
	s.joinRequests[requestID] = req
	delete(s.pendingReqIndex, compositeKey(req.MeetupID, req.UserID))
	return req, nil
}

// --- Messages ---

// CreateMessage persists a chat message or sticker for an authorized meetup participant.
func (s *MemoryStore) CreateMessage(_ context.Context, msg domain.Message) (domain.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if msg.MeetupID == "" || msg.SenderID == "" {
		return domain.Message{}, fmt.Errorf("meetup_id and sender_id are required: %w", domain.ErrValidation)
	}
	if _, ok := s.meetups[msg.MeetupID]; !ok {
		return domain.Message{}, domain.ErrNotFound
	}
	if _, isMember := s.participants[compositeKey(msg.MeetupID, msg.SenderID)]; !isMember {
		return domain.Message{}, domain.ErrForbidden
	}

	switch msg.Type {
	case "", domain.MessageText:
		msg.Type = domain.MessageText
		if strings.TrimSpace(msg.Body) == "" {
			return domain.Message{}, fmt.Errorf("message body is required: %w", domain.ErrValidation)
		}
	case domain.MessageSticker:
		if strings.TrimSpace(msg.StickerID) == "" {
			return domain.Message{}, fmt.Errorf("sticker_id is required: %w", domain.ErrValidation)
		}
	default:
		return domain.Message{}, fmt.Errorf("invalid message type %q: %w", msg.Type, domain.ErrValidation)
	}

	if msg.ID == "" {
		msg.ID = newID()
	}
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now().UTC()
	}

	s.messages[msg.MeetupID] = append(s.messages[msg.MeetupID], msg)
	return msg, nil
}

// ListMessages returns persistent chat history for meetupID in chronological order.
// When viewerID is provided, messages from bilaterally blocked users are filtered out.
func (s *MemoryStore) ListMessages(_ context.Context, meetupID, viewerID string, limit int) ([]domain.Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, ok := s.meetups[meetupID]; !ok {
		return nil, domain.ErrNotFound
	}

	src := s.messages[meetupID]
	out := make([]domain.Message, 0, len(src))
	for _, msg := range src {
		if viewerID != "" && s.isBlockedBetweenLocked(viewerID, msg.SenderID) {
			continue
		}
		out = append(out, msg)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})

	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}

// DeleteMessagesByUser removes all messages sent by userID across all meetups.
func (s *MemoryStore) DeleteMessagesByUser(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.deleteMessagesByUserLocked(userID)
	return nil
}

func (s *MemoryStore) deleteMessagesByUserLocked(userID string) {
	for meetupID, msgs := range s.messages {
		kept := msgs[:0]
		for _, msg := range msgs {
			if msg.SenderID != userID {
				kept = append(kept, msg)
			}
		}
		if len(kept) == 0 {
			delete(s.messages, meetupID)
		} else {
			s.messages[meetupID] = slices.Clone(kept)
		}
	}
}

// --- Reports & Moderation ---

// CreateReport stores a safety report in the moderator queue with status "open".
func (s *MemoryStore) CreateReport(_ context.Context, r domain.Report) (domain.Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if r.ReporterID == "" || r.TargetID == "" || strings.TrimSpace(r.Reason) == "" {
		return domain.Report{}, fmt.Errorf("reporter_id, target_id, and reason are required: %w", domain.ErrValidation)
	}
	switch r.TargetType {
	case "user", "meetup", "message":
	default:
		return domain.Report{}, fmt.Errorf("invalid target_type %q: %w", r.TargetType, domain.ErrValidation)
	}

	now := time.Now().UTC()
	if r.ID == "" {
		r.ID = newID()
	}
	r.Status = domain.ReportOpen
	if r.CreatedAt.IsZero() {
		r.CreatedAt = now
	}
	r.UpdatedAt = r.CreatedAt
	s.reports[r.ID] = r
	return r, nil
}

// GetReport retrieves a safety report by ID.
func (s *MemoryStore) GetReport(_ context.Context, reportID string) (domain.Report, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	r, ok := s.reports[reportID]
	if !ok {
		return domain.Report{}, domain.ErrNotFound
	}
	return r, nil
}

// ListReports returns safety reports (optionally filtered by status), newest first.
func (s *MemoryStore) ListReports(_ context.Context, status domain.ReportStatus) ([]domain.Report, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []domain.Report
	for _, r := range s.reports {
		if status != "" && r.Status != status {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// UpdateReportStatus updates a report's moderation status, reviewer, and notes.
func (s *MemoryStore) UpdateReportStatus(_ context.Context, reportID string, status domain.ReportStatus, moderatorID, notes string) (domain.Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	r, ok := s.reports[reportID]
	if !ok {
		return domain.Report{}, domain.ErrNotFound
	}
	switch status {
	case domain.ReportOpen, domain.ReportReviewing, domain.ReportResolved, domain.ReportDismissed:
	default:
		return domain.Report{}, fmt.Errorf("invalid report status %q: %w", status, domain.ErrValidation)
	}

	r.Status = status
	r.ReviewedBy = moderatorID
	r.ModeratorNotes = notes
	r.UpdatedAt = time.Now().UTC()
	s.reports[reportID] = r
	return r, nil
}

// --- Device Tokens ---

// RegisterDeviceToken upserts a push notification token keyed uniquely by token value.
func (s *MemoryStore) RegisterDeviceToken(_ context.Context, dt domain.DeviceToken) (domain.DeviceToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	dt.Token = strings.TrimSpace(dt.Token)
	if dt.UserID == "" || dt.Token == "" {
		return domain.DeviceToken{}, fmt.Errorf("user_id and token are required: %w", domain.ErrValidation)
	}
	switch dt.Platform {
	case "ios", "android", "web":
	default:
		return domain.DeviceToken{}, fmt.Errorf("invalid platform %q: %w", dt.Platform, domain.ErrValidation)
	}

	if existing, ok := s.deviceTokens[dt.Token]; ok {
		existing.UserID = dt.UserID
		existing.Platform = dt.Platform
		s.deviceTokens[dt.Token] = existing
		return existing, nil
	}

	if dt.ID == "" {
		dt.ID = newID()
	}
	if dt.CreatedAt.IsZero() {
		dt.CreatedAt = time.Now().UTC()
	}
	s.deviceTokens[dt.Token] = dt
	return dt, nil
}

// RemoveDeviceToken deletes a device token (idempotent).
func (s *MemoryStore) RemoveDeviceToken(_ context.Context, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.deviceTokens, strings.TrimSpace(token))
	return nil
}

// ListDeviceTokensForUser returns all registered device tokens for userID.
func (s *MemoryStore) ListDeviceTokensForUser(_ context.Context, userID string) ([]domain.DeviceToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []domain.DeviceToken
	for _, dt := range s.deviceTokens {
		if dt.UserID == userID {
			out = append(out, dt)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

// --- Helpers ---

func containsFold(items []string, target string) bool {
	for _, item := range items {
		if strings.EqualFold(item, target) {
			return true
		}
	}
	return false
}

func haversineMeters(lat1, lng1, lat2, lng2 float64) float64 {
	const earthRadiusMeters = 6371000.0
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLng := (lng2 - lng1) * math.Pi / 180.0
	rLat1 := lat1 * math.Pi / 180.0
	rLat2 := lat2 * math.Pi / 180.0

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(rLat1)*math.Cos(rLat2)*math.Sin(dLng/2)*math.Sin(dLng/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusMeters * c
}
