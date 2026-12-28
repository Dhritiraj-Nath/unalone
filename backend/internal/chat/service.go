package chat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

const (
	MaxMessageLength    = 2000
	DefaultHistoryLimit = 50
	MaxHistoryLimit     = 200
)

// AllowedStickers defines the approved MVP sticker set subject to the same
// membership, block, and reporting rules as text messages.
var AllowedStickers = map[string]struct{}{
	"wave":      {},
	"on_my_way": {},
	"here":      {},
	"chai":      {},
	"shy":       {},
	"thanks":    {},
}

// MessageStore persists and retrieves durable chat messages.
type MessageStore interface {
	SaveMessage(ctx context.Context, msg domain.Message) (domain.Message, error)
	ListMessages(ctx context.Context, meetupID string, since *time.Time, limit int) ([]domain.Message, error)
	DeleteMessagesByUser(ctx context.Context, userID string) error
}

// SendMessageInput represents a text or sticker chat message request.
type SendMessageInput struct {
	Type      domain.MessageType `json:"type"`
	Body      string             `json:"body,omitempty"`
	StickerID string             `json:"sticker_id,omitempty"`
}

// Service enforces meetup membership, closure, block, and content rules for chat.
type Service struct {
	store       MessageStore
	memberships domain.MembershipChecker
	blocks      domain.BlockChecker
	hub         *Hub
	publisher   domain.EventPublisher
	logger      *slog.Logger
	now         func() time.Time
}

var _ domain.UserMessageRemover = (*Service)(nil)

// NewService constructs a chat Service.
func NewService(
	store MessageStore,
	memberships domain.MembershipChecker,
	blocks domain.BlockChecker,
	hub *Hub,
	publisher domain.EventPublisher,
) *Service {
	return &Service{
		store:       store,
		memberships: memberships,
		blocks:      blocks,
		hub:         hub,
		publisher:   publisher,
		logger:      slog.Default(),
		now:         func() time.Time { return time.Now().UTC() },
	}
}

// SetLogger overrides the logger used for non-sensitive operational diagnostics.
func (s *Service) SetLogger(logger *slog.Logger) {
	if logger != nil {
		s.logger = logger
	}
}

// authorizeMembership verifies meetup existence and membership (pending, rejected,
// and non-members are denied with domain.ErrForbidden).
func (s *Service) authorizeMembership(ctx context.Context, meetupID, callerID string) (domain.Meetup, error) {
	if strings.TrimSpace(meetupID) == "" || strings.TrimSpace(callerID) == "" {
		return domain.Meetup{}, domain.ErrValidation
	}
	meetup, err := s.memberships.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.Meetup{}, err
	}
	isMember, err := s.memberships.IsMember(ctx, meetupID, callerID)
	if err != nil {
		return domain.Meetup{}, err
	}
	if !isMember {
		return domain.Meetup{}, domain.ErrForbidden
	}
	return meetup, nil
}

// AuthorizeSubscription verifies that callerID is a valid member of meetupID
// and not bilaterally blocked against the creator for live WebSocket subscriptions.
func (s *Service) AuthorizeSubscription(ctx context.Context, meetupID, callerID string) (domain.Meetup, error) {
	meetup, err := s.authorizeMembership(ctx, meetupID, callerID)
	if err != nil {
		return domain.Meetup{}, err
	}
	if s.blocks != nil && meetup.CreatorID != callerID {
		blocked, err := s.blocks.IsBlockedBetween(ctx, callerID, meetup.CreatorID)
		if err != nil {
			return domain.Meetup{}, err
		}
		if blocked {
			return domain.Meetup{}, domain.ErrBlocked
		}
	}
	return meetup, nil
}

// ValidateMessageInput validates text or sticker payloads.
func ValidateMessageInput(input SendMessageInput) (SendMessageInput, error) {
	msgType := input.Type
	body := strings.TrimSpace(input.Body)
	stickerID := strings.TrimSpace(input.StickerID)

	if msgType == "" && stickerID == "" {
		msgType = domain.MessageText
	}

	switch msgType {
	case domain.MessageText:
		if stickerID != "" {
			return SendMessageInput{}, fmt.Errorf("%w: text message must not include sticker_id", domain.ErrValidation)
		}
		if body == "" {
			return SendMessageInput{}, fmt.Errorf("%w: message body is required", domain.ErrValidation)
		}
		if utf8.RuneCountInString(body) > MaxMessageLength {
			return SendMessageInput{}, fmt.Errorf("%w: message body exceeds %d characters", domain.ErrValidation, MaxMessageLength)
		}
		return SendMessageInput{Type: domain.MessageText, Body: body}, nil

	case domain.MessageSticker:
		if body != "" {
			return SendMessageInput{}, fmt.Errorf("%w: sticker message must not include body", domain.ErrValidation)
		}
		if _, ok := AllowedStickers[stickerID]; !ok {
			return SendMessageInput{}, fmt.Errorf("%w: unsupported sticker_id", domain.ErrValidation)
		}
		return SendMessageInput{Type: domain.MessageSticker, StickerID: stickerID}, nil

	default:
		return SendMessageInput{}, fmt.Errorf("%w: unsupported message type", domain.ErrValidation)
	}
}

