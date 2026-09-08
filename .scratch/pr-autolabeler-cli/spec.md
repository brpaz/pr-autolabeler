Status: ready-for-agent

# PR Autolabeler CLI

## Problem Statement

Teams that use PR labels to categorize work (by area, type, etc.) have to apply those labels by hand, or write and maintain a bespoke labeling script per repo. Existing labeler actions are tied to a single git hosting backend (e.g. GitHub-only), so a team spread across GitHub, GitLab, Forgejo, and Gitea repos — or migrating between them — can't share one labeling config or tool.

## Solution

A single-binary CLI tool that runs once per PR (invoked from CI), reads a backend-agnostic YAML config of labeling Rules, inspects the PR's changed files/title/branch name, and adds or removes Managed Labels on the PR to match. The same config file works unchanged whether the repo is hosted on GitHub, GitLab, Forgejo, or Gitea.

## User Stories

1. As a maintainer, I want to define a Rule that labels any PR touching a given path glob, so that PRs are categorized by area (e.g. `area:api`) without manual tagging.
2. As a maintainer, I want to define a Rule that labels a PR based on its title matching a regex, so that PRs are categorized by type (e.g. `type:fix` from a Conventional Commits title).
3. As a maintainer, I want to define a Rule that labels a PR based on its branch name matching a regex, so that PRs are categorized by type even when the title doesn't follow a convention.
4. As a maintainer, I want a single Rule to apply multiple labels at once, so that one glob match (e.g. `docs/**`) can add both `area:docs` and `needs-review`.
5. As a maintainer, I want multiple Rules that each independently match to all apply their labels, so that a PR touching both `api/` and `docs/` gets both `area:api` and `area:docs` without precedence rules to learn.
6. As a maintainer, I want the same `.pr-autolabeler.yml` to work unchanged across GitHub, GitLab, Forgejo, and Gitea repos, so that I don't maintain per-backend labeling config.
7. As a maintainer, I want the tool to auto-detect which backend and PR it's running against from CI environment variables, so that I don't have to pass flags in the common case.
8. As a maintainer, I want to override auto-detection with explicit flags (`--backend`, `--repo`, `--pr`), so that I can run the tool locally or in a non-standard CI setup.
9. As a maintainer, I want the tool to read its auth token from a backend-specific environment variable (`GITHUB_TOKEN`, `GITLAB_TOKEN`, `FORGEJO_TOKEN`, `GITEA_TOKEN`), so that it picks up the token my CI already injects with no extra config.
10. As a maintainer, I want a `--token` flag that overrides the environment variable, so that I can supply a token from a non-standard secret store.
11. As a maintainer, I want a label that no longer matches any Rule to be automatically removed on the next run, so that labels stay accurate as a PR's content changes across pushes.
12. As a maintainer, I want labels not named in my config to be left alone regardless of who applied them, so that manual or third-party labels (e.g. `priority:high`) are never touched by this tool.
13. As a maintainer, I want a renamed file to be matched against both its old and new path, so that a label doesn't silently drop just because a file moved.
14. As a maintainer, I want draft PRs labeled the same as ready-for-review PRs, so that labels reflect what the PR touches regardless of review state.
15. As a maintainer, I want a label referenced in my config to be created automatically (with optional color/description) if it doesn't exist on the backend yet, so that I don't need a manual per-repo setup step.
16. As a maintainer, I want the tool to exit non-zero and fail the CI job when a backend call errors, so that a broken token or permissions issue surfaces immediately instead of silently producing no labels.
17. As a maintainer, I want a `--dry-run` flag that prints the planned label additions/removals without calling the backend, so that I can verify a new Rule before it runs for real.
18. As a maintainer, I want to point the tool at a non-default config path via `--config`, so that I can keep the config somewhere other than the repo root if needed.
19. As a new user, I want a default config path of `.pr-autolabeler.yml` at the repo root, so that the tool works with zero flags once the file is in place.
20. As a maintainer, I want the config to have no backend-specific sections or overrides, so that I can trust a Rule behaves identically no matter which backend the repo is hosted on.

## Implementation Decisions

- **Language/tooling**: Go CLI (per project defaults), distributed as a single static binary.
- **Two-module architecture**:
  - **Decision engine** (backend-agnostic, pure): takes a list of Rules and a `PRFacts` value (changed file paths — including both old and new path for renames, title, branch name) plus the PR's currently-applied Managed Labels, and produces a label diff (`toAdd`, `toRemove`). Contains all matching logic (path glob OR, title regex, branch regex, OR'd across match fields; Rules OR'd/additive across each other; sync semantics for Managed Labels) and no I/O.
  - **Backend adapter**: a `Backend` interface implemented once per platform (GitHub, GitLab, Forgejo, Gitea) per ADR-0001, exposing: fetch PR facts (changed files with rename info, title, branch, draft state), list existing labels on the PR, list/create labels at the repo level, set the PR's label set. Each implementation talks directly to that platform's REST API — no shelling out to `gh`/`glab`/`tea`.
