package db

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const rollbackTimeout = 5 * time.Second

// MongoStore is a persistent MongoDB / Amazon DocumentDB implementation of all 9 collections
// matching MemoryStore's exact method signatures. All atomic capacity and idempotency guarantees
// work on standalone single-node MongoDB 7 without requiring replica-set multi-document transactions.
type MongoStore struct {
	db            *mongo.Database
	users         *mongo.Collection
	meetups       *mongo.Collection
	joinRequests  *mongo.Collection
	participants  *mongo.Collection
	messages      *mongo.Collection
	blocks        *mongo.Collection
	reports       *mongo.Collection
	confirmations *mongo.Collection
	deviceTokens  *mongo.Collection
}

var (
	_ domain.BlockChecker       = (*MongoStore)(nil)
	_ domain.MembershipChecker  = (*MongoStore)(nil)
	_ domain.UserMessageRemover = (*MongoStore)(nil)
)

// NewMongoStore creates a MongoStore bound to the 9 Unalone collections in database.
func NewMongoStore(database *mongo.Database) *MongoStore {
	return &MongoStore{
		db:            database,
		users:         database.Collection(CollectionUsers),
		meetups:       database.Collection(CollectionMeetups),
		joinRequests:  database.Collection(CollectionJoinRequests),
		participants:  database.Collection(CollectionMeetupParticipants),
		messages:      database.Collection(CollectionMessages),
		blocks:        database.Collection(CollectionBlocks),
		reports:       database.Collection(CollectionReports),
		confirmations: database.Collection(CollectionMeetupConfirmations),
		deviceTokens:  database.Collection(CollectionDeviceTokens),
	}
}

func detachRollbackContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
}

func exactCaseInsensitiveRegex(value string) bson.D {
	return bson.D{
		{Key: "$regex", Value: "^" + regexp.QuoteMeta(value) + "$"},
		{Key: "$options", Value: "i"},
	}
}

func normalizeGeoPoint(p domain.GeoPoint) (domain.GeoPoint, bool) {
	if len(p.Coordinates) != 2 {
		return domain.GeoPoint{}, false
	}
	t := p.Type
	if t == "" {
		t = "Point"
	}
	return domain.GeoPoint{
		Type:        t,
		Coordinates: slices.Clone(p.Coordinates),
	}, true
}

// approxLocationBSON returns a BSON document for ApproxLocation that omits `point`
// when coordinates are unset so MongoDB's 2dsphere index never rejects empty GeoJSON.
func approxLocationBSON(loc domain.ApproxLocation) bson.M {
	doc := bson.M{"area_label": loc.AreaLabel}
	if pt, ok := normalizeGeoPoint(loc.Point); ok {
		doc["point"] = pt
	}
	return doc
}

func exactVenueBSON(v domain.ExactVenue) bson.M {
	doc := bson.M{
		"name":    v.Name,
		"address": v.Address,
	}
	if v.Notes != "" {
		doc["notes"] = v.Notes
	}
	if pt, ok := normalizeGeoPoint(v.Point); ok {
		doc["point"] = pt
	}
	return doc
}

func meetupToBSON(m domain.Meetup) bson.M {
	doc := bson.M{
		"_id":               m.ID,
		"creator_id":        m.CreatorID,
		"title":             m.Title,
		"description":       m.Description,
		"activity_category": m.ActivityCategory,
		"mode":              m.Mode,
		"status":            m.Status,
		"max_capacity":      m.MaxCapacity,
		"participant_count": m.ParticipantCount,
		"public_location":   approxLocationBSON(m.PublicLocation),
		"exact_venue":       exactVenueBSON(m.ExactVenue),
		"last_confirmed_at": m.LastConfirmedAt,
		"created_at":        m.CreatedAt,
		"updated_at":        m.UpdatedAt,
	}
	if len(m.Languages) > 0 {
		doc["languages"] = slices.Clone(m.Languages)
	}
	if m.StartTime != nil {
		doc["start_time"] = *m.StartTime
	}
	if m.ClosedAt != nil {
		doc["closed_at"] = *m.ClosedAt
	}
	return doc
}

// --- Users ---

// CreateUser inserts a new user, enforcing unique normalized email.
func (s *MongoStore) CreateUser(ctx context.Context, u domain.User) (domain.User, error) {
	email := normalizeEmail(u.Email)
	if email == "" {
		return domain.User{}, fmt.Errorf("email is required: %w", domain.ErrValidation)
	}

	now := time.Now().UTC()
	if u.ID == "" {
		u.ID = newID()
	}
	u.Email = email
	u.Languages = slices.Clone(u.Languages)
	if u.Role == "" {
		u.Role = domain.RoleUser
	}
	u.Deleted = false
	if u.CreatedAt.IsZero() {
		u.CreatedAt = now
	}
	u.UpdatedAt = u.CreatedAt

	if _, err := s.users.InsertOne(ctx, u); err != nil {
		if IsDuplicateKeyError(err) {
			return domain.User{}, domain.ErrConflict
		}
		return domain.User{}, fmt.Errorf("insert user: %w", err)
	}
	return cloneUser(u), nil
}

// GetUserByID returns an active (non-deleted) user by ID.
func (s *MongoStore) GetUserByID(ctx context.Context, userID string) (domain.User, error) {
	var u domain.User
	err := s.users.FindOne(ctx, bson.D{
		{Key: "_id", Value: userID},
		{Key: "deleted", Value: bson.D{{Key: "$ne", Value: true}}},
	}).Decode(&u)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.User{}, domain.ErrNotFound
		}
		return domain.User{}, fmt.Errorf("get user by id: %w", err)
	}
	return cloneUser(u), nil
}

// GetUserByEmail returns an active (non-deleted) user by email.
func (s *MongoStore) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	var u domain.User
	err := s.users.FindOne(ctx, bson.D{
		{Key: "email", Value: normalizeEmail(email)},
		{Key: "deleted", Value: bson.D{{Key: "$ne", Value: true}}},
	}).Decode(&u)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.User{}, domain.ErrNotFound
		}
		return domain.User{}, fmt.Errorf("get user by email: %w", err)
	}
	return cloneUser(u), nil
}

// UpdateUser updates mutable profile fields on an existing user.
func (s *MongoStore) UpdateUser(ctx context.Context, userID, displayName, bio string, languages []string) (domain.User, error) {
	now := time.Now().UTC()
	var u domain.User
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	err := s.users.FindOneAndUpdate(
		ctx,
		bson.D{
			{Key: "_id", Value: userID},
			{Key: "deleted", Value: bson.D{{Key: "$ne", Value: true}}},
		},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "display_name", Value: displayName},
			{Key: "bio", Value: bio},
			{Key: "languages", Value: slices.Clone(languages)},
			{Key: "updated_at", Value: now},
		}}},
		opts,
	).Decode(&u)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.User{}, domain.ErrNotFound
		}
		return domain.User{}, fmt.Errorf("update user: %w", err)
	}
	return cloneUser(u), nil
}

