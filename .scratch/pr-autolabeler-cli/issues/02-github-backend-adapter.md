# 02 — GitHub backend adapter

**What to build:** The GitHub implementation of the `Backend` interface (ADR-0001): fetch a PR's facts (changed files with old/new path for renames, title, branch name, draft state), list labels currently applied to the PR, list and create labels at the repo level (with optional color/description), and set the PR's full label set. Talks directly to the GitHub REST API — no shelling out to `gh`.

**Blocked by:** 01 (shares the `PRFacts`/`Label`/`Rule` data types the engine produces and consumes).

**Status:** done

- [x] Fetches the PR's changed files, including rename detection (GitHub's compare/files API reports `previous_filename` for renames) and maps it into the engine's dual old/new path representation.
- [x] Fetches PR title, branch (head ref), and draft state.
- [x] Lists labels currently applied to the PR.
- [x] Lists repo labels and creates a missing one given a name plus optional color/description (falls back to GitHub's default color when none given).
- [x] Sets the PR's label set to a given list (additions and removals in one call where the API supports it).
- [x] Every method is tested against an `httptest`-based mock server replaying GitHub's actual request/response shapes (status codes, pagination, rename metadata field name) — no live network calls in tests.
- [x] Adapter has no knowledge of Rules or matching — it only translates between GitHub's wire format and the shared `PRFacts`/`Label` types.

## Comments

Implemented as `internal/backend` (the `Backend` interface + shared `Ref`/`Label` types) and `internal/backend/github` (the GitHub `Client`). `EnsureLabel` checks existence via `GET /repos/{owner}/{repo}/labels/{name}` before creating, so it's idempotent and doesn't clobber an existing label's color. `SetLabels` uses `PUT /repos/{owner}/{repo}/issues/{number}/labels`, which fully replaces the PR's label set in one call. Changed-file pagination loops on `per_page=100` until a short page. `WithBaseURL`/`WithHTTPClient` options make the client testable without touching the real API. `go build ./...`, `go test ./...`, `golangci-lint run ./...` all clean.

Commit: `ba653fb`.
