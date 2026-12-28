package meetups

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/locations"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/participants"
)

const (
	minTitleLen       = 3
	maxTitleLen       = 120
	maxDescriptionLen = 2000
	maxCategoryLen    = 60
	minCapacity       = 2
	maxCapacity       = 50
	maxLanguages      = 10
	defaultRadiusKm   = 5.0
	maxRadiusKm       = 50.0
	defaultLimit      = 50
	maxLimit          = 100
)

var _ domain.MembershipChecker = (*Service)(nil)

// Store defines persistence operations required by the meetups module.
type Store interface {
	// CreateMeetup must atomically persist meetup (with ParticipantCount == 1)
	// and the creator's MeetupParticipant record.
	CreateMeetup(ctx context.Context, meetup domain.Meetup, creatorParticipant domain.MeetupParticipant) (domain.Meetup, error)
	GetMeetup(ctx context.Context, meetupID string) (domain.Meetup, error)
	UpdateMeetup(ctx context.Context, meetup domain.Meetup) (domain.Meetup, error)
	// ListNearbyActiveMeetups queries active meetups within radiusKm of (lng, lat)
	// using ONLY public_location.point (never exact_venue.point).
	ListNearbyActiveMeetups(ctx context.Context, lng, lat, radiusKm float64, category string, limit int) ([]domain.Meetup, error)
	// CloseMeetup must atomically mark meetup closed (setting ClosedAt) and expire
	// all pending join requests for that meetup.
	CloseMeetup(ctx context.Context, meetupID string, closedAt time.Time) (domain.Meetup, error)
	// RecordConfirmation persists a creator reconfirmation and updates LastConfirmedAt.
	RecordConfirmation(ctx context.Context, conf domain.MeetupConfirmation) (domain.Meetup, error)
	IsMember(ctx context.Context, meetupID, userID string) (bool, error)
}

// Options holds collaborators for meetups.Service.
type Options struct {
	Participants *participants.Service
	Blocks       domain.BlockChecker
	Events       domain.EventPublisher
	Now          func() time.Time
}

// CreateInput holds fields for creating a new meetup.
type CreateInput struct {
	Title            string            `json:"title"`
	Description      string            `json:"description"`
	ActivityCategory string            `json:"activity_category"`
	Mode             domain.MeetupMode `json:"mode"`
	MaxCapacity      int               `json:"max_capacity"`
	Languages        []string          `json:"languages,omitempty"`
	StartTime        *time.Time        `json:"start_time,omitempty"`
	AreaLabel        string            `json:"area_label"`
	ExactVenue       domain.ExactVenue `json:"exact_venue"`
}

// UpdateInput holds editable fields for PATCH /meetups/{id}.
type UpdateInput struct {
	Title            *string            `json:"title,omitempty"`
	Description      *string            `json:"description,omitempty"`
	ActivityCategory *string            `json:"activity_category,omitempty"`
	Mode             *domain.MeetupMode `json:"mode,omitempty"`
	MaxCapacity      *int               `json:"max_capacity,omitempty"`
	Languages        *[]string          `json:"languages,omitempty"`
	StartTime        *time.Time         `json:"start_time,omitempty"`
	AreaLabel        *string            `json:"area_label,omitempty"`
	ExactVenue       *domain.ExactVenue `json:"exact_venue,omitempty"`
}

// NearbyQuery specifies approximate search parameters for meetup discovery.
type NearbyQuery struct {
	Lng      float64
	Lat      float64
	RadiusKm float64
	Category string
	Limit    int
}

// Service implements meetup lifecycle, discovery, privacy projection, and reconfirmation.
type Service struct {
	store        Store
	participants *participants.Service
	blocks       domain.BlockChecker
	events       domain.EventPublisher
	now          func() time.Time
}

