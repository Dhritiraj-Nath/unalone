package db

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

// Collection names for all 9 Unalone MongoDB / DocumentDB collections.
const (
	CollectionUsers               = "users"
	CollectionMeetups             = "meetups"
	CollectionJoinRequests        = "join_requests"
	CollectionMeetupParticipants  = "meetup_participants"
	CollectionMessages            = "messages"
	CollectionBlocks              = "blocks"
	CollectionReports             = "reports"
	CollectionMeetupConfirmations = "meetup_confirmations"
	CollectionDeviceTokens        = "device_tokens"

	DefaultDatabaseName = "unalone"
	defaultMongoTimeout = 10 * time.Second
)

// ConnectMongo connects to MongoDB / Amazon DocumentDB and verifies connectivity with a primary ping.
func ConnectMongo(ctx context.Context, uri string, timeout time.Duration) (*mongo.Client, error) {
	if strings.TrimSpace(uri) == "" {
		return nil, fmt.Errorf("mongo uri is required: %w", domain.ErrValidation)
	}
	if timeout <= 0 {
		timeout = defaultMongoTimeout
	}

	connectCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	clientOpts := options.Client().
		ApplyURI(uri).
		SetConnectTimeout(timeout).
		SetServerSelectionTimeout(timeout)

	client, err := mongo.Connect(connectCtx, clientOpts)
	if err != nil {
		return nil, fmt.Errorf("connect mongo: %w", err)
	}

	pingCtx, pingCancel := context.WithTimeout(ctx, timeout)
	defer pingCancel()

	if err := client.Ping(pingCtx, readpref.Primary()); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("ping mongo: %w", err)
	}

	return client, nil
}

// DatabaseFromURI returns the database named in uri's path, or fallbackName when absent.
func DatabaseFromURI(client *mongo.Client, uri, fallbackName string) *mongo.Database {
	name := fallbackName
	if name == "" {
		name = DefaultDatabaseName
	}
	if parsed, err := url.Parse(uri); err == nil {
		if dbName := strings.TrimPrefix(parsed.Path, "/"); dbName != "" {
			name = dbName
		}
	}
	return client.Database(name)
}

