# PR Autolabeler

A CLI tool that inspects a pull/merge request and applies labels to it based on rules in a config file, across multiple git hosting backends.

## Language

**Backend**:
A git hosting platform the tool can talk to (GitHub, GitLab, Forgejo, Gitea). Selected by auto-detection from CI environment or explicit flag.
_Avoid_: Provider, platform, forge

**Rule**:
A config entry with a `match` (any combination of changed-file globs, a title regex, a branch-name regex — present fields OR together) and one or more Labels. All Rules are evaluated on every run; every matching Rule's Labels are applied (additive, no first-match-wins).
_Avoid_: Condition, matcher

**Managed Label**:
Any label name that appears in the config's Rules. The tool owns the presence of Managed Labels on a PR: it adds them when their Rule matches and removes them when it no longer matches. Labels not named in the config are never touched, however they were applied.
_Avoid_: Tool label, synced label
