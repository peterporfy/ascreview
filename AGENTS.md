# ascreview: notes for agents

A Go terminal UI for App Store customer reviews. It is a wrapper over the `asc` CLI: it never talks to Apple directly. Read `README.md` for what the user sees and `docs/STATE.md` for current status and open items.

## Build and run

    go build -o ascreview . && ./ascreview --demo

- Go comes from Homebrew (`brew install go`). There is no Makefile and there are no tests yet. The first build downloads the `charm.land` modules, so it needs network.
- Before finishing a change: `gofmt -l .` (must print nothing), `go vet ./...`, `go build -o ascreview .`.
- The built binary `ascreview` is git-ignored.

## Safety: replies are public

`asc reviews respond` publishes a developer response on the App Store under the owner's name. **Never send a real response while developing or testing.** Use `--demo`, where sending is simulated. In a real session, `r`, `ctrl+s` and then `y` publishes; any other key, `enter` included, backs out.

Default to `--demo` for all development. Run without it only when the owner asks: startup is read-only (`apps list`, `reviews list`, `reviews ratings`), but it calls the API once per app and writes real customer reviews into the cache.

## How to verify a change

There is no test suite, so verify by running the real TUI in a detached tmux session and reading the screen:

    tmux new-session -d -s ascr -x 140 -y 36 ./ascreview --demo
    sleep 1
    tmux send-keys -t ascr l j j        # keys as the user would type them
    sleep 0.4
    tmux capture-pane -t ascr -p
    tmux kill-session -t ascr

tmux details that matter:

- Send `Escape` in its own `send-keys` call and sleep after it. `send-keys Escape r` in one call is read as Alt+r and both keys are lost.
- `C-s` is ctrl+s, `Enter` is enter, and `send-keys -l 'some text'` types literal text.
- The simulated send in `--demo` takes 600 ms; wait about a second before capturing.
- `new-session` fails if a session named `ascr` already exists; kill it first.
- Plain `capture-pane -p` drops colour. Which of the two right-hand panels has focus is shown only by border colour, so add `-e` when that matters.

- `--demo` uses made-up data with a fixed seed (`demo.go`): it calls nothing, reads and writes no cache, and looks the same on every run apart from dates, which are relative to today.
- `--offline` shows the owner's real cached data without calling `asc`.
- Running with no flags calls `asc` for real and needs the owner's login (see Safety).
- The code paths `--demo` skips (JSON parsing in `asc.go`, the sync queue, cache reads and writes, error states) have no fixtures. To exercise them without the real account, put a fake executable named `asc` (a script that prints canned JSON, sleeps or fails) first on `PATH`, point `ASCREVIEW_CACHE_DIR` at a scratch directory, confirm with `which asc`, and run without flags.
- In zsh, a command held in a variable is not word-split: write `asc reviews list ...` out in full instead of `asc $cmd`.

## Layout

| File | Role |
| --- | --- |
| `main.go` | flags, startup |
| `asc.go` | the **only** file that runs `asc`; parses its JSON into `App`, `Review`, `Response`, `Ratings` |
| `cache.go` | cache directory, read/write helpers and maximum ages; the file names (`apps.json`, `reviews-<id>.json`, `ratings-<id>.json`) and the calls are in `model.go` |
| `model.go` | state, key and mouse handling, background sync queue |
| `view.go` | all rendering; one exception to "rendering is pure": `detailPanel` and `statsPanel` clamp their scroll offsets (`m.detailOff`, `m.statsOff`), and `move` relies on that |
| `demo.go` | made-up data for `--demo` |

## Things that are easy to get wrong

