---
title: "Hint when a survivor turns a condition into a constant"
status: in-progress
assignee: constant-condition-hint
labels: [cli]
---

- **Files:** `cmd/alel/report.go`, `internal/mutant/`, `docs/measurements.py`, `ROADMAP.md`
- **Problem:** Some survivors make a condition constant: COR `if s.Running` → `if true`, or ROR `r.Error == ""` → `r.Error >= ""` (always true for strings, as `n >= 0` is for unsigned). Such a survivor usually means the condition is redundant, not that a test is missing. The fix is to delete code. On 2026-12-05, `make ci` on the kovan send/wait change reported 3 survivors. 2 were this kind, and both were fixed by deleting the condition. The report looks the same for both kinds. So the reader starts writing a test first.
- **Goal:** Evaluate a hint on such survivors, e.g. `(condition is now always true: redundant?)`, with the skill's "equivalent mutant: simplify" bucket in mind.
- **Done when:** Measured on the corpus (how often constant-condition survivors are redundant code vs. real gaps). The decision is in `ROADMAP.md`. The hint is implemented with report tests if it is worth it.