// DeleteUserCascade closes all active meetups owned by userID first (expiring pending requests),
// cancels outgoing pending requests, removes memberships (decrementing active meetup counts),
// removes the user's messages, blocks, device tokens, and deletes the user profile.
func (s *MongoStore) DeleteUserCascade(ctx context.Context, userID string) ([]string, error) {
	var existing domain.User
	if err := s.users.FindOne(ctx, bson.D{{Key: "_id", Value: userID}}).Decode(&existing); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("find user for delete cascade: %w", err)
	}

	now := time.Now().UTC()

	// 1. Close active meetups owned by the user first and expire pending join requests.
	cur, err := s.meetups.Find(ctx, bson.D{
		{Key: "creator_id", Value: userID},
		{Key: "status", Value: string(domain.MeetupActive)},
	}, options.Find().SetProjection(bson.D{{Key: "_id", Value: 1}}))
	if err != nil {
		return nil, fmt.Errorf("find active owned meetups: %w", err)
	}
	var ownedMeetups []struct {
		ID string `bson:"_id"`
	}
	if err := cur.All(ctx, &ownedMeetups); err != nil {
		return nil, fmt.Errorf("decode active owned meetups: %w", err)
	}

	var closedMeetupIDs []string
	for _, m := range ownedMeetups {
		if _, _, err := s.closeMeetupInternal(ctx, m.ID, now); err != nil && !errors.Is(err, domain.ErrNotFound) {
			return nil, fmt.Errorf("close owned meetup %s: %w", m.ID, err)
		}
		closedMeetupIDs = append(closedMeetupIDs, m.ID)
	}
	sort.Strings(closedMeetupIDs)

	// 2. Cancel outgoing pending join requests submitted by the user.
	if _, err := s.joinRequests.UpdateMany(
		ctx,
		bson.D{
			{Key: "user_id", Value: userID},
			{Key: "status", Value: string(domain.RequestPending)},
		},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "status", Value: string(domain.RequestCancelled)},
			{Key: "updated_at", Value: now},
		}}},
	); err != nil {
		return nil, fmt.Errorf("cancel outgoing join requests: %w", err)
	}

	// 3. Remove memberships for the deleted user and decrement active meetup counts.
	pCur, err := s.participants.Find(ctx, bson.D{{Key: "user_id", Value: userID}})
	if err != nil {
		return nil, fmt.Errorf("find user memberships: %w", err)
	}
	var memberships []domain.MeetupParticipant
	if err := pCur.All(ctx, &memberships); err != nil {
		return nil, fmt.Errorf("decode user memberships: %w", err)
	}
	for _, p := range memberships {
		delErr := s.participants.FindOneAndDelete(ctx, bson.D{{Key: "_id", Value: p.ID}}).Err()
		if errors.Is(delErr, mongo.ErrNoDocuments) {
			continue
		}
		if delErr != nil {
			return nil, fmt.Errorf("delete membership %s: %w", p.ID, delErr)
		}
		if _, err := s.meetups.UpdateOne(
			ctx,
			bson.D{
				{Key: "_id", Value: p.MeetupID},
				{Key: "status", Value: string(domain.MeetupActive)},
				{Key: "participant_count", Value: bson.D{{Key: "$gt", Value: 0}}},
			},
			bson.D{
				{Key: "$inc", Value: bson.D{{Key: "participant_count", Value: -1}}},
				{Key: "$set", Value: bson.D{{Key: "updated_at", Value: now}}},
			},
		); err != nil {
			return nil, fmt.Errorf("decrement meetup %s count: %w", p.MeetupID, err)
		}
	}

	// 4. Delete all messages authored by the user.
	if err := s.DeleteMessagesByUser(ctx, userID); err != nil {
		return nil, fmt.Errorf("delete user messages: %w", err)
	}

	// 5. Remove blocks involving the user in either direction.
	if _, err := s.blocks.DeleteMany(ctx, bson.D{
		{Key: "$or", Value: bson.A{
			bson.D{{Key: "blocker_id", Value: userID}},
			bson.D{{Key: "blocked_id", Value: userID}},
		}},
	}); err != nil {
		return nil, fmt.Errorf("delete user blocks: %w", err)
	}

	// 6. Remove push notification device tokens for the user.
	if _, err := s.deviceTokens.DeleteMany(ctx, bson.D{{Key: "user_id", Value: userID}}); err != nil {
		return nil, fmt.Errorf("delete user device tokens: %w", err)
	}

	// 7. Remove user profile document.
	if _, err := s.users.DeleteOne(ctx, bson.D{{Key: "_id", Value: userID}}); err != nil {
		return nil, fmt.Errorf("delete user doc: %w", err)
	}

	return closedMeetupIDs, nil
}

// --- Blocks ---

// BlockUser records a directed block from blockerID to blockedID (idempotent).
func (s *MongoStore) BlockUser(ctx context.Context, blockerID, blockedID string) (domain.Block, error) {
	if blockerID == "" || blockedID == "" || blockerID == blockedID {
		return domain.Block{}, fmt.Errorf("invalid block participants: %w", domain.ErrValidation)
	}

	b := domain.Block{
		ID:        newID(),
		BlockerID: blockerID,
		BlockedID: blockedID,
		CreatedAt: time.Now().UTC(),
	}
	if _, err := s.blocks.InsertOne(ctx, b); err != nil {
		if IsDuplicateKeyError(err) {
			var existing domain.Block
			findErr := s.blocks.FindOne(ctx, bson.D{
				{Key: "blocker_id", Value: blockerID},
				{Key: "blocked_id", Value: blockedID},
			}).Decode(&existing)
			if findErr != nil {
				return domain.Block{}, fmt.Errorf("fetch existing block: %w", findErr)
			}
			return existing, nil
		}
		return domain.Block{}, fmt.Errorf("insert block: %w", err)
	}
	return b, nil
}

// UnblockUser removes a block from blockerID to blockedID (idempotent).
func (s *MongoStore) UnblockUser(ctx context.Context, blockerID, blockedID string) error {
	_, err := s.blocks.DeleteOne(ctx, bson.D{
		{Key: "blocker_id", Value: blockerID},
		{Key: "blocked_id", Value: blockedID},
	})
	if err != nil {
		return fmt.Errorf("delete block: %w", err)
	}
	return nil
}

// IsBlockedBetween reports whether a block exists in either direction between userA and userB.
func (s *MongoStore) IsBlockedBetween(ctx context.Context, userA, userB string) (bool, error) {
	if userA == "" || userB == "" || userA == userB {
		return false, nil
	}
	var b domain.Block
	err := s.blocks.FindOne(ctx, bson.D{
		{Key: "$or", Value: bson.A{
			bson.D{{Key: "blocker_id", Value: userA}, {Key: "blocked_id", Value: userB}},
			bson.D{{Key: "blocker_id", Value: userB}, {Key: "blocked_id", Value: userA}},
		}},
	}).Decode(&b)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return false, nil
		}
		return false, fmt.Errorf("check block between users: %w", err)
	}
	return true, nil
}

