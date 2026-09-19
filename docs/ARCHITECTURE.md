# Architecture

`pr-autolabeler` is a one-shot CLI: it runs once per pull/merge request, decides which labels the PR should carry, and reconciles them on the git hosting **Backend**. Vocabulary (Backend, Rule, Managed Label) is defined in [CONTEXT.md](../CONTEXT.md).

## Modules

```mermaid
flowchart LR
    main["cmd/pr-autolabeler"] --> app["internal/app"]
    app --> root["commands/root"]
    root --> label["commands/label"]
    label --> config["config"]
    label --> rules["rules (decision engine)"]
    label --> backend["backend (interface)"]
    backend --> github["backend/github"]
    backend --> gitlab["backend/gitlab"]
    backend --> forgejo["backend/forgejo"]
    backend --> gitea["backend/gitea"]
```

| Package                | Responsibility                                                                                                                                      |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| `internal/rules`       | Pure decision engine. Matches Rules against `PRFacts` and returns a `Diff` (`ToAdd`/`ToRemove`) limited to Managed Labels. No I/O.                   |
| `internal/config`      | Loads and validates the YAML config into `rules.Rule` values plus optional label metadata (color/description).                                       |
| `internal/backend`     | The `Backend` interface (`PRFacts`, `CurrentLabels`, `EnsureLabel`, `SetLabels`) and shared types. Knows nothing about Rules.                         |
| `internal/backend/*`   | One adapter per platform, each calling that platform's REST API directly ([ADR-0001](adr/0001-direct-backend-apis.md)).                              |
| `internal/commands/label` | CLI wiring: resolves backend/repo/PR (CI environment, overridden by flags) and the token, then runs the flow below.                              |

Dependencies point inwards: the engine and the `Backend` interface are defined without reference to any platform, and the command layer receives its dependencies (`Deps`) so tests substitute an in-memory backend.

## Run flow

```mermaid
sequenceDiagram
    participant CLI as commands/label
    participant B as Backend
    participant E as rules
    CLI->>CLI: resolve target + token, load config
    CLI->>B: PRFacts(ref)
    CLI->>B: CurrentLabels(ref)
    CLI->>E: Plan(rules, facts, current)
    E-->>CLI: Diff{ToAdd, ToRemove}
    alt --dry-run
        CLI-->>CLI: print planned diff, stop
    else
        CLI->>B: EnsureLabel(l) for each ToAdd
        CLI->>B: SetLabels(current - ToRemove + ToAdd)
    end
```

Read calls always happen, so a dry run reflects real state. Any Backend error aborts the run with a non-zero exit; there is no retry.

## Key decisions

- [ADR-0001](adr/0001-direct-backend-apis.md) — call each platform's REST API directly instead of wrapping `gh`/`glab`/`tea`.
- [ADR-0002](adr/0002-backend-agnostic-config.md) — the config has no backend-specific keys.
- [ADR-0003](adr/0003-managed-labels-sync.md) — labels named in the config are synced (added and removed); all others are left alone.

## Backend notes

- Renames contribute both the old and new path to `PRFacts.ChangedPaths`.
- GitHub and GitLab default to `api.github.com` / `gitlab.com`; `--base-url` (or `GITHUB_API_URL` / `CI_API_V4_URL` in CI) points them at GitHub Enterprise Server or self-hosted GitLab.
- Forgejo and Gitea have no default host; the instance URL is required.
- The Forgejo and Gitea adapters are near-identical and stand alone; a shared HTTP client is a possible future consolidation.
