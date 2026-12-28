# Backend Tests

Integration, authorization, privacy, concurrency, and reconnect tests belong here.

See section 11 (*Release acceptance tests*) of [docs/mvp-plan.md](../../docs/mvp-plan.md) for the full MVP test checklist, including:

- Concurrent joins racing for the last slot (exactly one succeeds).
- Creator counting toward capacity and requiring close before leaving.
- Public discovery API never exposing exact venue coordinates.
- Pending/rejected/blocked users denied chat and interaction access.
- Account deletion removing profile and messages and closing active meetups.