// EnsureIndexes creates all required collections (for DocumentDB transaction compatibility)
// and indexes across all 9 Unalone collections. Safe to call repeatedly at startup.
func EnsureIndexes(ctx context.Context, database *mongo.Database) error {
	if database == nil {
		return fmt.Errorf("mongo database is required: %w", domain.ErrValidation)
	}

	// Pre-create collections so multi-document transactions on Amazon DocumentDB
	// never encounter non-existent collections.
	allCollections := []string{
		CollectionUsers,
		CollectionMeetups,
		CollectionJoinRequests,
		CollectionMeetupParticipants,
		CollectionMessages,
		CollectionBlocks,
		CollectionReports,
		CollectionMeetupConfirmations,
		CollectionDeviceTokens,
	}
	for _, name := range allCollections {
		if err := database.CreateCollection(ctx, name); err != nil && !isNamespaceExistsError(err) {
			return fmt.Errorf("create collection %s: %w", name, err)
		}
	}

	specs := []struct {
		collection string
		models     []mongo.IndexModel
	}{
		{
			collection: CollectionUsers,
			models: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "email", Value: 1}},
					Options: options.Index().SetName("uniq_users_email").SetUnique(true),
				},
			},
		},
		{
			collection: CollectionMeetups,
			models: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "status", Value: 1}, {Key: "created_at", Value: -1}},
					Options: options.Index().SetName("idx_meetups_status_created_at"),
				},
				{
					// Geospatial discovery strictly indexes public_location.point — never exact_venue.
					Keys:    bson.D{{Key: "public_location.point", Value: "2dsphere"}},
					Options: options.Index().SetName("idx_meetups_public_location_2dsphere"),
				},
			},
		},
		{
			collection: CollectionJoinRequests,
			models: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "meetup_id", Value: 1}, {Key: "status", Value: 1}},
					Options: options.Index().SetName("idx_join_requests_meetup_status"),
				},
				{
					// Enforces at most one active pending request per (meetup_id, user_id).
					// Uses explicit $eq for Amazon DocumentDB 5.0+ partialFilterExpression compatibility.
					Keys: bson.D{{Key: "meetup_id", Value: 1}, {Key: "user_id", Value: 1}},
					Options: options.Index().
						SetName("uniq_join_requests_pending_meetup_user").
						SetUnique(true).
						SetPartialFilterExpression(bson.D{
							{Key: "status", Value: bson.D{{Key: "$eq", Value: string(domain.RequestPending)}}},
						}),
				},
			},
		},
		{
			collection: CollectionMeetupParticipants,
			models: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "meetup_id", Value: 1}, {Key: "user_id", Value: 1}},
					Options: options.Index().SetName("uniq_meetup_participants_meetup_user").SetUnique(true),
				},
			},
		},
		{
			collection: CollectionMessages,
			models: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "meetup_id", Value: 1}, {Key: "created_at", Value: 1}},
					Options: options.Index().SetName("idx_messages_meetup_created_at"),
				},
			},
		},
		{
			collection: CollectionBlocks,
			models: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "blocker_id", Value: 1}, {Key: "blocked_id", Value: 1}},
					Options: options.Index().SetName("uniq_blocks_blocker_blocked").SetUnique(true),
				},
				{
					// Supports fast bilateral block lookups in reverse direction.
					Keys:    bson.D{{Key: "blocked_id", Value: 1}, {Key: "blocker_id", Value: 1}},
					Options: options.Index().SetName("idx_blocks_blocked_blocker"),
				},
			},
		},
		{
			collection: CollectionReports,
			models: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "status", Value: 1}, {Key: "created_at", Value: -1}},
					Options: options.Index().SetName("idx_reports_status_created_at"),
				},
			},
		},
		{
			collection: CollectionMeetupConfirmations,
			models: []mongo.IndexModel{
				{
					// Matches domain.MeetupConfirmation.ConfirmedAt (`bson:"confirmed_at"`).
					Keys:    bson.D{{Key: "meetup_id", Value: 1}, {Key: "confirmed_at", Value: -1}},
					Options: options.Index().SetName("idx_meetup_confirmations_meetup_confirmed_at"),
				},
			},
		},
		{
			collection: CollectionDeviceTokens,
			models: []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "token", Value: 1}},
					Options: options.Index().SetName("uniq_device_tokens_token").SetUnique(true),
				},
				{
					Keys:    bson.D{{Key: "user_id", Value: 1}},
					Options: options.Index().SetName("idx_device_tokens_user_id"),
				},
			},
		},
	}

	for _, s := range specs {
		if _, err := database.Collection(s.collection).Indexes().CreateMany(ctx, s.models); err != nil {
			return fmt.Errorf("create indexes on %s: %w", s.collection, err)
		}
	}

	return nil
}

// AtomicCapacityReserveFilter builds the conditional filter used for atomic slot reservation
// in MongoDB / DocumentDB: status == "active" AND participant_count < max_capacity.
// Always pair with `{"$inc": {"participant_count": 1}}` and a unique meetup_participants insert.
func AtomicCapacityReserveFilter(meetupID string) bson.D {
	return bson.D{
		{Key: "_id", Value: meetupID},
		{Key: "status", Value: string(domain.MeetupActive)},
		{Key: "$expr", Value: bson.D{
			{Key: "$lt", Value: bson.A{"$participant_count", "$max_capacity"}},
		}},
	}
}

// IsDuplicateKeyError reports whether err is a MongoDB / DocumentDB duplicate-key error (code 11000).
func IsDuplicateKeyError(err error) bool {
	return mongo.IsDuplicateKeyError(err)
}

func isNamespaceExistsError(err error) bool {
	var cmdErr mongo.CommandError
	if errors.As(err, &cmdErr) && cmdErr.Code == 48 {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "already exists")
}
