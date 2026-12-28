package safety

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

const (
	defaultReportListLimit = 50
	maxReportListLimit     = 200
	maxTargetIDLen         = 128
	maxReasonLen           = 200
	maxDetailsLen          = 2000
	maxModeratorNotesLen   = 2000
)

// ReportFilter scopes moderator queries over submitted reports.
type ReportFilter struct {
	Status     domain.ReportStatus
	TargetType string
	TargetID   string
	Limit      int
	Offset     int
}

// SubmitReportInput holds caller-supplied fields when filing a safety report.
// Status is intentionally absent; new reports always start as domain.ReportOpen.
type SubmitReportInput struct {
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	Reason     string `json:"reason"`
	Details    string `json:"details,omitempty"`
}

// ReviewReportInput holds moderator-supplied fields when updating a report.
// ReviewedBy is intentionally absent; it is always derived from the authenticated moderator.
type ReviewReportInput struct {
	Status         domain.ReportStatus `json:"status"`
	ModeratorNotes string              `json:"moderator_notes,omitempty"`
}

// Store persists user blocks and safety reports.
// Implementations should enforce uniqueness on (blocker_id, blocked_id) in blocks
// and treat duplicate AddBlock / missing RemoveBlock calls idempotently.
type Store interface {
	AddBlock(ctx context.Context, block domain.Block) error
	RemoveBlock(ctx context.Context, blockerID, blockedID string) error
	IsBlockedBetween(ctx context.Context, userA, userB string) (bool, error)
	BlockedUserIDsFor(ctx context.Context, userID string) ([]string, error)
	CreateReport(ctx context.Context, report domain.Report) error
	ListReports(ctx context.Context, filter ReportFilter) ([]domain.Report, error)
	GetReport(ctx context.Context, reportID string) (domain.Report, error)
	UpdateReport(ctx context.Context, report domain.Report) error
}

// Service implements block enforcement, report intake, and moderator-only report review.
// It satisfies domain.BlockChecker for cross-module enforcement across discovery,
// join requests, membership, and chat.
type Service struct {
	store  Store
	logger *slog.Logger
	now    func() time.Time
}

var _ domain.BlockChecker = (*Service)(nil)

// NewService constructs a safety Service backed by store.
// If logger is nil, slog.Default() is used.
func NewService(store Store, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		store:  store,
		logger: logger,
		now:    time.Now,
	}
}

// WithClock overrides the clock used for timestamps (primarily for tests).
func (s *Service) WithClock(now func() time.Time) *Service {
	if now != nil {
		s.now = now
	}
	return s
}

// BlockUser records a block from blockerID against blockedID.
// Blocking is enforced bilaterally via IsBlockedBetween and BlockedUserIDsFor.
func (s *Service) BlockUser(ctx context.Context, blockerID, blockedID string) (domain.Block, error) {
	blockerID = strings.TrimSpace(blockerID)
	blockedID = strings.TrimSpace(blockedID)
	if blockerID == "" {
		return domain.Block{}, domain.ErrUnauthorized
	}
	if blockedID == "" {
		return domain.Block{}, fmt.Errorf("%w: blocked user id is required", domain.ErrValidation)
	}
	if blockerID == blockedID {
		return domain.Block{}, fmt.Errorf("%w: cannot block yourself", domain.ErrValidation)
	}

	id, err := newID("blk")
	if err != nil {
		return domain.Block{}, err
	}

	block := domain.Block{
		ID:        id,
		BlockerID: blockerID,
		BlockedID: blockedID,
		CreatedAt: s.now().UTC(),
	}
	if err := s.store.AddBlock(ctx, block); err != nil {
		return domain.Block{}, err
	}

	s.logger.InfoContext(ctx, "safety.block_added",
		"actor_id", blockerID,
		"target_user_id", blockedID,
		"block_id", block.ID,
	)
	return block, nil
}

// UnblockUser removes a block previously created by blockerID against blockedID.
// Only removes blockerID -> blockedID; a reverse block by blockedID remains in effect.
func (s *Service) UnblockUser(ctx context.Context, blockerID, blockedID string) error {
	blockerID = strings.TrimSpace(blockerID)
	blockedID = strings.TrimSpace(blockedID)
	if blockerID == "" {
		return domain.ErrUnauthorized
	}
	if blockedID == "" {
		return fmt.Errorf("%w: blocked user id is required", domain.ErrValidation)
	}
	if blockerID == blockedID {
		return fmt.Errorf("%w: cannot unblock yourself", domain.ErrValidation)
	}

	if err := s.store.RemoveBlock(ctx, blockerID, blockedID); err != nil {
		return err
	}

	s.logger.InfoContext(ctx, "safety.block_removed",
		"actor_id", blockerID,
		"target_user_id", blockedID,
	)
	return nil
}

