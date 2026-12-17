# Backlog

One file per item under `docs/backlog/`. Never create a root `backlog/` directory; `make ci` (`repolint`) rejects it.

## Layout

- `docs/backlog/inbox/<slug>.md` — **Quarantine.** Raw field notes, agent friction logs, and retro ideas land here. Worker agents never pick from `inbox/`.
- `docs/backlog/<slug>.md` — **Open.** Approved, ready-to-work items.
- `docs/backlog/done/<slug>.md` — **Done.** Closed items moved here with `git mv` in the PR that solves them.

## Format

`docs/backlog/<id>.md`: small YAML front matter, then four required Markdown fields.

```markdown
---
title: Timeout budget flag
status: open
labels: [cli]
---

- **Files:** ...
- **Problem:** ...
- **Goal:** ...
- **Done when:** ...
```

## Immutable Spec Rule

Do not write `status: in-progress`, `assignee`, or timestamps into item files. An item file describes the problem, not transient execution state. Live ownership comes from running `kovan` VMs and open PRs (`head: backlog/<slug>`). A crashed VM leaves no stale lock in git.

## Ids

The id is the filename without `.md`.

- Legacy items keep their number (`04-enum-ordering-ror.md`).
- New items have **no number**: `<slug>.md` matching `^[a-z][a-z0-9-]{2,62}\.md$` (letter-first, matching `boxd` VM names and `backlog/<slug>` branches 1:1).
- Never rename or reuse an id. Link by id.

## Promote (`inbox/` -> open)

Before moving an item out of `inbox/`:
1. For mutator/noise ideas, count occurrences across the 10-repo corpus (`docs/data/`). If it appears in fewer than 2 places or hides real gaps (`RefGaps`), drop it and record the result under `ROADMAP.md` ("Measured and dropped").
2. Add concrete `Files`, `Problem`, `Goal`, and `Done when` (a unit test or `M` metric condition).

## Close

In the PR that does the work, set `status: done` and move the file to `docs/backlog/done/` (`git mv`, same name). Rejected items after evaluation also move to `done/` with the decision recorded in `ROADMAP.md`.
