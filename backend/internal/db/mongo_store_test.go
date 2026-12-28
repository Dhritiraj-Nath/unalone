package db

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
)

func newTestMongoStore(t *testing.T) *MongoStore {
	t.Helper()
	uri := os.Getenv("MONGO_TEST_URI")
	if uri == "" {
		t.Skip("MONGO_TEST_URI not set; skipping MongoStore integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := ConnectMongo(ctx, uri, 5*time.Second)
	if err != nil {
		t.Fatalf("ConnectMongo: %v", err)
	}
	database := DatabaseFromURI(client, uri, "unalone_test")
	if err := database.Drop(ctx); err != nil {
		_ = client.Disconnect(context.Background())
		t.Fatalf("drop test database: %v", err)
	}
	if err := EnsureIndexes(ctx, database); err != nil {
		_ = client.Disconnect(context.Background())
		t.Fatalf("EnsureIndexes: %v", err)
	}

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_ = database.Drop(cleanCtx)
		_ = client.Disconnect(cleanCtx)
	})

	return NewMongoStore(database)
}

func TestMongoStore_AtomicCapacityJoinRace(t *testing.T) {
	ctx := context.Background()
	store := newTestMongoStore(t)

	m, err := store.CreateMeetup(ctx, domain.Meetup{
		CreatorID:   "creator",
		Title:       "Coffee Walk",
		Mode:        domain.ModeOpen,
		MaxCapacity: 3, // creator counts as 1 -> only 2 slots available
		PublicLocation: domain.ApproxLocation{
			AreaLabel: "Downtown",
			Point:     domain.GeoPoint{Type: "Point", Coordinates: []float64{-122.4194, 37.7749}},
		},
	})
	if err != nil {
		t.Fatalf("CreateMeetup: %v", err)
	}
	if m.ParticipantCount != 1 {
		t.Fatalf("expected creator to count as 1, got %d", m.ParticipantCount)
	}

	const contenders = 25
	var joined atomic.Int32
	var full atomic.Int32
	var joinedUser atomic.Value
	var wg sync.WaitGroup
	wg.Add(contenders)

	for i := 0; i < contenders; i++ {
		userID := fmt.Sprintf("user-%d", i)
		go func() {
			defer wg.Done()
			_, _, joinErr := store.JoinMeetupAtomic(ctx, m.ID, userID)
			switch {
			case joinErr == nil:
				joined.Add(1)
				joinedUser.Store(userID)
			case errors.Is(joinErr, domain.ErrMeetupFull):
				full.Add(1)
			default:
				t.Errorf("unexpected join error for %s: %v", userID, joinErr)
			}
		}()
	}
	wg.Wait()

	if joined.Load() != 2 {
		t.Fatalf("expected exactly 2 successful joins, got %d", joined.Load())
	}
	if full.Load() != contenders-2 {
		t.Fatalf("expected %d ErrMeetupFull responses, got %d", contenders-2, full.Load())
	}

	// Duplicate join by an existing member returns ErrAlreadyMember without incrementing.
	if _, _, err := store.JoinMeetupAtomic(ctx, m.ID, joinedUser.Load().(string)); !errors.Is(err, domain.ErrAlreadyMember) {
		t.Fatalf("expected ErrAlreadyMember on duplicate join, got %v", err)
	}

	got, err := store.GetMeetup(ctx, m.ID)
	if err != nil {
		t.Fatalf("GetMeetup: %v", err)
	}
	if got.ParticipantCount != 3 {
		t.Fatalf("expected final participant_count 3, got %d", got.ParticipantCount)
	}
	parts, err := store.ListParticipants(ctx, m.ID)
	if err != nil {
		t.Fatalf("ListParticipants: %v", err)
	}
	if len(parts) != 3 {
		t.Fatalf("expected 3 participants, got %d", len(parts))
	}

	// Joining a closed meetup returns ErrMeetupClosed.
	if _, _, err := store.ForceCloseMeetup(ctx, m.ID); err != nil {
		t.Fatalf("ForceCloseMeetup: %v", err)
	}
	if _, _, err := store.JoinMeetupAtomic(ctx, m.ID, "late-user"); !errors.Is(err, domain.ErrMeetupClosed) {
		t.Fatalf("expected ErrMeetupClosed, got %v", err)
	}
}

