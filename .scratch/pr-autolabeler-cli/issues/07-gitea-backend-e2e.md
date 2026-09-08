# 07 — Gitea backend adapter + CLI wiring

**What to build:** The Gitea implementation of the `Backend` interface, plus wiring it into the existing CLI harness so the tool works end-to-end against a Gitea PR. Talks directly to the Gitea REST API — no shelling out to `tea`.

**Blocked by:** 01, 03.

**Status:** ready-for-agent

- [ ] Fetches PR changed files (including rename old/new path), title, branch, and draft state.
- [ ] Lists labels currently applied to the PR; lists/creates repo labels with optional color/description.
- [ ] Sets the PR's label set to a given list.
- [ ] Auto-detects backend/repo/PR from Gitea Actions environment variables; existing `--backend`/`--repo`/`--pr` flags override.
- [ ] Resolves auth from `GITEA_TOKEN`, overridable by `--token`.
- [ ] Adapter tested against an `httptest`-based mock server replaying Gitea's actual REST shapes; no live network calls in tests.
- [ ] Full flow (including `--dry-run`) verified against a real Gitea PR.
- [ ] Note: Gitea's API is close to Forgejo's — check ticket 06 for shared HTTP client reuse before writing one from scratch.
