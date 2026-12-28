package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Dhritiraj-Nath/unalone/backend/internal/auth"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/chat"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/domain"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/meetups"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/notifications"
	"github.com/Dhritiraj-Nath/unalone/backend/internal/safety"
)

// Rule 1: Two+ users race for the last slot; exactly one succeeds.
func TestAcceptance_01_RaceForLastSlot(t *testing.T) {
	t.Run("open_mode_concurrent_joins", func(t *testing.T) {
		env := newTestEnv(t)
		ctx := context.Background()
		creator := env.registerUser("creator_race_open")
		// MaxCapacity=2 means creator holds slot 1, leaving exactly 1 slot.
		m := env.createMeetup(creator.User.ID, domain.ModeOpen, 2)

		const racers = 12
		contenders := make([]auth.AuthResult, racers)
		for i := range racers {
			contenders[i] = env.registerUser(fmt.Sprintf("racer_open_%d", i))
		}

		start := make(chan struct{})
		var wg sync.WaitGroup
		var succeeded atomic.Int32
		var fullErrs atomic.Int32
		var otherErrs atomic.Int32

		for _, u := range contenders {
			wg.Add(1)
			go func(userID string) {
				defer wg.Done()
				<-start
				_, _, err := env.meetups.JoinOpen(ctx, m.ID, userID)
				switch {
				case err == nil:
					succeeded.Add(1)
				case errors.Is(err, domain.ErrMeetupFull):
					fullErrs.Add(1)
				default:
					otherErrs.Add(1)
					t.Errorf("unexpected join error: %v", err)
				}
			}(u.User.ID)
		}

		close(start)
		wg.Wait()

		if got := succeeded.Load(); got != 1 {
			t.Fatalf("expected exactly 1 winning join, got %d (full=%d, other=%d)", got, fullErrs.Load(), otherErrs.Load())
		}
		if got := fullErrs.Load(); got != racers-1 {
			t.Fatalf("expected %d ErrMeetupFull results, got %d", racers-1, got)
		}

		gotMeetup, err := env.meetups.GetByID(ctx, m.ID, creator.User.ID)
		if err != nil {
			t.Fatalf("GetByID: %v", err)
		}
		if gotMeetup.ParticipantCount != 2 {
			t.Fatalf("expected participant_count=2, got %d", gotMeetup.ParticipantCount)
		}
		parts, err := env.participants.ListParticipants(ctx, m.ID)
		if err != nil {
			t.Fatalf("ListParticipants: %v", err)
		}
		if len(parts) != 2 {
			t.Fatalf("expected 2 stored participants, got %d", len(parts))
		}
	})

	t.Run("approval_mode_concurrent_accepts", func(t *testing.T) {
		env := newTestEnv(t)
		ctx := context.Background()
		creator := env.registerUser("creator_race_approval")
		m := env.createMeetup(creator.User.ID, domain.ModeApproval, 2)

		const racers = 6
		reqIDs := make([]string, racers)
		for i := range racers {
			u := env.registerUser(fmt.Sprintf("racer_app_%d", i))
			req, err := env.requests.Create(ctx, m.ID, u.User.ID, "Would love to join!")
			if err != nil {
				t.Fatalf("Create request %d: %v", i, err)
			}
			reqIDs[i] = req.ID
		}

		start := make(chan struct{})
		var wg sync.WaitGroup
		var succeeded atomic.Int32
		var fullErrs atomic.Int32

		for _, reqID := range reqIDs {
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				<-start
				_, err := env.requests.Accept(ctx, id, creator.User.ID)
				switch {
				case err == nil:
					succeeded.Add(1)
				case errors.Is(err, domain.ErrMeetupFull):
					fullErrs.Add(1)
				default:
					t.Errorf("unexpected accept error for %s: %v", id, err)
				}
			}(reqID)
		}

		close(start)
		wg.Wait()

		if got := succeeded.Load(); got != 1 {
			t.Fatalf("expected exactly 1 accepted request, got %d (full=%d)", got, fullErrs.Load())
		}
		if got := fullErrs.Load(); got != racers-1 {
			t.Fatalf("expected %d ErrMeetupFull results, got %d", racers-1, got)
		}
		parts, err := env.participants.ListParticipants(ctx, m.ID)
		if err != nil {
			t.Fatalf("ListParticipants: %v", err)
		}
		if len(parts) != 2 {
			t.Fatalf("expected 2 stored participants, got %d", len(parts))
		}
	})
}

// Rule 2: Creator counts toward capacity.
func TestAcceptance_02_CreatorCountsTowardCapacity(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_cap")
	member1 := env.registerUser("member_cap_1")
	member2 := env.registerUser("member_cap_2")

	// Reject capacity < 2 (creator alone already fills 1).
	if _, err := env.meetups.Create(ctx, creator.User.ID, meetups.CreateInput{
		Title:            "Too Small Meetup",
		ActivityCategory: "coffee",
		Mode:             domain.ModeOpen,
		MaxCapacity:      1,
		AreaLabel:        "Central",
		ExactVenue:       defaultVenue(),
	}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("expected ErrValidation for max_capacity=1, got %v", err)
	}

	m := env.createMeetup(creator.User.ID, domain.ModeOpen, 2)
	if m.ParticipantCount != 1 {
		t.Fatalf("expected creator to count as participant #1, got %d", m.ParticipantCount)
	}
	isMember, err := env.participants.IsMember(ctx, m.ID, creator.User.ID)
	if err != nil || !isMember {
		t.Fatalf("expected creator to be persisted as member, got isMember=%v err=%v", isMember, err)
	}

	updated, _, err := env.meetups.JoinOpen(ctx, m.ID, member1.User.ID)
	if err != nil {
		t.Fatalf("member1 join failed: %v", err)
	}
	if updated.ParticipantCount != 2 {
		t.Fatalf("expected participant_count=2 after member1 joins, got %d", updated.ParticipantCount)
	}

	if _, _, err := env.meetups.JoinOpen(ctx, m.ID, member2.User.ID); !errors.Is(err, domain.ErrMeetupFull) {
		t.Fatalf("expected member2 join to fail with ErrMeetupFull, got %v", err)
	}
}