// SendMessage authorizes the caller, enforces closed-meetup and bilateral block rules,
// validates content, persists the message FIRST, and then broadcasts chat.message_created
// transiently via the Hub and EventPublisher.
func (s *Service) SendMessage(ctx context.Context, meetupID, senderID string, input SendMessageInput) (domain.Message, error) {
	meetup, err := s.AuthorizeSubscription(ctx, meetupID, senderID)
	if err != nil {
		return domain.Message{}, err
	}

	if meetup.Status == domain.MeetupClosed {
		return domain.Message{}, domain.ErrMeetupClosed
	}

	if s.blocks != nil && meetup.CreatorID != "" && meetup.CreatorID != senderID {
		blocked, err := s.blocks.IsBlockedBetween(ctx, senderID, meetup.CreatorID)
		if err != nil {
			return domain.Message{}, err
		}
		if blocked {
			return domain.Message{}, domain.ErrBlocked
		}
	}

	validated, err := ValidateMessageInput(input)
	if err != nil {
		return domain.Message{}, err
	}

	msg := domain.Message{
		ID:        generateID("msg_"),
		MeetupID:  meetupID,
		SenderID:  senderID,
		Type:      validated.Type,
		Body:      validated.Body,
		StickerID: validated.StickerID,
		CreatedAt: s.now(),
	}

	// Persist durably FIRST before any transient fan-out.
	saved, err := s.store.SaveMessage(ctx, msg)
	if err != nil {
		return domain.Message{}, err
	}

	event := domain.Event{
		Type:      domain.EventChatMessageCreated,
		MeetupID:  saved.MeetupID,
		ActorID:   saved.SenderID,
		Payload:   saved,
		Timestamp: saved.CreatedAt,
	}

	s.fanOut(ctx, event)

	return saved, nil
}

func (s *Service) fanOut(ctx context.Context, event domain.Event) {
	if s.hub != nil {
		var shouldDeliver func(userID string) bool
		if s.blocks != nil {
			blockedIDs, err := s.blocks.BlockedUserIDsFor(ctx, event.ActorID)
			if err != nil {
				if s.logger != nil {
					s.logger.Warn("skipping live chat broadcast due to block lookup error",
						"meetup_id", event.MeetupID,
						"error", err,
					)
				}
				return
			}
			if len(blockedIDs) > 0 {
				blockedSet := make(map[string]struct{}, len(blockedIDs))
				for _, id := range blockedIDs {
					blockedSet[id] = struct{}{}
				}
				shouldDeliver = func(userID string) bool {
					_, blocked := blockedSet[userID]
					return !blocked
				}
			}
		}

		if _, err := s.hub.BroadcastFiltered(event, shouldDeliver); err != nil && s.logger != nil {
			s.logger.Warn("failed to broadcast chat event to hub",
				"meetup_id", event.MeetupID,
				"event_type", event.Type,
				"error", err,
			)
		}
	}

	// Publish transiently exactly once (prefer explicit service publisher, fallback to hub publisher).
	var pubErr error
	if s.publisher != nil {
		pubErr = s.publisher.Publish(ctx, RoomChannel(event.MeetupID), event)
	} else if s.hub != nil {
		pubErr = s.hub.Publish(ctx, event)
	}
	if pubErr != nil && s.logger != nil {
		s.logger.Warn("failed to publish transient chat event",
			"meetup_id", event.MeetupID,
			"event_type", event.Type,
			"error", pubErr,
		)
	}
}

// ListHistory returns persisted chat history for active AND closed meetup members.
// Pending, rejected, and non-members are denied with domain.ErrForbidden.
// Messages from bilaterally blocked users are omitted.
func (s *Service) ListHistory(ctx context.Context, meetupID, callerID string, since *time.Time, limit int) ([]domain.Message, error) {
	if _, err := s.authorizeMembership(ctx, meetupID, callerID); err != nil {
		return nil, err
	}

	if limit <= 0 {
		limit = DefaultHistoryLimit
	} else if limit > MaxHistoryLimit {
		limit = MaxHistoryLimit
	}

	messages, err := s.store.ListMessages(ctx, meetupID, since, limit)
	if err != nil {
		return nil, err
	}

	if len(messages) == 0 {
		return []domain.Message{}, nil
	}

	if s.blocks == nil {
		return messages, nil
	}

	blockedIDs, err := s.blocks.BlockedUserIDsFor(ctx, callerID)
	if err != nil {
		return nil, err
	}
	if len(blockedIDs) == 0 {
		return messages, nil
	}

	blockedSet := make(map[string]struct{}, len(blockedIDs))
	for _, id := range blockedIDs {
		blockedSet[id] = struct{}{}
	}

	filtered := make([]domain.Message, 0, len(messages))
	for _, msg := range messages {
		if _, blocked := blockedSet[msg.SenderID]; blocked {
			continue
		}
		filtered = append(filtered, msg)
	}
	return filtered, nil
}

// DeleteMessagesByUser removes all messages authored by userID during account deletion.
func (s *Service) DeleteMessagesByUser(ctx context.Context, userID string) error {
	if strings.TrimSpace(userID) == "" {
		return domain.ErrValidation
	}
	return s.store.DeleteMessagesByUser(ctx, userID)
}

func generateID(prefix string) string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%s%d", prefix, time.Now().UnixNano())
	}
	return prefix + hex.EncodeToString(b[:])
}
