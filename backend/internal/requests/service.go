package requests

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

const maxRequestMessageLen = 500

// Store defines the persistence operations required for approval-based join requests.
type Store interface {
	GetMeetup(ctx context.Context, meetupID string) (domain.Meetup, error)
	IsMember(ctx context.Context, meetupID, userID string) (bool, error)
	// CreateJoinRequest must enforce at most one active pending request per (meetup_id, user_id),
	// returning domain.ErrDuplicateRequest if one already exists.
	CreateJoinRequest(ctx context.Context, req domain.JoinRequest) (domain.JoinRequest, error)
	GetJoinRequest(ctx context.Context, requestID string) (domain.JoinRequest, error)
	ListJoinRequestsByMeetup(ctx context.Context, meetupID string) ([]domain.JoinRequest, error)
	// AcceptRequestAtomic must atomically verify the request is pending, meetup is active,
	// participant_count < max_capacity, and user is not already a member, then transition
	// the request to accepted, create the participant record, and increment participant_count.
	AcceptRequestAtomic(ctx context.Context, requestID string, now time.Time) (domain.JoinRequest, domain.Meetup, domain.MeetupParticipant, error)
	// UpdateRequestStatus must atomically transition a request from expected to next status.
	UpdateRequestStatus(ctx context.Context, requestID string, expected, next domain.RequestStatus, now time.Time) (domain.JoinRequest, error)
}

// Options holds optional collaborators for requests.Service.
type Options struct {
	Blocks domain.BlockChecker
	Events domain.EventPublisher
	Now    func() time.Time
}

// AcceptResult captures the outcome of accepting a join request.
type AcceptResult struct {
	Request     domain.JoinRequest       `json:"request"`
	Meetup      domain.MeetupView        `json:"meetup"`
	Participant domain.MeetupParticipant `json:"participant"`
}

// Service manages approval-based join request lifecycle.
type Service struct {
	store  Store
	blocks domain.BlockChecker
	events domain.EventPublisher
	now    func() time.Time
}

