# Unalone Agent Team Guide

This project uses a **3-tier multi-agent architecture**: **Top Manager → Quality Gatekeepers → Core Builders** so agents can work simultaneously without file conflicts while enforcing strict safety and quality checks.

## Tier 1 — Top Manager

| Agent | Role | Owned Paths |
| --- | --- | --- |
| `unalone-lead` | Master plan, spec reconciliation, `/api/v1` & `/ws` contracts, parallel delegation, merge gating | `docs/`, `README.md`, shared contracts |

## Tier 2 — Quality Check & Gatekeepers (Audit Before Merge)

| Agent | Mode | Focus | Owned Paths |
| --- | --- | --- | --- |
| `unalone-qa` | Write tests | Functional, concurrency, reconnect & §11 acceptance tests | `backend/tests/` |
| `unalone-security-review` | Read-only audit | Auth/authz on every endpoint, exact coordinate leak check, block enforcement, moderator-only `/admin/reports`, 18+ check, secrets hygiene | Audit only |
| `unalone-ux-qa` | Read-only audit | Warm Circle tokens, contrast, `48×48` targets, screen readers, list alternative, reduced motion, no streaks/guilt messages | Audit only |

## Tier 3 — Core Builders (Run Simultaneously)

| Domain | Agent | Role | Owned Paths |
| --- | --- | --- | --- |
| **Frontend** | `unalone-mobile` | React Native consumer app, Warm Circle UI, offline retry, stickers | `mobile/` |
| **Frontend** | `unalone-admin-ui` | Standalone minimal moderator report-review screen | `admin/` |
| **Backend** | `unalone-backend` | Go API core: auth (18+), users, meetups, requests, participants, locations | `backend/cmd/api/`, `backend/internal/{config,auth,users,meetups,requests,participants,locations}/` |
| **Backend** | `unalone-realtime` | WebSocket `/ws` rooms, persistent messages, Redis Pub/Sub, FCM push | `backend/internal/{chat,notifications}/` |
| **Backend** | `unalone-safety` | Blocking across all flows, reports, rate limits, `/admin/reports*` | `backend/internal/safety/` |
| **Database** | `unalone-database` | MongoDB collections, indexes, atomic capacity, DocumentDB compatibility | `backend/internal/db/`, `docs/specs/database.md` |
| **Cloud** | `unalone-cloud` | AWS production plan (DocumentDB, ElastiCache, S3, CloudWatch, IAM, cost guardrails) | `infrastructure/aws/`, `docs/specs/cloud.md` |
| **Infra & CI** | `unalone-infra` | Local Docker Compose, Dockerfile, GitHub Actions CI, `.env.example` | `infrastructure/docker-compose.yml`, `backend/Dockerfile`, `.github/workflows/`, `.env.example` |

## Technical Specifications
- Frontend: [docs/specs/frontend.md](docs/specs/frontend.md)
- Backend: [docs/specs/backend.md](docs/specs/backend.md)
- Database: [docs/specs/database.md](docs/specs/database.md)
- Cloud & Infra: [docs/specs/cloud.md](docs/specs/cloud.md)

## Execution Workflow
1. **Contracts first:** `unalone-lead` locks specs, `/api/v1` + `/ws` contracts, and DB indexes.
2. **Parallel build:** Tier 3 agents run simultaneously inside strictly disjoint paths (isolated branches/workspaces when running multiple writers).
3. **Quality gate:** `unalone-qa`, `unalone-security-review`, and `unalone-ux-qa` run checks and report PASS/FAIL directly to `unalone-lead` before any slice merges.

## Non-Negotiable Rules
- Modular monolith in Go; local-first Docker Compose; no paid AWS resources before local MVP validation.
- 18+ eligibility; approximate coordinates only in public discovery; exact venue only for authorized participants; never log private coordinates or live personal location.
- Atomic capacity enforcement (creator counts as 1); creator must close before leaving; closing expires pending requests and keeps chat/venue read-only for members; account deletion removes profile/messages and closes active meetups first.
- Blocking enforced across discovery, requests, membership, and chat; moderator-only `/admin/reports*`; no streaks, popularity counts, or guilt messages.