// Rule 3: Duplicate membership and duplicate pending requests are prevented.
func TestAcceptance_03_NoDuplicateMembershipOrRequests(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_dup")
	user := env.registerUser("user_dup")

	// Open meetup: creator and existing member cannot join again.
	openM := env.createMeetup(creator.User.ID, domain.ModeOpen, 5)
	if _, _, err := env.meetups.JoinOpen(ctx, openM.ID, creator.User.ID); !errors.Is(err, domain.ErrAlreadyMember) {
		t.Fatalf("expected creator re-join to return ErrAlreadyMember, got %v", err)
	}
	if _, _, err := env.meetups.JoinOpen(ctx, openM.ID, user.User.ID); err != nil {
		t.Fatalf("first join failed: %v", err)
	}
	if _, _, err := env.meetups.JoinOpen(ctx, openM.ID, user.User.ID); !errors.Is(err, domain.ErrAlreadyMember) {
		t.Fatalf("expected duplicate join to return ErrAlreadyMember, got %v", err)
	}

	// Approval meetup: duplicate pending request and existing member request prevented.
	appM := env.createMeetup(creator.User.ID, domain.ModeApproval, 5)
	if _, err := env.requests.Create(ctx, appM.ID, creator.User.ID, "self"); !errors.Is(err, domain.ErrAlreadyMember) {
		t.Fatalf("expected creator request to return ErrAlreadyMember, got %v", err)
	}
	req1, err := env.requests.Create(ctx, appM.ID, user.User.ID, "first request")
	if err != nil {
		t.Fatalf("first request failed: %v", err)
	}
	if _, err := env.requests.Create(ctx, appM.ID, user.User.ID, "second request"); !errors.Is(err, domain.ErrDuplicateRequest) {
		t.Fatalf("expected duplicate pending request to return ErrDuplicateRequest, got %v", err)
	}

	// Concurrent duplicate requests: exactly 1 succeeds.
	user2 := env.registerUser("user_dup_conc")
	start := make(chan struct{})
	var wg sync.WaitGroup
	var okCount, dupCount atomic.Int32
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := env.requests.Create(ctx, appM.ID, user2.User.ID, "race request")
			switch {
			case err == nil:
				okCount.Add(1)
			case errors.Is(err, domain.ErrDuplicateRequest):
				dupCount.Add(1)
			default:
				t.Errorf("unexpected duplicate request error: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if okCount.Load() != 1 || dupCount.Load() != 5 {
		t.Fatalf("expected 1 ok and 5 ErrDuplicateRequest, got ok=%d dup=%d", okCount.Load(), dupCount.Load())
	}

	// Once accepted, requesting again returns ErrAlreadyMember.
	if _, err := env.requests.Accept(ctx, req1.ID, creator.User.ID); err != nil {
		t.Fatalf("accept failed: %v", err)
	}
	if _, err := env.requests.Create(ctx, appM.ID, user.User.ID, "after accept"); !errors.Is(err, domain.ErrAlreadyMember) {
		t.Fatalf("expected ErrAlreadyMember after acceptance, got %v", err)
	}

	gotOpen, _ := env.meetups.GetByID(ctx, openM.ID, creator.User.ID)
	if gotOpen.ParticipantCount != 2 {
		t.Fatalf("expected open meetup count=2, got %d", gotOpen.ParticipantCount)
	}
}

// Rule 4: Approval request does not grant chat access before acceptance.
func TestAcceptance_04_PendingRequestNoChatAccessBeforeAcceptance(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_req_chat")
	applicant := env.registerUser("applicant_req_chat")

	m := env.createMeetup(creator.User.ID, domain.ModeApproval, 4)
	if _, err := env.chat.SendMessage(ctx, m.ID, creator.User.ID, chat.SendMessageInput{
		Type: domain.MessageText,
		Body: "Welcome accepted folks!",
	}); err != nil {
		t.Fatalf("creator seed message: %v", err)
	}

	req, err := env.requests.Create(ctx, m.ID, applicant.User.ID, "Can I join?")
	if err != nil {
		t.Fatalf("Create request: %v", err)
	}
	if req.Status != domain.RequestPending {
		t.Fatalf("expected pending status, got %s", req.Status)
	}

	// Before acceptance: denied membership, exact venue, chat service, chat HTTP, and WS.
	if ok, _ := env.participants.IsMember(ctx, m.ID, applicant.User.ID); ok {
		t.Fatalf("pending user must not be a member")
	}
	viewBefore, err := env.meetups.GetByID(ctx, m.ID, applicant.User.ID)
	if err != nil {
		t.Fatalf("GetByID applicant: %v", err)
	}
	if viewBefore.ExactVenue != nil {
		t.Fatalf("pending user must not see exact venue before acceptance")
	}
	if _, err := env.chat.AuthorizeSubscription(ctx, m.ID, applicant.User.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected AuthorizeSubscription ErrForbidden, got %v", err)
	}
	if _, err := env.chat.SendMessage(ctx, m.ID, applicant.User.ID, chat.SendMessageInput{Body: "sneaking in"}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected SendMessage ErrForbidden, got %v", err)
	}
	if _, err := env.chat.ListHistory(ctx, m.ID, applicant.User.ID, nil, 50); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("expected ListHistory ErrForbidden, got %v", err)
	}
	if resp, _ := env.doJSON(http.MethodGet, "/api/v1/meetups/"+m.ID+"/messages", applicant.Tokens.AccessToken, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected HTTP 403 for GET messages while pending, got %d", resp.StatusCode)
	}
	if resp, _ := env.doJSON(http.MethodPost, "/api/v1/meetups/"+m.ID+"/messages", applicant.Tokens.AccessToken, map[string]string{"body": "hi"}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected HTTP 403 for POST messages while pending, got %d", resp.StatusCode)
	}
	if conn, resp, err := env.dialWS(m.ID, applicant.Tokens.AccessToken); err == nil {
		_ = conn.Close()
		t.Fatalf("expected WS upgrade denied for pending user")
	} else if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected WS HTTP 403 for pending user, got resp=%v err=%v", resp, err)
	}

	// Accept request -> now applicant gets exact venue and chat access.
	if _, err := env.requests.Accept(ctx, req.ID, creator.User.ID); err != nil {
		t.Fatalf("Accept request: %v", err)
	}
	viewAfter, err := env.meetups.GetByID(ctx, m.ID, applicant.User.ID)
	if err != nil {
		t.Fatalf("GetByID after accept: %v", err)
	}
	if viewAfter.ExactVenue == nil || viewAfter.ExactVenue.Name != defaultVenue().Name {
		t.Fatalf("expected accepted member to see exact venue, got %+v", viewAfter.ExactVenue)
	}
	hist, err := env.chat.ListHistory(ctx, m.ID, applicant.User.ID, nil, 50)
	if err != nil || len(hist) != 1 {
		t.Fatalf("expected accepted member to read 1 message, got len=%d err=%v", len(hist), err)
	}
	if _, err := env.chat.SendMessage(ctx, m.ID, applicant.User.ID, chat.SendMessageInput{Body: "Thanks for accepting!"}); err != nil {
		t.Fatalf("expected accepted member SendMessage to succeed, got %v", err)
	}
	conn, _, err := env.dialWS(m.ID, applicant.Tokens.AccessToken)
	if err != nil {
		t.Fatalf("expected accepted member WS connect to succeed, got %v", err)
	}
	_ = conn.Close()
}

// Rule 5: Rejected and pending users cannot access participant chat.
func TestAcceptance_05_RejectedAndPendingUsersDeniedChat(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_rp")
	pendingUser := env.registerUser("pending_rp")
	rejectedUser := env.registerUser("rejected_rp")

	m := env.createMeetup(creator.User.ID, domain.ModeApproval, 4)
	if _, err := env.requests.Create(ctx, m.ID, pendingUser.User.ID, "pending"); err != nil {
		t.Fatalf("create pending request: %v", err)
	}
	rejReq, err := env.requests.Create(ctx, m.ID, rejectedUser.User.ID, "to reject")
	if err != nil {
		t.Fatalf("create rejected request: %v", err)
	}
	if _, err := env.requests.Reject(ctx, rejReq.ID, creator.User.ID); err != nil {
		t.Fatalf("reject request: %v", err)
	}

	for _, tc := range []struct {
		name string
		user auth.AuthResult
	}{
		{"pending", pendingUser},
		{"rejected", rejectedUser},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := env.chat.AuthorizeSubscription(ctx, m.ID, tc.user.User.ID); !errors.Is(err, domain.ErrForbidden) {
				t.Fatalf("AuthorizeSubscription: want ErrForbidden, got %v", err)
			}
			if _, err := env.chat.ListHistory(ctx, m.ID, tc.user.User.ID, nil, 50); !errors.Is(err, domain.ErrForbidden) {
				t.Fatalf("ListHistory: want ErrForbidden, got %v", err)
			}
			if _, err := env.chat.SendMessage(ctx, m.ID, tc.user.User.ID, chat.SendMessageInput{Body: "denied"}); !errors.Is(err, domain.ErrForbidden) {
				t.Fatalf("SendMessage: want ErrForbidden, got %v", err)
			}
			if resp, _ := env.doJSON(http.MethodGet, "/api/v1/meetups/"+m.ID+"/messages", tc.user.Tokens.AccessToken, nil); resp.StatusCode != http.StatusForbidden {
				t.Fatalf("GET messages HTTP: want 403, got %d", resp.StatusCode)
			}
			if conn, resp, err := env.dialWS(m.ID, tc.user.Tokens.AccessToken); err == nil {
				_ = conn.Close()
				t.Fatalf("WS upgrade should fail for %s user", tc.name)
			} else if resp == nil || resp.StatusCode != http.StatusForbidden {
				t.Fatalf("WS upgrade HTTP: want 403, got resp=%v err=%v", resp, err)
			}
			view, err := env.meetups.GetByID(ctx, m.ID, tc.user.User.ID)
			if err != nil {
				t.Fatalf("GetByID: %v", err)
			}
			if view.ExactVenue != nil {
				t.Fatalf("%s user must not see exact venue", tc.name)
			}
		})
	}
}

