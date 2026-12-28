# Unalone — Database Specification

Source: [../mvp-plan.md](../mvp-plan.md)  
Owner: `unalone-database` · Reviewers: `unalone-security-review`, `unalone-qa`

## Engine Strategy
- **Local development:** MongoDB 7 (`infrastructure/docker-compose.yml`).
- **Production evaluation:** Verify exact **Amazon DocumentDB** engine compatibility for multi-document transactions and geospatial indexes before production deployment.
- **Transient layer:** Redis 7 is strictly for caching and Pub/Sub event distribution — **never** durable message storage.

## Collections

| Collection | Purpose | Key Indexes |
| --- | --- | --- |
| `users` | Account credentials, 18+ DOB/eligibility, profile, role (`user`/`moderator`) | Unique auth identifier (e.g. email) |
| `meetups` | Title, description, activity, mode (`open`/`approval`), capacity, participant_count, status, approximate public location + restricted exact venue | `status + created_at`; geospatial index on public discovery location |
| `join_requests` | Approval-mode requests (`pending`/`accepted`/`rejected`/`cancelled`/`expired`) | `meetup_id + status`; unique partial index enforcing **one active pending request per `(meetup_id, user_id)`** |
| `meetup_participants` | Active/past membership including creator (`role`: creator/member) | Unique `(meetup_id, user_id)` |
| `messages` | Persistent meetup chat history (and stickers when approved) | `meetup_id + created_at` |
| `blocks` | User-to-user blocks enforced across discovery, requests, joins, chat | `(blocker_id, blocked_id)` |
| `reports` | Safety reports with moderation status and notes | Status + created_at (for moderator queue) |
| `meetup_confirmations` | Creator reconfirmation timestamps/prompts for long-running meetups | `meetup_id + created_at` |
| `device_tokens` | FCM push notification tokens per user/device | `user_id` + unique token |

## Concurrency & Privacy Guarantees
- **Atomic capacity:** Reserve slots with a single conditional atomic update (`participant_count < max_capacity` AND `status == "active"`) combined with unique membership insert (transaction where supported). Never read-then-increment.
- **Creator invariant:** Creator is inserted into `meetup_participants` at creation and counted in `participant_count`.
- **Account deletion:** Close active meetups owned by the user first, then remove the user profile and their messages.
- **Location privacy:** Store approximate public discovery coordinates separately from exact venue details; projection on public endpoints must never include exact venue fields. Never store personal live location.
