# State

How the code is organised and why lives in `AGENTS.md`. This file is only current status.

## Status (2026-12-03)

First version works against a real account: browsing, filters, ratings charts, replying. Three real responses were sent from it by the owner. Private repo at github.com/peterporfy/ascreview, BSD 3-Clause.

## Open items

- No tests.
- An `asc` call that legitimately needs more than 2 minutes (a very large review list, or ratings for every storefront on a slow connection) is killed with no partial result.
- The directory named by `ASCREVIEW_CACHE_DIR` is set to `0700` and every `*.json` in it to `0600`, whatever it points at.
- Mouse clicks and the wheel have only been checked by reading the code.
- Reply drafts live in memory only and are lost on quit.
- 30 apps share 12 colours, so some collide.
- No delete-response, no review summarizations, no translation.
- The response timestamp after sending falls back to the local clock when `asc` does not return one.
