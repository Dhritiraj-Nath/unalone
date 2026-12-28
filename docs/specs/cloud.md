# Unalone — Cloud & Infrastructure Specification

Source: [../mvp-plan.md](../mvp-plan.md)  
Owners: `unalone-infra` (local/CI), `unalone-cloud` (AWS production) · Reviewer: `unalone-security-review`

## Cost-First Rollout
1. **MVP Phase (Current):** Local development via Docker Compose (`infrastructure/docker-compose.yml`: MongoDB 7 + Redis 7). **Zero paid AWS resources** until the local MVP passes §11 acceptance tests.
2. **Pre-Production Gate:** Confirm Amazon DocumentDB engine compatibility (transactions, partial unique indexes, geospatial queries) and set AWS billing budgets/alerts before provisioning.
3. **Controlled Beta:** Single campus/city community; monitor safety/closure metrics before scaling.

## Environment Mapping

| Capability | Local Dev | Production Target (Post-Validation) |
| --- | --- | --- |
| Go Backend API | Docker / `go run ./cmd/api` | Managed container service (single modular monolith service) |
| Primary DB | MongoDB 7 container | Amazon DocumentDB (after compatibility check) |
| Cache / Pub-Sub | Redis 7 container | Managed Redis (ElastiCache) |
| Media Storage | Local / deferred | Amazon S3 |
| Push Notifications | FCM dev config | Firebase Cloud Messaging |
| Monitoring & Logs | JSON `slog` to stdout | Amazon CloudWatch (metrics, alarms, structured logs — **no private coords**) |
| CI/CD | GitHub Actions (`backend-ci.yml`) | Build/vet/test/race + image push + staged deploy |

## Security & Operations Baseline
- Least-privilege IAM roles; never commit `.env` or static credentials.
- Use secret storage (SSM Parameter Store / Secrets Manager) in production.
- Structured audit logging for sensitive actions (account deletion, meetup close, report moderation) with **redaction of private venue coordinates**.
- Document teardown steps for every test/staging stack to prevent orphaned billing.