// BlockedUserIDsFor returns all user IDs bilaterally blocked with userID.
func (s *MongoStore) BlockedUserIDsFor(ctx context.Context, userID string) ([]string, error) {
	cur, err := s.blocks.Find(ctx, bson.D{
		{Key: "$or", Value: bson.A{
			bson.D{{Key: "blocker_id", Value: userID}},
			bson.D{{Key: "blocked_id", Value: userID}},
		}},
	})
	if err != nil {
		return nil, fmt.Errorf("find blocks for user: %w", err)
	}
	var list []domain.Block
	if err := cur.All(ctx, &list); err != nil {
		return nil, fmt.Errorf("decode blocks for user: %w", err)
	}

	seen := make(map[string]struct{}, len(list))
	for _, b := range list {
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

// ListBlocks returns all blocks initiated by blockerID, newest first.
func (s *MongoStore) ListBlocks(ctx context.Context, blockerID string) ([]domain.Block, error) {
	cur, err := s.blocks.Find(
		ctx,
		bson.D{{Key: "blocker_id", Value: blockerID}},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}),
	)
	if err != nil {
		return nil, fmt.Errorf("list blocks: %w", err)
	}
	var out []domain.Block
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("decode blocks: %w", err)
	}
	return out, nil
}

// --- Meetups ---

// CreateMeetup creates an active meetup with ParticipantCount=1 and inserts its creator as participant #1.
func (s *MongoStore) CreateMeetup(ctx context.Context, m domain.Meetup) (domain.Meetup, error) {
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
	m.Status = domain.MeetupActive
	m.ParticipantCount = 1 // Creator invariant: creator always counts as 1.
	m.ClosedAt = nil
	if m.CreatedAt.IsZero() {
		m.CreatedAt = now
	}
	m.UpdatedAt = m.CreatedAt
	m.LastConfirmedAt = m.CreatedAt

	if pt, ok := normalizeGeoPoint(m.PublicLocation.Point); ok {
		m.PublicLocation.Point = pt
	} else {
		m.PublicLocation.Point = domain.GeoPoint{}
	}
	if pt, ok := normalizeGeoPoint(m.ExactVenue.Point); ok {
		m.ExactVenue.Point = pt
	} else {
		m.ExactVenue.Point = domain.GeoPoint{}
	}

	if _, err := s.meetups.InsertOne(ctx, meetupToBSON(m)); err != nil {
		if IsDuplicateKeyError(err) {
			return domain.Meetup{}, domain.ErrConflict
		}
		return domain.Meetup{}, fmt.Errorf("insert meetup: %w", err)
	}

	creator := domain.MeetupParticipant{
		ID:       newID(),
		MeetupID: m.ID,
		UserID:   m.CreatorID,
		Role:     "creator",
		JoinedAt: m.CreatedAt,
	}
	if _, err := s.participants.InsertOne(ctx, creator); err != nil {
		rbCtx, cancel := detachRollbackContext(ctx)
		_, _ = s.meetups.DeleteOne(rbCtx, bson.D{{Key: "_id", Value: m.ID}})
		cancel()
		return domain.Meetup{}, fmt.Errorf("insert creator participant: %w", err)
	}

	return cloneMeetup(m), nil
}

// GetMeetup retrieves a meetup by ID.
func (s *MongoStore) GetMeetup(ctx context.Context, meetupID string) (domain.Meetup, error) {
	var m domain.Meetup
	if err := s.meetups.FindOne(ctx, bson.D{{Key: "_id", Value: meetupID}}).Decode(&m); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.Meetup{}, domain.ErrNotFound
		}
		return domain.Meetup{}, fmt.Errorf("get meetup: %w", err)
	}
	return cloneMeetup(m), nil
}

// ListMeetups returns meetups matching filter, ordered newest first.
// Bilateral blocks with filter.ViewerID are excluded, and geospatial filtering strictly uses
// public_location.point — never exact_venue.
func (s *MongoStore) ListMeetups(ctx context.Context, filter MeetupFilter) ([]domain.Meetup, error) {
	query := bson.D{}
	if filter.Status != "" {
		query = append(query, bson.E{Key: "status", Value: string(filter.Status)})
	}
	if filter.Category != "" {
		query = append(query, bson.E{Key: "activity_category", Value: exactCaseInsensitiveRegex(filter.Category)})
	}
	if filter.Mode != "" {
		query = append(query, bson.E{Key: "mode", Value: string(filter.Mode)})
	}
	if filter.Language != "" {
		query = append(query, bson.E{Key: "languages", Value: exactCaseInsensitiveRegex(filter.Language)})
	}
	if filter.ViewerID != "" {
		blockedIDs, err := s.BlockedUserIDsFor(ctx, filter.ViewerID)
		if err != nil {
			return nil, err
		}
		if len(blockedIDs) > 0 {
			query = append(query, bson.E{Key: "creator_id", Value: bson.D{{Key: "$nin", Value: blockedIDs}}})
		}
	}

	useGeo := filter.HasGeo && filter.MaxDistanceMeters > 0
	findOpts := options.Find()
	if useGeo {
		// Strictly query public_location.point via the 2dsphere index — never exact_venue.
		query = append(query, bson.E{
			Key: "public_location.point",
			Value: bson.D{
				{Key: "$nearSphere", Value: bson.D{
					{Key: "$geometry", Value: bson.D{
						{Key: "type", Value: "Point"},
						{Key: "coordinates", Value: bson.A{filter.Lng, filter.Lat}},
					}},
					{Key: "$maxDistance", Value: filter.MaxDistanceMeters},
				}},
			},
		})
	} else {
		findOpts.SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}})
		if filter.Limit > 0 {
			findOpts.SetLimit(int64(filter.Limit))
		}
	}

	cur, err := s.meetups.Find(ctx, query, findOpts)
	if err != nil {
		return nil, fmt.Errorf("list meetups: %w", err)
	}
	var fetched []domain.Meetup
	if err := cur.All(ctx, &fetched); err != nil {
		return nil, fmt.Errorf("decode meetups: %w", err)
	}

	if !useGeo {
		for i := range fetched {
			fetched[i] = cloneMeetup(fetched[i])
		}
		return fetched, nil
	}

	// Post-filter with haversineMeters for exact distance matching and sort newest first.
	out := make([]domain.Meetup, 0, len(fetched))
	for _, m := range fetched {
		if len(m.PublicLocation.Point.Coordinates) != 2 {
			continue
		}
		dist := haversineMeters(
			filter.Lat, filter.Lng,
			m.PublicLocation.Point.Coordinates[1], m.PublicLocation.Point.Coordinates[0],
		)
		if dist > filter.MaxDistanceMeters {
			continue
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
func (s *MongoStore) UpdateMeetup(ctx context.Context, meetupID, actorID string, upd MeetupUpdate) (domain.Meetup, error) {
	m, err := s.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.Meetup{}, err
	}
	if m.CreatorID != actorID {
		return domain.Meetup{}, domain.ErrForbidden
	}
	if m.Status != domain.MeetupActive {
		return domain.Meetup{}, domain.ErrMeetupClosed
	}

	setDoc := bson.D{{Key: "updated_at", Value: time.Now().UTC()}}
	unsetDoc := bson.D{}

	if upd.MaxCapacity != nil {
		if *upd.MaxCapacity < 1 || *upd.MaxCapacity < m.ParticipantCount {
			return domain.Meetup{}, fmt.Errorf("max_capacity cannot be below current participant_count: %w", domain.ErrValidation)
		}
		setDoc = append(setDoc, bson.E{Key: "max_capacity", Value: *upd.MaxCapacity})
	}
	if upd.Mode != nil {
		if *upd.Mode != domain.ModeOpen && *upd.Mode != domain.ModeApproval {
			return domain.Meetup{}, fmt.Errorf("invalid meetup mode %q: %w", *upd.Mode, domain.ErrValidation)
		}
		setDoc = append(setDoc, bson.E{Key: "mode", Value: string(*upd.Mode)})
	}
	if upd.Title != nil {
		setDoc = append(setDoc, bson.E{Key: "title", Value: *upd.Title})
	}
	if upd.Description != nil {
		setDoc = append(setDoc, bson.E{Key: "description", Value: *upd.Description})
	}
	if upd.ActivityCategory != nil {
		setDoc = append(setDoc, bson.E{Key: "activity_category", Value: *upd.ActivityCategory})
	}
	if upd.Languages != nil {
		setDoc = append(setDoc, bson.E{Key: "languages", Value: slices.Clone(*upd.Languages)})
	}
	if upd.StartTime != nil {
		setDoc = append(setDoc, bson.E{Key: "start_time", Value: *upd.StartTime})
	}
	if upd.PublicLocation != nil {
		setDoc = append(setDoc, bson.E{Key: "public_location.area_label", Value: upd.PublicLocation.AreaLabel})
		if pt, ok := normalizeGeoPoint(upd.PublicLocation.Point); ok {
			setDoc = append(setDoc, bson.E{Key: "public_location.point", Value: pt})
		} else {
			unsetDoc = append(unsetDoc, bson.E{Key: "public_location.point", Value: ""})
		}
	}
	if upd.ExactVenue != nil {
		setDoc = append(setDoc,
			bson.E{Key: "exact_venue.name", Value: upd.ExactVenue.Name},
			bson.E{Key: "exact_venue.address", Value: upd.ExactVenue.Address},
			bson.E{Key: "exact_venue.notes", Value: upd.ExactVenue.Notes},
		)
		if pt, ok := normalizeGeoPoint(upd.ExactVenue.Point); ok {
			setDoc = append(setDoc, bson.E{Key: "exact_venue.point", Value: pt})
		} else {
			unsetDoc = append(unsetDoc, bson.E{Key: "exact_venue.point", Value: ""})
		}
	}

	update := bson.D{{Key: "$set", Value: setDoc}}
	if len(unsetDoc) > 0 {
		update = append(update, bson.E{Key: "$unset", Value: unsetDoc})
	}

	var updated domain.Meetup
	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	filter := bson.D{
		{Key: "_id", Value: meetupID},
		{Key: "creator_id", Value: actorID},
		{Key: "status", Value: string(domain.MeetupActive)},
	}
	if upd.MaxCapacity != nil {
		filter = append(filter, bson.E{Key: "participant_count", Value: bson.D{{Key: "$lte", Value: *upd.MaxCapacity}}})
	}
	if err := s.meetups.FindOneAndUpdate(ctx, filter, update, opts).Decode(&updated); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			cur, getErr := s.GetMeetup(ctx, meetupID)
			if getErr != nil {
				return domain.Meetup{}, getErr
			}
			if cur.Status != domain.MeetupActive {
				return domain.Meetup{}, domain.ErrMeetupClosed
			}
			if upd.MaxCapacity != nil && *upd.MaxCapacity < cur.ParticipantCount {
				return domain.Meetup{}, fmt.Errorf("max_capacity cannot be below current participant_count: %w", domain.ErrValidation)
			}
			return domain.Meetup{}, domain.ErrConflict
		}
		return domain.Meetup{}, fmt.Errorf("update meetup: %w", err)
	}
	return cloneMeetup(updated), nil
}

