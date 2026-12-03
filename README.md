# ascreview

![ascreview showing the reviews of one app, with demo data](docs/screenshot.png)

A terminal UI for App Store reviews. It is a thin wrapper over the [`asc`](https://github.com/rorkai/App-Store-Connect-CLI) CLI: every fetch and every reply is an `asc` call, and results are cached locally.

- All your apps in a sidebar, colour-coded, with a count of reviews still waiting for a reply.
- Reviews across every app or for one app, filterable by stars, text, or unanswered.
- Reply to a review, or edit your response, without leaving the terminal.
- Rating charts per app: App Store star histogram, per-country breakdown, written reviews by year.

## Run

    go build -o ascreview . && ./ascreview

Needs `asc` in `PATH`, already logged in (`asc auth login`).

Flags: `--demo` (made-up apps and reviews for screenshots; nothing is fetched, sent or cached), `--offline` (cache only, never calls `asc`), `--refresh` (refetch everything on start), `--unanswered-days N` (unanswered reviews older than N days are not counted, default 180, 0 counts all), `--no-mouse` (leave the mouse to the terminal so text can be selected).

## Keys

| Key | Action |
| --- | --- |
| `j`/`k`, `g`/`G`, `ctrl+d`/`ctrl+u` | move |
| `tab`, `h`/`l` | switch panel |
| `u` | unanswered only |
| `1`-`5` | filter by stars |
| `/` | search |
| `n` | next unanswered |
| `r` | reply or edit a response (`ctrl+s` sends, after a confirmation) |
| `s` | ratings charts (`l` or `tab` focuses them, then the move keys scroll) |
| `R` | refetch selected app, or everything on "All apps" |
| `?` | help |

## Cache

`~/Library/Caches/ascreview` on macOS (`ASCREVIEW_CACHE_DIR` overrides it). Apps and ratings are refetched after 24 h, reviews after 6 h, or on `R`. The cache holds your customers' reviews, so it is readable only by you (directory `0700`, files `0600`).

An `asc` call that takes longer than 2 minutes is stopped and reported in the footer.

## License

BSD 3-Clause, see [LICENSE](LICENSE).
