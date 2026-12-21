# AGENTS.md

Personal single-user daily tech article reader in Go + SQLite + Tailwind CSS v4 (CDN).

## Commands (run from repo root)
- Test: `go test -v ./...`
- Vet: `go vet ./...`
- Lint: `golangci-lint run` (if installed)
- Build static binary: `CGO_ENABLED=0 go build -trimpath -o daily-reader ./cmd/server`
- Run locally: `go run ./cmd/server`

## Architecture Boundaries
- `internal/domain`: Pure structs, errors, and interfaces (`Store`, `PageInspector`). Zero DB or HTTP imports.
- `internal/picker`: Selection/rotation business logic. Must only talk to `domain.Store` and `domain.PageInspector`—never import `database/sql` or `modernc.org/sqlite`.
- `internal/store`: SQLite implementation. Schema changes must append a new entry to `migrations` (versioned via `PRAGMA user_version`); never edit existing migrations. Keep `db.SetMaxOpenConns(1)`.
- `internal/web`: HTTP handlers + `html/template` (`templates/index.html`). No SQL queries or business rules in handlers.

## Frontend & Dependency Rules
- Keep frontend zero-build: plain Go `html/template` + Tailwind v4 browser script + `<form method="POST">` with `303 See Other` redirects. Do NOT introduce Node, npm, React, or Vite.
- Keep `CGO_ENABLED=0` compatibility: do NOT switch `modernc.org/sqlite` to `mattn/go-sqlite3`.
- Never invent or add unverified URLs to `internal/seed/seed.json`.

## Verification
- After changing logic in `internal/picker` or `internal/store`, run `go test ./...` and verify tests pass before finishing.