- **Charm v2, not v1.** Imports are `charm.land/bubbletea/v2`, `charm.land/lipgloss/v2`, `charm.land/bubbles/v2`. `View()` returns `tea.View` (alt screen and mouse are fields on it, not program options), and key presses arrive as `tea.KeyPressMsg`. Most examples online are v1 and will not compile. Use `go doc charm.land/bubbletea/v2 <Name>` to check an API.
- **Panels are drawn by hand** (`box` in `view.go`) instead of with Lip Gloss borders, so every line has an exact width. Content lines go through `fit`, which truncates and pads by display width. Keep new content inside that scheme, or the right border will drift.
- **Layout numbers are shared.** `model.layout()` gives the panel sizes used by rendering, scrolling and mouse hit-testing, so change sizes there. Offsets derived from them are not centralised: border and footer rows appear as `-1`, `-2`, `-3` in `clampScroll`, `pageSize`, `onClick` and `replyPanel`. Grep for `listH`, `detailH` and `bodyH` when changing the frame of a panel.
- **"Unanswered" has an age limit.** `needsReply` in `model.go` is the single definition: no response, and newer than `--unanswered-days` (default 180). Counts, the `u` filter, the `n` jump and the marks all go through it. Test `Response == nil` directly only to tell the three states apart (`●` needs a reply, `○` unanswered but too old, `✓` answered). The window is the package variable `unansweredWindow`, set from the flag in `main.go`; `0` means every unanswered review counts.
- **Review objects are replaced on refetch.** `setReviews` builds new pointers, so a `*Review` held across a fetch goes stale. Look reviews up by ID again after any message that may follow a fetch (see the `sentMsg` handler). The reverse race, a fetch that started before a send and lands after it, is covered by `reapplySent`.
- **Never run `asc` inside `Update`.** Every `asc` call is a `tea.Cmd`. Review fetches go through `enqueue`/`pump`, at most 4 at a time, and every `asc` call is killed after `ascTimeout` (2 minutes, `asc.go`). Cache files are small and are read and written synchronously.
- **`visible` is derived.** Call `refilter()` after any change to reviews, filters or the selected app. It keeps the cursor on the same review only once focus has left the apps panel.
- **`appCur` is 1-based.** Index 0 is the "All apps" row; `selectedAppID()` returns `""` for it.
- **`--demo` implies offline.** `main.go` sets `opts.offline` too, so every offline check also applies to demo; replying is the one place with an explicit demo exception (`startReply`).
- **Keys are dispatched by mode first** (`onKey`). A new key also needs the footer hints (`footer` in `view.go`), `helpLines`, and the README table.
- **Cache age is checked only at startup** and after an apps fetch. A long-running session does not refetch by itself; `R` does.
- **Store ratings are separate from reviews.** `asc reviews ratings --all` reads public storefront data, takes several seconds, and is fetched lazily: when the ratings view opens, when moving between apps while it is open, or on `R` there. Never for "All apps". Its star histogram covers only the storefronts that publish one, so it can sum to less than the total.

## Design decisions

- Interface colours use the terminal's ANSI palette (red `"1"`, green `"2"`, yellow `"3"`, cyan `"6"`, grey `"8"`), so the app follows the user's theme. Only per-app colours are fixed hex values, picked by hashing the app ID into 12 colours; collisions are expected.
- The apps sidebar is always on the left and the right side is always reviews above review text; help and ratings temporarily replace the right side, and the list shrinks while replying. Nothing else moves. Vim-style keys, a short footer of the current keys, and `?` for the main list (it omits some aliases such as arrows, paging keys and `0`). Keep new features inside that pattern.
- Sending a response always asks for confirmation first.
- Cache lives in the user cache directory (`~/Library/Caches/ascreview` on macOS; `ASCREVIEW_CACHE_DIR` overrides). It holds real customer reviews: never copy it into the repo. The directory is `0700` and its files `0600`.

## Repo habits

- `docs/CHANGELOG.md` is append-only: one line per code change, `YYYY-MM-DD HH:MM — what changed and why`, added at the bottom.
- Update `docs/STATE.md` when status or open items change, and `README.md` when flags or keys change (the help screen in `view.go` lists keys too).
- Code comments explain why, never what.