// CloseMeetup closes a meetup owned by actorID and expires all pending join requests (idempotent).
func (s *MongoStore) CloseMeetup(ctx context.Context, meetupID, actorID string) (domain.Meetup, []string, error) {
	m, err := s.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.Meetup{}, nil, err
	}
	if m.CreatorID != actorID {
		return domain.Meetup{}, nil, domain.ErrForbidden
	}
	if m.Status == domain.MeetupClosed {
		return m, nil, nil
	}
	return s.closeMeetupInternal(ctx, meetupID, time.Now().UTC())
}

// ForceCloseMeetup closes a meetup for moderation/system workflows without requiring creator ownership (idempotent).
func (s *MongoStore) ForceCloseMeetup(ctx context.Context, meetupID string) (domain.Meetup, []string, error) {
	m, err := s.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.Meetup{}, nil, err
	}
	if m.Status == domain.MeetupClosed {
		return m, nil, nil
	}
	return s.closeMeetupInternal(ctx, meetupID, time.Now().UTC())
}

func (s *MongoStore) closeMeetupInternal(ctx context.Context, meetupID string, now time.Time) (domain.Meetup, []string, error) {
	var closed domain.Meetup
	err := s.meetups.FindOneAndUpdate(
		ctx,
		bson.D{
			{Key: "_id", Value: meetupID},
			{Key: "status", Value: string(domain.MeetupActive)},
		},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "status", Value: string(domain.MeetupClosed)},
			{Key: "closed_at", Value: now},
			{Key: "updated_at", Value: now},
		}}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&closed)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			cur, getErr := s.GetMeetup(ctx, meetupID)
			if getErr != nil {
				return domain.Meetup{}, nil, getErr
			}
			// Already closed concurrently; still sweep any stray pending requests cleanly.
			expiredIDs, _ := s.expirePendingRequests(ctx, meetupID, now)
			return cur, expiredIDs, nil
		}
		return domain.Meetup{}, nil, fmt.Errorf("close meetup: %w", err)
	}

	expiredIDs, err := s.expirePendingRequests(ctx, meetupID, now)
	if err != nil {
		return domain.Meetup{}, nil, err
	}
	return cloneMeetup(closed), expiredIDs, nil
}

func (s *MongoStore) expirePendingRequests(ctx context.Context, meetupID string, now time.Time) ([]string, error) {
	cur, err := s.joinRequests.Find(
		ctx,
		bson.D{
			{Key: "meetup_id", Value: meetupID},
			{Key: "status", Value: string(domain.RequestPending)},
		},
		options.Find().SetProjection(bson.D{{Key: "_id", Value: 1}}),
	)
	if err != nil {
		return nil, fmt.Errorf("find pending requests to expire: %w", err)
	}
	var docs []struct {
		ID string `bson:"_id"`
	}
	if err := cur.All(ctx, &docs); err != nil {
		return nil, fmt.Errorf("decode pending requests to expire: %w", err)
	}

	expiredIDs := make([]string, 0, len(docs))
	for _, d := range docs {
		expiredIDs = append(expiredIDs, d.ID)
	}
	sort.Strings(expiredIDs)

	if _, err := s.joinRequests.UpdateMany(
		ctx,
		bson.D{
			{Key: "meetup_id", Value: meetupID},
			{Key: "status", Value: string(domain.RequestPending)},
		},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "status", Value: string(domain.RequestExpired)},
			{Key: "updated_at", Value: now},
		}}},
	); err != nil {
		return nil, fmt.Errorf("expire pending requests: %w", err)
	}
	return expiredIDs, nil
}

