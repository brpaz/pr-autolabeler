# 07 — Gitea backend adapter + CLI wiring

**What to build:** The Gitea implementation of the `Backend` interface, plus wiring it into the existing CLI harness so the tool works end-to-end against a Gitea PR. Talks directly to the Gitea REST API — no shelling out to `tea`.

**Blocked by:** 01, 03.

**Status:** done

- [x] Fetches PR changed files (including rename old/new path), title, branch, and draft state.
- [x] Lists labels currently applied to the PR; lists/creates repo labels with optional color/description.
- [x] Sets the PR's label set to a given list.
- [x] Auto-detects backend/repo/PR from Gitea Actions environment variables; existing `--backend`/`--repo`/`--pr` flags override.
- [x] Resolves auth from `GITEA_TOKEN`, overridable by `--token`.
- [x] Adapter tested against an `httptest`-based mock server replaying Gitea's actual REST shapes; no live network calls in tests.
- [ ] Full flow (including `--dry-run`) verified against a real Gitea PR — no live Gitea instance/credentials available in this environment; substituted with full `httptest` coverage plus a manual `--help`/error-path smoke test of the built binary (see Comments).
- [x] Note: Gitea's API is close to Forgejo's — check ticket 06 for shared HTTP client reuse before writing one from scratch. (Ticket 06 was not yet implemented in this worktree when this ticket was picked up, and each ticket's acceptance criteria says "each adapter and its tests stand on their own," so a standalone `internal/backend/gitea` client was written. If ticket 06 lands a shared HTTP client, a follow-up refactor can consolidate both.)

## Comments

**API version assumptions.** Researched against the current Gitea API docs (docs.gitea.com, "Gitea API 1.27.3" at the time of writing) via WebFetch/WebSearch rather than from memory, per this project's engineering practice. No live Gitea instance was available to verify against, so behavior is based on the published API docs and the `go-gitea/gitea` PR that introduced the changed-files endpoint (#21177). Endpoints used:
- `GET /repos/{owner}/{repo}/pulls/{index}` — title, draft, `head.ref` (branch).
- `GET /repos/{owner}/{repo}/pulls/{index}/files?limit=&page=` — paginated changed files.
- `GET /repos/{owner}/{repo}/issues/{index}/labels` — labels currently on the PR (Gitea PRs share the issue label endpoints, confirmed in docs).
- `GET /repos/{owner}/{repo}/labels` — list repo labels (used by `EnsureLabel` to check existence).
- `POST /repos/{owner}/{repo}/labels` — create a repo label.
- `PUT /repos/{owner}/{repo}/issues/{index}/labels` — replace the full label set (accepts a JSON body `{"labels": [...]}` of label name strings, confirmed via the operation docs — Gitea also accepts numeric label IDs, but this tool only ever passes names, matching the `Backend` interface contract).

**Rename handling.** Gitea's `/pulls/{index}/files` response is a `ChangedFile` object with `filename`, `previous_filename`, and `status` fields — the same shape GitHub uses. A rename carries the new path in `filename` and the old path in `previous_filename`, so `PRFacts` contributes both sides exactly like the GitHub adapter does. No API limitation found here; this is a straightforward, well-supported case (unlike the concern raised in the ticket prompt).

**EnsureLabel divergence from GitHub.** Gitea has no "get label by name" endpoint — only `GET /repos/{owner}/{repo}/labels/{id}` by numeric ID. So unlike the GitHub adapter (which probes `GET /labels/{name}` and creates on 404), the Gitea adapter lists all repo labels via `GET /repos/{owner}/{repo}/labels` and checks for a name match before creating. Also, Gitea's label creation requires the `color` field to carry a leading `#` (its docs show `#00aabb`), whereas GitHub's does not; the adapter normalizes this by prepending `#` when the caller's `backend.Label.Color` lacks one.

**Base-URL problem.** There is no public multi-tenant Gitea SaaS, so `gitea.New(token, instanceURL string, opts ...Option) *Client` takes the instance's base URL as a required constructor argument with no default — it appends `/api/v1` internally, so callers (CLI flag or auto-detection) always pass the bare instance root (e.g. `https://git.example.com`), matching the `--base-url` flag's documented example. Resolution order in `resolveTarget` (`internal/commands/label/target.go`): Gitea Actions auto-detection populates `Target.BaseURL` first, then an explicit `--base-url` flag overrides it. If the resolved backend is `gitea` and no base URL was found either way, `resolveTarget` returns a clear error before any backend call is attempted.

Added a `--base-url` flag to `internal/commands/label/label.go`'s `Flags()` (it did not exist yet when this ticket was picked up) and a `BaseURL` field to `Target` in `target.go` (additive). Also changed `Deps.NewBackend`'s signature from `func(backendName, token string) (backend.Backend, error)` to `func(backendName, token, baseURL string) (backend.Backend, error)` — GitHub's implementation ignores the new argument. This touches the same function two other concurrent agents (GitLab/Forgejo tickets) are also editing in separate worktrees for their own backends' analogous base-URL/self-hosted needs; the coordinator will reconcile the merge. `internal/commands/label/label_test.go` was updated only mechanically (function-signature arity) to keep the build green after this change.

**Gitea Actions environment variables used for auto-detection** (`detectFromGiteaActions` in `internal/commands/label/target.go`):
- `GITEA_ACTIONS` — Gitea's own marker, always `"true"` on a Gitea Actions runner. Used both to gate `detectFromGiteaActions` and, in `detectFromGitHubActions`, to bail out early — this is the disambiguator.
- `GITHUB_REPOSITORY` — `owner/repo`, same shape as real GitHub Actions.
- `GITHUB_EVENT_PATH` — path to the webhook payload JSON; reused the existing `pullRequestNumberFromEvent` helper since Gitea Actions mirrors the `pull_request.number` event shape.
- `GITHUB_SERVER_URL` — the Gitea instance's own base URL (e.g. `https://git.example.com`), despite the `GITHUB_` prefix — Gitea sets this for GitHub Actions compatibility. Used to populate `Target.BaseURL`. (Gitea also sets `GITHUB_API_URL` pointing at `<instance>/api/v1` directly, but `GITHUB_SERVER_URL` was chosen since it matches the `--base-url` flag's documented "instance root" semantics and what `gitea.New` expects, avoiding an extra strip-suffix step.)

**Disambiguating Gitea from real GitHub Actions.** Per Gitea's docs, a Gitea Actions runner sets `GITHUB_ACTIONS=true` for GitHub Actions compatibility *in addition to* its own `GITEA_ACTIONS=true` marker — real GitHub Actions never sets `GITEA_ACTIONS`. `detectFromGitHubActions` now checks `GITEA_ACTIONS != "true"` before claiming the run as GitHub, and `resolveTarget` tries `detectFromGitHubActions` first, falling back to `detectFromGiteaActions` only when the former returns an empty `Target.Backend`. This means a Gitea runner never gets misidentified as GitHub, and vice versa (real GitHub Actions never sets `GITEA_ACTIONS`, so `detectFromGiteaActions` correctly no-ops there).
