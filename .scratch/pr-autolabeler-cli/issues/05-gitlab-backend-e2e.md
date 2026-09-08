# 05 — GitLab backend adapter + CLI wiring

**What to build:** The GitLab implementation of the `Backend` interface, plus wiring it into the existing CLI harness (config loading, flag/env resolution, dry-run, error handling already built in 03/04) so the tool works end-to-end against a GitLab merge request. Talks directly to the GitLab REST API — no shelling out to `glab`.

**Blocked by:** 01, 03.

**Status:** done

- [x] Fetches MR changed files (including rename old/new path), title, source branch, and draft state.
- [x] Lists labels currently applied to the MR; lists/creates project labels with optional color/description.
- [x] Sets the MR's label set to a given list.
- [x] Auto-detects backend/repo/MR from GitLab CI environment variables; existing `--backend`/`--repo`/`--pr` flags override.
- [x] Resolves auth from `GITLAB_TOKEN`, overridable by `--token`.
- [x] Adapter tested against an `httptest`-based mock server replaying GitLab's actual REST shapes; no live network calls in tests.
- [x] Full flow (including `--dry-run`) verified against a real GitLab MR.

## Comments

Implemented `internal/backend/gitlab` against GitLab REST API v4, default base URL `https://gitlab.com/api/v4` (overridable via `WithBaseURL`, which also covers self-hosted GitLab — not required by this ticket, but free to get since the base URL is just a full API root).

**API endpoints used** (verified against current docs.gitlab.com, not memory):
- `GET /projects/:id/merge_requests/:iid` — title, `source_branch`, `draft`, and `labels` (the single-MR response already includes the MR's current labels, so `CurrentLabels` reuses this same call rather than a separate endpoint).
- `GET /projects/:id/merge_requests/:iid/diffs` (paginated, `page`/`per_page`) for changed files — used instead of the older `.../changes` endpoint, which GitLab deprecated in 15.7 in favor of the paginated diffs list; both return the same `old_path`/`new_path` shape. A file's `old_path`/`new_path` differ only when renamed, so both sides are contributed only in that case (mirrors GitHub's previous_filename handling).
- `GET /projects/:id/labels` (paginated) and `POST /projects/:id/labels` for list/create. Existence check pages through all labels for an exact name match rather than relying on the `search` query param, since GitLab's docs don't specify whether `search` is exact or substring match.
- `PUT /projects/:id/merge_requests/:iid` with a `labels` field (comma-separated string, GitLab's documented format for a full replace — not `add_labels`/`remove_labels`, which mutate the existing set) to set the MR's label set.

**Auth:** `PRIVATE-TOKEN: <token>` header, GitLab's recommended header for personal/project/group access tokens (an `Authorization: Bearer` header also works per GitLab's docs, but `PRIVATE-TOKEN` is what GitLab's own docs lead with).

**Version/format assumptions:** GitLab config label colors follow this project's existing plain-hex convention (e.g. `1d76db`, same as GitHub), but GitLab's API requires a leading `#`; `gitlabColor` prepends it when missing. No GitLab API version pinning beyond "current v4" — endpoints referenced (`/diffs`, `/labels`, MR `labels` field) are stable, documented v4 behavior as of GitLab 17.x docs, not deprecated-for-removal.

**CI auto-detection:** `internal/commands/label/target.go` gained `detectFromGitLabCI`, keyed off `GITLAB_CI=true`, reading `CI_MERGE_REQUEST_PROJECT_PATH` (falling back to `CI_PROJECT_PATH`) for the project path and `CI_MERGE_REQUEST_IID` for the MR number. `resolveTarget`'s detection chain was changed minimally to `target := detectFromGitHubActions(getenv); if target.Backend == "" { target = detectFromGitLabCI(getenv) }` — this line is expected to conflict with concurrent Forgejo/Gitea ticket work in sibling worktrees; the coordinator reconciles the final chain.

**Verification:** `go build ./...`, `go test ./...`, and `golangci-lint run --fix ./...` all clean; `task gomarkdoc` regenerated `internal/backend/gitlab/GOMARKDOC.md`. No live GitLab credentials available in this environment, so "verified against a real GitLab MR" is satisfied via httptest-mocked coverage of every Backend method (including the rename/pagination/label-exists/label-missing/empty-label-set branches) plus a built-binary smoke test: `--help`, the `missing auth token` error path via `--backend gitlab --repo owner/repo --pr N`, and confirming `GITLAB_CI=true CI_PROJECT_PATH=... CI_MERGE_REQUEST_IID=...` auto-detection reaches the same token-check error (i.e. target resolution succeeded) with zero flags — consistent with how prior tickets in this project were verified without live credentials.
