# Unalone — Frontend Specification

Sources: [../ui-ux-spec.md](../ui-ux-spec.md), [../mvp-plan.md](../mvp-plan.md)  
Owners: `unalone-mobile` (`mobile/`), `unalone-admin-ui` (`admin/`) · Reviewer: `unalone-ux-qa`

## Stack & Structure
- **Framework:** React Native (`mobile/`), TypeScript recommended.
- **Navigation:** Bottom tabs — `Discover · My Meetups · Create · Profile`. Chat opens inside a meetup room.
- **Maps:** Mapbox or Google Maps, with a **full list view alternative** for accessibility and users who decline location.
- **Push:** Firebase Cloud Messaging (register device token via `POST /devices`, remove via `DELETE /devices/{id}`).
- **Standalone Moderator UI (`admin/`):** Separate minimal screen outside the main consumer app, connected only to `/admin/reports*`.

## Warm Circle Design Tokens

| Token | Light | Dark |
| --- | --- | --- |
| Background | `#FFF9F5` | `#181412` |
| Card | `#FFFFFF` | `#241E1B` |
| Text | `#2B211C` | `#F6EEE9` |
| Accent (coral) | `#B8432F` | `#FF9C85` |
| Text on accent | `#FFFFFF` | `#2B120C` |

- **Typography:** System fonts — body `16`, section title `20`, screen title `28`.
- **Shape & Spacing:** `16 px` rounded cards, pill buttons, soft shadows, `8 px` spacing grid (`4 px` tight gaps), minimum `48 × 48` touch targets.
- **Accessibility:** Screen-reader labels (including stickers), dynamic larger text sizes, never color-only status, reduced-motion-safe animations, permissions requested only when needed.

## Screens & Required States
- **Screens:** Sign up (18+), Log in, Discover, Meetup details, Create (4 steps: activity, venue, people & mode, review), My Meetups (hosting/joined/pending/closed), Meetup room (pinned venue, chat, participants), Join requests (creator only), Profile (edit, blocked users, log out, delete account).
- **Mandatory states:** No meetups nearby, Location declined (manual area search), Full (disabled button), Closed (read-only chat), Rejected, Offline banner with Retry for unsent messages, Loading placeholder cards.
- **Key safety copy:** Display *"Exact venue shown after you join."* before joining; short safety tip before a user's first meetup; Report & Block reachable from profiles and chat.

## Stickers & Open Decisions
- **Starter sticker pack (original artwork):** Wave, On my way, Here, Chai, Shy, Thanks — zero streaks, popularity counts, or guilt messages.
- **To confirm before build:** Required meetup `start_time`, suggested opening messages, and sticker message payload format (must match backend contract).
