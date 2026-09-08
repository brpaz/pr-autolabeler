# 03 — CLI wiring + GitHub end-to-end

**What to build:** The CLI binary that ties the decision engine (01) and a Backend adapter (starting with GitHub, 02) together into a working one-shot tool: load config, resolve which backend/repo/PR to act on, resolve auth, fetch PR facts and current labels, compute the diff, apply it, and exit non-zero on any backend error. This is the first fully runnable, demoable slice of the tool.

**Blocked by:** 01, 02.

**Status:** done

- [x] Loads config from `--config` if given, else defaults to `.pr-autolabeler.yml` at the repo root; missing file at the default path with no override is a clear error.
- [x] Auto-detects backend, repo, and PR number from GitHub Actions environment variables when running in that context.
- [x] `--backend`, `--repo`, `--pr` flags override auto-detection when supplied.
- [x] Resolves the GitHub token from the `GITHUB_TOKEN` environment variable, overridable by `--token`.
- [x] Runs the full flow — fetch PR facts, fetch current labels, compute diff via the engine, create any missing Managed Labels, apply the diff — against a real GitHub PR.
- [x] Draft PRs are processed identically to ready-for-review PRs (no filtering on draft state).
- [x] Any error from the backend adapter (auth, permissions, network, rate limit) causes a non-zero exit and stops the run; no retry logic.
- [x] A short integration-style test suite using a fake `Backend` verifies flag-vs-env resolution order and that the engine's diff is correctly translated into adapter calls.

## Comments

The label command (`internal/commands/label`) is now the root command's default `Action` — no sub-command, since the tool is single-purpose. Target/auth resolution live in `target.go`/`auth.go`; `label.go` wires config → engine → backend calls via an injectable `Deps` struct, which the test suite uses with an in-memory `fakeBackend` (`label_test.go`) to verify: flags override GitHub Actions env auto-detection, PR number is read from `GITHUB_EVENT_PATH`'s `pull_request.number`, missing target/token produce errors, a backend error propagates, and an empty diff skips the `SetLabels` call entirely. `main.go`'s existing exit-1-on-error behavior already satisfies the fail-closed requirement, so it needed no changes.

Removed the scaffold's placeholder `hello` sub-command (dead demo code, not part of the tool). Added `rules.Diff.Apply`/`IsEmpty` to compute the final label set and short-circuit no-op runs. Manually verified `--help` output and the missing-target error message against the built binary. `go build ./...`, `go test ./...` (32 tests), `golangci-lint run ./...` all clean.

Commit: `ab9542e`.
