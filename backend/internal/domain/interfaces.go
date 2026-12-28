package domain

import "context"

// EventPublisher distributes transient real-time events (Redis Pub/Sub or in-memory for tests).
type EventPublisher interface {
	Publish(ctx context.Context, channel string, event Event) error
}

// BlockChecker enforces bilateral block rules across discovery, requests, joins, and chat.
type BlockChecker interface {
	IsBlockedBetween(ctx context.Context, userA, userB string) (bool, error)
	BlockedUserIDsFor(ctx context.Context, userID string) ([]string, error)
}

// MembershipChecker checks meetup membership and creator authorization.
type MembershipChecker interface {
	IsMember(ctx context.Context, meetupID, userID string) (bool, error)
	GetMeetup(ctx context.Context, meetupID string) (Meetup, error)
}

// UserMessageRemover removes a deleted user's chat messages during account deletion.
type UserMessageRemover interface {
	DeleteMessagesByUser(ctx context.Context, userID string) error
}

// Authenticator extracts the authenticated caller ID & role from a bearer token.
type Authenticator interface {
	VerifyAccessToken(token string) (userID string, role UserRole, err error)
}
