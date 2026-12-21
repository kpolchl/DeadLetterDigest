# Dead Letter Digest

Personal single-user daily tech article reader built with Go, SQLite (`modernc.org/sqlite`), and zero-build Tailwind CSS v4 (CDN).

It serves one unread systems or engineering article per day rotated across your enabled themes, checks links before displaying them, and tracks your reading habit with a 52-week activity heatmap.

## Features

- **Daily pick rotation:** Chooses one article per day across active themes, prioritizing the least recently picked themes and skipping dead links.
- **Click-to-read tracking:** Opening an article (via the headline or **Open article**) marks it read via `GET /open`, logs it in `read_log`, and immediately flips the card to **Done for today**.
- **Read another & Swap pick:** Skip the current pick with **Swap pick**, or keep reading with **Read another** while preserving earlier reads from the same day.
- **52-week activity heatmap:** Inline SVG GitHub-style contribution grid with daily hover tooltips, consecutive-day streak, active days, and reads today.
- **Recall prompts:** Shows theme-specific comprehension questions alongside the article.
- **Custom queue:** Toggle themes in rotation and add new URLs (auto-fetching page title and estimated reading time when left blank).
- **Single static binary:** Embeds templates and seed data directly into the Go binary with `CGO_ENABLED=0`.

## Quick start

Prerequisites: Go matching the version in [`go.mod`](go.mod).

```bash
# Run locally
go run ./cmd/server
# or: make run

# Run tests
go test -v ./...
# or: make test

# Build static binary (outputs ./daily-reader)
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o daily-reader ./cmd/server
# or: make build
```

Then open <http://localhost:8080>.

## Configuration

All settings are read from environment variables:

| Variable | Default | Description |
| --- | --- | --- |
| `ADDR` | `:8080` | HTTP listen address |
| `DB_PATH` | `daily.db` | Path to the SQLite database file |
| `TZ` | `Europe/Warsaw` | Time zone used to determine the daily pick boundary |

## HTTP routes

| Method & Path | Behavior |
| --- | --- |
| `GET /` | Renders the daily pick, progress bar, activity heatmap, and controls |
| `GET /healthz` | Pings SQLite and returns `200 ok` |
| `GET /open` | Marks today's pick as read and redirects (`303`) to its URL |
| `POST /read` | Marks today's pick as read and redirects (`303`) to `/` |
| `POST /swap` | Marks today's unread pick as skipped, clears today's slot, redirects (`303`) to `/` |
| `POST /another` | Clears today's slot without skipping so a new pick is drawn, redirects (`303`) to `/` |
| `POST /themes/{id}/toggle` | Enables or disables a theme in rotation |
| `POST /articles` | Validates and adds a new article URL (fetches title/time if omitted) |

## Architecture

```text
cmd/server/             HTTP server entrypoint and graceful shutdown
internal/config/        Environment configuration and embedded tzdata
internal/domain/        Pure types, errors, and Store / PageInspector interfaces
internal/fetcher/       HTTP liveness checks, title extraction, read-time estimation
internal/picker/        Daily rotation, OpenToday, and activity/streak logic
internal/seed/          Embedded seed.json themes and curated articles
internal/store/         SQLite implementation (modernc.org/sqlite, WAL, MaxOpenConns=1)
internal/web/           HTTP handlers, heatmap SVG builder, embedded html/template
```

## Development notes

- Frontend stays zero-build: plain Go `html/template`, Tailwind v4 browser script, and standard `<form method="POST">` with `303 See Other` redirects.
- Keep `CGO_ENABLED=0` compatibility by staying on `modernc.org/sqlite`.
- The schema is initialized via `PRAGMA user_version` migrations in `internal/store/sqlite.go`. If you reset during development, remove `daily.db*` and restart the server.
- Only add verified URLs to `internal/seed/seed.json`.
- Note: the Go module path and default `Makefile` binary name are currently `daily-reader`.