func TestMongoStore_ApprovalRequestLifecycleAndIdempotency(t *testing.T) {
	ctx := context.Background()
	store := newTestMongoStore(t)

	m, err := store.CreateMeetup(ctx, domain.Meetup{
		CreatorID:   "host",
		Title:       "Board Games",
		Mode:        domain.ModeApproval,
		MaxCapacity: 2,
	})
	if err != nil {
		t.Fatalf("CreateMeetup: %v", err)
	}

	if _, _, err := store.JoinMeetupAtomic(ctx, m.ID, "alice"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ErrForbidden on approval meetup direct join, got %v", err)
	}

	req1, err := store.CreateJoinRequest(ctx, m.ID, "alice", "Would love to join")
	if err != nil {
		t.Fatalf("CreateJoinRequest: %v", err)
	}
	dup, err := store.CreateJoinRequest(ctx, m.ID, "alice", "Second try")
	if !errors.Is(err, domain.ErrDuplicateRequest) || dup.ID != req1.ID {
		t.Fatalf("expected duplicate request %s with ErrDuplicateRequest, got (%s, %v)", req1.ID, dup.ID, err)
	}

	accepted, updated, _, err := store.AcceptJoinRequest(ctx, req1.ID, "host")
	if err != nil || accepted.Status != domain.RequestAccepted || updated.ParticipantCount != 2 {
		t.Fatalf("AcceptJoinRequest failed: req=%v count=%d err=%v", accepted.Status, updated.ParticipantCount, err)
	}
	accepted2, updated2, _, err := store.AcceptJoinRequest(ctx, req1.ID, "host")
	if err != nil || accepted2.Status != domain.RequestAccepted || updated2.ParticipantCount != 2 {
		t.Fatalf("idempotent AcceptJoinRequest failed: req=%v count=%d err=%v", accepted2.Status, updated2.ParticipantCount, err)
	}

	// Bob's request cannot be accepted when meetup is full; participant and request roll back cleanly.
	bobReq, err := store.CreateJoinRequest(ctx, m.ID, "bob", "Count me in")
	if err != nil {
		t.Fatalf("CreateJoinRequest bob: %v", err)
	}
	if _, _, _, err := store.AcceptJoinRequest(ctx, bobReq.ID, "host"); !errors.Is(err, domain.ErrMeetupFull) {
		t.Fatalf("expected ErrMeetupFull accepting bob, got %v", err)
	}
	if isMem, _ := store.IsMember(ctx, m.ID, "bob"); isMem {
		t.Fatalf("expected bob membership rolled back after ErrMeetupFull")
	}
	if gotBob, _ := store.GetJoinRequest(ctx, bobReq.ID); gotBob.Status != domain.RequestPending {
		t.Fatalf("expected bob request rolled back to pending, got %v", gotBob.Status)
	}

	// Closing expires Bob's pending request and is idempotent.
	closed, expiredIDs, err := store.CloseMeetup(ctx, m.ID, "host")
	if err != nil || closed.Status != domain.MeetupClosed {
		t.Fatalf("CloseMeetup failed: status=%v err=%v", closed.Status, err)
	}
	if len(expiredIDs) != 1 || expiredIDs[0] != bobReq.ID {
		t.Fatalf("expected bob's request to expire, got %v", expiredIDs)
	}
	if gotBob, _ := store.GetJoinRequest(ctx, bobReq.ID); gotBob.Status != domain.RequestExpired {
		t.Fatalf("expected bob status expired, got %v", gotBob.Status)
	}
	if _, exp2, err := store.CloseMeetup(ctx, m.ID, "host"); err != nil || len(exp2) != 0 {
		t.Fatalf("expected idempotent close, got exp=%v err=%v", exp2, err)
	}
}

