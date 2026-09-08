# 04 — `--dry-run` flag

**What to build:** A `--dry-run` flag that runs the full decision flow (fetching PR facts and current labels, computing the diff via the engine) but performs no mutating backend calls — no label creation, no PR label updates — and instead prints the planned additions/removals.

**Blocked by:** 03.

**Status:** done

- [x] `--dry-run` still performs read-only backend calls (fetch PR facts, list current labels) so the printed diff reflects real state.
- [x] `--dry-run` performs zero mutating calls (no create-label, no set-labels).
- [x] Output clearly lists which labels would be added and which would be removed.
- [x] Exit code reflects whether the dry-run itself succeeded (read calls succeeded), independent of what the diff contains.
- [x] Test verifies that, given a fake `Backend`, no mutating method is invoked when `--dry-run` is set.

## Comments

Single `cli.BoolFlag` added to `Flags()`; `run()` checks `cmd.Bool("dry-run")` right after the diff is computed (and after the "no changes needed" short-circuit, which already applied identically to dry-run and real runs) — so the read calls (`PRFacts`, `CurrentLabels`) happen unconditionally before the dry-run check, and the mutating calls (`EnsureLabel`, `SetLabels`) are simply never reached. Tests use call counters on the fake backend to assert reads still happened and writes didn't, plus a stdout-content check for the planned diff.

Commit: `81b5858`.