// Rule 6: Full and closed meetups reject joins.
func TestAcceptance_06_FullAndClosedMeetupsRejectJoins(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_fc")
	m1 := env.registerUser("member_fc_1")
	m2 := env.registerUser("member_fc_2")

	// Full open meetup.
	fullOpen := env.createMeetup(creator.User.ID, domain.ModeOpen, 2)
	if _, _, err := env.meetups.JoinOpen(ctx, fullOpen.ID, m1.User.ID); err != nil {
		t.Fatalf("join m1: %v", err)
	}
	if _, _, err := env.meetups.JoinOpen(ctx, fullOpen.ID, m2.User.ID); !errors.Is(err, domain.ErrMeetupFull) {
		t.Fatalf("full open join: want ErrMeetupFull, got %v", err)
	}
	if resp, _ := env.doJSON(http.MethodPost, "/api/v1/meetups/"+fullOpen.ID+"/join", m2.Tokens.AccessToken, nil); resp.StatusCode != http.StatusConflict {
		t.Fatalf("full open HTTP join: want 409, got %d", resp.StatusCode)
	}

	// Full approval meetup rejects new join request.
	fullApp := env.createMeetup(creator.User.ID, domain.ModeApproval, 2)
	req1, err := env.requests.Create(ctx, fullApp.ID, m1.User.ID, "please")
	if err != nil {
		t.Fatalf("create req1: %v", err)
	}
	if _, err := env.requests.Accept(ctx, req1.ID, creator.User.ID); err != nil {
		t.Fatalf("accept req1: %v", err)
	}
	if _, err := env.requests.Create(ctx, fullApp.ID, m2.User.ID, "late"); !errors.Is(err, domain.ErrMeetupFull) {
		t.Fatalf("full approval request: want ErrMeetupFull, got %v", err)
	}

	// Closed open meetup rejects joins.
	closedOpen := env.createMeetup(creator.User.ID, domain.ModeOpen, 4)
	if _, err := env.meetups.Close(ctx, closedOpen.ID, creator.User.ID); err != nil {
		t.Fatalf("close open meetup: %v", err)
	}
	if _, _, err := env.meetups.JoinOpen(ctx, closedOpen.ID, m1.User.ID); !errors.Is(err, domain.ErrMeetupClosed) {
		t.Fatalf("closed open join: want ErrMeetupClosed, got %v", err)
	}
	if resp, _ := env.doJSON(http.MethodPost, "/api/v1/meetups/"+closedOpen.ID+"/join", m1.Tokens.AccessToken, nil); resp.StatusCode != http.StatusConflict {
		t.Fatalf("closed open HTTP join: want 409, got %d", resp.StatusCode)
	}

	// Closed approval meetup rejects new join requests.
	closedApp := env.createMeetup(creator.User.ID, domain.ModeApproval, 4)
	if _, err := env.meetups.Close(ctx, closedApp.ID, creator.User.ID); err != nil {
		t.Fatalf("close approval meetup: %v", err)
	}
	if _, err := env.requests.Create(ctx, closedApp.ID, m1.User.ID, "after close"); !errors.Is(err, domain.ErrMeetupClosed) {
		t.Fatalf("closed approval request: want ErrMeetupClosed, got %v", err)
	}
}

// Rule 7: Closing expires pending requests and prevents new messages.
func TestAcceptance_07_ClosingExpiresPendingAndBlocksMessages(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_close")
	member := env.registerUser("member_close")
	p1 := env.registerUser("pending_close_1")
	p2 := env.registerUser("pending_close_2")

	m := env.createMeetup(creator.User.ID, domain.ModeApproval, 6)
	memberReq, err := env.requests.Create(ctx, m.ID, member.User.ID, "let me in")
	if err != nil {
		t.Fatalf("member request: %v", err)
	}
	if _, err := env.requests.Accept(ctx, memberReq.ID, creator.User.ID); err != nil {
		t.Fatalf("accept member: %v", err)
	}
	req1, err := env.requests.Create(ctx, m.ID, p1.User.ID, "pending 1")
	if err != nil {
		t.Fatalf("p1 request: %v", err)
	}
	req2, err := env.requests.Create(ctx, m.ID, p2.User.ID, "pending 2")
	if err != nil {
		t.Fatalf("p2 request: %v", err)
	}

	closed, err := env.meetups.Close(ctx, m.ID, creator.User.ID)
	if err != nil {
		t.Fatalf("Close meetup: %v", err)
	}
	if closed.Status != domain.MeetupClosed || closed.ClosedAt == nil {
		t.Fatalf("expected closed status with closed_at set, got status=%s closed_at=%v", closed.Status, closed.ClosedAt)
	}

	for _, id := range []string{req1.ID, req2.ID} {
		got, err := env.store.GetJoinRequest(ctx, id)
		if err != nil {
			t.Fatalf("GetJoinRequest(%s): %v", id, err)
		}
		if got.Status != domain.RequestExpired {
			t.Fatalf("expected request %s to be expired, got %s", id, got.Status)
		}
		if _, err := env.requests.Accept(ctx, id, creator.User.ID); err == nil {
			t.Fatalf("expected accepting expired request %s to fail", id)
		}
	}

	// Creator and member cannot send new messages after closure.
	for _, u := range []auth.AuthResult{creator, member} {
		if _, err := env.chat.SendMessage(ctx, m.ID, u.User.ID, chat.SendMessageInput{Body: "after close"}); !errors.Is(err, domain.ErrMeetupClosed) {
			t.Fatalf("expected SendMessage ErrMeetupClosed for %s, got %v", u.User.ID, err)
		}
		if resp, _ := env.doJSON(http.MethodPost, "/api/v1/meetups/"+m.ID+"/messages", u.Tokens.AccessToken, map[string]string{"body": "after close"}); resp.StatusCode != http.StatusConflict {
			t.Fatalf("expected HTTP 409 for POST message on closed meetup, got %d", resp.StatusCode)
		}
	}
}

