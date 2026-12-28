package users

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

const (
	maxDisplayNameLen = 80
	maxBioLen         = 500
	maxLanguages      = 10
	maxLanguageLen    = 40
)

// Store defines the user profile persistence operations required by users.
type Store interface {
	GetUserByID(ctx context.Context, id string) (domain.User, error)
	UpdateUser(ctx context.Context, user domain.User) (domain.User, error)
	DeleteUser(ctx context.Context, id string) error
}

// MeetupCloser closes all active meetups owned by a user before account deletion.
type MeetupCloser interface {
	CloseActiveMeetupsByCreator(ctx context.Context, creatorID string) error
}

// TokenRevoker optionally revokes all refresh tokens for a deleted user.
type TokenRevoker interface {
	RevokeAllUserTokens(ctx context.Context, userID string) error
}

// UpdateProfileInput holds editable profile fields for PATCH /users/me.
type UpdateProfileInput struct {
	DisplayName *string   `json:"display_name,omitempty"`
	Bio         *string   `json:"bio,omitempty"`
	Languages   *[]string `json:"languages,omitempty"`
}

// Service handles user profile management and safe account deletion.
type Service struct {
	store          Store
	meetupCloser   MeetupCloser
	messageRemover domain.UserMessageRemover
	blocks         domain.BlockChecker
	tokenRevoker   TokenRevoker
	now            func() time.Time
}

// Options holds optional collaborators for users.Service.
type Options struct {
	MeetupCloser   MeetupCloser
	MessageRemover domain.UserMessageRemover
	Blocks         domain.BlockChecker
	TokenRevoker   TokenRevoker
	Now            func() time.Time
}

// NewService constructs a users Service.
func NewService(store Store, opts Options) (*Service, error) {
	if store == nil {
		return nil, fmt.Errorf("%w: users store is required", domain.ErrValidation)
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &Service{
		store:          store,
		meetupCloser:   opts.MeetupCloser,
		messageRemover: opts.MessageRemover,
		blocks:         opts.Blocks,
		tokenRevoker:   opts.TokenRevoker,
		now:            nowFn,
	}, nil
}

// GetMe returns the authenticated user's full non-deleted profile.
func (s *Service) GetMe(ctx context.Context, userID string) (domain.User, error) {
	user, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return domain.User{}, err
	}
	if user.Deleted {
		return domain.User{}, domain.ErrNotFound
	}
	return user, nil
}

// GetPublicProfile returns another user's public profile, enforcing block rules.
func (s *Service) GetPublicProfile(ctx context.Context, callerID, targetID string) (domain.PublicProfile, error) {
	if strings.TrimSpace(targetID) == "" {
		return domain.PublicProfile{}, fmt.Errorf("%w: user id is required", domain.ErrValidation)
	}
	if callerID != targetID && s.blocks != nil {
		blocked, err := s.blocks.IsBlockedBetween(ctx, callerID, targetID)
		if err != nil {
			return domain.PublicProfile{}, err
		}
		if blocked {
			return domain.PublicProfile{}, domain.ErrBlocked
		}
	}
	user, err := s.store.GetUserByID(ctx, targetID)
	if err != nil {
		return domain.PublicProfile{}, err
	}
	if user.Deleted {
		return domain.PublicProfile{}, domain.ErrNotFound
	}
	return user.Public(), nil
}

// UpdateMe updates editable profile fields for the authenticated user.
func (s *Service) UpdateMe(ctx context.Context, userID string, input UpdateProfileInput) (domain.User, error) {
	user, err := s.GetMe(ctx, userID)
	if err != nil {
		return domain.User{}, err
	}

	if input.DisplayName != nil {
		name := strings.TrimSpace(*input.DisplayName)
		if name == "" || utf8.RuneCountInString(name) > maxDisplayNameLen {
			return domain.User{}, fmt.Errorf("%w: display_name must be 1-%d characters", domain.ErrValidation, maxDisplayNameLen)
		}
		user.DisplayName = name
	}
	if input.Bio != nil {
		bio := strings.TrimSpace(*input.Bio)
		if utf8.RuneCountInString(bio) > maxBioLen {
			return domain.User{}, fmt.Errorf("%w: bio must be at most %d characters", domain.ErrValidation, maxBioLen)
		}
		user.Bio = bio
	}
	if input.Languages != nil {
		langs, err := validateLanguages(*input.Languages)
		if err != nil {
			return domain.User{}, err
		}
		user.Languages = langs
	}

	user.UpdatedAt = s.now().UTC()
	return s.store.UpdateUser(ctx, user)
}

// DeleteMe executes the MVP account deletion sequence:
// 1. Close active meetups owned by the user first (expires pending requests).
// 2. Delete the user's chat messages via domain.UserMessageRemover.
// 3. Delete/anonymize the user's profile.
// 4. Revoke active refresh tokens if configured.
func (s *Service) DeleteMe(ctx context.Context, userID string) error {
	if _, err := s.GetMe(ctx, userID); err != nil {
		return err
	}

	if s.meetupCloser != nil {
		if err := s.meetupCloser.CloseActiveMeetupsByCreator(ctx, userID); err != nil {
			return fmt.Errorf("close active meetups: %w", err)
		}
	}
	if s.messageRemover != nil {
		if err := s.messageRemover.DeleteMessagesByUser(ctx, userID); err != nil {
			return fmt.Errorf("delete user messages: %w", err)
		}
	}
	if err := s.store.DeleteUser(ctx, userID); err != nil {
		return fmt.Errorf("delete user profile: %w", err)
	}
	if s.tokenRevoker != nil {
		if err := s.tokenRevoker.RevokeAllUserTokens(ctx, userID); err != nil {
			return err
		}
	}
	return nil
}

func validateLanguages(raw []string) ([]string, error) {
	if len(raw) > maxLanguages {
		return nil, fmt.Errorf("%w: at most %d languages allowed", domain.ErrValidation, maxLanguages)
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if utf8.RuneCountInString(trimmed) > maxLanguageLen {
			return nil, fmt.Errorf("%w: language name too long", domain.ErrValidation)
		}
		out = append(out, trimmed)
	}
	return out, nil
}