// ConfirmMeetup records a creator reconfirmation timestamp for a long-running active meetup.
func (s *MongoStore) ConfirmMeetup(ctx context.Context, meetupID, creatorID string) (domain.Meetup, domain.MeetupConfirmation, error) {
	m, err := s.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.Meetup{}, domain.MeetupConfirmation{}, err
	}
	if m.CreatorID != creatorID {
		return domain.Meetup{}, domain.MeetupConfirmation{}, domain.ErrForbidden
	}
	if m.Status != domain.MeetupActive {
		return domain.Meetup{}, domain.MeetupConfirmation{}, domain.ErrMeetupClosed
	}

	now := time.Now().UTC()
	var updated domain.Meetup
	err = s.meetups.FindOneAndUpdate(
		ctx,
		bson.D{
			{Key: "_id", Value: meetupID},
			{Key: "creator_id", Value: creatorID},
			{Key: "status", Value: string(domain.MeetupActive)},
		},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "last_confirmed_at", Value: now},
			{Key: "updated_at", Value: now},
		}}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			cur, getErr := s.GetMeetup(ctx, meetupID)
			if getErr != nil {
				return domain.Meetup{}, domain.MeetupConfirmation{}, getErr
			}
			if cur.CreatorID != creatorID {
				return domain.Meetup{}, domain.MeetupConfirmation{}, domain.ErrForbidden
			}
			return domain.Meetup{}, domain.MeetupConfirmation{}, domain.ErrMeetupClosed
		}
		return domain.Meetup{}, domain.MeetupConfirmation{}, fmt.Errorf("confirm meetup: %w", err)
	}

	conf := domain.MeetupConfirmation{
		ID:          newID(),
		MeetupID:    meetupID,
		CreatorID:   creatorID,
		ConfirmedAt: now,
	}
	if _, err := s.confirmations.InsertOne(ctx, conf); err != nil {
		return domain.Meetup{}, domain.MeetupConfirmation{}, fmt.Errorf("insert meetup confirmation: %w", err)
	}
	return cloneMeetup(updated), conf, nil
}

// ListConfirmations returns confirmations for a meetup ordered newest first.
func (s *MongoStore) ListConfirmations(ctx context.Context, meetupID string) ([]domain.MeetupConfirmation, error) {
	cur, err := s.confirmations.Find(
		ctx,
		bson.D{{Key: "meetup_id", Value: meetupID}},
		options.Find().SetSort(bson.D{{Key: "confirmed_at", Value: -1}}),
	)
	if err != nil {
		return nil, fmt.Errorf("list confirmations: %w", err)
	}
	var out []domain.MeetupConfirmation
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("decode confirmations: %w", err)
	}
	return out, nil
}

// --- Participants & Atomic Capacity ---

// JoinMeetupAtomic atomically joins an active open-mode meetup if capacity permits.
// Inserts the unique meetup_participants row first, then performs a conditional FindOneAndUpdate
// with AtomicCapacityReserveFilter(meetupID) and $inc participant_count: 1. If the reserve fails,
// the participant row is rolled back and ErrMeetupFull or ErrMeetupClosed is returned accurately.
func (s *MongoStore) JoinMeetupAtomic(ctx context.Context, meetupID, userID string) (domain.Meetup, domain.MeetupParticipant, error) {
	m, err := s.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.Meetup{}, domain.MeetupParticipant{}, err
	}
	if m.Status != domain.MeetupActive {
		return domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrMeetupClosed
	}
	if m.Mode != domain.ModeOpen {
		return domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrForbidden
	}
	blocked, err := s.IsBlockedBetween(ctx, m.CreatorID, userID)
	if err != nil {
		return domain.Meetup{}, domain.MeetupParticipant{}, err
	}
	if blocked {
		return domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrBlocked
	}

	now := time.Now().UTC()
	p := domain.MeetupParticipant{
		ID:       newID(),
		MeetupID: meetupID,
		UserID:   userID,
		Role:     "member",
		JoinedAt: now,
	}
	if _, err := s.participants.InsertOne(ctx, p); err != nil {
		if IsDuplicateKeyError(err) {
			var existing domain.MeetupParticipant
			_ = s.participants.FindOne(ctx, bson.D{
				{Key: "meetup_id", Value: meetupID},
				{Key: "user_id", Value: userID},
			}).Decode(&existing)
			cur, _ := s.GetMeetup(ctx, meetupID)
			return cur, existing, domain.ErrAlreadyMember
		}
		return domain.Meetup{}, domain.MeetupParticipant{}, fmt.Errorf("insert participant: %w", err)
	}

	var updated domain.Meetup
	err = s.meetups.FindOneAndUpdate(
		ctx,
		AtomicCapacityReserveFilter(meetupID),
		bson.D{
			{Key: "$inc", Value: bson.D{{Key: "participant_count", Value: 1}}},
			{Key: "$set", Value: bson.D{{Key: "updated_at", Value: now}}},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		rbCtx, cancel := detachRollbackContext(ctx)
		_, _ = s.participants.DeleteOne(rbCtx, bson.D{{Key: "_id", Value: p.ID}})
		cancel()

		if errors.Is(err, mongo.ErrNoDocuments) {
			cur, getErr := s.GetMeetup(ctx, meetupID)
			if getErr != nil {
				return domain.Meetup{}, domain.MeetupParticipant{}, getErr
			}
			if cur.Status != domain.MeetupActive {
				return cur, domain.MeetupParticipant{}, domain.ErrMeetupClosed
			}
			return cur, domain.MeetupParticipant{}, domain.ErrMeetupFull
		}
		return domain.Meetup{}, domain.MeetupParticipant{}, fmt.Errorf("reserve meetup capacity: %w", err)
	}

	return cloneMeetup(updated), p, nil
}

// LeaveMeetup removes a participant from a meetup. Creators must close an active meetup before leaving.
func (s *MongoStore) LeaveMeetup(ctx context.Context, meetupID, userID string) (domain.Meetup, error) {
	m, err := s.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.Meetup{}, err
	}
	if m.CreatorID == userID && m.Status == domain.MeetupActive {
		return domain.Meetup{}, domain.ErrCreatorMustClose
	}

	res, err := s.participants.DeleteOne(ctx, bson.D{
		{Key: "meetup_id", Value: meetupID},
		{Key: "user_id", Value: userID},
	})
	if err != nil {
		return domain.Meetup{}, fmt.Errorf("delete participant: %w", err)
	}
	if res.DeletedCount == 0 {
		return domain.Meetup{}, domain.ErrNotFound
	}

	if m.Status == domain.MeetupActive {
		var updated domain.Meetup
		err := s.meetups.FindOneAndUpdate(
			ctx,
			bson.D{
				{Key: "_id", Value: meetupID},
				{Key: "status", Value: string(domain.MeetupActive)},
				{Key: "participant_count", Value: bson.D{{Key: "$gt", Value: 0}}},
			},
			bson.D{
				{Key: "$inc", Value: bson.D{{Key: "participant_count", Value: -1}}},
				{Key: "$set", Value: bson.D{{Key: "updated_at", Value: time.Now().UTC()}}},
			},
			options.FindOneAndUpdate().SetReturnDocument(options.After),
		).Decode(&updated)
		if err == nil {
			return cloneMeetup(updated), nil
		}
		if !errors.Is(err, mongo.ErrNoDocuments) {
			return domain.Meetup{}, fmt.Errorf("decrement meetup participant_count: %w", err)
		}
		cur, getErr := s.GetMeetup(ctx, meetupID)
		if getErr != nil {
			return domain.Meetup{}, getErr
		}
		return cur, nil
	}
	return m, nil
}

