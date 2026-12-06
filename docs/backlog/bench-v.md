---
title: The metric in cmd/bench
status: open
labels: [metric]
---

- **Files:** `cmd/bench/`, `ROADMAP.md`, `docs/the_metric.py`
- **Problem:** `docs/research/the-metric.md` §5 designs the metric; it lives only in a Python script.
- **Goal:** implement it in Go, one function per part as in the script: the four value parts (fault J, survivor utility, fidelity, speed as geometric mean of per-repo speedups), the guards (contracts, 80% per-repo gap floor, 1.5× per-repo slowdown cap), the exact weighted log sum, one margin, the dual anchor (fixed and main) and a `bless` command for the anchor. Print the parts, not only the sum. Print M v2 beside it.
- **Depends on:** bench-contracts, bench-reference-stable, bench-aa-variance (their numbers set the margin).
- **Done when:** the scenario table and the audit table of `docs/the_metric.py` are Go regression tests with the same verdicts; the bench gate decides by this rule; ROADMAP "The metric" is rewritten with M v2 kept as history.