// NewService constructs a meetups Service.
func NewService(store Store, opts Options) (*Service, error) {
	if store == nil {
		return nil, fmt.Errorf("%w: meetups store is required", domain.ErrValidation)
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &Service{
		store:        store,
		participants: opts.Participants,
		blocks:       opts.Blocks,
		events:       opts.Events,
		now:          nowFn,
	}, nil
}

// Create creates an active meetup where the creator counts as 1 participant.
// PublicLocation coordinates are coarsened via locations.ApproximatePoint.
func (s *Service) Create(ctx context.Context, creatorID string, input CreateInput) (domain.MeetupView, error) {
	if strings.TrimSpace(creatorID) == "" {
		return domain.MeetupView{}, domain.ErrUnauthorized
	}

	title := strings.TrimSpace(input.Title)
	if utf8.RuneCountInString(title) < minTitleLen || utf8.RuneCountInString(title) > maxTitleLen {
		return domain.MeetupView{}, fmt.Errorf("%w: title must be %d-%d characters", domain.ErrValidation, minTitleLen, maxTitleLen)
	}
	desc := strings.TrimSpace(input.Description)
	if utf8.RuneCountInString(desc) > maxDescriptionLen {
		return domain.MeetupView{}, fmt.Errorf("%w: description must be at most %d characters", domain.ErrValidation, maxDescriptionLen)
	}
	category := strings.TrimSpace(input.ActivityCategory)
	if category == "" || utf8.RuneCountInString(category) > maxCategoryLen {
		return domain.MeetupView{}, fmt.Errorf("%w: activity_category is required", domain.ErrValidation)
	}
	if input.Mode != domain.ModeOpen && input.Mode != domain.ModeApproval {
		return domain.MeetupView{}, fmt.Errorf("%w: mode must be open or approval", domain.ErrValidation)
	}
	if input.MaxCapacity < minCapacity || input.MaxCapacity > maxCapacity {
		return domain.MeetupView{}, fmt.Errorf("%w: max_capacity must be between %d and %d", domain.ErrValidation, minCapacity, maxCapacity)
	}
	venue, err := validateExactVenue(input.ExactVenue)
	if err != nil {
		return domain.MeetupView{}, err
	}
	approxLoc, err := locations.BuildApproxLocation(input.AreaLabel, venue.Point)
	if err != nil {
		return domain.MeetupView{}, err
	}

	meetupID, err := newID("mtp_")
	if err != nil {
		return domain.MeetupView{}, fmt.Errorf("generate meetup id: %w", err)
	}
	partID, err := newID("prt_")
	if err != nil {
		return domain.MeetupView{}, fmt.Errorf("generate participant id: %w", err)
	}

	now := s.now().UTC()
	meetup := domain.Meetup{
		ID:               meetupID,
		CreatorID:        creatorID,
		Title:            title,
		Description:      desc,
		ActivityCategory: category,
		Mode:             input.Mode,
		Status:           domain.MeetupActive,
		MaxCapacity:      input.MaxCapacity,
		ParticipantCount: 1, // Creator counts as 1 participant.
		Languages:        cleanLanguages(input.Languages),
		StartTime:        input.StartTime,
		PublicLocation:   approxLoc,
		ExactVenue:       venue,
		LastConfirmedAt:  now,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	creatorParticipant := domain.MeetupParticipant{
		ID:       partID,
		MeetupID: meetupID,
		UserID:   creatorID,
		Role:     "creator",
		JoinedAt: now,
	}

	created, err := s.store.CreateMeetup(ctx, meetup, creatorParticipant)
	if err != nil {
		return domain.MeetupView{}, err
	}

	// Never publish exact venue details on transient event channels.
	s.publish(ctx, "meetups:discovery", domain.Event{
		Type:      domain.EventMeetupCreated,
		MeetupID:  created.ID,
		ActorID:   creatorID,
		Timestamp: now,
		Payload:   created.ToView(false),
	})

	return created.ToView(true), nil
}

// Nearby returns active meetups near (lng, lat), excluding blocked creators.
// Returned views ALWAYS omit ExactVenue (ToView(false)).
// Never log query coordinates.
func (s *Service) Nearby(ctx context.Context, callerID string, q NearbyQuery) ([]domain.MeetupView, error) {
	if err := locations.ValidateCoords(q.Lng, q.Lat); err != nil {
		return nil, err
	}
	radiusKm, err := locations.NormalizeRadiusKm(q.RadiusKm, defaultRadiusKm, maxRadiusKm)
	if err != nil {
		return nil, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = defaultLimit
	} else if limit > maxLimit {
		limit = maxLimit
	}
	category := strings.TrimSpace(q.Category)

	blockedSet := make(map[string]struct{})
	if s.blocks != nil && callerID != "" {
		blockedIDs, err := s.blocks.BlockedUserIDsFor(ctx, callerID)
		if err != nil {
			return nil, err
		}
		for _, id := range blockedIDs {
			blockedSet[id] = struct{}{}
		}
	}

	candidates, err := s.store.ListNearbyActiveMeetups(ctx, q.Lng, q.Lat, radiusKm, category, limit)
	if err != nil {
		return nil, err
	}

	filtered := make([]domain.Meetup, 0, len(candidates))
	for _, m := range candidates {
		if m.Status != domain.MeetupActive {
			continue
		}
		if _, blocked := blockedSet[m.CreatorID]; blocked {
			continue
		}
		filtered = append(filtered, m)
	}

	// Sort by distance from query using approximate public coordinates only.
	sort.Slice(filtered, func(i, j int) bool {
		pi := filtered[i].PublicLocation.Point.Coordinates
		pj := filtered[j].PublicLocation.Point.Coordinates
		di := locations.HaversineKm(q.Lat, q.Lng, pi[1], pi[0])
		dj := locations.HaversineKm(q.Lat, q.Lng, pj[1], pj[0])
		if di == dj {
			return filtered[i].CreatedAt.After(filtered[j].CreatedAt)
		}
		return di < dj
	})

	if len(filtered) > limit {
		filtered = filtered[:limit]
	}

	views := make([]domain.MeetupView, 0, len(filtered))
	for _, m := range filtered {
		views = append(views, m.ToView(false))
	}
	return views, nil
}

// GetByID returns a meetup view. Authorized members retain exact venue access
// even after the meetup is closed; non-members never receive ExactVenue.
func (s *Service) GetByID(ctx context.Context, meetupID, callerID string) (domain.MeetupView, error) {
	meetup, err := s.store.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.MeetupView{}, err
	}

	isMember := meetup.CreatorID == callerID
	if !isMember && callerID != "" {
		var err error
		isMember, err = s.store.IsMember(ctx, meetupID, callerID)
		if err != nil {
			return domain.MeetupView{}, err
		}
	}

	if !isMember && s.blocks != nil && callerID != "" {
		blocked, err := s.blocks.IsBlockedBetween(ctx, callerID, meetup.CreatorID)
		if err != nil {
			return domain.MeetupView{}, err
		}
		if blocked {
			return domain.MeetupView{}, domain.ErrBlocked
		}
	}

	return meetup.ToView(isMember), nil
}

// Update allows the creator to modify an active meetup.
func (s *Service) Update(ctx context.Context, meetupID, callerID string, input UpdateInput) (domain.MeetupView, error) {
	meetup, err := s.store.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.MeetupView{}, err
	}
	if meetup.CreatorID != callerID {
		return domain.MeetupView{}, domain.ErrForbidden
	}
	if meetup.Status != domain.MeetupActive {
		return domain.MeetupView{}, domain.ErrMeetupClosed
	}

	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if utf8.RuneCountInString(title) < minTitleLen || utf8.RuneCountInString(title) > maxTitleLen {
			return domain.MeetupView{}, fmt.Errorf("%w: title must be %d-%d characters", domain.ErrValidation, minTitleLen, maxTitleLen)
		}
		meetup.Title = title
	}
	if input.Description != nil {
		desc := strings.TrimSpace(*input.Description)
		if utf8.RuneCountInString(desc) > maxDescriptionLen {
			return domain.MeetupView{}, fmt.Errorf("%w: description must be at most %d characters", domain.ErrValidation, maxDescriptionLen)
		}
		meetup.Description = desc
	}
	if input.ActivityCategory != nil {
		cat := strings.TrimSpace(*input.ActivityCategory)
		if cat == "" || utf8.RuneCountInString(cat) > maxCategoryLen {
			return domain.MeetupView{}, fmt.Errorf("%w: invalid activity_category", domain.ErrValidation)
		}
		meetup.ActivityCategory = cat
	}
	if input.Mode != nil {
		if *input.Mode != domain.ModeOpen && *input.Mode != domain.ModeApproval {
			return domain.MeetupView{}, fmt.Errorf("%w: mode must be open or approval", domain.ErrValidation)
		}
		meetup.Mode = *input.Mode
	}
	if input.MaxCapacity != nil {
		capVal := *input.MaxCapacity
		if capVal < minCapacity || capVal > maxCapacity {
			return domain.MeetupView{}, fmt.Errorf("%w: max_capacity must be between %d and %d", domain.ErrValidation, minCapacity, maxCapacity)
		}
		if capVal < meetup.ParticipantCount {
			return domain.MeetupView{}, fmt.Errorf("%w: max_capacity cannot be less than current participant_count (%d)", domain.ErrValidation, meetup.ParticipantCount)
		}
		meetup.MaxCapacity = capVal
	}
	if input.Languages != nil {
		meetup.Languages = cleanLanguages(*input.Languages)
	}
	if input.StartTime != nil {
		meetup.StartTime = input.StartTime
	}
	if input.ExactVenue != nil {
		venue, err := validateExactVenue(*input.ExactVenue)
		if err != nil {
			return domain.MeetupView{}, err
		}
		meetup.ExactVenue = venue
		areaLabel := meetup.PublicLocation.AreaLabel
		if input.AreaLabel != nil {
			areaLabel = *input.AreaLabel
		}
		approxLoc, err := locations.BuildApproxLocation(areaLabel, venue.Point)
		if err != nil {
			return domain.MeetupView{}, err
		}
		meetup.PublicLocation = approxLoc
	} else if input.AreaLabel != nil {
		label := strings.TrimSpace(*input.AreaLabel)
		if label != "" {
			meetup.PublicLocation.AreaLabel = label
		}
	}

	now := s.now().UTC()
	meetup.UpdatedAt = now
	updated, err := s.store.UpdateMeetup(ctx, meetup)
	if err != nil {
		return domain.MeetupView{}, err
	}

	s.publish(ctx, "meetup:"+meetupID, domain.Event{
		Type:      domain.EventMeetupUpdated,
		MeetupID:  meetupID,
		ActorID:   callerID,
		Timestamp: now,
		Payload:   updated.ToView(false),
	})

	return updated.ToView(true), nil
}

