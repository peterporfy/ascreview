# ascreview: notes for agents

A Go terminal UI for App Store customer reviews. It is a wrapper over the `asc` CLI: it never talks to Apple directly. Read `README.md` for what the user sees and `docs/STATE.md` for current status and open items.

## Build and run

    go build -o ascreview . && ./ascreview --demo

- Go comes from Homebrew (`brew install go`). There is no Makefile and there are no tests yet.
- Before finishing a change: `gofmt -l .` (must print nothing), `go vet ./...`, `go build -o ascreview .`.
- The built binary `ascreview` is git-ignored.

## Safety: replies are public

`asc reviews respond` publishes a developer response on the App Store under the owner's name. **Never send a real response while developing or testing.** Use `--demo`, where sending is simulated, or stop at the confirmation prompt and answer `n`. Fetching (`apps list`, `reviews list`, `reviews ratings`) is read-only and safe.

## How to verify a change

There is no test suite, so verify by running the real TUI in a detached tmux session and reading the screen:

    tmux new-session -d -s ascr -x 140 -y 36 ./ascreview --demo
    sleep 1
    tmux send-keys -t ascr l j j        # keys as the user would type them
    sleep 0.4
    tmux capture-pane -t ascr -p
    tmux kill-session -t ascr

- `--demo` uses made-up data with a fixed seed (`demo.go`): it calls nothing, reads and writes no cache, and looks the same on every run apart from dates, which are relative to today.
- `--offline` shows the owner's real cached data without calling `asc`.
- Running with no flags calls `asc` for real (read-only) and needs the owner's login.
- In zsh, a command held in a variable is not word-split: write `asc reviews list ...` out in full instead of `asc $cmd`.

## Layout

| File | Role |
| --- | --- |
| `main.go` | flags, startup |
| `asc.go` | the **only** file that runs `asc`; parses its JSON into `App`, `Review`, `Response`, `Ratings` |
| `cache.go` | JSON cache files and their maximum ages |
| `model.go` | state, key and mouse handling, background sync queue |
| `view.go` | all rendering |
| `demo.go` | made-up data for `--demo` |

## Things that are easy to get wrong

- **Charm v2, not v1.** Imports are `charm.land/bubbletea/v2`, `charm.land/lipgloss/v2`, `charm.land/bubbles/v2`. `View()` returns `tea.View` (alt screen and mouse are fields on it, not program options), and key presses arrive as `tea.KeyPressMsg`. Most examples online are v1 and will not compile. Use `go doc charm.land/bubbletea/v2 <Name>` to check an API.
- **Panels are drawn by hand** (`box` in `view.go`) instead of with Lip Gloss borders, so every line has an exact width. Content lines go through `fit`, which truncates and pads by display width. Keep new content inside that scheme, or the right border will drift.
- **Layout numbers are shared.** `model.layout()` is used by rendering, scrolling and mouse hit-testing. Change panel sizes there, not in `view.go`.
- **"Unanswered" has an age limit.** `needsReply` in `model.go` is the single definition: no response, and newer than `--unanswered-days` (default 180). Counts, the `u` filter, the `n` jump and the marks all go through it. Do not test `Response == nil` directly for those.
- **Review objects are replaced on refetch.** `setReviews` builds new pointers, so a `*Review` held across a fetch goes stale. Look reviews up by ID again after any message that may follow a fetch (see the `sentMsg` handler).
- **Never block in `Update`.** Every `asc` call is a `tea.Cmd`. Review fetches go through `enqueue`/`pump`, at most 4 at a time.
- **Store ratings are separate from reviews.** `asc reviews ratings --all` reads public storefront data, takes several seconds, and is fetched only when the ratings view opens. Its star histogram covers only the storefronts that publish one, so it can sum to less than the total.

## Design decisions

- Interface colours use the terminal's ANSI palette (`"1"`-`"8"`), so the app follows the user's theme. Only per-app colours are fixed hex values, picked by hashing the app ID into 12 colours; collisions are expected.
- Persistent panels that never rearrange, vim-style keys, a short footer of current keys, and `?` for the full list. Keep new features inside that pattern.
- Sending a response always asks for confirmation first.
- Cache lives in the user cache directory (`~/Library/Caches/ascreview` on macOS; `ASCREVIEW_CACHE_DIR` overrides). It holds real customer reviews: never copy it into the repo.

## Repo habits

- `docs/CHANGELOG.md` is append-only: one line per code change, `YYYY-MM-DD HH:MM — what changed and why`, added at the bottom.
- Update `docs/STATE.md` when status or open items change, and `README.md` when flags or keys change (the help screen in `view.go` lists keys too).
- Code comments explain why, never what.
