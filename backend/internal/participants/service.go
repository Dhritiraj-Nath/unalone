package participants

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

// Store defines the atomic membership persistence operations required by participants.
type Store interface {
	GetMeetup(ctx context.Context, meetupID string) (domain.Meetup, error)
	IsMember(ctx context.Context, meetupID, userID string) (bool, error)
	ListParticipants(ctx context.Context, meetupID string) ([]domain.MeetupParticipant, error)
	// JoinAtomic must atomically verify meetup status is active, participant_count < max_capacity,
	// and no existing membership for (meetupID, userID), then insert the participant record
	// and increment participant_count in a single critical section / conditional update.
	JoinAtomic(ctx context.Context, meetupID, userID string, joinedAt time.Time) (domain.Meetup, domain.MeetupParticipant, error)
	// LeaveAtomic must atomically verify membership exists and remove the participant while
	// decrementing participant_count.
	LeaveAtomic(ctx context.Context, meetupID, userID string) (domain.Meetup, error)
}

// Options holds optional collaborators for participants.Service.
type Options struct {
	Blocks domain.BlockChecker
	Events domain.EventPublisher
	Now    func() time.Time
}

// Service manages atomic open joins, leaves, and membership queries.
type Service struct {
	store  Store
	blocks domain.BlockChecker
	events domain.EventPublisher
	now    func() time.Time
}

// NewService constructs a participants Service.
func NewService(store Store, opts Options) (*Service, error) {
	if store == nil {
		return nil, fmt.Errorf("%w: participants store is required", domain.ErrValidation)
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &Service{
		store:  store,
		blocks: opts.Blocks,
		events: opts.Events,
		now:    nowFn,
	}, nil
}

// JoinOpen enforces active status, open mode, block rules, and atomic capacity reservation.
func (s *Service) JoinOpen(ctx context.Context, meetupID, userID string) (domain.Meetup, domain.MeetupParticipant, error) {
	if strings.TrimSpace(meetupID) == "" || strings.TrimSpace(userID) == "" {
		return domain.Meetup{}, domain.MeetupParticipant{}, fmt.Errorf("%w: meetup_id and user_id are required", domain.ErrValidation)
	}

	meetup, err := s.store.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.Meetup{}, domain.MeetupParticipant{}, err
	}
	if meetup.Status != domain.MeetupActive {
		return domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrMeetupClosed
	}
	if s.blocks != nil && userID != meetup.CreatorID {
		blocked, err := s.blocks.IsBlockedBetween(ctx, userID, meetup.CreatorID)
		if err != nil {
			return domain.Meetup{}, domain.MeetupParticipant{}, err
		}
		if blocked {
			return domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrBlocked
		}
	}
	if meetup.Mode != domain.ModeOpen {
		return domain.Meetup{}, domain.MeetupParticipant{}, fmt.Errorf("%w: meetup requires approval to join", domain.ErrForbidden)
	}
	if userID == meetup.CreatorID {
		return domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrAlreadyMember
	}

	now := s.now().UTC()
	updated, participant, err := s.store.JoinAtomic(ctx, meetupID, userID, now)
	if err != nil {
		return domain.Meetup{}, domain.MeetupParticipant{}, err
	}

	s.publish(ctx, meetupID, domain.Event{
		Type:      domain.EventParticipantJoined,
		MeetupID:  meetupID,
		ActorID:   userID,
		Timestamp: now,
		Payload: map[string]any{
			"user_id":           userID,
			"participant_count": updated.ParticipantCount,
		},
	})
	return updated, participant, nil
}

// Leave removes a non-creator participant atomically. Creators must close the meetup instead.
func (s *Service) Leave(ctx context.Context, meetupID, userID string) (domain.Meetup, error) {
	if strings.TrimSpace(meetupID) == "" || strings.TrimSpace(userID) == "" {
		return domain.Meetup{}, fmt.Errorf("%w: meetup_id and user_id are required", domain.ErrValidation)
	}

	meetup, err := s.store.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.Meetup{}, err
	}
	if meetup.CreatorID == userID {
		return domain.Meetup{}, domain.ErrCreatorMustClose
	}

	updated, err := s.store.LeaveAtomic(ctx, meetupID, userID)
	if err != nil {
		return domain.Meetup{}, err
	}

	s.publish(ctx, meetupID, domain.Event{
		Type:      domain.EventParticipantLeft,
		MeetupID:  meetupID,
		ActorID:   userID,
		Timestamp: s.now().UTC(),
		Payload: map[string]any{
			"user_id":           userID,
			"participant_count": updated.ParticipantCount,
		},
	})
	return updated, nil
}

// IsMember checks whether userID is an authorized member of meetupID.
func (s *Service) IsMember(ctx context.Context, meetupID, userID string) (bool, error) {
	return s.store.IsMember(ctx, meetupID, userID)
}

// ListParticipants returns all participants belonging to meetupID.
func (s *Service) ListParticipants(ctx context.Context, meetupID string) ([]domain.MeetupParticipant, error) {
	return s.store.ListParticipants(ctx, meetupID)
}

func (s *Service) publish(ctx context.Context, meetupID string, event domain.Event) {
	if s.events == nil {
		return
	}
	_ = s.events.Publish(ctx, "meetup:"+meetupID, event)
}