// IsMember reports whether userID is currently a participant in meetupID.
func (s *MongoStore) IsMember(ctx context.Context, meetupID, userID string) (bool, error) {
	var p domain.MeetupParticipant
	err := s.participants.FindOne(ctx, bson.D{
		{Key: "meetup_id", Value: meetupID},
		{Key: "user_id", Value: userID},
	}, options.FindOne().SetProjection(bson.D{{Key: "_id", Value: 1}})).Decode(&p)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return false, nil
		}
		return false, fmt.Errorf("check membership: %w", err)
	}
	return true, nil
}

// ListParticipants returns all current participants of a meetup ordered by JoinedAt ascending.
func (s *MongoStore) ListParticipants(ctx context.Context, meetupID string) ([]domain.MeetupParticipant, error) {
	cur, err := s.participants.Find(
		ctx,
		bson.D{{Key: "meetup_id", Value: meetupID}},
		options.Find().SetSort(bson.D{{Key: "joined_at", Value: 1}, {Key: "_id", Value: 1}}),
	)
	if err != nil {
		return nil, fmt.Errorf("list participants: %w", err)
	}
	var out []domain.MeetupParticipant
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("decode participants: %w", err)
	}
	return out, nil
}

// ListMeetupsForUser returns all meetups where userID is currently a participant, newest first.
func (s *MongoStore) ListMeetupsForUser(ctx context.Context, userID string) ([]domain.Meetup, error) {
	pCur, err := s.participants.Find(
		ctx,
		bson.D{{Key: "user_id", Value: userID}},
		options.Find().SetProjection(bson.D{{Key: "meetup_id", Value: 1}}),
	)
	if err != nil {
		return nil, fmt.Errorf("find memberships for user: %w", err)
	}
	var refs []struct {
		MeetupID string `bson:"meetup_id"`
	}
	if err := pCur.All(ctx, &refs); err != nil {
		return nil, fmt.Errorf("decode memberships for user: %w", err)
	}
	if len(refs) == 0 {
		return nil, nil
	}

	ids := make([]string, 0, len(refs))
	for _, r := range refs {
		ids = append(ids, r.MeetupID)
	}

	cur, err := s.meetups.Find(
		ctx,
		bson.D{{Key: "_id", Value: bson.D{{Key: "$in", Value: ids}}}},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}),
	)
	if err != nil {
		return nil, fmt.Errorf("list meetups for user: %w", err)
	}
	var out []domain.Meetup
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("decode meetups for user: %w", err)
	}
	for i := range out {
		out[i] = cloneMeetup(out[i])
	}
	return out, nil
}

// --- Join Requests ---

// CreateJoinRequest creates a pending approval-mode join request.
// Enforces at most one pending request per (meetup_id, user_id), returning the existing request
// alongside domain.ErrDuplicateRequest on duplicate attempts.
func (s *MongoStore) CreateJoinRequest(ctx context.Context, meetupID, userID, message string) (domain.JoinRequest, error) {
	m, err := s.GetMeetup(ctx, meetupID)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	if m.Status != domain.MeetupActive {
		return domain.JoinRequest{}, domain.ErrMeetupClosed
	}
	if m.Mode != domain.ModeApproval {
		return domain.JoinRequest{}, fmt.Errorf("meetup does not require approval: %w", domain.ErrValidation)
	}
	blocked, err := s.IsBlockedBetween(ctx, m.CreatorID, userID)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	if blocked {
		return domain.JoinRequest{}, domain.ErrBlocked
	}
	isMember, err := s.IsMember(ctx, meetupID, userID)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	if isMember {
		return domain.JoinRequest{}, domain.ErrAlreadyMember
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
	if _, err := s.joinRequests.InsertOne(ctx, req); err != nil {
		if IsDuplicateKeyError(err) {
			var existing domain.JoinRequest
			findErr := s.joinRequests.FindOne(ctx, bson.D{
				{Key: "meetup_id", Value: meetupID},
				{Key: "user_id", Value: userID},
				{Key: "status", Value: string(domain.RequestPending)},
			}).Decode(&existing)
			if findErr != nil {
				return domain.JoinRequest{}, fmt.Errorf("fetch duplicate pending request: %w", findErr)
			}
			return existing, domain.ErrDuplicateRequest
		}
		return domain.JoinRequest{}, fmt.Errorf("insert join request: %w", err)
	}
	return req, nil
}

// GetJoinRequest returns a join request by ID.
func (s *MongoStore) GetJoinRequest(ctx context.Context, requestID string) (domain.JoinRequest, error) {
	var req domain.JoinRequest
	if err := s.joinRequests.FindOne(ctx, bson.D{{Key: "_id", Value: requestID}}).Decode(&req); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.JoinRequest{}, domain.ErrNotFound
		}
		return domain.JoinRequest{}, fmt.Errorf("get join request: %w", err)
	}
	return req, nil
}

// ListJoinRequestsForMeetup lists join requests for a meetup (optionally filtered by status), oldest first.
func (s *MongoStore) ListJoinRequestsForMeetup(ctx context.Context, meetupID string, status domain.RequestStatus) ([]domain.JoinRequest, error) {
	filter := bson.D{{Key: "meetup_id", Value: meetupID}}
	if status != "" {
		filter = append(filter, bson.E{Key: "status", Value: string(status)})
	}
	cur, err := s.joinRequests.Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}, {Key: "_id", Value: 1}}),
	)
	if err != nil {
		return nil, fmt.Errorf("list join requests for meetup: %w", err)
	}
	var out []domain.JoinRequest
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("decode join requests for meetup: %w", err)
	}
	return out, nil
}

// ListJoinRequestsForUser lists join requests submitted by userID, newest first.
func (s *MongoStore) ListJoinRequestsForUser(ctx context.Context, userID string) ([]domain.JoinRequest, error) {
	cur, err := s.joinRequests.Find(
		ctx,
		bson.D{{Key: "user_id", Value: userID}},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}),
	)
	if err != nil {
		return nil, fmt.Errorf("list join requests for user: %w", err)
	}
	var out []domain.JoinRequest
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("decode join requests for user: %w", err)
	}
	return out, nil
}

