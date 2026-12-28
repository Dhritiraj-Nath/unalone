# Unalone — Backend Specification

Source: [../mvp-plan.md](../mvp-plan.md)  
Owners: `unalone-backend`, `unalone-realtime`, `unalone-safety` · Reviewers: `unalone-security-review`, `unalone-qa`

## Architecture
- **Style:** Single Go **modular monolith** (`backend/`). No microservices for MVP.
- **Base paths:** REST `/api/v1` · WebSocket `/ws` · Health `/healthz`.
- **Modules:**
  - `auth`: register, login, refresh, logout, **server-side 18+ age check**.
  - `users`: profile read/update, account deletion (closes active meetups first, deletes profile & messages), device tokens.
  - `meetups`: create, nearby discovery, details, update, close, creator reconfirmation (`confirm`).
  - `requests`: join request creation, accept, reject, cancel, expiry on closure.
  - `participants`: open join, leave (creator must close instead), **atomic capacity** (creator counts as 1).
  - `locations`: geospatial search, **approximate coords in public discovery**, exact venue only for authorized participants.
  - `chat`: authenticated `/ws` rooms, persistent message storage, reconnect history (`GET /meetups/{id}/messages`), Redis Pub/Sub transient fan-out.
  - `notifications`: FCM push + in-app notifications.
  - `safety`: blocks (enforced across discovery, requests, membership, chat), reports, rate limits, moderator-only `/admin/reports*`.

## API Surface (`/api/v1`)
- **Auth:** `POST /auth/register`, `POST /auth/login`, `POST /auth/refresh`, `POST /auth/logout`
- **Users & Devices:** `GET/PATCH/DELETE /users/me`, `GET /users/{id}`, `POST /devices`, `DELETE /devices/{id}`
- **Meetups:** `POST /meetups`, `GET /meetups/nearby`, `GET/PATCH /meetups/{id}`, `POST /meetups/{id}/{close,confirm,join,leave}`
- **Requests:** `GET /meetups/{id}/requests`, `POST /requests/{id}/{accept,reject,cancel}`
- **Chat:** `GET/POST /meetups/{id}/messages`, WS `/ws`
- **Safety:** `POST/DELETE /users/{id}/block`, `POST /reports`
- **Moderator only:** `GET /admin/reports`, `GET/PATCH /admin/reports/{id}`

## Real-Time Events (Transient via Redis Pub/Sub)
`meetup.created` · `meetup.updated` · `meetup.closed` · `join_request.created` · `join_request.accepted` · `join_request.rejected` · `meetup.participant_joined` · `meetup.participant_left` · `chat.message_created`

## Cross-Cutting Rules
- Every endpoint authenticates and authorizes the caller; chat subscription/sending requires active meetup membership (closed meetups are read-only for members).
- Never log private venue coordinates or personal live location.
- Handle concurrent joins, duplicate requests, and retries idempotently.
- Do not treat unverified reports as proof of misconduct.