// Rule 8: Public discovery API never returns exact venue coordinates.
func TestAcceptance_08_PublicDiscoveryNeverLeaksExactVenue(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_priv")
	viewer := env.registerUser("viewer_priv")

	exact := defaultVenue()
	m := env.createMeetup(creator.User.ID, domain.ModeOpen, 5)

	// Service-level Nearby check.
	items, err := env.meetups.Nearby(ctx, viewer.User.ID, meetups.NearbyQuery{
		Lng:      exact.Point.Coordinates[0],
		Lat:      exact.Point.Coordinates[1],
		RadiusKm: 5,
	})
	if err != nil {
		t.Fatalf("Nearby: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 nearby meetup, got %d", len(items))
	}
	if items[0].ExactVenue != nil {
		t.Fatalf("Nearby returned non-nil ExactVenue: %+v", items[0].ExactVenue)
	}
	pubCoords := items[0].PublicLocation.Point.Coordinates
	if len(pubCoords) != 2 {
		t.Fatalf("expected 2 public coordinates, got %v", pubCoords)
	}
	if pubCoords[0] == exact.Point.Coordinates[0] && pubCoords[1] == exact.Point.Coordinates[1] {
		t.Fatalf("public coordinates matched exact venue coordinates verbatim: %v", pubCoords)
	}

	// HTTP GET /api/v1/meetups/nearby raw JSON check.
	path := fmt.Sprintf("/api/v1/meetups/nearby?lat=%f&lng=%f&radius_km=5", exact.Point.Coordinates[1], exact.Point.Coordinates[0])
	resp, rawBody := env.doJSON(http.MethodGet, path, viewer.Tokens.AccessToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET nearby status=%d body=%s", resp.StatusCode, string(rawBody))
	}
	bodyStr := string(rawBody)
	forbiddenSubstrings := []string{
		"exact_venue",
		exact.Name,
		exact.Address,
		exact.Notes,
		fmt.Sprintf("%.6f", exact.Point.Coordinates[0]),
		fmt.Sprintf("%.6f", exact.Point.Coordinates[1]),
	}
	for _, needle := range forbiddenSubstrings {
		if strings.Contains(bodyStr, needle) {
			t.Fatalf("public discovery response leaked %q: %s", needle, bodyStr)
		}
	}

	// Non-member GET /api/v1/meetups/{id} also must not leak exact venue.
	resp, rawDetail := env.doJSON(http.MethodGet, "/api/v1/meetups/"+m.ID, viewer.Tokens.AccessToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET detail status=%d", resp.StatusCode)
	}
	for _, needle := range forbiddenSubstrings {
		if strings.Contains(string(rawDetail), needle) {
			t.Fatalf("non-member detail response leaked %q: %s", needle, string(rawDetail))
		}
	}

	// Transient discovery event payload must also omit exact venue.
	for _, ev := range env.publisher.Events() {
		if ev.Event.Type == domain.EventMeetupCreated {
			rawEv, _ := json.Marshal(ev.Event.Payload)
			for _, needle := range forbiddenSubstrings {
				if strings.Contains(string(rawEv), needle) {
					t.Fatalf("meetup.created event leaked %q: %s", needle, string(rawEv))
				}
			}
		}
	}

	// Push notification payload sanitization strips exact coordinates & venue keys.
	dev, err := env.notifs.RegisterDevice(ctx, viewer.User.ID, notifications.RegisterDeviceInput{
		Token:    "tok_priv_check_123",
		Platform: "ios",
	})
	if err != nil {
		t.Fatalf("RegisterDevice: %v", err)
	}
	_ = dev
	if err := env.notifs.NotifyUsers(ctx, []string{viewer.User.ID}, notifications.PushMessage{
		Title:    "Update",
		Body:     "Check app",
		Event:    domain.EventMeetupCreated,
		MeetupID: m.ID,
		Data: map[string]string{
			"meetup_id":   m.ID,
			"lat":         "12.971891",
			"lng":         "77.641234",
			"exact_venue": exact.Name,
			"address":     exact.Address,
		},
	}); err != nil {
		t.Fatalf("NotifyUsers: %v", err)
	}
	msgs := env.notifier.Messages()
	if len(msgs) != 1 {
		t.Fatalf("expected 1 push message, got %d", len(msgs))
	}
	for _, bannedKey := range []string{"lat", "lng", "exact_venue", "address"} {
		if _, leaked := msgs[0].Data[bannedKey]; leaked {
			t.Fatalf("notification leaked sensitive key %q", bannedKey)
		}
	}
}

