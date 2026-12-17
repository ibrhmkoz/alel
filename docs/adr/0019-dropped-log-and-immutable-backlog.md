# ADR-0019: Single Dropped Log and Immutable Backlog Items

- **Status:** Accepted
- **Date:** 2026-12-18
- **Supersedes:** Parts of [ADR-0011](0011-backlog-flow.md) (moving `Measured and dropped` out of `ROADMAP.md` and removing `docs/backlog/done/`)

## Context

ADR-0011 placed rejected ideas under `ROADMAP.md` ("Measured and dropped") and kept closed item files under `docs/backlog/done/`. In practice, two failure modes appeared:

1. **Stale hypotheses in `done/` poisoned searches.** `docs/backlog/done/constant-condition-hint.md` carried `status: done` above its pre-measurement hypothesis ("the condition is redundant, delete code"), while the corpus measurement disproving it lived only in `ROADMAP.md`.
2. **Transient fields in item files drifted.** Writing `status: in-progress` or `assignee` into Markdown files on feature branches left stale locks when VMs crashed and created unnecessary diffs.

## Decision

1. **`docs/dropped.md` is the single source of truth** for measured-and-dropped ideas, false-equivalent traps, and non-goals. Every entry carries `**Trap / Idea:**`, `**Evidence:**`, and `**Revisit only if:**`.
2. **`docs/backlog/done/` is removed.** Closing an item deletes its file (`git rm docs/backlog/<slug>.md`) in the PR that solves it. Closed work lives in code, tests, ADRs, and git history. Rejected items are removed and recorded in `docs/dropped.md`.
3. **Item files are immutable problem specs.** Do not write `status: in-progress`, `status: done`, `assignee`, or `claimed_at` into active items. Live ownership comes from running `kovan` VMs and open PRs.
4. **`make ci` (`internal/repolint`) enforces these rules** automatically: no root `backlog/`, no `docs/backlog/done/`, no `## Measured and dropped` in `ROADMAP.md`, boxd-valid slugs for active items, flat `.md` files in `docs/backlog/inbox/`, and required fields in `docs/dropped.md`.

## Consequences

- Agents and humans check one file (`docs/dropped.md`) before proposing or retrying an idea.
- `docs/backlog/` contains only `README.md`, `inbox/` (quarantine), and active open items.