// Close closes a meetup idempotently (creator only) and expires pending requests.
// Existing members keep read-only access to chat history and exact venue details.
func (s *Service) Close(ctx context.Context, meetupID, callerID string) (domain.MeetupView, error) {
	meetup, err := s.store.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.MeetupView{}, err
	}
	if meetup.CreatorID != callerID {
		return domain.MeetupView{}, domain.ErrForbidden
	}
	if meetup.Status == domain.MeetupClosed {
		return meetup.ToView(true), nil
	}

	now := s.now().UTC()
	closed, err := s.store.CloseMeetup(ctx, meetupID, now)
	if err != nil {
		return domain.MeetupView{}, err
	}

	s.publish(ctx, "meetup:"+meetupID, domain.Event{
		Type:      domain.EventMeetupClosed,
		MeetupID:  meetupID,
		ActorID:   callerID,
		Timestamp: now,
		Payload:   closed.ToView(false),
	})

	return closed.ToView(true), nil
}

// Confirm records a creator reconfirmation for a long-running active meetup.
// Creator disconnects never auto-close a meetup.
func (s *Service) Confirm(ctx context.Context, meetupID, callerID string) (domain.MeetupView, error) {
	meetup, err := s.store.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.MeetupView{}, err
	}
	if meetup.CreatorID != callerID {
		return domain.MeetupView{}, domain.ErrForbidden
	}
	if meetup.Status != domain.MeetupActive {
		return domain.MeetupView{}, domain.ErrMeetupClosed
	}

	confID, err := newID("cnf_")
	if err != nil {
		return domain.MeetupView{}, fmt.Errorf("generate confirmation id: %w", err)
	}
	now := s.now().UTC()
	updated, err := s.store.RecordConfirmation(ctx, domain.MeetupConfirmation{
		ID:          confID,
		MeetupID:    meetupID,
		CreatorID:   callerID,
		ConfirmedAt: now,
	})
	if err != nil {
		return domain.MeetupView{}, err
	}
	return updated.ToView(true), nil
}

