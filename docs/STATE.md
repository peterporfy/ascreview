# State

How the code is organised and why lives in `AGENTS.md`. This file is only current status.

## Status (2026-12-03)

First version works against a real account: browsing, filters, ratings charts, replying. Three real responses were sent from it by the owner. Private repo at github.com/peterporfy/ascreview, BSD 3-Clause.

## Open items

- No tests.
- Reply drafts live in memory only and are lost on quit.
- 30 apps share 12 colours, so some collide.
- No delete-response, no review summarizations, no translation.
- The response timestamp after sending falls back to the local clock when `asc` does not return one.

## Known bugs (found by a cold review on 2026-12-03, not fixed)

- At the publish prompt, `enter` sends as well as `y`, but the prompt only mentions `y` and `n`.
- A review refetch that started before a send and lands after it overwrites the new response locally until the next fetch.
- Clicking the bottom border of the apps panel selects an app that is scrolled out of view.
- Opening a saved draft, deleting all its text and pressing `esc` does not discard the draft.
- `asc` calls have no timeout, so a hung `asc` holds a fetch slot and the spinner forever.
- The ratings view does not scroll, so a long "By country" list is cut off.
- Cache files are written world-readable (`0644`) although they hold real customer reviews.
- Help text: `u` says "without a response" and ignores the age limit; `s` says "selected app" but also works on All apps; in `--demo` the help still names the cache directory.
