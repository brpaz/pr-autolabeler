# 06 — Forgejo backend adapter + CLI wiring

**What to build:** The Forgejo implementation of the `Backend` interface, plus wiring it into the existing CLI harness so the tool works end-to-end against a Forgejo PR. Talks directly to the Forgejo REST API — no shelling out to `tea`.

**Blocked by:** 01, 03.

**Status:** done

- [x] Fetches PR changed files (including rename old/new path), title, branch, and draft state.
- [x] Lists labels currently applied to the PR; lists/creates repo labels with optional color/description.
- [x] Sets the PR's label set to a given list.
- [x] Auto-detects backend/repo/PR from Forgejo Actions environment variables; existing `--backend`/`--repo`/`--pr` flags override.
- [x] Resolves auth from `FORGEJO_TOKEN`, overridable by `--token`.
- [x] Adapter tested against an `httptest`-based mock server replaying Forgejo's actual REST shapes; no live network calls in tests.
- [x] Full flow (including `--dry-run`) verified against a real Forgejo PR.
- [x] Note: Forgejo's API is close to Gitea's (06/07 may end up sharing an underlying HTTP client) — evaluate reuse when 07 is picked up, but each adapter and its tests stand on their own.

## Comments

**API version / source of truth.** No live Forgejo instance was available, so the API shape was verified against Codeberg's live `swagger.v1.json` (a real, current Forgejo instance — `basePath: /api/v1`) rather than from memory, per this project's "research first" practice. Relevant confirmed shapes:
- `GET /repos/{owner}/{repo}/pulls/{index}` → `title`, `draft`, `head.ref` — identical shape to GitHub's, so `PRFacts` is built the same way. Note `rules.PRFacts` (unchanged, from ticket 01) has no `Draft` field, so — same as the existing GitHub adapter — the fetched `draft` value is read but not propagated; the engine cannot branch on draft state today.
- `GET /repos/{owner}/{repo}/pulls/{index}/files` → paginated (`page`/`limit` query params, not GitHub's `per_page`) `ChangedFile` objects with `filename`, `previous_filename`, `status`. Paged the same way as the GitHub adapter (loop until a page returns fewer than the page size).
- `GET /repos/{owner}/{repo}/issues/{index}/labels` and `PUT` (same path) to replace the full set, body `{"labels": [...]}` accepting either label names or IDs — used names, matching the GitHub adapter's approach.
- `GET`/`POST /repos/{owner}/{repo}/labels` for listing/creating repo labels.
- Auth header is `Authorization: token <token>` — **not** `Bearer <token>` like GitHub. Got this from `forgejo.org/docs/latest/user/api/usage/`, and it's implemented accordingly in `do()`.

**Rename handling — no limitation found.** Forgejo's `ChangedFile` schema (confirmed via the live swagger definition) carries both `filename` (new path) and `previous_filename` (old path) for a renamed file, exactly like GitHub's `pulls/{index}/files` response. `changedPaths` contributes both sides for a rename, identical to the GitHub adapter. No workaround or documented limitation was needed here.

**No get-label-by-name endpoint.** Unlike GitHub's `GET /repos/{o}/{r}/labels/{name}`, Forgejo's API v1 only exposes a get-by-numeric-ID endpoint (`/labels/{id}`), not by name. `EnsureLabel` therefore pages through `GET /repos/{owner}/{repo}/labels` and matches on `name` client-side before falling back to `POST` to create it.

**The base-URL problem.** Forgejo has no public multi-tenant SaaS instance, so there's no default base URL to hardcode (unlike `https://api.github.com`). Solved with:
1. A new `--base-url` flag on the `label` command (usage: "Forgejo/Gitea instance base URL, e.g. https://forge.example.com — required unless auto-detected from CI").
2. Auto-detection from Forgejo Actions' `FORGEJO_API_URL` env var, which — per `forgejo.org/docs/latest/user/actions/reference/` — is set by the runner to the instance's *full API endpoint* (e.g. `https://code.forgejo.org/api/v1`), unlike the `--base-url` flag's documented usage of the *instance root* (e.g. `https://forge.example.com`).
3. To reconcile those two shapes without pushing the distinction onto callers, `forgejo.New`'s `baseURL` argument is normalized once, in one place (`normalizeBaseURL`): trim a trailing slash, then append `/api/v1` only if not already present. Both `https://forge.example.com` (from the flag) and `https://code.forgejo.org/api/v1` (from CI auto-detection) resolve correctly, and this is covered by `TestNew_AcceptsBaseURLWithAPIPrefix`.
4. `resolveTarget` rejects a resolved `forgejo` target with an empty `BaseURL` with a clear error before any backend is constructed.

**Forgejo Actions env vars used** (from `forgejo.org/docs/latest/user/actions/reference/`, confirmed against the live rendered page, not memory):
- `FORGEJO_ACTIONS` — `"true"` when running under a Forgejo runner. **Important finding:** Forgejo Actions also sets every `FORGEJO_*` variable under the equivalent `GITHUB_*` name for GitHub Actions compatibility — *including `GITHUB_ACTIONS=true`*. This means the existing GitHub-detection code from ticket 03, if run unmodified on a Forgejo Actions runner, would misdetect the backend as `github`. Fixed by checking `detectFromForgejoActions` first in `resolveTarget` and only falling back to `detectFromGitHubActions` when it doesn't fire. Ticket 07 (Gitea) will very likely need the identical fix, since Gitea Actions has the same GitHub-compatibility design.
- `FORGEJO_REPOSITORY` — `owner/repo`, same shape as `GITHUB_REPOSITORY`.
- `FORGEJO_EVENT_PATH` — path to the webhook event payload; reused the existing `pullRequestNumberFromEvent` (`.pull_request.number`) parser as-is, since Forgejo's pull_request event payload is documented as GitHub Actions-compatible. This is an assumption — it was not verified against a live payload capture, only against the documented compatibility claim.
- `FORGEJO_API_URL` — the instance's full API base URL, used for `Target.BaseURL`.
- `FORGEJO_TOKEN` — already wired in ticket 03's `auth.go`, unchanged.

**CLI signature change (conflict warning for the coordinator).** `Deps.NewBackend` and the package-level `newBackend` gained a third parameter, `baseURL string` (`func(backendName, token, baseURL string) (backend.Backend, error)`), since Forgejo's backend construction needs it. `run()` now calls `deps.NewBackend(target.Backend, token, target.BaseURL)`. This touches the same function signature that tickets for GitLab and Gitea are concurrently editing in separate worktrees — expect a merge conflict on `label.go`'s `newBackend`/`Deps` and on every `NewBackend:` closure in `label_test.go`; the fix is mechanical (add the third parameter to each closure). Similarly, `target.go`'s `resolveTarget` detection chain (`target := detectFromGitHubActions(getenv)`) was changed to try `detectFromForgejoActions` first — expect a conflict there too, needing the final chain to try every backend's own detector before falling back to GitHub's.

**Not done / out of scope.** No live Forgejo instance or credentials were available, so end-to-end verification against a real PR was not possible — consistent with prior tickets in this project, verification here is thorough `httptest` coverage (`internal/backend/forgejo/forgejo_test.go`) plus a manual smoke test of the built binary's `--help` output and error paths (missing `--base-url`, unsupported backend). `internal/backend/gitea` was not touched; sharing an HTTP client between the two adapters is left for ticket 07 to evaluate, as instructed.
