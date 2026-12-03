2026-12-03 18:10 — First version: Go TUI over the asc CLI (apps sidebar, reviews list, detail, reply editor, ratings charts, local JSON cache).
2026-12-03 18:40 — Unanswered reviews older than 180 days (--unanswered-days) no longer count in badges, the u filter or n; they show a dim ○ instead.
2026-12-03 19:00 — Added .gitignore and a feature summary in the README; initialised git and pushed to a private GitHub repo.
2026-12-03 19:15 — Added BSD 3-Clause license.
2026-12-03 19:40 — Added --demo: made-up apps, reviews and ratings for screenshots; nothing is fetched, sent or cached.
2026-12-03 22:10 — Added a demo-data screenshot to the top of the README.
2026-12-03 22:45 — Added AGENTS.md (with CLAUDE.md importing it), validated by a cold agent and corrected; STATE.md now holds status and known bugs only.
2026-12-03 22:17 — Only y publishes at the confirmation prompt; enter no longer sends, so a stray keypress cannot post a public reply.
2026-12-03 22:17 — A refetch that was already running when a response was sent no longer hides that response; it is reapplied when the fetch lands.
2026-12-03 22:17 — asc calls are killed after 2 minutes, so a hung asc no longer holds a fetch slot and the spinner forever.
2026-12-03 22:17 — Cache directory is now 0700 and its files 0600 (existing caches are tightened on start), because they hold real customer reviews.
2026-12-03 22:17 — The ratings view can be focused (l or tab) and scrolled with j/k, paging keys or the mouse wheel, so long country lists are reachable.
2026-12-03 22:17 — Clicking the bottom border of the apps panel no longer selects an app that is scrolled out of view.
2026-12-03 22:17 — Clearing a reply draft and pressing esc now discards it instead of bringing the old text back.
2026-12-03 22:17 — Help text corrected: u describes the age limit, s mentions All apps, and demo mode no longer names the cache directory.
2026-12-03 22:24 — The asc timeout now also fires when a killed asc leaves a child process holding its output (found in revalidation).
2026-12-03 22:24 — A leftover temporary cache file from an older version can no longer make a new cache file world-readable.
2026-12-03 22:24 — Closing an empty reply clears the "response is empty" message instead of leaving it in the footer.
2026-12-03 22:24 — Help, README, AGENTS.md and STATE.md updated for ratings scrolling, cache permissions, the timeout and testing with a fake asc.
