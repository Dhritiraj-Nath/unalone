package domain

import (
	"errors"
	"time"
)

// Shared sentinel errors mapped cleanly to HTTP statuses by handlers.
var (
	ErrNotFound          = errors.New("resource not found")
	ErrUnauthorized      = errors.New("unauthorized")
	ErrForbidden         = errors.New("forbidden")
	ErrConflict          = errors.New("conflict")
	ErrValidation        = errors.New("validation error")
	ErrUnderage          = errors.New("users must be 18 or older")
	ErrMeetupFull        = errors.New("meetup is full")
	ErrMeetupClosed      = errors.New("meetup is closed")
	ErrBlocked           = errors.New("action blocked by safety rules")
	ErrAlreadyMember     = errors.New("already a participant")
	ErrDuplicateRequest  = errors.New("pending request already exists")
	ErrCreatorMustClose  = errors.New("creator must close meetup before leaving")
	ErrRateLimited       = errors.New("too many requests")
)

type UserRole string

const (
	RoleUser      UserRole = "user"
	RoleModerator UserRole = "moderator"
)

type MeetupMode string

const (
	ModeOpen     MeetupMode = "open"
	ModeApproval MeetupMode = "approval"
)

type MeetupStatus string

const (
	MeetupActive MeetupStatus = "active"
	MeetupClosed MeetupStatus = "closed"
)

type RequestStatus string

const (
	RequestPending   RequestStatus = "pending"
	RequestAccepted  RequestStatus = "accepted"
	RequestRejected  RequestStatus = "rejected"
	RequestCancelled RequestStatus = "cancelled"
	RequestExpired   RequestStatus = "expired"
)

type MessageType string

const (
	MessageText    MessageType = "text"
	MessageSticker MessageType = "sticker"
)

type ReportStatus string

const (
	ReportOpen      ReportStatus = "open"
	ReportReviewing ReportStatus = "reviewing"
	ReportResolved  ReportStatus = "resolved"
	ReportDismissed ReportStatus = "dismissed"
)

// Real-time event names matching docs/mvp-plan.md §8.
const (
	EventMeetupCreated       = "meetup.created"
	EventMeetupUpdated       = "meetup.updated"
	EventMeetupClosed        = "meetup.closed"
	EventJoinRequestCreated  = "join_request.created"
	EventJoinRequestAccepted = "join_request.accepted"
	EventJoinRequestRejected = "join_request.rejected"
	EventParticipantJoined   = "meetup.participant_joined"
	EventParticipantLeft     = "meetup.participant_left"
	EventChatMessageCreated  = "chat.message_created"
)

type GeoPoint struct {
	Type        string    `bson:"type" json:"type"`               // "Point"
	Coordinates []float64 `bson:"coordinates" json:"coordinates"` // [lng, lat]
}

// ApproxLocation is safe for public discovery responses.
type ApproxLocation struct {
	AreaLabel string   `bson:"area_label" json:"area_label"`
	Point     GeoPoint `bson:"point" json:"point"`
}

// ExactVenue is strictly withheld from non-members and never logged.
type ExactVenue struct {
	Name    string   `bson:"name" json:"name"`
	Address string   `bson:"address" json:"address"`
	Notes   string   `bson:"notes,omitempty" json:"notes,omitempty"`
	Point   GeoPoint `bson:"point" json:"point"`
}

type User struct {
	ID           string    `bson:"_id" json:"id"`
	Email        string    `bson:"email" json:"email"`
	PasswordHash string    `bson:"password_hash" json:"-"`
	DisplayName  string    `bson:"display_name" json:"display_name"`
	Bio          string    `bson:"bio,omitempty" json:"bio,omitempty"`
	Languages    []string  `bson:"languages,omitempty" json:"languages,omitempty"`
	DateOfBirth  string    `bson:"date_of_birth" json:"date_of_birth"` // YYYY-MM-DD
	Role         UserRole  `bson:"role" json:"role"`
	Deleted      bool      `bson:"deleted,omitempty" json:"-"`
	CreatedAt    time.Time `bson:"created_at" json:"created_at"`
	UpdatedAt    time.Time `bson:"updated_at" json:"updated_at"`
}

type PublicProfile struct {
	ID          string   `json:"id"`
	DisplayName string   `json:"display_name"`
	Bio         string   `json:"bio,omitempty"`
	Languages   []string `json:"languages,omitempty"`
}

func (u User) Public() PublicProfile {
	return PublicProfile{
		ID:          u.ID,
		DisplayName: u.DisplayName,
		Bio:         u.Bio,
		Languages:   u.Languages,
	}
}

type Meetup struct {
	ID               string         `bson:"_id" json:"id"`
	CreatorID        string         `bson:"creator_id" json:"creator_id"`
	Title            string         `bson:"title" json:"title"`
	Description      string         `bson:"description" json:"description"`
	ActivityCategory string         `bson:"activity_category" json:"activity_category"`
	Mode             MeetupMode     `bson:"mode" json:"mode"`
	Status           MeetupStatus   `bson:"status" json:"status"`
	MaxCapacity      int            `bson:"max_capacity" json:"max_capacity"`
	ParticipantCount int            `bson:"participant_count" json:"participant_count"`
	Languages        []string       `bson:"languages,omitempty" json:"languages,omitempty"`
	StartTime        *time.Time     `bson:"start_time,omitempty" json:"start_time,omitempty"`
	PublicLocation   ApproxLocation `bson:"public_location" json:"public_location"`
	ExactVenue       ExactVenue     `bson:"exact_venue" json:"-"` // Projected explicitly for authorized members only
	LastConfirmedAt  time.Time      `bson:"last_confirmed_at" json:"last_confirmed_at"`
	ClosedAt         *time.Time     `bson:"closed_at,omitempty" json:"closed_at,omitempty"`
	CreatedAt        time.Time      `bson:"created_at" json:"created_at"`
	UpdatedAt        time.Time      `bson:"updated_at" json:"updated_at"`
}

