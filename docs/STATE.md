# State

First version, built 2026-12-03. Go 1.27, Bubble Tea / Lip Gloss / Bubbles v2.

## Layout

- `asc.go`: the only place that shells out to `asc` (`apps list`, `reviews list`, `reviews ratings --all`, `reviews respond`).
- `cache.go`: JSON files per app in the user cache dir, with TTLs.
- `model.go`: state, key and mouse handling, background sync queue (4 concurrent fetches).
- `view.go`: rendering. Panels are drawn by hand (`box`) so widths are exact.

## Decisions

- Chrome colours come from the terminal's ANSI palette; only the per-app colour (hash of app id into 12 colours) is fixed.
- Sending a response always asks for confirmation because it is public.
- Store ratings come from `asc reviews ratings --all` (public iTunes data), fetched lazily when the ratings view opens.

## Not done yet

- No tests.
- Sending a response has never been exercised against the real API (only up to the confirmation prompt).
- Reply drafts live in memory only.
- 30 apps share 12 colours, so some collide.
- No delete-response, no review summarizations, no translation.