// JoinOpen delegates atomic open-mode join to the participants service.
func (s *Service) JoinOpen(ctx context.Context, meetupID, userID string) (domain.MeetupView, domain.MeetupParticipant, error) {
	if s.participants == nil {
		return domain.MeetupView{}, domain.MeetupParticipant{}, fmt.Errorf("participants service not configured")
	}
	updated, participant, err := s.participants.JoinOpen(ctx, meetupID, userID)
	if err != nil {
		return domain.MeetupView{}, domain.MeetupParticipant{}, err
	}
	return updated.ToView(true), participant, nil
}

// Leave delegates atomic non-creator leave to the participants service.
func (s *Service) Leave(ctx context.Context, meetupID, userID string) (domain.MeetupView, error) {
	if s.participants == nil {
		return domain.MeetupView{}, fmt.Errorf("participants service not configured")
	}
	updated, err := s.participants.Leave(ctx, meetupID, userID)
	if err != nil {
		return domain.MeetupView{}, err
	}
	// User is no longer a member, so do not expose exact venue details.
	return updated.ToView(false), nil
}

// IsMember implements domain.MembershipChecker.
func (s *Service) IsMember(ctx context.Context, meetupID, userID string) (bool, error) {
	return s.store.IsMember(ctx, meetupID, userID)
}

