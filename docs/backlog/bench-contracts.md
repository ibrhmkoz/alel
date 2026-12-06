---
title: Bench contract tests (the metric's guards)
status: in-progress
assignee: bench-contracts
labels: [metric, ci]
---

- **Files:** `cmd/bench/`, `cmd/alel/`, `internal/mutant/`
- **Problem:** `docs/research/the-metric.md` §7 step 1. Several attacks are closed only by contracts that nothing checks today: one mutant per line in default mode, unknown keys not above base, default ⊆ `-all`, scoring on `choose()` before the per-line pick, and Confirm's flake check.
- **Goal:** each contract is a test or a bench guard. Confirm gets a synthetic flaky test: a test that fails once in two runs must not count as a kill.
- **Done when:** attacks #4, #9, #11, #14, #19, #23 of `docs/the_metric.py`'s table are shown closed by these guards (port the rows as Go tests); `make ci` under ten seconds.