// MeetupView is the privacy-safe API projection. ExactVenue is populated ONLY when authorized.
type MeetupView struct {
	ID               string         `json:"id"`
	CreatorID        string         `json:"creator_id"`
	Title            string         `json:"title"`
	Description      string         `json:"description"`
	ActivityCategory string         `json:"activity_category"`
	Mode             MeetupMode     `json:"mode"`
	Status           MeetupStatus   `json:"status"`
	MaxCapacity      int            `json:"max_capacity"`
	ParticipantCount int            `json:"participant_count"`
	Languages        []string       `json:"languages,omitempty"`
	StartTime        *time.Time     `json:"start_time,omitempty"`
	PublicLocation   ApproxLocation `json:"public_location"`
	ExactVenue       *ExactVenue    `json:"exact_venue,omitempty"`
	LastConfirmedAt  time.Time      `json:"last_confirmed_at"`
	ClosedAt         *time.Time     `json:"closed_at,omitempty"`
	CreatedAt        time.Time      `json:"created_at"`
}

func (m Meetup) ToView(includeExactVenue bool) MeetupView {
	v := MeetupView{
		ID:               m.ID,
		CreatorID:        m.CreatorID,
		Title:            m.Title,
		Description:      m.Description,
		ActivityCategory: m.ActivityCategory,
		Mode:             m.Mode,
		Status:           m.Status,
		MaxCapacity:      m.MaxCapacity,
		ParticipantCount: m.ParticipantCount,
		Languages:        m.Languages,
		StartTime:        m.StartTime,
		PublicLocation:   m.PublicLocation,
		LastConfirmedAt:  m.LastConfirmedAt,
		ClosedAt:         m.ClosedAt,
		CreatedAt:        m.CreatedAt,
	}
	if includeExactVenue {
		ev := m.ExactVenue
		v.ExactVenue = &ev
	}
	return v
}

type JoinRequest struct {
	ID        string        `bson:"_id" json:"id"`
	MeetupID  string        `bson:"meetup_id" json:"meetup_id"`
	UserID    string        `bson:"user_id" json:"user_id"`
	Message   string        `bson:"message,omitempty" json:"message,omitempty"`
	Status    RequestStatus `bson:"status" json:"status"`
	CreatedAt time.Time     `bson:"created_at" json:"created_at"`
	UpdatedAt time.Time     `bson:"updated_at" json:"updated_at"`
}

type MeetupParticipant struct {
	ID       string    `bson:"_id" json:"id"`
	MeetupID string    `bson:"meetup_id" json:"meetup_id"`
	UserID   string    `bson:"user_id" json:"user_id"`
	Role     string    `bson:"role" json:"role"` // "creator" | "member"
	JoinedAt time.Time `bson:"joined_at" json:"joined_at"`
}

type Message struct {
	ID        string      `bson:"_id" json:"id"`
	MeetupID  string      `bson:"meetup_id" json:"meetup_id"`
	SenderID  string      `bson:"sender_id" json:"sender_id"`
	Type      MessageType `bson:"type" json:"type"`
	Body      string      `bson:"body,omitempty" json:"body,omitempty"`
	StickerID string      `bson:"sticker_id,omitempty" json:"sticker_id,omitempty"`
	CreatedAt time.Time   `bson:"created_at" json:"created_at"`
}

type Block struct {
	ID        string    `bson:"_id" json:"id"`
	BlockerID string    `bson:"blocker_id" json:"blocker_id"`
	BlockedID string    `bson:"blocked_id" json:"blocked_id"`
	CreatedAt time.Time `bson:"created_at" json:"created_at"`
}

type Report struct {
	ID             string       `bson:"_id" json:"id"`
	ReporterID     string       `bson:"reporter_id" json:"reporter_id"`
	TargetType     string       `bson:"target_type" json:"target_type"` // "user" | "meetup" | "message"
	TargetID       string       `bson:"target_id" json:"target_id"`
	Reason         string       `bson:"reason" json:"reason"`
	Details        string       `bson:"details,omitempty" json:"details,omitempty"`
	Status         ReportStatus `bson:"status" json:"status"`
	ModeratorNotes string       `bson:"moderator_notes,omitempty" json:"moderator_notes,omitempty"`
	ReviewedBy     string       `bson:"reviewed_by,omitempty" json:"reviewed_by,omitempty"`
	CreatedAt      time.Time    `bson:"created_at" json:"created_at"`
	UpdatedAt      time.Time    `bson:"updated_at" json:"updated_at"`
}

type MeetupConfirmation struct {
	ID          string    `bson:"_id" json:"id"`
	MeetupID    string    `bson:"meetup_id" json:"meetup_id"`
	CreatorID   string    `bson:"creator_id" json:"creator_id"`
	ConfirmedAt time.Time `bson:"confirmed_at" json:"confirmed_at"`
}

type DeviceToken struct {
	ID        string    `bson:"_id" json:"id"`
	UserID    string    `bson:"user_id" json:"user_id"`
	Token     string    `bson:"token" json:"token"`
	Platform  string    `bson:"platform" json:"platform"` // "ios" | "android" | "web"
	CreatedAt time.Time `bson:"created_at" json:"created_at"`
}

type Event struct {
	Type      string    `json:"type"`
	MeetupID  string    `json:"meetup_id,omitempty"`
	ActorID   string    `json:"actor_id,omitempty"`
	Payload   any       `json:"payload,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}
