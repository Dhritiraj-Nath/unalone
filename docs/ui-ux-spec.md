# Unalone — UI/UX Spec (MVP)

**Theme:** Warm Circle  
**Style:** Map-first, card-based, warm and calm. It should not feel like a dating app.

## 1. Principles

- One clear main action per screen.
- Safety and privacy rules are visible where they matter.
- Ask for permissions only when they are needed.
- Never rely on color alone to show status.

## 2. Visual style

Starting values, to be checked on real devices.

| Token | Light | Dark |
| --- | --- | --- |
| Background | `#FFF9F5` | `#181412` |
| Card | `#FFFFFF` | `#241E1B` |
| Text | `#2B211C` | `#F6EEE9` |
| Accent (coral) | `#B8432F` | `#FF9C85` |
| Text on accent | `#FFFFFF` | `#2B120C` |

- **Type:** system fonts. Body 16, section titles 20, screen titles 28.
- **Shape:** cards with 16 px corners, pill buttons, soft shadows.
- **Spacing:** multiples of 8, with 4 for tight gaps.
- **Touch targets:** at least 48 × 48.

## 3. Navigation

Bottom tabs: **Discover · My Meetups · Create · Profile**. Chat opens from inside a meetup.

## 4. Screens

| Screen | Contents | Main action |
| --- | --- | --- |
| Sign up | Email or other login, age (18+), basic profile | Create account |
| Log in | Credentials | Log in |
| Discover | Map with soft circles, sliding list of cards | Open meetup |
| Meetup details | Activity, description, spots left, mode, approximate area | Join / Request to join |
| Create | Steps: activity, venue, people, review | Publish |
| My Meetups | Hosting, joined, pending, closed | Open meetup |
| Meetup room | Pinned venue, chat, participants | Send |
| Join requests | Requester profile (creator only) | Accept / Reject |
| Profile | Edit profile, blocked users, log out, delete account | Save |

## 5. Key flows

- **Join:** Discover → Details → Join → Meetup room.
- **Request:** Details → Request to join → “Request sent” (with Cancel) → Accepted or rejected.
- **Create:** Activity → Venue → People and mode → Review → Publish.
- **Close:** Meetup room → Close meetup → Confirm. Chat history and venue stay visible.
- **Creator leaving:** explain that leaving closes the meetup, then confirm.
- **Delete account:** explain that the profile and messages are removed and active meetups close, then confirm.

## 6. States

| State | What the person sees |
| --- | --- |
| No meetups nearby | “Nothing here yet. Start one?” |
| Location declined | Manual area search |
| Full | “This meetup is full” and a disabled button |
| Closed | “Closed” label; chat is read-only for members |
| Rejected | “The host couldn’t add you this time.” |
| Offline | Banner; unsent messages offer Retry |
| Loading | Placeholder cards |

## 7. Safety and accessibility

- Before joining, show: “Exact venue shown after you join.”
- Report and Block are reachable from profiles and chat.
- Show a short safety tip before a person’s first meetup.
- Support screen readers and larger text sizes.
- Offer the list as a full alternative to the map.

## 8. Proposed, not yet in the plan

- A required **start time** for each meetup, shown on cards and details.
- Suggested opening messages for first-time participants.

Report review is a moderator tool and needs its own simple screen outside the main app flow.

## 9. Stickers and feel-good moments

### Starter sticker pack (original artwork, to be designed)

| Sticker | Idea | Label |
| --- | --- | --- |
| Wave | A smiling circle waving | “Hi all!” |
| On my way | A circle with a tiny backpack | “On my way” |
| Here | A circle holding a small flag | “I’m here” |
| Chai | Two circles sharing cups | “Chai after?” |
| Shy | A circle peeking out | “First time here” |
| Thanks | Two circles high-fiving | “That was fun” |

### Feel-good moments

- **First join:** “You’re in! Saying hi is a great start.” with a short, gentle animation.
- **Empty chat:** offer the Wave and Shy stickers as one-tap openers.
- **Request accepted:** “Good news, there’s a spot for you.”
- **After closing:** “Hope you had a good time,” with the Thanks sticker.

### Guardrails

- No streaks, popularity counts or guilt messages for staying away.
- Animations are brief and respect the reduced-motion setting.
- Every sticker has a text label for screen readers.
- Stickers follow the same membership, block and report rules as messages.
