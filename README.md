# Unalone

A location-based social meetup platform that helps people turn loneliness into real-world connections at public venues.

**Core journey:** Create meetup → Discover → Join or request → Chat → Meet → Close

> **Status:** Initial repository scaffold (Week 1 — Foundation).  
> See [docs/mvp-plan.md](docs/mvp-plan.md) for the full product/implementation scope and [docs/ui-ux-spec.md](docs/ui-ux-spec.md) for the Warm Circle UI/UX specification.

## Architecture

- **Mobile (`mobile/`):** React Native — map-first, card-based UI with bottom tabs (`Discover`, `My Meetups`, `Create`, `Profile`).
- **Backend (`backend/`):** Go **modular monolith** (`/api/v1` + `/ws`) with clear internal modules:
  `auth`, `users`, `meetups`, `requests`, `participants`, `locations`, `chat`, `notifications`, `safety`.
- **Database & Cache (`infrastructure/`):** MongoDB-compatible local DB (evaluating Amazon DocumentDB compatibility before production) and Redis for caching and transient Pub/Sub event distribution.
- **Safety & Privacy First:** 18+ eligibility, approximate coordinates in public discovery, exact venue only for authorized participants, blocking across all flows, report & moderator review, and atomic capacity enforcement.

## Repository Structure

```text
unalone/
  backend/
    cmd/api/main.go         # API entrypoint (config, logging, /healthz, graceful shutdown)
    internal/
      config/               # Environment configuration
      auth/                 # Registration, login, tokens, 18+ check
      users/                # Profile management and account deletion
      meetups/              # Create, update, close, discover, details
      requests/             # Join request, accept, reject, cancel, expiry
      participants/         # Membership, leave, atomic capacity
      locations/            # Geospatial search and location privacy
      chat/                 # WebSocket rooms, message persistence, history
      notifications/        # Push and in-app notifications
      safety/               # Blocks, reports, rate limits, moderation
    tests/                  # Integration, concurrency, and privacy tests
    Dockerfile
    go.mod
  mobile/                   # React Native app (to be initialized)
    src/
      screens/
      components/
      navigation/
      services/
      hooks/
  infrastructure/
    docker-compose.yml      # Local MongoDB + Redis
    aws/                    # Future production IaC notes
  docs/
    mvp-plan.md             # Final MVP Plan (v1.1)
    ui-ux-spec.md           # Warm Circle UI/UX Spec (MVP)
  .github/workflows/        # CI workflows
```

## Local Development

1. Copy environment variables:
   ```bash
   cp .env.example .env
   ```
2. Start local database and Redis:
   ```bash
   docker compose -f infrastructure/docker-compose.yml up -d
   ```
3. Run the Go backend API:
   ```bash
   cd backend
   go run ./cmd/api
   ```
4. Verify health:
   ```bash
   curl http://localhost:8080/healthz
   ```

## Immediate Next Actions

1. Initialize the React Native app in `mobile/`.
2. Connect the Go API to MongoDB and Redis with startup health checks.
3. Implement `auth` and `users` (including the 18+ registration rule).
4. Build the first vertical slice: create meetup, discover nearby, join/request, and close.
5. Add WebSocket chat only after membership and authorization rules are verified.
