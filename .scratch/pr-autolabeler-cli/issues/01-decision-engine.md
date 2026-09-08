# 01 — Decision engine

**What to build:** The backend-agnostic core: given a list of Rules and the facts about a PR (changed file paths, title, branch name), plus the set of Managed Labels currently applied to the PR, compute the label diff (which Managed Labels to add, which to remove) that brings the PR in line with the config. Also the YAML config loader that parses `.pr-autolabeler.yml` (or a `--config` path) into this Rule list, including the optional top-level `labels:` map for per-label color/description.

**Blocked by:** None — can start immediately.

**Status:** ready-for-agent

- [ ] A Rule's `match` supports `paths` (glob list), `title` (regex), `branch` (regex); any present field matching is sufficient (OR across fields).
- [ ] Within `paths`, matching is OR across the glob list (any changed file matching any glob is enough).
- [ ] Every Rule is evaluated independently; all matching Rules' labels are unioned into the desired set (no first-match-wins).
- [ ] The Managed Label set is the union of every label name across all Rules' `labels:` lists.
- [ ] Given the desired set and the PR's currently-applied Managed Labels, the diff adds labels in the desired set but not currently applied, and removes currently-applied Managed Labels not in the desired set.
- [ ] Labels currently on the PR that are not in the Managed Label set are never included in the diff's removals.
- [ ] A renamed file is represented as touching both its old and new path for the purposes of path-glob matching.
- [ ] Config parses a flat `rules:` list and an optional top-level `labels:` map (`color`, `description` per entry); invalid YAML or an unknown field produces a clear error.
- [ ] No I/O or backend dependency anywhere in this module — pure functions over plain data types.
- [ ] Table-driven unit tests cover: single path-glob match, title-regex match, branch-regex match, OR combination within one Rule, two Rules both matching (additive), a previously-applied Managed Label whose Rule no longer matches (removal), a rename touching old+new path, and a non-Managed label present on the PR (left out of the diff).
