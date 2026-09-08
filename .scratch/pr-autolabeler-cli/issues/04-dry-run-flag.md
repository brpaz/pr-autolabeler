# 04 — `--dry-run` flag

**What to build:** A `--dry-run` flag that runs the full decision flow (fetching PR facts and current labels, computing the diff via the engine) but performs no mutating backend calls — no label creation, no PR label updates — and instead prints the planned additions/removals.

**Blocked by:** 03.

**Status:** ready-for-agent

- [ ] `--dry-run` still performs read-only backend calls (fetch PR facts, list current labels) so the printed diff reflects real state.
- [ ] `--dry-run` performs zero mutating calls (no create-label, no set-labels).
- [ ] Output clearly lists which labels would be added and which would be removed.
- [ ] Exit code reflects whether the dry-run itself succeeded (read calls succeeded), independent of what the diff contains.
- [ ] Test verifies that, given a fake `Backend`, no mutating method is invoked when `--dry-run` is set.