// NewService constructs a requests Service.
func NewService(store Store, opts Options) (*Service, error) {
	if store == nil {
		return nil, fmt.Errorf("%w: requests store is required", domain.ErrValidation)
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

// Create submits a single pending join request for an approval-based active meetup.
// Pending and rejected requests never grant membership or chat access.
func (s *Service) Create(ctx context.Context, meetupID, userID, message string) (domain.JoinRequest, error) {
	if strings.TrimSpace(meetupID) == "" || strings.TrimSpace(userID) == "" {
		return domain.JoinRequest{}, fmt.Errorf("%w: meetup_id and user_id are required", domain.ErrValidation)
	}
	msg := strings.TrimSpace(message)
	if utf8.RuneCountInString(msg) > maxRequestMessageLen {
		return domain.JoinRequest{}, fmt.Errorf("%w: message must be at most %d characters", domain.ErrValidation, maxRequestMessageLen)
	}

	meetup, err := s.store.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	if meetup.Status != domain.MeetupActive {
		return domain.JoinRequest{}, domain.ErrMeetupClosed
	}
	if s.blocks != nil && userID != meetup.CreatorID {
		blocked, err := s.blocks.IsBlockedBetween(ctx, userID, meetup.CreatorID)
		if err != nil {
			return domain.JoinRequest{}, err
		}
		if blocked {
			return domain.JoinRequest{}, domain.ErrBlocked
		}
	}
	if meetup.Mode != domain.ModeApproval {
		return domain.JoinRequest{}, fmt.Errorf("%w: meetup uses open join mode", domain.ErrValidation)
	}
	if userID == meetup.CreatorID {
		return domain.JoinRequest{}, domain.ErrAlreadyMember
	}
	isMember, err := s.store.IsMember(ctx, meetupID, userID)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	if isMember {
		return domain.JoinRequest{}, domain.ErrAlreadyMember
	}
	if meetup.ParticipantCount >= meetup.MaxCapacity {
		return domain.JoinRequest{}, domain.ErrMeetupFull
	}

	id, err := newID("req_")
	if err != nil {
		return domain.JoinRequest{}, fmt.Errorf("generate request id: %w", err)
	}
	now := s.now().UTC()
	created, err := s.store.CreateJoinRequest(ctx, domain.JoinRequest{
		ID:        id,
		MeetupID:  meetupID,
		UserID:    userID,
		Message:   msg,
		Status:    domain.RequestPending,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		return domain.JoinRequest{}, err
	}

	s.publish(ctx, meetupID, domain.Event{
		Type:      domain.EventJoinRequestCreated,
		MeetupID:  meetupID,
		ActorID:   userID,
		Timestamp: now,
		Payload:   created,
	})
	return created, nil
}

// ListByMeetup returns join requests for meetupID (creator only).
func (s *Service) ListByMeetup(ctx context.Context, meetupID, callerID, statusFilter string) ([]domain.JoinRequest, error) {
	meetup, err := s.store.GetMeetup(ctx, meetupID)
	if err != nil {
		return nil, err
	}
	if meetup.CreatorID != callerID {
		return nil, domain.ErrForbidden
	}

	all, err := s.store.ListJoinRequestsByMeetup(ctx, meetupID)
	if err != nil {
		return nil, err
	}
	filter := strings.TrimSpace(strings.ToLower(statusFilter))
	blocked := make(map[string]struct{})
	if s.blocks != nil {
		ids, err := s.blocks.BlockedUserIDsFor(ctx, callerID)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			blocked[id] = struct{}{}
		}
	}
	out := make([]domain.JoinRequest, 0, len(all))
	for _, r := range all {
		if _, isBlocked := blocked[r.UserID]; isBlocked {
			continue
		}
		if filter != "" && string(r.Status) != filter {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// Accept lets the meetup creator atomically approve a pending request and reserve a slot.
func (s *Service) Accept(ctx context.Context, requestID, callerID string) (AcceptResult, error) {
	req, err := s.store.GetJoinRequest(ctx, requestID)
	if err != nil {
		return AcceptResult{}, err
	}
	meetup, err := s.store.GetMeetup(ctx, req.MeetupID)
	if err != nil {
		return AcceptResult{}, err
	}
	if meetup.CreatorID != callerID {
		return AcceptResult{}, domain.ErrForbidden
	}
	if meetup.Status != domain.MeetupActive {
		return AcceptResult{}, domain.ErrMeetupClosed
	}
	if req.Status != domain.RequestPending {
		return AcceptResult{}, domain.ErrConflict
	}
	if s.blocks != nil {
		blocked, err := s.blocks.IsBlockedBetween(ctx, callerID, req.UserID)
		if err != nil {
			return AcceptResult{}, err
		}
		if blocked {
			return AcceptResult{}, domain.ErrBlocked
		}
	}

	now := s.now().UTC()
	accepted, updatedMeetup, participant, err := s.store.AcceptRequestAtomic(ctx, requestID, now)
	if err != nil {
		return AcceptResult{}, err
	}

	s.publish(ctx, accepted.MeetupID, domain.Event{
		Type:      domain.EventJoinRequestAccepted,
		MeetupID:  accepted.MeetupID,
		ActorID:   callerID,
		Timestamp: now,
		Payload:   accepted,
	})
	s.publish(ctx, accepted.MeetupID, domain.Event{
		Type:      domain.EventParticipantJoined,
		MeetupID:  accepted.MeetupID,
		ActorID:   accepted.UserID,
		Timestamp: now,
		Payload: map[string]any{
			"user_id":           accepted.UserID,
			"participant_count": updatedMeetup.ParticipantCount,
		},
	})

	// Creator is an authorized member, so exact venue projection is safe.
	return AcceptResult{
		Request:     accepted,
		Meetup:      updatedMeetup.ToView(true),
		Participant: participant,
	}, nil
}

// Reject lets the meetup creator reject a pending request.
func (s *Service) Reject(ctx context.Context, requestID, callerID string) (domain.JoinRequest, error) {
	req, err := s.store.GetJoinRequest(ctx, requestID)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	meetup, err := s.store.GetMeetup(ctx, req.MeetupID)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	if meetup.CreatorID != callerID {
		return domain.JoinRequest{}, domain.ErrForbidden
	}

	now := s.now().UTC()
	updated, err := s.store.UpdateRequestStatus(ctx, requestID, domain.RequestPending, domain.RequestRejected, now)
	if err != nil {
		return domain.JoinRequest{}, err
	}

	s.publish(ctx, updated.MeetupID, domain.Event{
		Type:      domain.EventJoinRequestRejected,
		MeetupID:  updated.MeetupID,
		ActorID:   callerID,
		Timestamp: now,
		Payload:   updated,
	})
	return updated, nil
}

// Cancel lets the original requester cancel their own pending request.
func (s *Service) Cancel(ctx context.Context, requestID, callerID string) (domain.JoinRequest, error) {
	req, err := s.store.GetJoinRequest(ctx, requestID)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	if req.UserID != callerID {
		return domain.JoinRequest{}, domain.ErrForbidden
	}
	return s.store.UpdateRequestStatus(ctx, requestID, domain.RequestPending, domain.RequestCancelled, s.now().UTC())
}

func (s *Service) publish(ctx context.Context, meetupID string, event domain.Event) {
	if s.events == nil {
		return
	}
	_ = s.events.Publish(ctx, "meetup:"+meetupID, event)
}

func newID(prefix string) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b), nil
}
