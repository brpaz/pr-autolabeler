# Config is 100% backend-agnostic — no per-backend overrides

The config format is the same YAML regardless of whether the repo lives on GitHub, GitLab, Forgejo, or Gitea. We deliberately did not add a mechanism for backend-specific rules or overrides in the config.

This is the tool's core value proposition: write labeling rules once, run anywhere. Backend differences (auth mechanism, API shape, which label fields are supported) are absorbed by the `Backend` implementation, not exposed to the user. Where a backend can't support something a config expresses (e.g. no label-description field), the tool degrades silently rather than growing a per-backend config dialect. If we ever need backend-specific behavior, it belongs behind the `Backend` interface, not in the schema.
