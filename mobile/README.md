# Unalone Mobile App

React Native (Expo + TypeScript) client for **Unalone**, designed with the **Warm Circle** theme from [docs/ui-ux-spec.md](../docs/ui-ux-spec.md) and [docs/specs/frontend.md](../docs/specs/frontend.md).

## Running locally

> **Note:** Node.js and npm were not available when this scaffold was authored, so install dependencies and run TypeScript checking in an environment with Node 18+.

```bash
cd mobile
npm install
npm run typecheck   # runs: tsc --noEmit
npx expo start
```

From the Expo CLI, press `i` for iOS simulator, `a` for Android emulator, or scan the QR code with Expo Go.

### Connecting to the Go backend

By default, the app runs in **local mock mode** using realistic sample data (`src/data/mockData.ts`) so every flow can be explored without a running backend. To target the live Go API (`/api/v1`), set:

```bash
EXPO_PUBLIC_API_URL=http://localhost:8080/api/v1 npx expo start
```

### Testing required states (QA preview controls)

Open the **Profile** tab and expand **Local preview controls (QA states)** to toggle:
- Offline banner & message Retry
- Location declined (manual area search)
- Loading placeholder cards
- Empty nearby state (*“Nothing here yet. Start one?”*)
- Light / dark theme preview
- Resetting the first-meetup safety tip

## Structure

- `App.tsx` — Root entry wrapped in `SafeAreaProvider` and `AppProvider`
- `src/theme/tokens.ts` — Warm Circle light/dark tokens, typography (`16` / `20` / `28`), `16 px` card corners, pill radii, `8 px` spacing grid (`4 px` tight), `>= 48x48` touch targets
- `src/types/unalone.ts` — Domain models & `/api/v1` DTOs matching `docs/mvp-plan.md`
- `src/data/mockData.ts` — Public meetup fixtures (approximate area separated from exact venue) & the 6 starter stickers
- `src/services/api.ts` — Typed REST client targeting `/api/v1` with WebSocket URL helper (`/ws`)
- `src/context/AppContext.tsx` — Interactive local state store honoring capacity, privacy, block/report, close/leave, and account deletion rules
- `src/hooks/` — `useTheme.ts` (OS light/dark) and `useReducedMotion.ts` (OS reduced motion)
- `src/components/` — `WarmCard`, `PillButton`, `StatusBadge`, `StickerArtwork`, `StickerPicker`, `LoadingCards`, `OfflineBanner`, `ConfirmModal`, `SafetyActionSheet`, `MeetupCard`
- `src/navigation/` — Bottom tabs (`Discover · My Meetups · Create · Profile`) + stack screens (`MeetupDetails`, `MeetupRoom`, `JoinRequests`) and Auth stack (`Login`, `SignUp`)
- `src/screens/` — All 9 MVP screens

## Open decisions to confirm with backend

1. Optional meetup **`start_time`** field (included as optional across types, Create flow, cards, and details per `docs/ui-ux-spec.md` §8).
2. **Sticker message payload format** (`type: 'sticker'`, `sticker_id`) — confirm exact JSON contract with `backend/internal/chat`.
3. **Suggested opening messages** shown in empty chat rooms (included as optional one-tap chips).
4. **Live map SDK** (Mapbox or Google Maps) replacing the stylized hotspot map canvas while preserving the full List alternative.
5. **FCM push token registration** wiring (`POST /devices`, `DELETE /devices/{id}`).
