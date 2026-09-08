# 03 — CLI wiring + GitHub end-to-end

**What to build:** The CLI binary that ties the decision engine (01) and a Backend adapter (starting with GitHub, 02) together into a working one-shot tool: load config, resolve which backend/repo/PR to act on, resolve auth, fetch PR facts and current labels, compute the diff, apply it, and exit non-zero on any backend error. This is the first fully runnable, demoable slice of the tool.

**Blocked by:** 01, 02.

**Status:** ready-for-agent

- [ ] Loads config from `--config` if given, else defaults to `.pr-autolabeler.yml` at the repo root; missing file at the default path with no override is a clear error.
- [ ] Auto-detects backend, repo, and PR number from GitHub Actions environment variables when running in that context.
- [ ] `--backend`, `--repo`, `--pr` flags override auto-detection when supplied.
- [ ] Resolves the GitHub token from the `GITHUB_TOKEN` environment variable, overridable by `--token`.
- [ ] Runs the full flow — fetch PR facts, fetch current labels, compute diff via the engine, create any missing Managed Labels, apply the diff — against a real GitHub PR.
- [ ] Draft PRs are processed identically to ready-for-review PRs (no filtering on draft state).
- [ ] Any error from the backend adapter (auth, permissions, network, rate limit) causes a non-zero exit and stops the run; no retry logic.
- [ ] A short integration-style test suite using a fake `Backend` verifies flag-vs-env resolution order and that the engine's diff is correctly translated into adapter calls.
