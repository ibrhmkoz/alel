---
title: "Say when a survivor is likely equivalent, so -strict needs fewer ignores"
status: in-progress
assignee: likely-equivalent-hints
labels: [cli, metric]
---

- **Files:** `internal/mutant/`, `cmd/alel/report.go`, `ROADMAP.md`, `docs/labels/`
- **Problem:** `-strict` fails on every survivor, also an equivalent one. The only way out is `//alel:ignore`. This repository has 137 of them outside tests. So ignores pile up, and each costs a reader the time to prove the mutant equivalent first. The constant-condition note (#52) shows a hint works: the report said "comparison always true", and the fix was to delete code, not write a test. On 2026-12-06 the only survivor while merging #56 was equivalent again: `dedupeIgnored` compacts a sorted slice with `a.Path == b.Path`, and `>=` is the same there (inbox `sorted-neighbor-equivalent`). The report read like a missing test.
- **Goal:** find the kinds of equivalent survivors that come up most, and give each a hint the report prints, as the constant-condition note does. Start from data, not guesses:
  1. Sort the 137 ignores by their reason and by the mutant they hide. Which shapes repeat (sorted neighbors, `len(x) > 0` before a range, a guard the caller already checks, ...)?
  2. Do the same with the equivalent labels in `docs/labels/adjudicated.ndjson`.
  3. For the top shapes, write a check in `internal/mutant` that tags the mutant, and measure on the corpus: how often it fires, and how often the tag is wrong (a labeled real gap).
  A hint only explains, it does not skip. Skipping is a separate decision per shape, made only on low error.
- **Done when:** the ignore count by shape is in `ROADMAP.md`; at least the top shape has a hint with report tests and a measured false rate on the labels; the decision per shape (hint, skip, or drop) is in `ROADMAP.md`.
