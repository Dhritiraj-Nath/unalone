# Unalone — Final MVP Plan

**Version:** 1.1  
**Date:** 2026-12-29  
**Status:** Product and implementation scope

## 1. Product vision

Unalone is a location-based social meetup platform that helps people turn loneliness into real-world connections. Users can create meetups or discover nearby ones (shown on the map as hotspots), join or request to join, chat with participants, and meet at a public venue.

**Core journey:** Create meetup → Discover → Join or request → Chat → Meet → Close

## 2. MVP scope

### Included
- User registration, login, logout, and profile management.
- Users must be 18 or older.
- Account deletion, which removes the user's profile and messages.
- Creator reconfirmation prompts for long-running meetups.
- Nearby meetup discovery on a map.
- Create, edit, view, and close meetups.
- Open and approval-based meetup modes.
- Creator-defined capacity, including the creator.
- Meetups that remain active until the creator closes them.
- Approximate public location, with exact venue details for authorized participants only.
- Join, leave, accept, and reject flows.
- Real-time group chat and persistent message history.
- Push notifications for relevant meetup and chat events.
- Blocking, reporting, and basic moderation/rate limits.

### Deferred until after MVP
- City forums.
- Advanced friend/follow system.
- Complex trust-point or reputation algorithms.
- AI recommendations.
- Video calls.
- Paid subscriptions.
- Microservices.

## 3. Meetup rules and user flows

### Eligibility and account deletion
- Registration requires users to be 18 or older.
- Account deletion removes the user's profile and messages.
- Deleting a creator's account closes their active meetups first.

### Create
The creator supplies:
- Title and description.
- Activity category.
- Public venue.
- Meetup mode: open or approval.
- Maximum capacity.
- Optional language preferences.

The creator counts as one participant.

### Open meetup
1. The user discovers an active open meetup.
2. The user selects **Join**.
3. The backend checks authentication, meetup status, capacity, duplicate membership, and block rules.
4. The backend atomically reserves a slot and creates membership.
5. The participant receives chat access and a notification.

### Approval-based meetup
1. The user selects **Request to Join**.
2. The backend validates eligibility and creates one pending request.
3. The creator receives a notification.
4. The creator accepts or rejects.
5. On acceptance, the backend atomically reserves capacity and creates membership.
6. The accepted participant receives chat access.

### Close and leave
- The creator can close the meetup at any time.
- A creator who wants to leave must close the meetup.
- After closing, members keep access to chat history and exact venue details.
- Closing prevents new joins, expires pending requests, notifies participants, and prevents new chat messages.
- Other participants can leave at any time.
- A creator disconnecting does not automatically close a meetup.
- Long-running meetups should prompt their creators to reconfirm availability rather than silently closing.

### Safety and location privacy
- Use public, appropriate meeting venues.
- Show only approximate venue coordinates in public discovery responses.
- Reveal exact venue details only to authorized participants.
- Never expose personal live location.
- Enforce block rules across discovery, requests, membership, and chat.
- Provide report, block, leave, and close controls.
- Do not treat unverified reports as proof of misconduct.

## 4. Technology stack

- Mobile: React Native.
- Backend: Go.
- Database: MongoDB-compatible local development database; evaluate Amazon DocumentDB compatibility before production.
- Cache and event distribution: Redis.
- Real-time transport: WebSockets.
- Maps: Mapbox or Google Maps.
- Media storage: S3 after production deployment.
- Push notifications: Firebase Cloud Messaging.
- Monitoring: CloudWatch in production.

**Architecture:** modular monolith. Use one Go backend with clear internal modules. Do not introduce microservices for the MVP.

**Cost approach:** develop locally using Docker Compose. Avoid paid AWS resources until the local MVP is validated. Monitor AWS billing and clean up test resources.

## 5. Backend modules

- auth: registration, login, token lifecycle. Enforces the 18+ rule.
- users: profile management and account deletion.
- meetups: create, update, close, discover, details.
- requests: join request, accept, reject, cancel, expiry.
- participants: membership, leave, capacity.
- locations: geospatial search and location privacy.
- chat: WebSocket rooms, message persistence, history.
- notifications: push and in-app notifications.
- safety: blocks, reports, rate limits, moderation.

## 6. Data collections

- users
- meetups
- join_requests
- meetup_participants
- messages
- blocks
- reports
- meetup_confirmations
- device_tokens

### Important indexes
- Unique user authentication identifier.
- Geospatial index on the public discovery location, after validating support in the chosen database.
- `meetups`: `status` + `created_at`.
- `join_requests`: `meetup_id` + `status`; enforce one active request per user/meetup.
- `meetup_participants`: unique `meetup_id` + `user_id`.
- `messages`: `meetup_id` + `created_at`.
- `blocks`: `blocker_id` + `blocked_id`.

### Concurrency

Capacity must be enforced atomically. Do not read participant_count and increment it in separate unprotected operations. Handle concurrent joins, duplicate requests, and retries idempotently. Verify transaction and geospatial feature compatibility against the exact DocumentDB engine version before production.

## 7. API outline

Base path: `/api/v1`

### Authentication

- `POST /auth/register`
- `POST /auth/login`
- `POST /auth/refresh`
- `POST /auth/logout`

### Profiles and devices

