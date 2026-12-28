# Unalone — Moderator Report Review Console

Standalone, zero-dependency HTML/CSS/JS review tool for Unalone moderators, kept strictly separate from `mobile/` and `backend/`.

## Open Locally

No build step, npm install, or CDN is required.

- Double-click `index.html` in a browser, or
- Serve locally (recommended for clean origin behavior):

```bash
python3 -m http.server 3001 --directory admin
# Open http://localhost:3001
```

## Endpoints Used

Matches `backend/internal/safety/handler.go`:

- `GET {API_BASE}/admin/reports` (supports `status`: `open`, `reviewing`, `resolved`, `dismissed`; optional `target_type`: `user`, `meetup`, `message`)
- `GET {API_BASE}/admin/reports/{id}`
- `PATCH {API_BASE}/admin/reports/{id}` with `{ "status": "...", "moderator_notes": "..." }`

Default API base: `http://localhost:8080/api/v1`.

## Modes & Auth

- **Demo preview (`DEMO DATA`)**: Enabled automatically when no token is saved so the queue, detail view, filters, and review form can be inspected immediately using clearly synthetic data.
- **Live API (`LIVE API`)**: Paste a moderator-role JWT into **Moderator Bearer Token** and click **Save & Connect**. The token is stored **only in `sessionStorage`** (cleared when the browser tab closes), never hardcoded, and never logged.

## Safety & Privacy Rules

- Unverified reports are **not** proof of misconduct; reviewing updates report status/notes only and does not automatically penalize accounts or meetups.
- Do not paste, log, or share private venue coordinates or personal live locations in moderator notes.
- Dynamic fields are rendered via DOM `textContent` (no HTML interpolation).
