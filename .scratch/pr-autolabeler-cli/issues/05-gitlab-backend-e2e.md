# 05 — GitLab backend adapter + CLI wiring

**What to build:** The GitLab implementation of the `Backend` interface, plus wiring it into the existing CLI harness (config loading, flag/env resolution, dry-run, error handling already built in 03/04) so the tool works end-to-end against a GitLab merge request. Talks directly to the GitLab REST API — no shelling out to `glab`.

**Blocked by:** 01, 03.

**Status:** ready-for-agent

- [ ] Fetches MR changed files (including rename old/new path), title, source branch, and draft state.
- [ ] Lists labels currently applied to the MR; lists/creates project labels with optional color/description.
- [ ] Sets the MR's label set to a given list.
- [ ] Auto-detects backend/repo/MR from GitLab CI environment variables; existing `--backend`/`--repo`/`--pr` flags override.
- [ ] Resolves auth from `GITLAB_TOKEN`, overridable by `--token`.
- [ ] Adapter tested against an `httptest`-based mock server replaying GitLab's actual REST shapes; no live network calls in tests.
- [ ] Full flow (including `--dry-run`) verified against a real GitLab MR.