// IsBlockedBetween reports whether either user has blocked the other (bilateral check).
func (s *Service) IsBlockedBetween(ctx context.Context, userA, userB string) (bool, error) {
	userA = strings.TrimSpace(userA)
	userB = strings.TrimSpace(userB)
	if userA == "" || userB == "" || userA == userB {
		return false, nil
	}
	return s.store.IsBlockedBetween(ctx, userA, userB)
}

// BlockedUserIDsFor returns all user IDs that userID has blocked or that have blocked userID.
func (s *Service) BlockedUserIDsFor(ctx context.Context, userID string) ([]string, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, nil
	}
	return s.store.BlockedUserIDsFor(ctx, userID)
}

// SubmitReport creates a new unverified report with status domain.ReportOpen.
// Unverified reports are never treated as proof of misconduct and do not automatically
// suspend, remove, or modify the reported user, meetup, or message.
func (s *Service) SubmitReport(ctx context.Context, reporterID string, in SubmitReportInput) (domain.Report, error) {
	reporterID = strings.TrimSpace(reporterID)
	if reporterID == "" {
		return domain.Report{}, domain.ErrUnauthorized
	}

	targetType := strings.ToLower(strings.TrimSpace(in.TargetType))
	if !isValidTargetType(targetType) {
		return domain.Report{}, fmt.Errorf("%w: target_type must be one of user, meetup, or message", domain.ErrValidation)
	}

	targetID := strings.TrimSpace(in.TargetID)
	if targetID == "" || len(targetID) > maxTargetIDLen {
		return domain.Report{}, fmt.Errorf("%w: target_id must be between 1 and %d characters", domain.ErrValidation, maxTargetIDLen)
	}
	if targetType == "user" && targetID == reporterID {
		return domain.Report{}, fmt.Errorf("%w: cannot report yourself", domain.ErrValidation)
	}

	reason := strings.TrimSpace(in.Reason)
	if reason == "" || len(reason) > maxReasonLen {
		return domain.Report{}, fmt.Errorf("%w: reason must be between 1 and %d characters", domain.ErrValidation, maxReasonLen)
	}

	details := strings.TrimSpace(in.Details)
	if len(details) > maxDetailsLen {
		return domain.Report{}, fmt.Errorf("%w: details must not exceed %d characters", domain.ErrValidation, maxDetailsLen)
	}

	id, err := newID("rpt")
	if err != nil {
		return domain.Report{}, err
	}

	now := s.now().UTC()
	report := domain.Report{
		ID:         id,
		ReporterID: reporterID,
		TargetType: targetType,
		TargetID:   targetID,
		Reason:     reason,
		Details:    details,
		Status:     domain.ReportOpen,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.store.CreateReport(ctx, report); err != nil {
		return domain.Report{}, err
	}

	// Free-text details are intentionally omitted from audit logs to avoid recording
	// user-pasted private venue coordinates or personal location data.
	s.logger.InfoContext(ctx, "safety.report_submitted",
		"actor_id", reporterID,
		"report_id", report.ID,
		"target_type", report.TargetType,
		"target_id", report.TargetID,
		"status", report.Status,
	)
	return report, nil
}

// ListReports returns reports matching filter. Strictly restricted to moderators.
func (s *Service) ListReports(ctx context.Context, callerID string, callerRole domain.UserRole, filter ReportFilter) ([]domain.Report, error) {
	if err := s.requireModerator(ctx, "safety.report_list_denied", callerID, callerRole, ""); err != nil {
		return nil, err
	}

	filter.Status = domain.ReportStatus(strings.ToLower(strings.TrimSpace(string(filter.Status))))
	if filter.Status != "" && !isValidReportStatus(filter.Status) {
		return nil, fmt.Errorf("%w: invalid report status", domain.ErrValidation)
	}

	filter.TargetType = strings.ToLower(strings.TrimSpace(filter.TargetType))
	if filter.TargetType != "" && !isValidTargetType(filter.TargetType) {
		return nil, fmt.Errorf("%w: invalid target_type filter", domain.ErrValidation)
	}

	filter.TargetID = strings.TrimSpace(filter.TargetID)
	if filter.Limit <= 0 {
		filter.Limit = defaultReportListLimit
	} else if filter.Limit > maxReportListLimit {
		filter.Limit = maxReportListLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	reports, err := s.store.ListReports(ctx, filter)
	if err != nil {
		return nil, err
	}
	if reports == nil {
		reports = []domain.Report{}
	}

	s.logger.InfoContext(ctx, "safety.reports_listed",
		"actor_id", callerID,
		"status_filter", filter.Status,
		"target_type_filter", filter.TargetType,
		"result_count", len(reports),
	)
	return reports, nil
}

// GetReport fetches a single report by ID. Strictly restricted to moderators.
func (s *Service) GetReport(ctx context.Context, callerID string, callerRole domain.UserRole, reportID string) (domain.Report, error) {
	reportID = strings.TrimSpace(reportID)
	if err := s.requireModerator(ctx, "safety.report_view_denied", callerID, callerRole, reportID); err != nil {
		return domain.Report{}, err
	}
	if reportID == "" {
		return domain.Report{}, fmt.Errorf("%w: report id is required", domain.ErrValidation)
	}

	report, err := s.store.GetReport(ctx, reportID)
	if err != nil {
		return domain.Report{}, err
	}

	s.logger.InfoContext(ctx, "safety.report_viewed",
		"actor_id", callerID,
		"report_id", report.ID,
		"status", report.Status,
	)
	return report, nil
}

// ReviewReport updates a report's moderation status, notes, and reviewed_by metadata.
// Strictly restricted to moderators. Does not automatically penalize the reported target.
func (s *Service) ReviewReport(ctx context.Context, callerID string, callerRole domain.UserRole, reportID string, in ReviewReportInput) (domain.Report, error) {
	reportID = strings.TrimSpace(reportID)
	if err := s.requireModerator(ctx, "safety.report_review_denied", callerID, callerRole, reportID); err != nil {
		return domain.Report{}, err
	}
	if reportID == "" {
		return domain.Report{}, fmt.Errorf("%w: report id is required", domain.ErrValidation)
	}

	status := domain.ReportStatus(strings.ToLower(strings.TrimSpace(string(in.Status))))
	if !isValidReportStatus(status) {
		return domain.Report{}, fmt.Errorf("%w: status must be one of open, reviewing, resolved, or dismissed", domain.ErrValidation)
	}

	notes := strings.TrimSpace(in.ModeratorNotes)
	if len(notes) > maxModeratorNotesLen {
		return domain.Report{}, fmt.Errorf("%w: moderator_notes must not exceed %d characters", domain.ErrValidation, maxModeratorNotesLen)
	}

	report, err := s.store.GetReport(ctx, reportID)
	if err != nil {
		return domain.Report{}, err
	}

	previousStatus := report.Status
	report.Status = status
	report.ModeratorNotes = notes
	report.ReviewedBy = strings.TrimSpace(callerID)
	report.UpdatedAt = s.now().UTC()

	if err := s.store.UpdateReport(ctx, report); err != nil {
		return domain.Report{}, err
	}

	// Moderator notes are intentionally omitted from audit logs to prevent recording
	// sensitive investigation details or private venue coordinates.
	s.logger.InfoContext(ctx, "safety.report_reviewed",
		"actor_id", callerID,
		"report_id", report.ID,
		"target_type", report.TargetType,
		"target_id", report.TargetID,
		"previous_status", previousStatus,
		"new_status", report.Status,
	)
	return report, nil
}

func (s *Service) requireModerator(ctx context.Context, event, callerID string, callerRole domain.UserRole, reportID string) error {
	callerID = strings.TrimSpace(callerID)
	if callerID == "" {
		return domain.ErrUnauthorized
	}
	if callerRole != domain.RoleModerator {
		attrs := []any{
			"actor_id", callerID,
			"role", callerRole,
		}
		if reportID != "" {
			attrs = append(attrs, "report_id", reportID)
		}
		s.logger.WarnContext(ctx, event, attrs...)
		return domain.ErrForbidden
	}
	return nil
}

func isValidTargetType(t string) bool {
	switch t {
	case "user", "meetup", "message":
		return true
	default:
		return false
	}
}

func isValidReportStatus(s domain.ReportStatus) bool {
	switch s {
	case domain.ReportOpen, domain.ReportReviewing, domain.ReportResolved, domain.ReportDismissed:
		return true
	default:
		return false
	}
}

func newID(prefix string) (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	return prefix + "_" + hex.EncodeToString(b[:]), nil
}