- **CLI resolution order**: backend and PR identity are auto-detected from CI environment variables (GitHub Actions, GitLab CI, and equivalents for Forgejo/Gitea Actions) first; `--backend`, `--repo`, `--pr` flags override auto-detection when present.
- **Auth resolution order**: backend-specific env var (`GITHUB_TOKEN` / `GITLAB_TOKEN` / `FORGEJO_TOKEN` / `GITEA_TOKEN`) based on the resolved backend; `--token` flag overrides.
- **Config schema** (YAML, default path `.pr-autolabeler.yml`, override via `--config`):
  - Top-level `rules:` — a flat list.
  - Each Rule: `match:` object with optional `paths:` (glob list), `title:` (regex string), `branch:` (regex string) — all present fields OR'd; `labels:` — list of label names.
  - Optional top-level `labels:` map keyed by label name, each entry optionally specifying `color:` and `description:` for auto-creation; a label with no entry here still gets auto-created with the backend's default color.
  - No backend-specific keys anywhere in the schema (ADR-0002).
- **Managed Label set** = the union of every label name appearing in any Rule's `labels:` list. On each run, the tool computes the desired subset (Rules that match) and reconciles it against the Managed Label set currently on the PR: adds what's missing, removes any Managed Label present but no longer desired. Labels on the PR that aren't in the Managed Label set are never read for removal purposes and never removed (ADR-0003).
- **Rename handling**: a renamed file contributes both its pre-rename and post-rename path to the changed-file set used for path-glob matching, regardless of whether the backend's API exposes rename metadata explicitly.
- **Draft PRs**: no special-casing; the full match/sync flow runs identically regardless of draft state.
- **Error handling**: any error from the Backend adapter (auth failure, rate limit, permission denied creating a label, network error) causes a non-zero exit and aborts the run. No built-in retry or continue-on-error flag — that's left to the CI system's own job-level error handling.
- **Dry-run**: a `--dry-run` flag runs the full decision engine and prints the computed `toAdd`/`toRemove` diff, skipping every mutating Backend call (label creation and PR label updates); read-only calls (fetching PR facts, listing existing labels) still happen so the diff is accurate.

## Testing Decisions

- Tests should assert on observable behavior (the label diff produced, or the sequence of Backend calls made) rather than internal function calls or private state.
- **Decision engine**: table-driven unit tests, no I/O, no mocks needed since the engine takes plain data in and returns plain data out. Cases should cover: single path-glob match, title-regex match, branch-regex match, OR combination within one Rule's match fields, multiple Rules both matching (additive), a Rule no longer matching after a Managed Label was previously applied (removal), a rename touching both old and new path, and a label present on the PR but absent from any Rule (left untouched).
- **Backend adapters**: one test suite per backend implementation, run against an `httptest`-style mock HTTP server that replays that platform's actual REST request/response shapes (status codes, pagination, rename metadata format) captured from real API docs/fixtures. Assert the adapter translates backend-specific payloads into the shared `PRFacts`/label types correctly, and that it issues the right HTTP calls (method, path, body) for create-label and set-labels operations.
- **CLI layer** (flag/env resolution, wiring engine output to adapter calls): a thin layer, tested with a handful of integration-style tests using a fake `Backend` implementation to verify resolution order (flags override env/auto-detect) and dry-run suppressing mutating calls.
- No prior art in this repo (greenfield) — patterns above follow standard Go table-driven testing and `net/http/httptest` conventions.

## Out of Scope

- Size-based labeling (lines/files changed thresholds) — deferred, different concern from content categorization.
- All-of (AND) semantics for path-glob lists — only any-of (OR) is supported in this spec.
- Backend-specific config overrides or per-backend Rule sections.
- A `--continue-on-error` flag or any built-in retry logic.
- Any long-running/daemon/webhook-server mode — the tool is strictly one-shot CLI.
- Wrapping `gh`/`glab`/`tea` CLIs instead of calling REST APIs directly.
- Label removal or sync for labels outside the Managed Label set.

## Further Notes

- Domain vocabulary (Backend, Rule, Managed Label, PR) is defined in `CONTEXT.md` at the repo root — use these terms as-is in code, docs, and future tickets.
- Three ADRs already recorded and binding for this spec: `docs/adr/0001-direct-backend-apis.md`, `docs/adr/0002-backend-agnostic-config.md`, `docs/adr/0003-managed-labels-sync.md`.
- A known operational gotcha not covered by this spec (implementation/docs concern, not a design decision): on GitHub, the default `GITHUB_TOKEN` for `pull_request`-triggered workflows from a fork PR has read-only permissions, which will cause label-writing calls to fail fail-closed as designed. Worth a callout in setup docs/README when written.