// GetMeetup implements domain.MembershipChecker.
func (s *Service) GetMeetup(ctx context.Context, meetupID string) (domain.Meetup, error) {
	return s.store.GetMeetup(ctx, meetupID)
}

func validateExactVenue(v domain.ExactVenue) (domain.ExactVenue, error) {
	name := strings.TrimSpace(v.Name)
	addr := strings.TrimSpace(v.Address)
	if name == "" {
		return domain.ExactVenue{}, fmt.Errorf("%w: exact_venue.name is required", domain.ErrValidation)
	}
	if addr == "" {
		return domain.ExactVenue{}, fmt.Errorf("%w: exact_venue.address is required", domain.ErrValidation)
	}
	if err := locations.ValidateGeoPoint(v.Point); err != nil {
		return domain.ExactVenue{}, err
	}
	return domain.ExactVenue{
		Name:    name,
		Address: addr,
		Notes:   strings.TrimSpace(v.Notes),
		Point: domain.GeoPoint{
			Type:        "Point",
			Coordinates: []float64{v.Point.Coordinates[0], v.Point.Coordinates[1]},
		},
	}, nil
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
		if len(out) >= maxLanguages {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (s *Service) publish(ctx context.Context, channel string, event domain.Event) {
	if s.events == nil {
		return
	}
	_ = s.events.Publish(ctx, channel, event)
}

func newID(prefix string) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b), nil
}