// AcceptJoinRequest verifies creator ownership and pending status, atomically transitions the
// request from pending -> accepted, inserts the participant row, and atomically reserves capacity
// via AtomicCapacityReserveFilter. If the meetup is full or closed, both writes roll back cleanly.
// Re-accepting an already-accepted request is idempotent.
func (s *MongoStore) AcceptJoinRequest(ctx context.Context, requestID, actorID string) (domain.JoinRequest, domain.Meetup, domain.MeetupParticipant, error) {
	req, err := s.GetJoinRequest(ctx, requestID)
	if err != nil {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, err
	}
	m, err := s.GetMeetup(ctx, req.MeetupID)
	if err != nil {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, err
	}
	if m.CreatorID != actorID {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrForbidden
	}

	if req.Status == domain.RequestAccepted {
		var existing domain.MeetupParticipant
		_ = s.participants.FindOne(ctx, bson.D{
			{Key: "meetup_id", Value: req.MeetupID},
			{Key: "user_id", Value: req.UserID},
		}).Decode(&existing)
		return req, m, existing, nil
	}
	if req.Status != domain.RequestPending {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrConflict
	}
	if m.Status != domain.MeetupActive {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrMeetupClosed
	}
	blocked, err := s.IsBlockedBetween(ctx, m.CreatorID, req.UserID)
	if err != nil {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, err
	}
	if blocked {
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrBlocked
	}

	now := time.Now().UTC()
	var accepted domain.JoinRequest
	err = s.joinRequests.FindOneAndUpdate(
		ctx,
		bson.D{
			{Key: "_id", Value: requestID},
			{Key: "status", Value: string(domain.RequestPending)},
		},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "status", Value: string(domain.RequestAccepted)},
			{Key: "updated_at", Value: now},
		}}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&accepted)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			curReq, getErr := s.GetJoinRequest(ctx, requestID)
			if getErr != nil {
				return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, getErr
			}
			if curReq.Status == domain.RequestAccepted {
				var existing domain.MeetupParticipant
				_ = s.participants.FindOne(ctx, bson.D{
					{Key: "meetup_id", Value: curReq.MeetupID},
					{Key: "user_id", Value: curReq.UserID},
				}).Decode(&existing)
				curMeetup, _ := s.GetMeetup(ctx, curReq.MeetupID)
				return curReq, curMeetup, existing, nil
			}
			return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, domain.ErrConflict
		}
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, fmt.Errorf("accept join request status: %w", err)
	}

	p := domain.MeetupParticipant{
		ID:       newID(),
		MeetupID: req.MeetupID,
		UserID:   req.UserID,
		Role:     "member",
		JoinedAt: now,
	}
	if _, err := s.participants.InsertOne(ctx, p); err != nil {
		if IsDuplicateKeyError(err) {
			var existing domain.MeetupParticipant
			_ = s.participants.FindOne(ctx, bson.D{
				{Key: "meetup_id", Value: req.MeetupID},
				{Key: "user_id", Value: req.UserID},
			}).Decode(&existing)
			curMeetup, _ := s.GetMeetup(ctx, req.MeetupID)
			return accepted, curMeetup, existing, nil
		}
		s.rollbackAcceptedRequest(ctx, requestID, now)
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, fmt.Errorf("insert accepted participant: %w", err)
	}

	var updated domain.Meetup
	err = s.meetups.FindOneAndUpdate(
		ctx,
		AtomicCapacityReserveFilter(m.ID),
		bson.D{
			{Key: "$inc", Value: bson.D{{Key: "participant_count", Value: 1}}},
			{Key: "$set", Value: bson.D{{Key: "updated_at", Value: now}}},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		rbCtx, cancel := detachRollbackContext(ctx)
		_, _ = s.participants.DeleteOne(rbCtx, bson.D{{Key: "_id", Value: p.ID}})
		cancel()
		s.rollbackAcceptedRequest(ctx, requestID, now)

		if errors.Is(err, mongo.ErrNoDocuments) {
			curMeetup, getErr := s.GetMeetup(ctx, m.ID)
			if getErr != nil {
				return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, getErr
			}
			if curMeetup.Status != domain.MeetupActive {
				return req, curMeetup, domain.MeetupParticipant{}, domain.ErrMeetupClosed
			}
			return req, curMeetup, domain.MeetupParticipant{}, domain.ErrMeetupFull
		}
		return domain.JoinRequest{}, domain.Meetup{}, domain.MeetupParticipant{}, fmt.Errorf("reserve meetup capacity for request: %w", err)
	}

	return accepted, cloneMeetup(updated), p, nil
}

func (s *MongoStore) rollbackAcceptedRequest(ctx context.Context, requestID string, now time.Time) {
	rbCtx, cancel := detachRollbackContext(ctx)
	defer cancel()
	_, _ = s.joinRequests.UpdateOne(
		rbCtx,
		bson.D{
			{Key: "_id", Value: requestID},
			{Key: "status", Value: string(domain.RequestAccepted)},
		},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "status", Value: string(domain.RequestPending)},
			{Key: "updated_at", Value: now},
		}}},
	)
}

// RejectJoinRequest marks a pending request as rejected (idempotent if already rejected).
func (s *MongoStore) RejectJoinRequest(ctx context.Context, requestID, actorID string) (domain.JoinRequest, error) {
	req, err := s.GetJoinRequest(ctx, requestID)
	if err != nil {
		return domain.JoinRequest{}, err
	}
	m, err := s.GetMeetup(ctx, req.MeetupID)
	if err != nil {
		return domain.JoinRequest{}, err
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

	var updated domain.JoinRequest
	err = s.joinRequests.FindOneAndUpdate(
		ctx,
		bson.D{
			{Key: "_id", Value: requestID},
			{Key: "status", Value: string(domain.RequestPending)},
		},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "status", Value: string(domain.RequestRejected)},
			{Key: "updated_at", Value: time.Now().UTC()},
		}}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			cur, getErr := s.GetJoinRequest(ctx, requestID)
			if getErr != nil {
				return domain.JoinRequest{}, getErr
			}
			if cur.Status == domain.RequestRejected {
				return cur, nil
			}
			return domain.JoinRequest{}, domain.ErrConflict
		}
		return domain.JoinRequest{}, fmt.Errorf("reject join request: %w", err)
	}
	return updated, nil
}

// CancelJoinRequest lets the requesting user cancel a pending request (idempotent if already cancelled).
func (s *MongoStore) CancelJoinRequest(ctx context.Context, requestID, actorID string) (domain.JoinRequest, error) {
	req, err := s.GetJoinRequest(ctx, requestID)
	if err != nil {
		return domain.JoinRequest{}, err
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

	var updated domain.JoinRequest
	err = s.joinRequests.FindOneAndUpdate(
		ctx,
		bson.D{
			{Key: "_id", Value: requestID},
			{Key: "status", Value: string(domain.RequestPending)},
		},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "status", Value: string(domain.RequestCancelled)},
			{Key: "updated_at", Value: time.Now().UTC()},
		}}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			cur, getErr := s.GetJoinRequest(ctx, requestID)
			if getErr != nil {
				return domain.JoinRequest{}, getErr
			}
			if cur.Status == domain.RequestCancelled {
				return cur, nil
			}
			return domain.JoinRequest{}, domain.ErrConflict
		}
		return domain.JoinRequest{}, fmt.Errorf("cancel join request: %w", err)
	}
	return updated, nil
}

// --- Messages ---