// Rule 9: Blocked users cannot interact through meetup discovery, requests, joins, or chat.
func TestAcceptance_09_BlockedUsersCannotInteract(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_blk")
	other := env.registerUser("other_blk")
	third := env.registerUser("third_blk")
	exact := defaultVenue()

	openM := env.createMeetup(creator.User.ID, domain.ModeOpen, 5)
	appM := env.createMeetup(creator.User.ID, domain.ModeApproval, 5)

	// Block creator -> other. Verify bilateral enforcement in both directions.
	if _, err := env.safety.BlockUser(ctx, creator.User.ID, other.User.ID); err != nil {
		t.Fatalf("BlockUser: %v", err)
	}

	// Discovery excluded for both parties.
	nearbyOther, err := env.meetups.Nearby(ctx, other.User.ID, meetups.NearbyQuery{
		Lng: exact.Point.Coordinates[0], Lat: exact.Point.Coordinates[1], RadiusKm: 5,
	})
	if err != nil {
		t.Fatalf("Nearby other: %v", err)
	}
	if len(nearbyOther) != 0 {
		t.Fatalf("blocked user discovered creator's meetups: %+v", nearbyOther)
	}

	// Non-member meetup detail & public profile denied.
	if _, err := env.meetups.GetByID(ctx, openM.ID, other.User.ID); !errors.Is(err, domain.ErrBlocked) {
		t.Fatalf("GetByID blocked: want ErrBlocked, got %v", err)
	}
	if _, err := env.users.GetPublicProfile(ctx, other.User.ID, creator.User.ID); !errors.Is(err, domain.ErrBlocked) {
		t.Fatalf("GetPublicProfile blocked: want ErrBlocked, got %v", err)
	}
	if _, err := env.users.GetPublicProfile(ctx, creator.User.ID, other.User.ID); !errors.Is(err, domain.ErrBlocked) {
		t.Fatalf("GetPublicProfile reverse blocked: want ErrBlocked, got %v", err)
	}

	// Open join denied.
	if _, _, err := env.meetups.JoinOpen(ctx, openM.ID, other.User.ID); !errors.Is(err, domain.ErrBlocked) {
		t.Fatalf("JoinOpen blocked: want ErrBlocked, got %v", err)
	}

	// Approval request denied.
	if _, err := env.requests.Create(ctx, appM.ID, other.User.ID, "hi"); !errors.Is(err, domain.ErrBlocked) {
		t.Fatalf("Request Create blocked: want ErrBlocked, got %v", err)
	}

	// Reverse block (third blocks creator): third also cannot discover, join, or request.
	if _, err := env.safety.BlockUser(ctx, third.User.ID, creator.User.ID); err != nil {
		t.Fatalf("reverse BlockUser: %v", err)
	}
	nearbyThird, _ := env.meetups.Nearby(ctx, third.User.ID, meetups.NearbyQuery{
		Lng: exact.Point.Coordinates[0], Lat: exact.Point.Coordinates[1], RadiusKm: 5,
	})
	if len(nearbyThird) != 0 {
		t.Fatalf("reverse-blocking user still discovered creator's meetups")
	}
	if _, _, err := env.meetups.JoinOpen(ctx, openM.ID, third.User.ID); !errors.Is(err, domain.ErrBlocked) {
		t.Fatalf("reverse JoinOpen blocked: want ErrBlocked, got %v", err)
	}
	if _, err := env.requests.Create(ctx, appM.ID, third.User.ID, "hi"); !errors.Is(err, domain.ErrBlocked) {
		t.Fatalf("reverse Request Create blocked: want ErrBlocked, got %v", err)
	}

	// Block created AFTER pending request blocks acceptance.
	lateUser := env.registerUser("late_blk")
	lateReq, err := env.requests.Create(ctx, appM.ID, lateUser.User.ID, "before block")
	if err != nil {
		t.Fatalf("lateReq create: %v", err)
	}
	if _, err := env.safety.BlockUser(ctx, creator.User.ID, lateUser.User.ID); err != nil {
		t.Fatalf("block lateUser: %v", err)
	}
	if _, err := env.requests.Accept(ctx, lateReq.ID, creator.User.ID); !errors.Is(err, domain.ErrBlocked) {
		t.Fatalf("accept after block: want ErrBlocked, got %v", err)
	}

	// Chat enforcement when a block happens AFTER joining.
	joinedUser := env.registerUser("joined_blk")
	if _, _, err := env.meetups.JoinOpen(ctx, openM.ID, joinedUser.User.ID); err != nil {
		t.Fatalf("joinedUser join: %v", err)
	}
	if _, err := env.chat.SendMessage(ctx, openM.ID, joinedUser.User.ID, chat.SendMessageInput{Body: "before block"}); err != nil {
		t.Fatalf("send before block: %v", err)
	}
	if _, err := env.safety.BlockUser(ctx, creator.User.ID, joinedUser.User.ID); err != nil {
		t.Fatalf("block joinedUser: %v", err)
	}
	if _, err := env.chat.SendMessage(ctx, openM.ID, joinedUser.User.ID, chat.SendMessageInput{Body: "after block"}); !errors.Is(err, domain.ErrBlocked) {
		t.Fatalf("chat SendMessage after block: want ErrBlocked, got %v", err)
	}
	creatorHist, err := env.chat.ListHistory(ctx, openM.ID, creator.User.ID, nil, 50)
	if err != nil {
		t.Fatalf("creator ListHistory: %v", err)
	}
	if len(creatorHist) != 0 {
		t.Fatalf("expected creator chat history to filter out blocked user's messages, got %d", len(creatorHist))
	}

	// Participant-to-participant block filters live hub broadcast and history.
	pA := env.registerUser("part_a_blk")
	pB := env.registerUser("part_b_blk")
	if _, _, err := env.meetups.JoinOpen(ctx, openM.ID, pA.User.ID); err != nil {
		t.Fatalf("pA join: %v", err)
	}
	if _, _, err := env.meetups.JoinOpen(ctx, openM.ID, pB.User.ID); err != nil {
		t.Fatalf("pB join: %v", err)
	}
	if _, err := env.safety.BlockUser(ctx, pA.User.ID, pB.User.ID); err != nil {
		t.Fatalf("pA block pB: %v", err)
	}
	subA := env.hub.Subscribe(openM.ID, pA.User.ID, nil)
	subCreator := env.hub.Subscribe(openM.ID, creator.User.ID, nil)
	defer env.hub.Unsubscribe(subA)
	defer env.hub.Unsubscribe(subCreator)

	if _, err := env.chat.SendMessage(ctx, openM.ID, pB.User.ID, chat.SendMessageInput{Body: "from pB"}); err != nil {
		t.Fatalf("pB send: %v", err)
	}
	select {
	case <-subCreator.Messages():
	case <-time.After(time.Second):
		t.Fatalf("expected unblocked creator to receive pB's message")
	}
	select {
	case msg := <-subA.Messages():
		t.Fatalf("blocked participant pA received live message from pB: %s", string(msg))
	case <-time.After(50 * time.Millisecond):
	}
	histA, err := env.chat.ListHistory(ctx, openM.ID, pA.User.ID, nil, 50)
	if err != nil {
		t.Fatalf("histA: %v", err)
	}
	for _, msg := range histA {
		if msg.SenderID == pB.User.ID {
			t.Fatalf("pA history included message from blocked participant pB")
		}
	}
}

// Rule 10: Participants other than the creator can leave.
func TestAcceptance_10_NonCreatorParticipantCanLeave(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_leave")
	member1 := env.registerUser("member_leave_1")
	member2 := env.registerUser("member_leave_2")

	m := env.createMeetup(creator.User.ID, domain.ModeOpen, 2)
	if _, _, err := env.meetups.JoinOpen(ctx, m.ID, member1.User.ID); err != nil {
		t.Fatalf("member1 join: %v", err)
	}

	leftView, err := env.meetups.Leave(ctx, m.ID, member1.User.ID)
	if err != nil {
		t.Fatalf("member1 leave: %v", err)
	}
	if leftView.ParticipantCount != 1 {
		t.Fatalf("expected participant_count=1 after leave, got %d", leftView.ParticipantCount)
	}
	if leftView.ExactVenue != nil {
		t.Fatalf("leave response must not expose exact venue after leaving")
	}
	if ok, _ := env.participants.IsMember(ctx, m.ID, member1.User.ID); ok {
		t.Fatalf("member1 should no longer be a member after leaving")
	}
	if _, err := env.chat.ListHistory(ctx, m.ID, member1.User.ID, nil, 50); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("former member should lose chat access, got %v", err)
	}

	// Freed slot can now be taken by member2.
	joined2, _, err := env.meetups.JoinOpen(ctx, m.ID, member2.User.ID)
	if err != nil {
		t.Fatalf("member2 join freed slot failed: %v", err)
	}
	if joined2.ParticipantCount != 2 {
		t.Fatalf("expected participant_count=2, got %d", joined2.ParticipantCount)
	}
}

