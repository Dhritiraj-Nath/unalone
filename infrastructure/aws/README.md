# AWS Infrastructure

Production AWS infrastructure definitions will live here once the local MVP is validated.

Per [docs/mvp-plan.md](../../docs/mvp-plan.md):
- Evaluate Amazon DocumentDB compatibility (transactions and geospatial index support) before production.
- Avoid paid AWS resources during local development; use `infrastructure/docker-compose.yml` locally.
- Monitor billing and clean up test resources.
