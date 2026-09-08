# 06 — Forgejo backend adapter + CLI wiring

**What to build:** The Forgejo implementation of the `Backend` interface, plus wiring it into the existing CLI harness so the tool works end-to-end against a Forgejo PR. Talks directly to the Forgejo REST API — no shelling out to `tea`.

**Blocked by:** 01, 03.

**Status:** ready-for-agent

- [ ] Fetches PR changed files (including rename old/new path), title, branch, and draft state.
- [ ] Lists labels currently applied to the PR; lists/creates repo labels with optional color/description.
- [ ] Sets the PR's label set to a given list.
- [ ] Auto-detects backend/repo/PR from Forgejo Actions environment variables; existing `--backend`/`--repo`/`--pr` flags override.
- [ ] Resolves auth from `FORGEJO_TOKEN`, overridable by `--token`.
- [ ] Adapter tested against an `httptest`-based mock server replaying Forgejo's actual REST shapes; no live network calls in tests.
- [ ] Full flow (including `--dry-run`) verified against a real Forgejo PR.
- [ ] Note: Forgejo's API is close to Gitea's (06/07 may end up sharing an underlying HTTP client) — evaluate reuse when 07 is picked up, but each adapter and its tests stand on their own.