// Rule 11: Chat history is available after reconnect.
func TestAcceptance_11_ChatHistoryAvailableAfterReconnect(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_reconn")
	member := env.registerUser("member_reconn")

	m := env.createMeetup(creator.User.ID, domain.ModeOpen, 4)
	if _, _, err := env.meetups.JoinOpen(ctx, m.ID, member.User.ID); err != nil {
		t.Fatalf("member join: %v", err)
	}

	wsMember, _, err := env.dialWS(m.ID, member.Tokens.AccessToken)
	if err != nil {
		t.Fatalf("initial member WS dial: %v", err)
	}
	msg1, err := env.chat.SendMessage(ctx, m.ID, creator.User.ID, chat.SendMessageInput{Body: "First message"})
	if err != nil {
		t.Fatalf("send msg1: %v", err)
	}

	// Simulate brief live receipt, then disconnect member.
	_ = wsMember.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := wsMember.ReadMessage(); err != nil {
		t.Fatalf("member expected live msg1: %v", err)
	}
	_ = wsMember.Close()

	// Send missed messages while member is offline.
	time.Sleep(5 * time.Millisecond)
	msg2, err := env.chat.SendMessage(ctx, m.ID, creator.User.ID, chat.SendMessageInput{Body: "Missed while offline #1"})
	if err != nil {
		t.Fatalf("send msg2: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	msg3, err := env.chat.SendMessage(ctx, m.ID, creator.User.ID, chat.SendMessageInput{Type: domain.MessageSticker, StickerID: "chai"})
	if err != nil {
		t.Fatalf("send msg3: %v", err)
	}

	// Reconnect WS and recover missed messages via REST history API.
	wsReconn, _, err := env.dialWS(m.ID, member.Tokens.AccessToken)
	if err != nil {
		t.Fatalf("reconnect member WS dial: %v", err)
	}
	defer wsReconn.Close()

	since := url.QueryEscape(msg1.CreatedAt.UTC().Format(time.RFC3339Nano))
	resp, rawMissed := env.doJSON(http.MethodGet, "/api/v1/meetups/"+m.ID+"/messages?since="+since, member.Tokens.AccessToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET missed messages status=%d body=%s", resp.StatusCode, string(rawMissed))
	}
	var missed struct {
		Messages []domain.Message `json:"messages"`
	}
	if err := json.Unmarshal(rawMissed, &missed); err != nil {
		t.Fatalf("unmarshal missed: %v", err)
	}
	if len(missed.Messages) != 2 || missed.Messages[0].ID != msg2.ID || missed.Messages[1].ID != msg3.ID {
		t.Fatalf("expected missed messages [%s, %s], got %+v", msg2.ID, msg3.ID, missed.Messages)
	}

	// Full history also intact in chronological order.
	resp, rawAll := env.doJSON(http.MethodGet, "/api/v1/meetups/"+m.ID+"/messages", member.Tokens.AccessToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET full history status=%d", resp.StatusCode)
	}
	var all struct {
		Messages []domain.Message `json:"messages"`
	}
	if err := json.Unmarshal(rawAll, &all); err != nil {
		t.Fatalf("unmarshal all: %v", err)
	}
	if len(all.Messages) != 3 || all.Messages[0].ID != msg1.ID || all.Messages[2].ID != msg3.ID {
		t.Fatalf("expected 3 messages in chronological order, got %+v", all.Messages)
	}
}

// Rule 12: Report and moderation controls work; only moderators can review reports.
func TestAcceptance_12_ReportsAndModeratorOnlyReview(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	reporter := env.registerUser("reporter_mod")
	target := env.registerUser("target_mod")
	mod := env.createModerator("moderator_1")

	// Public registration must never grant moderator role.
	if reporter.User.Role != domain.RoleUser {
		t.Fatalf("expected registered user role=user, got %s", reporter.User.Role)
	}

	m := env.createMeetup(target.User.ID, domain.ModeOpen, 4)

	// Unauthenticated admin access returns 401.
	if resp, _ := env.doJSON(http.MethodGet, "/api/v1/admin/reports", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth GET /admin/reports: want 401, got %d", resp.StatusCode)
	}

	// Self-report rejected.
	if resp, _ := env.doJSON(http.MethodPost, "/api/v1/reports", reporter.Tokens.AccessToken, safety.SubmitReportInput{
		TargetType: "user",
		TargetID:   reporter.User.ID,
		Reason:     "self test",
	}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("self report: want 400, got %d", resp.StatusCode)
	}

	// Valid report submitted by regular user starts open and does NOT punish target.
	resp, rawReport := env.doJSON(http.MethodPost, "/api/v1/reports", reporter.Tokens.AccessToken, safety.SubmitReportInput{
		TargetType: "meetup",
		TargetID:   m.ID,
		Reason:     "Suspicious venue details",
		Details:    "Please check this listing.",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /reports: want 201, got %d body=%s", resp.StatusCode, string(rawReport))
	}
	var created domain.Report
	if err := json.Unmarshal(rawReport, &created); err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if created.Status != domain.ReportOpen {
		t.Fatalf("expected new report status=open, got %s", created.Status)
	}

	// Unverified report must not auto-close meetup or delete user.
	stillActive, err := env.meetups.GetByID(ctx, m.ID, target.User.ID)
	if err != nil || stillActive.Status != domain.MeetupActive {
		t.Fatalf("unverified report must not close meetup: status=%s err=%v", stillActive.Status, err)
	}

	// Non-moderator denied all admin report endpoints.
	if resp, _ := env.doJSON(http.MethodGet, "/api/v1/admin/reports", reporter.Tokens.AccessToken, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("regular user GET /admin/reports: want 403, got %d", resp.StatusCode)
	}
	if resp, _ := env.doJSON(http.MethodGet, "/api/v1/admin/reports/"+created.ID, reporter.Tokens.AccessToken, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("regular user GET /admin/reports/{id}: want 403, got %d", resp.StatusCode)
	}
	if resp, _ := env.doJSON(http.MethodPatch, "/api/v1/admin/reports/"+created.ID, reporter.Tokens.AccessToken, safety.ReviewReportInput{
		Status:         domain.ReportResolved,
		ModeratorNotes: "trying to self-resolve",
	}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("regular user PATCH /admin/reports/{id}: want 403, got %d", resp.StatusCode)
	}

	// Moderator can list, view, and review reports.
	resp, rawList := env.doJSON(http.MethodGet, "/api/v1/admin/reports?status=open", mod.Tokens.AccessToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("moderator GET /admin/reports: want 200, got %d", resp.StatusCode)
	}
	var listRes struct {
		Reports []domain.Report `json:"reports"`
	}
	if err := json.Unmarshal(rawList, &listRes); err != nil || len(listRes.Reports) != 1 {
		t.Fatalf("expected 1 open report, got len=%d err=%v", len(listRes.Reports), err)
	}
	if resp, _ := env.doJSON(http.MethodGet, "/api/v1/admin/reports/"+created.ID, mod.Tokens.AccessToken, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("moderator GET /admin/reports/{id}: want 200, got %d", resp.StatusCode)
	}
	resp, rawReviewed := env.doJSON(http.MethodPatch, "/api/v1/admin/reports/"+created.ID, mod.Tokens.AccessToken, safety.ReviewReportInput{
		Status:         domain.ReportResolved,
		ModeratorNotes: "Verified public cafe venue.",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("moderator PATCH /admin/reports/{id}: want 200, got %d body=%s", resp.StatusCode, string(rawReviewed))
	}
	var reviewed domain.Report
	if err := json.Unmarshal(rawReviewed, &reviewed); err != nil {
		t.Fatalf("unmarshal reviewed: %v", err)
	}
	if reviewed.Status != domain.ReportResolved || reviewed.ReviewedBy != mod.User.ID {
		t.Fatalf("unexpected reviewed report state: %+v", reviewed)
	}
}

// Rule 13: Creator disconnect does not close an active meetup.
func TestAcceptance_13_CreatorDisconnectDoesNotCloseMeetup(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_disc")
	member := env.registerUser("member_disc")
	lateJoiner := env.registerUser("late_disc")

	m := env.createMeetup(creator.User.ID, domain.ModeOpen, 4)
	if _, _, err := env.meetups.JoinOpen(ctx, m.ID, member.User.ID); err != nil {
		t.Fatalf("member join: %v", err)
	}

	wsCreator, _, err := env.dialWS(m.ID, creator.Tokens.AccessToken)
	if err != nil {
		t.Fatalf("creator WS dial: %v", err)
	}
	if err := wsCreator.WriteJSON(chat.SendMessageInput{Body: "BRB phone dying"}); err != nil {
		t.Fatalf("creator WS write: %v", err)
	}
	// Wait briefly for message persistence before abrupt disconnect.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		hist, _ := env.chat.ListHistory(ctx, m.ID, member.User.ID, nil, 10)
		if len(hist) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	_ = wsCreator.Close()

	// Wait for ReadPump cleanup to unsubscribe creator.
	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) && env.hub.ClientCount(m.ID) > 0 {
		time.Sleep(10 * time.Millisecond)
	}

	got, err := env.meetups.GetByID(ctx, m.ID, member.User.ID)
	if err != nil {
		t.Fatalf("GetByID after creator disconnect: %v", err)
	}
	if got.Status != domain.MeetupActive || got.ClosedAt != nil {
		t.Fatalf("creator disconnect must not close meetup, got status=%s closed_at=%v", got.Status, got.ClosedAt)
	}
	if _, err := env.chat.SendMessage(ctx, m.ID, member.User.ID, chat.SendMessageInput{Body: "Still active!"}); err != nil {
		t.Fatalf("member should still send messages after creator disconnect: %v", err)
	}
	if _, _, err := env.meetups.JoinOpen(ctx, m.ID, lateJoiner.User.ID); err != nil {
		t.Fatalf("new user should still join active meetup after creator disconnect: %v", err)
	}
}

// Rule 14: Users under 18 cannot register.
func TestAcceptance_14_UnderageCannotRegister(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	fixedToday := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	env.setNow(fixedToday)

	cases := []struct {
		name       string
		dob        string
		wantErr    error
		wantStatus int
	}{
		{"turns_18_tomorrow", "2008-12-30", domain.ErrUnderage, http.StatusForbidden},
		{"child_10_years_old", "2016-05-01", domain.ErrUnderage, http.StatusForbidden},
		{"future_dob", "2027-01-01", domain.ErrValidation, http.StatusBadRequest},
		{"invalid_format", "15-06-2000", domain.ErrValidation, http.StatusBadRequest},
		{"exactly_18_today", "2008-12-29", nil, http.StatusCreated},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			email := fmt.Sprintf("age_%s@example.com", tc.name)
			_, err := env.auth.Register(ctx, auth.RegisterInput{
				Email:       email,
				Password:    "StrongPass!123",
				DisplayName: tc.name,
				DateOfBirth: tc.dob,
			})
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("service Register(%s): want %v, got %v", tc.dob, tc.wantErr, err)
				}
			} else if err != nil {
				t.Fatalf("service Register(%s): unexpected error %v", tc.dob, err)
			}

			// Verify HTTP status mapping using distinct email.
			resp, _ := env.doJSON(http.MethodPost, "/api/v1/auth/register", "", auth.RegisterInput{
				Email:       "http_" + email,
				Password:    "StrongPass!123",
				DisplayName: tc.name,
				DateOfBirth: tc.dob,
			})
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("HTTP register(%s): want %d, got %d", tc.dob, tc.wantStatus, resp.StatusCode)
			}
		})
	}
}