func TestMongoStore_LeaveAndDeleteCascade(t *testing.T) {
	ctx := context.Background()
	store := newTestMongoStore(t)

	alice, err := store.CreateUser(ctx, domain.User{Email: "Alice@Example.com", DisplayName: "Alice", DateOfBirth: "1995-01-01"})
	if err != nil {
		t.Fatalf("CreateUser alice: %v", err)
	}
	if _, err := store.CreateUser(ctx, domain.User{Email: "alice@example.com", DisplayName: "Dup", DateOfBirth: "1995-01-01"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate normalized email, got %v", err)
	}
	bob, err := store.CreateUser(ctx, domain.User{Email: "bob@example.com", DisplayName: "Bob", DateOfBirth: "1994-01-01"})
	if err != nil {
		t.Fatalf("CreateUser bob: %v", err)
	}

	owned, _ := store.CreateMeetup(ctx, domain.Meetup{CreatorID: alice.ID, Title: "Alice Run", Mode: domain.ModeApproval, MaxCapacity: 5})
	pending, _ := store.CreateJoinRequest(ctx, owned.ID, bob.ID, "Hi")

	if _, err := store.LeaveMeetup(ctx, owned.ID, alice.ID); !errors.Is(err, domain.ErrCreatorMustClose) {
		t.Fatalf("expected ErrCreatorMustClose, got %v", err)
	}

	// Outgoing pending request by Alice on a meetup Bob owns.
	bobApproval, _ := store.CreateMeetup(ctx, domain.Meetup{CreatorID: bob.ID, Title: "Bob Book Club", Mode: domain.ModeApproval, MaxCapacity: 5})
	outgoingReq, _ := store.CreateJoinRequest(ctx, bobApproval.ID, alice.ID, "Let me in")

	// Open meetup owned by Bob that Alice joins and chats in.
	joinedMeetup, _ := store.CreateMeetup(ctx, domain.Meetup{CreatorID: bob.ID, Title: "Bob Lunch", Mode: domain.ModeOpen, MaxCapacity: 5})
	if _, _, err := store.JoinMeetupAtomic(ctx, joinedMeetup.ID, alice.ID); err != nil {
		t.Fatalf("JoinMeetupAtomic alice: %v", err)
	}
	if _, err := store.CreateMessage(ctx, domain.Message{MeetupID: joinedMeetup.ID, SenderID: alice.ID, Type: domain.MessageText, Body: "On my way!"}); err != nil {
		t.Fatalf("CreateMessage alice: %v", err)
	}
	if _, err := store.CreateMessage(ctx, domain.Message{MeetupID: joinedMeetup.ID, SenderID: bob.ID, Type: domain.MessageText, Body: "See you soon!"}); err != nil {
		t.Fatalf("CreateMessage bob: %v", err)
	}
	_, _ = store.RegisterDeviceToken(ctx, domain.DeviceToken{UserID: alice.ID, Token: "tok-1", Platform: "ios"})
	_, _ = store.BlockUser(ctx, alice.ID, bob.ID)

	closedIDs, err := store.DeleteUserCascade(ctx, alice.ID)
	if err != nil {
		t.Fatalf("DeleteUserCascade: %v", err)
	}
	if len(closedIDs) != 1 || closedIDs[0] != owned.ID {
		t.Fatalf("expected owned meetup closed, got %v", closedIDs)
	}
	if _, err := store.GetUserByID(ctx, alice.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected alice removed, got %v", err)
	}
	if reqAfter, _ := store.GetJoinRequest(ctx, pending.ID); reqAfter.Status != domain.RequestExpired {
		t.Fatalf("expected pending incoming request expired, got %v", reqAfter.Status)
	}
	if outAfter, _ := store.GetJoinRequest(ctx, outgoingReq.ID); outAfter.Status != domain.RequestCancelled {
		t.Fatalf("expected outgoing pending request cancelled, got %v", outAfter.Status)
	}
	if mAfter, _ := store.GetMeetup(ctx, joinedMeetup.ID); mAfter.ParticipantCount != 1 {
		t.Fatalf("expected bob's meetup count decremented to 1, got %d", mAfter.ParticipantCount)
	}
	if msgs, _ := store.ListMessages(ctx, joinedMeetup.ID, "", 10); len(msgs) != 1 || msgs[0].SenderID != bob.ID {
		t.Fatalf("expected only bob's message remaining, got %+v", msgs)
	}
	if toks, _ := store.ListDeviceTokensForUser(ctx, alice.ID); len(toks) != 0 {
		t.Fatalf("expected alice device tokens removed, got %d", len(toks))
	}
	if blocked, _ := store.IsBlockedBetween(ctx, alice.ID, bob.ID); blocked {
		t.Fatalf("expected blocks involving alice removed")
	}
}

func TestMongoStore_GeoBlocksConfirmReportsAndTokens(t *testing.T) {
	ctx := context.Background()
	store := newTestMongoStore(t)

	mNear, err := store.CreateMeetup(ctx, domain.Meetup{
		CreatorID:        "host1",
		Title:            "Near",
		ActivityCategory: "Coffee",
		Mode:             domain.ModeOpen,
		MaxCapacity:      4,
		Languages:        []string{"en", "hi"},
		PublicLocation: domain.ApproxLocation{
			AreaLabel: "Zone A",
			Point:     domain.GeoPoint{Type: "Point", Coordinates: []float64{-122.4194, 37.7749}},
		},
		ExactVenue: domain.ExactVenue{
			Name:  "Secret Cafe",
			Point: domain.GeoPoint{Type: "Point", Coordinates: []float64{-122.4194, 37.7749}},
		},
		CreatedAt: time.Now().UTC().Add(-time.Minute),
	})
	if err != nil {
		t.Fatalf("CreateMeetup near: %v", err)
	}
	// Meetup with far public_location.point but near exact_venue.point — must NOT match discovery!
	_, err = store.CreateMeetup(ctx, domain.Meetup{
		CreatorID:        "host2",
		Title:            "FarPublicNearExact",
		ActivityCategory: "Coffee",
		Mode:             domain.ModeOpen,
		MaxCapacity:      4,
		PublicLocation: domain.ApproxLocation{
			AreaLabel: "Zone B",
			Point:     domain.GeoPoint{Type: "Point", Coordinates: []float64{-118.2437, 34.0522}},
		},
		ExactVenue: domain.ExactVenue{
			Name:  "Trap Cafe",
			Point: domain.GeoPoint{Type: "Point", Coordinates: []float64{-122.4194, 37.7749}},
		},
	})
	if err != nil {
		t.Fatalf("CreateMeetup far: %v", err)
	}

	near, err := store.ListMeetups(ctx, MeetupFilter{
		Status:            domain.MeetupActive,
		Category:          "coffee",
		Language:          "HI",
		HasGeo:            true,
		Lat:               37.775,
		Lng:               -122.419,
		MaxDistanceMeters: 1000,
	})
	if err != nil || len(near) != 1 || near[0].ID != mNear.ID {
		t.Fatalf("expected only near meetup via public_location.point, got %+v err=%v", near, err)
	}

	// Bilateral block hides meetup from viewer and blocks joining.
	if _, err := store.BlockUser(ctx, mNear.CreatorID, "viewer"); err != nil {
		t.Fatalf("BlockUser: %v", err)
	}
	if _, err := store.BlockUser(ctx, mNear.CreatorID, "viewer"); err != nil {
		t.Fatalf("idempotent BlockUser: %v", err)
	}
	filtered, err := store.ListMeetups(ctx, MeetupFilter{Status: domain.MeetupActive, ViewerID: "viewer"})
	if err != nil || len(filtered) != 1 || filtered[0].CreatorID != "host2" {
		t.Fatalf("expected host1 meetup hidden from blocked viewer, got %+v err=%v", filtered, err)
	}
	if _, _, err := store.JoinMeetupAtomic(ctx, mNear.ID, "viewer"); !errors.Is(err, domain.ErrBlocked) {
		t.Fatalf("expected ErrBlocked joining blocked creator meetup, got %v", err)
	}

	// Confirmation
	updated, conf, err := store.ConfirmMeetup(ctx, mNear.ID, "host1")
	if err != nil || conf.MeetupID != mNear.ID || updated.LastConfirmedAt.Before(mNear.LastConfirmedAt) {
		t.Fatalf("ConfirmMeetup failed: err=%v conf=%+v", err, conf)
	}
	if confs, err := store.ListConfirmations(ctx, mNear.ID); err != nil || len(confs) != 1 {
		t.Fatalf("ListConfirmations failed: len=%d err=%v", len(confs), err)
	}

	// Reports & moderation
	rep, err := store.CreateReport(ctx, domain.Report{ReporterID: "viewer", TargetType: "meetup", TargetID: mNear.ID, Reason: "spam"})
	if err != nil || rep.Status != domain.ReportOpen {
		t.Fatalf("CreateReport failed: %+v err=%v", rep, err)
	}
	modRep, err := store.UpdateReportStatus(ctx, rep.ID, domain.ReportResolved, "mod1", "handled")
	if err != nil || modRep.Status != domain.ReportResolved || modRep.ReviewedBy != "mod1" {
		t.Fatalf("UpdateReportStatus failed: %+v err=%v", modRep, err)
	}

	// Device token upsert preserves uniqueness by token.
	if _, err := store.RegisterDeviceToken(ctx, domain.DeviceToken{UserID: "u1", Token: "abc", Platform: "ios"}); err != nil {
		t.Fatalf("RegisterDeviceToken u1: %v", err)
	}
	if _, err := store.RegisterDeviceToken(ctx, domain.DeviceToken{UserID: "u2", Token: "abc", Platform: "android"}); err != nil {
		t.Fatalf("RegisterDeviceToken u2: %v", err)
	}
	if u1Toks, _ := store.ListDeviceTokensForUser(ctx, "u1"); len(u1Toks) != 0 {
		t.Fatalf("expected token reassigned from u1, got %d", len(u1Toks))
	}
	if u2Toks, _ := store.ListDeviceTokensForUser(ctx, "u2"); len(u2Toks) != 1 || u2Toks[0].Platform != "android" {
		t.Fatalf("expected token assigned to u2/android, got %+v", u2Toks)
	}

	// ListMessages limit returns most recent messages in chronological ascending order.
	base := time.Now().UTC().Truncate(time.Millisecond)
	for i := 1; i <= 3; i++ {
		_, err := store.CreateMessage(ctx, domain.Message{
			MeetupID:  mNear.ID,
			SenderID:  "host1",
			Type:      domain.MessageText,
			Body:      fmt.Sprintf("msg-%d", i),
			CreatedAt: base.Add(time.Duration(i) * time.Second),
		})
		if err != nil {
			t.Fatalf("CreateMessage %d: %v", i, err)
		}
	}
	msgs, err := store.ListMessages(ctx, mNear.ID, "", 2)
	if err != nil || len(msgs) != 2 || msgs[0].Body != "msg-2" || msgs[1].Body != "msg-3" {
		t.Fatalf("expected [msg-2, msg-3], got %+v err=%v", msgs, err)
	}
}
