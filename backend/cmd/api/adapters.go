package main

import (
	"context"
	"strings"
	"time"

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

// memoryAdapters adapts db.MemoryStore to every module's Store interface.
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