// Rule 15: A creator cannot leave without closing the meetup.
func TestAcceptance_15_CreatorCannotLeaveWithoutClosing(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_noleave")
	member := env.registerUser("member_noleave")

	m := env.createMeetup(creator.User.ID, domain.ModeOpen, 4)
	if _, _, err := env.meetups.JoinOpen(ctx, m.ID, member.User.ID); err != nil {
		t.Fatalf("member join: %v", err)
	}

	if _, err := env.meetups.Leave(ctx, m.ID, creator.User.ID); !errors.Is(err, domain.ErrCreatorMustClose) {
		t.Fatalf("creator Leave: want ErrCreatorMustClose, got %v", err)
	}
	if resp, _ := env.doJSON(http.MethodPost, "/api/v1/meetups/"+m.ID+"/leave", creator.Tokens.AccessToken, nil); resp.StatusCode != http.StatusConflict {
		t.Fatalf("creator HTTP leave: want 409, got %d", resp.StatusCode)
	}

	got, err := env.meetups.GetByID(ctx, m.ID, creator.User.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != domain.MeetupActive || got.ParticipantCount != 2 {
		t.Fatalf("meetup state altered after failed creator leave: status=%s count=%d", got.Status, got.ParticipantCount)
	}
	if ok, _ := env.participants.IsMember(ctx, m.ID, creator.User.ID); !ok {
		t.Fatalf("creator must remain a member")
	}
}

// Rule 16: Members can read chat history and exact venue details after closure.
func TestAcceptance_16_MembersRetainHistoryAndVenueAfterClosure(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_postclose")
	member := env.registerUser("member_postclose")
	outsider := env.registerUser("outsider_postclose")

	m := env.createMeetup(creator.User.ID, domain.ModeOpen, 4)
	if _, _, err := env.meetups.JoinOpen(ctx, m.ID, member.User.ID); err != nil {
		t.Fatalf("member join: %v", err)
	}
	msg1, err := env.chat.SendMessage(ctx, m.ID, creator.User.ID, chat.SendMessageInput{Body: "See you at Table 7"})
	if err != nil {
		t.Fatalf("send msg1: %v", err)
	}
	msg2, err := env.chat.SendMessage(ctx, m.ID, member.User.ID, chat.SendMessageInput{Body: "On my way!"})
	if err != nil {
		t.Fatalf("send msg2: %v", err)
	}

	if _, err := env.meetups.Close(ctx, m.ID, creator.User.ID); err != nil {
		t.Fatalf("close meetup: %v", err)
	}

	exact := defaultVenue()
	for _, u := range []auth.AuthResult{creator, member} {
		view, err := env.meetups.GetByID(ctx, m.ID, u.User.ID)
		if err != nil {
			t.Fatalf("GetByID closed meetup for %s: %v", u.User.ID, err)
		}
		if view.Status != domain.MeetupClosed {
			t.Fatalf("expected closed status, got %s", view.Status)
		}
		if view.ExactVenue == nil || view.ExactVenue.Address != exact.Address || view.ExactVenue.Name != exact.Name {
			t.Fatalf("member %s lost exact venue details after closure: %+v", u.User.ID, view.ExactVenue)
		}
		hist, err := env.chat.ListHistory(ctx, m.ID, u.User.ID, nil, 50)
		if err != nil {
			t.Fatalf("ListHistory closed meetup for %s: %v", u.User.ID, err)
		}
		if len(hist) != 2 || hist[0].ID != msg1.ID || hist[1].ID != msg2.ID {
			t.Fatalf("member %s expected 2 historical messages after closure, got %+v", u.User.ID, hist)
		}
	}

	// Outsiders still cannot read exact venue or chat history on a closed meetup.
	outsiderView, err := env.meetups.GetByID(ctx, m.ID, outsider.User.ID)
	if err != nil {
		t.Fatalf("GetByID outsider: %v", err)
	}
	if outsiderView.ExactVenue != nil {
		t.Fatalf("outsider must not see exact venue on closed meetup")
	}
	if _, err := env.chat.ListHistory(ctx, m.ID, outsider.User.ID, nil, 50); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("outsider ListHistory on closed meetup: want ErrForbidden, got %v", err)
	}
}