// CreateMessage persists a chat message or sticker for an authorized meetup participant.
func (s *MongoStore) CreateMessage(ctx context.Context, msg domain.Message) (domain.Message, error) {
	if msg.MeetupID == "" || msg.SenderID == "" {
		return domain.Message{}, fmt.Errorf("meetup_id and sender_id are required: %w", domain.ErrValidation)
	}
	if _, err := s.GetMeetup(ctx, msg.MeetupID); err != nil {
		return domain.Message{}, err
	}
	isMember, err := s.IsMember(ctx, msg.MeetupID, msg.SenderID)
	if err != nil {
		return domain.Message{}, err
	}
	if !isMember {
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

	if _, err := s.messages.InsertOne(ctx, msg); err != nil {
		if IsDuplicateKeyError(err) {
			return domain.Message{}, domain.ErrConflict
		}
		return domain.Message{}, fmt.Errorf("insert message: %w", err)
	}
	return msg, nil
}

// ListMessages returns persistent chat history for meetupID in chronological order.
// When viewerID is provided, messages from bilaterally blocked users are filtered out.
func (s *MongoStore) ListMessages(ctx context.Context, meetupID, viewerID string, limit int) ([]domain.Message, error) {
	if _, err := s.GetMeetup(ctx, meetupID); err != nil {
		return nil, err
	}

	filter := bson.D{{Key: "meetup_id", Value: meetupID}}
	if viewerID != "" {
		blockedIDs, err := s.BlockedUserIDsFor(ctx, viewerID)
		if err != nil {
			return nil, err
		}
		if len(blockedIDs) > 0 {
			filter = append(filter, bson.E{Key: "sender_id", Value: bson.D{{Key: "$nin", Value: blockedIDs}}})
		}
	}

	findOpts := options.Find()
	if limit > 0 {
		// Fetch the newest `limit` messages, then reverse into chronological ascending order.
		findOpts.SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}})
		findOpts.SetLimit(int64(limit))
	} else {
		findOpts.SetSort(bson.D{{Key: "created_at", Value: 1}, {Key: "_id", Value: 1}})
	}

	cur, err := s.messages.Find(ctx, filter, findOpts)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	var out []domain.Message
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("decode messages: %w", err)
	}
	if limit > 0 {
		slices.Reverse(out)
	}
	return out, nil
}

// DeleteMessagesByUser removes all messages sent by userID across all meetups.
func (s *MongoStore) DeleteMessagesByUser(ctx context.Context, userID string) error {
	if _, err := s.messages.DeleteMany(ctx, bson.D{{Key: "sender_id", Value: userID}}); err != nil {
		return fmt.Errorf("delete messages by user: %w", err)
	}
	return nil
}

// --- Reports & Moderation ---

// CreateReport stores a safety report in the moderator queue with status "open".
func (s *MongoStore) CreateReport(ctx context.Context, r domain.Report) (domain.Report, error) {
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

	if _, err := s.reports.InsertOne(ctx, r); err != nil {
		if IsDuplicateKeyError(err) {
			return domain.Report{}, domain.ErrConflict
		}
		return domain.Report{}, fmt.Errorf("insert report: %w", err)
	}
	return r, nil
}

// GetReport retrieves a safety report by ID.
func (s *MongoStore) GetReport(ctx context.Context, reportID string) (domain.Report, error) {
	var r domain.Report
	if err := s.reports.FindOne(ctx, bson.D{{Key: "_id", Value: reportID}}).Decode(&r); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.Report{}, domain.ErrNotFound
		}
		return domain.Report{}, fmt.Errorf("get report: %w", err)
	}
	return r, nil
}

// ListReports returns safety reports (optionally filtered by status), newest first.
func (s *MongoStore) ListReports(ctx context.Context, status domain.ReportStatus) ([]domain.Report, error) {
	filter := bson.D{}
	if status != "" {
		filter = append(filter, bson.E{Key: "status", Value: string(status)})
	}
	cur, err := s.reports.Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}),
	)
	if err != nil {
		return nil, fmt.Errorf("list reports: %w", err)
	}
	var out []domain.Report
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("decode reports: %w", err)
	}
	return out, nil
}

// UpdateReportStatus updates a report's moderation status, reviewer, and notes.
func (s *MongoStore) UpdateReportStatus(ctx context.Context, reportID string, status domain.ReportStatus, moderatorID, notes string) (domain.Report, error) {
	switch status {
	case domain.ReportOpen, domain.ReportReviewing, domain.ReportResolved, domain.ReportDismissed:
	default:
		return domain.Report{}, fmt.Errorf("invalid report status %q: %w", status, domain.ErrValidation)
	}

	var updated domain.Report
	err := s.reports.FindOneAndUpdate(
		ctx,
		bson.D{{Key: "_id", Value: reportID}},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "status", Value: string(status)},
			{Key: "reviewed_by", Value: moderatorID},
			{Key: "moderator_notes", Value: notes},
			{Key: "updated_at", Value: time.Now().UTC()},
		}}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return domain.Report{}, domain.ErrNotFound
		}
		return domain.Report{}, fmt.Errorf("update report status: %w", err)
	}
	return updated, nil
}

// --- Device Tokens ---

// RegisterDeviceToken upserts a push notification token keyed uniquely by token value.
func (s *MongoStore) RegisterDeviceToken(ctx context.Context, dt domain.DeviceToken) (domain.DeviceToken, error) {
	dt.Token = strings.TrimSpace(dt.Token)
	if dt.UserID == "" || dt.Token == "" {
		return domain.DeviceToken{}, fmt.Errorf("user_id and token are required: %w", domain.ErrValidation)
	}
	switch dt.Platform {
	case "ios", "android", "web":
	default:
		return domain.DeviceToken{}, fmt.Errorf("invalid platform %q: %w", dt.Platform, domain.ErrValidation)
	}

	if dt.ID == "" {
		dt.ID = newID()
	}
	if dt.CreatedAt.IsZero() {
		dt.CreatedAt = time.Now().UTC()
	}

	var stored domain.DeviceToken
	err := s.deviceTokens.FindOneAndUpdate(
		ctx,
		bson.D{{Key: "token", Value: dt.Token}},
		bson.D{
			{Key: "$set", Value: bson.D{
				{Key: "user_id", Value: dt.UserID},
				{Key: "platform", Value: dt.Platform},
			}},
			{Key: "$setOnInsert", Value: bson.D{
				{Key: "_id", Value: dt.ID},
				{Key: "token", Value: dt.Token},
				{Key: "created_at", Value: dt.CreatedAt},
			}},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&stored)
	if err != nil {
		return domain.DeviceToken{}, fmt.Errorf("upsert device token: %w", err)
	}
	return stored, nil
}

// RemoveDeviceToken deletes a device token (idempotent).
func (s *MongoStore) RemoveDeviceToken(ctx context.Context, token string) error {
	if _, err := s.deviceTokens.DeleteOne(ctx, bson.D{{Key: "token", Value: strings.TrimSpace(token)}}); err != nil {
		return fmt.Errorf("remove device token: %w", err)
	}
	return nil
}

// ListDeviceTokensForUser returns all registered device tokens for userID.
func (s *MongoStore) ListDeviceTokensForUser(ctx context.Context, userID string) ([]domain.DeviceToken, error) {
	cur, err := s.deviceTokens.Find(
		ctx,
		bson.D{{Key: "user_id", Value: userID}},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}),
	)
	if err != nil {
		return nil, fmt.Errorf("list device tokens: %w", err)
	}
	var out []domain.DeviceToken
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("decode device tokens: %w", err)
	}
	return out, nil
}
