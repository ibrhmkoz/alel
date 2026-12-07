---
title: The judge should not share code with what it judges
status: open
labels: [metric]
---

- **Files:** `cmd/bench/`, `cmd/bench/guard.go`, `internal/matrix/`, `pkg/adequacy/`, `pkg/ndjson/`
- **Problem:** `cmd/bench` (the judge) imports `internal/matrix` (formerly `internal/killmatrix`), which alel also uses to run mutants. The guard counts every file the judge imports as the judge. So most alel PRs become "judge changes" that only the owner may merge: on 2026-12-06, #52 (constant-condition-hint), #54 (choose-returns-ignored) and #56 (timeout-budget-flag) were all flagged only for touching `internal/killmatrix`. An autonomous loop (ADR-0011) cannot run like that. The concern behind the rule is real: judge code merged today scores every later PR.
- **Goal:** the judge depends only on code that alel does not change in normal work. For example: the judge reads alel's `-json` output and the reference ndjson with its own small reader, and keeps its own copy of what it needs from `internal/matrix` (frozen, changed only with the owner). Then the guard's list shrinks to the judge's own files, the data and the workflows.
- **Done when:** `go list -deps ./cmd/bench` holds no package that `cmd/alel` changes in normal work; a test checks it; the guard list in `guard.go` and the workflow paths match; a PR that only touches `internal/matrix` runs the bench and is not flagged as a judge change; scores on the corpus are the same before and after (same ndjson output).