// Rule 17: Account deletion removes profile and messages and closes active meetups.
func TestAcceptance_17_AccountDeletionCascade(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_del")
	member := env.registerUser("member_del")
	applicant := env.registerUser("applicant_del")

	openM := env.createMeetup(creator.User.ID, domain.ModeOpen, 4)
	appM := env.createMeetup(creator.User.ID, domain.ModeApproval, 4)

	if _, _, err := env.meetups.JoinOpen(ctx, openM.ID, member.User.ID); err != nil {
		t.Fatalf("member join: %v", err)
	}
	pendingReq, err := env.requests.Create(ctx, appM.ID, applicant.User.ID, "waiting")
	if err != nil {
		t.Fatalf("applicant request: %v", err)
	}

	if _, err := env.chat.SendMessage(ctx, openM.ID, creator.User.ID, chat.SendMessageInput{Body: "creator secret message"}); err != nil {
		t.Fatalf("creator open msg: %v", err)
	}
	memberMsg, err := env.chat.SendMessage(ctx, openM.ID, member.User.ID, chat.SendMessageInput{Body: "member message stays"})
	if err != nil {
		t.Fatalf("member open msg: %v", err)
	}
	if _, err := env.chat.SendMessage(ctx, appM.ID, creator.User.ID, chat.SendMessageInput{Body: "creator approval msg"}); err != nil {
		t.Fatalf("creator app msg: %v", err)
	}

	if _, err := env.notifs.RegisterDevice(ctx, creator.User.ID, notifications.RegisterDeviceInput{
		Token:    "tok_creator_del",
		Platform: "android",
	}); err != nil {
		t.Fatalf("register device: %v", err)
	}
	if _, err := env.safety.BlockUser(ctx, creator.User.ID, applicant.User.ID); err != nil {
		t.Fatalf("block applicant: %v", err)
	}

	// Execute account deletion via HTTP endpoint.
	resp, rawDel := env.doJSON(http.MethodDelete, "/api/v1/users/me", creator.Tokens.AccessToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /users/me: want 200, got %d body=%s", resp.StatusCode, string(rawDel))
	}

	// Profile removed everywhere.
	if _, err := env.users.GetMe(ctx, creator.User.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted GetMe: want ErrNotFound, got %v", err)
	}
	if _, err := env.users.GetPublicProfile(ctx, member.User.ID, creator.User.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted GetPublicProfile: want ErrNotFound, got %v", err)
	}
	if _, err := env.auth.Login(ctx, auth.LoginInput{Email: creator.User.Email, Password: "StrongPass!123"}); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("deleted Login: want ErrUnauthorized, got %v", err)
	}
	if _, err := env.auth.Refresh(ctx, creator.Tokens.RefreshToken); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("deleted Refresh: want ErrUnauthorized, got %v", err)
	}

	// Both active meetups closed and pending request expired.
	for _, mid := range []string{openM.ID, appM.ID} {
		gm, err := env.store.GetMeetup(ctx, mid)
		if err != nil {
			t.Fatalf("GetMeetup(%s): %v", mid, err)
		}
		if gm.Status != domain.MeetupClosed || gm.ClosedAt == nil {
			t.Fatalf("expected meetup %s closed on creator deletion, got %s", mid, gm.Status)
		}
	}
	gotReq, err := env.store.GetJoinRequest(ctx, pendingReq.ID)
	if err != nil || gotReq.Status != domain.RequestExpired {
		t.Fatalf("expected pending request expired, got status=%s err=%v", gotReq.Status, err)
	}

	// Creator's messages removed while surviving member's message remains.
	openMsgs, err := env.chat.ListHistory(ctx, openM.ID, member.User.ID, nil, 50)
	if err != nil {
		t.Fatalf("member ListHistory after creator deletion: %v", err)
	}
	if len(openMsgs) != 1 || openMsgs[0].ID != memberMsg.ID {
		t.Fatalf("expected only surviving member message [%s], got %+v", memberMsg.ID, openMsgs)
	}
	appMsgs, err := env.store.ListMessages(ctx, appM.ID, "", 50)
	if err != nil {
		t.Fatalf("store.ListMessages appM: %v", err)
	}
	if len(appMsgs) != 0 {
		t.Fatalf("expected creator messages deleted from appM, got %d", len(appMsgs))
	}

	// Surviving member keeps exact venue details on the closed meetup.
	survView, err := env.meetups.GetByID(ctx, openM.ID, member.User.ID)
	if err != nil || survView.ExactVenue == nil {
		t.Fatalf("expected surviving member to keep exact venue details, got view=%+v err=%v", survView, err)
	}

	// Device tokens and blocks involving deleted user are removed.
	devs, _ := env.store.ListDeviceTokensForUser(ctx, creator.User.ID)
	if len(devs) != 0 {
		t.Fatalf("expected deleted user's device tokens removed, got %d", len(devs))
	}
	blocked, _ := env.safety.IsBlockedBetween(ctx, creator.User.ID, applicant.User.ID)
	if blocked {
		t.Fatalf("expected blocks involving deleted user removed")
	}
}

// Rule 18: Reconfirmation prompts/confirmations do not silently close meetups.
func TestAcceptance_18_ReconfirmationDoesNotSilentlyClose(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	creator := env.registerUser("creator_conf")
	member := env.registerUser("member_conf")

	m := env.createMeetup(creator.User.ID, domain.ModeOpen, 4)
	if _, _, err := env.meetups.JoinOpen(ctx, m.ID, member.User.ID); err != nil {
		t.Fatalf("member join: %v", err)
	}
	initialConfirmed := m.LastConfirmedAt

	// Simulate a long-running meetup (48 hours elapsed).
	// Refresh tokens since access tokens expire after 15m.
	env.advanceNow(48 * time.Hour)
	creatorTokens, err := env.auth.Refresh(ctx, creator.Tokens.RefreshToken)
	if err != nil {
		t.Fatalf("refresh creator token after 48h: %v", err)
	}
	creator.Tokens = creatorTokens
	memberTokens, err := env.auth.Refresh(ctx, member.Tokens.RefreshToken)
	if err != nil {
		t.Fatalf("refresh member token after 48h: %v", err)
	}
	member.Tokens = memberTokens

	stillActive, err := env.meetups.GetByID(ctx, m.ID, member.User.ID)
	if err != nil {
		t.Fatalf("GetByID after 48h: %v", err)
	}
	if stillActive.Status != domain.MeetupActive || stillActive.ClosedAt != nil {
		t.Fatalf("long-running meetup must not silently close, got status=%s closed_at=%v", stillActive.Status, stillActive.ClosedAt)
	}

	// Non-creator cannot confirm.
	if _, err := env.meetups.Confirm(ctx, m.ID, member.User.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("non-creator Confirm: want ErrForbidden, got %v", err)
	}
	if resp, _ := env.doJSON(http.MethodPost, "/api/v1/meetups/"+m.ID+"/confirm", member.Tokens.AccessToken, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-creator HTTP confirm: want 403, got %d", resp.StatusCode)
	}

	// Creator confirms via HTTP endpoint; meetup remains active and timestamp updates.
	time.Sleep(5 * time.Millisecond)
	resp, rawConf := env.doJSON(http.MethodPost, "/api/v1/meetups/"+m.ID+"/confirm", creator.Tokens.AccessToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("creator HTTP confirm: want 200, got %d body=%s", resp.StatusCode, string(rawConf))
	}
	var confirmed domain.MeetupView
	if err := json.Unmarshal(rawConf, &confirmed); err != nil {
		t.Fatalf("unmarshal confirm response: %v", err)
	}
	if confirmed.Status != domain.MeetupActive || confirmed.ClosedAt != nil {
		t.Fatalf("confirm must keep meetup active, got status=%s closed_at=%v", confirmed.Status, confirmed.ClosedAt)
	}
	if !confirmed.LastConfirmedAt.After(initialConfirmed) {
		t.Fatalf("expected last_confirmed_at to advance: before=%v after=%v", initialConfirmed, confirmed.LastConfirmedAt)
	}
	confs, err := env.store.ListConfirmations(ctx, m.ID)
	if err != nil || len(confs) != 1 || confs[0].CreatorID != creator.User.ID {
		t.Fatalf("expected 1 confirmation record by creator, got %+v err=%v", confs, err)
	}

	// Confirming a closed meetup returns ErrMeetupClosed (409).
	if _, err := env.meetups.Close(ctx, m.ID, creator.User.ID); err != nil {
		t.Fatalf("close meetup: %v", err)
	}
	if _, err := env.meetups.Confirm(ctx, m.ID, creator.User.ID); !errors.Is(err, domain.ErrMeetupClosed) {
		t.Fatalf("confirm closed meetup: want ErrMeetupClosed, got %v", err)
	}
}
