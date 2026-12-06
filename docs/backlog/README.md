# Backlog

One file per item. Parallel agents and humans each touch only their own file, so no shared-file merge conflicts, and `status` shows who works on what.

## Format

`docs/backlog/<id>.md`: small YAML front matter, then Markdown.

```markdown
---
title: Timeout budget flag
status: open          # open | in-progress | done
labels: [cli]         # optional
---

- **Files:** ...
- **Problem:** ...
- **Goal:** ...
- **Done when:** ...
```

Add `assignee: <vm or person>` while `in-progress`.

## Ids

The id is the filename without `.md`.

- Legacy items keep their number: `13-timeout-budget-flag` is "item 13". Refer to them by number (`item 13`).
- New items have **no number**: `<short-slug>.md`, e.g. `flaky-test-quarantine.md`. Number allocation is the thing that collides across parallel branches (two branches both take `15`), so we don't allocate. Slugs collide only when two branches pick the same words, and then git reports it as an add/add conflict.
- Never rename or reuse an id. Link by id.

## Add

New file, `status: open`, with the same four fields (Files, Problem, Goal, Done when). Own PR, or in the PR that finds the problem.

## Pick

Pick an `open` item. First commit of your branch: set `status: in-progress` (+ `assignee`) and push, so others see it taken. A claim lives on its branch until the PR merges, so check every pushed branch, not just `origin/main`, before picking:

```sh
git fetch -q origin && git grep -l 'status: in-progress' $(git for-each-ref --format='%(refname)' refs/remotes/origin) -- docs/backlog/ ':!docs/backlog/README.md'
```

## Close

In the PR that does the work, set `status: done` and move the file to `docs/backlog/done/` (`git mv`, same name: the id does not change). So `docs/backlog/` lists only work that is open or in progress. Items that are rejected after evaluation: `done`, with the decision in `ROADMAP.md` as the item's "Done when" asks.

## List

```sh
grep -H --exclude=README.md '^status:' docs/backlog/*.md
```

Done items: `ls docs/backlog/done/`.