- `GET /users/me`
- `PATCH /users/me`
- `DELETE /users/me`
- `GET /users/{id}`
- `POST /devices`
- `DELETE /devices/{id}`

### Meetups

- `POST /meetups`
- `GET /meetups/nearby`
- `GET /meetups/{id}`
- `PATCH /meetups/{id}`
- `POST /meetups/{id}/close`
- `POST /meetups/{id}/confirm`
- `POST /meetups/{id}/join`
- `POST /meetups/{id}/leave`

### Join requests

- `GET /meetups/{id}/requests`
- `POST /requests/{id}/accept`
- `POST /requests/{id}/reject`
- `POST /requests/{id}/cancel`

### Chat

- `GET /meetups/{id}/messages`
- `POST /meetups/{id}/messages`
- WebSocket endpoint: `/ws`

### Safety

- `POST /users/{id}/block`
- `DELETE /users/{id}/block`
- `POST /reports`

### Report review (moderators only)

- `GET /admin/reports`
- `GET /admin/reports/{id}`
- `PATCH /admin/reports/{id}`

Every endpoint must authenticate and authorize the caller. Chat room subscription and message sending require valid meetup membership.

## 8. Real-time events

- `meetup.created`
- `meetup.updated`
- `meetup.closed`
- `join_request.created`
- `join_request.accepted`
- `join_request.rejected`
- `meetup.participant_joined`
- `meetup.participant_left`
- `chat.message_created`

Persist messages in the database. Redis Pub/Sub is for transient event distribution, not durable message storage. On reconnect, clients should fetch missed messages from the API.

## 9. Suggested repository structure

```text
unalone/
  backend/
    cmd/api/main.go
    internal/
      auth/
      users/
      meetups/
      requests/
      participants/
      locations/
      chat/
      notifications/
      safety/
    config/
    tests/
    Dockerfile
    go.mod
  mobile/
    src/
      screens/
      components/
      navigation/
      services/
      hooks/
  infrastructure/
    docker-compose.yml
    aws/
  .github/workflows/
  README.md
```

## 10. Eight-week delivery roadmap

### Week 1 — Foundation

- Create repository and Go API skeleton.
- Add configuration, logging, health endpoint, and graceful shutdown.
- Run MongoDB-compatible database and Redis locally using Docker Compose.
- Initialize React Native app.

### Week 2 — Authentication and profiles

- Registration and login.
- Token-based authentication.
- Profile create/read/update.
- 18+ check at registration.
- Request validation and authorization middleware.

### Weeks 3–4 — Meetup system

- Meetup create, edit, details, close.
- Nearby discovery and map integration.
- Open join and approval request flows.
- Accept/reject/leave.
- Atomic capacity handling.
- Approximate/exact location access control.

### Week 5 — Chat

- Authenticated WebSocket connections.
- Membership-authorized chat rooms.
- Persistent messages and history API.
- Redis event distribution.
- Reconnection and missed-message recovery.

### Week 6 — Safety and notifications

- Block and report.
- Push token registration, ahead of push notifications.
- Report review for moderators, required before public beta.
- Creator reconfirmation prompts.
- Account deletion, including profile and messages.
- Rate limiting and moderation basics.
- Push notifications.
- Audit sensitive actions and avoid logging private coordinates.

### Week 7 — Mobile integration

- Connect screens to backend.
- Complete create/discover/join/chat flows.
- Add loading, empty, offline, and error states.

### Week 8 — Testing and controlled beta

- Run integration, authorization, privacy, concurrency, and reconnect tests.
- Fix critical defects.
- Deploy a limited beta only after safety checks pass.
- Collect feedback and iterate.

## 11. Release acceptance tests

- Two users race for the last slot; exactly one succeeds.
- Creator counts toward capacity.
- Duplicate membership and duplicate pending requests are prevented.
- Approval request does not grant chat access before acceptance.
- Rejected and pending users cannot access participant chat.
- Full and closed meetups reject joins.
- Closing expires pending requests and prevents new messages.
- Public API never returns exact venue coordinates.
- Blocked users cannot interact through meetup discovery, requests, or chat.
- Participants other than the creator can leave.
- Chat history is available after reconnect.
- Report and moderation controls work.
- Creator disconnect does not close an active meetup.
- Users under 18 cannot register.
- A creator cannot leave without closing the meetup.
- Members can read chat history and venue details after closure.
- Account deletion removes the profile and messages.
- Only moderators can review reports.
- Reconfirmation prompts do not silently close meetups.

## 12. Beta launch strategy and metrics

Start with one campus or city community and a small group of beta testers. Use public meeting venues and provide clear safety guidance.

### Metrics
- Active meetups.
- Join requests and successful joins.
- Join-to-attendance conversion.
- Repeat participation.
- Reports and safety incidents.
- Meetup closure and stale-meetup rates.

Do not expand until the core journey is reliable and safety issues are being handled.

## 13. Immediate next actions

1. Create the Unalone GitHub repository.
2. Create the Go backend skeleton.
3. Add Docker Compose for the local database and Redis.
4. Implement the health endpoint and configuration.
5. Implement authentication and user profiles.
6. Build the first vertical slice: create hotspot, discover it, join/request, and close it.
7. Add chat only after membership and authorization rules are correct.

### Definition of MVP success

A user can safely create or discover a nearby meetup, join or request access, chat with authorized participants, meet at the agreed public venue, and close or leave the meetup.
