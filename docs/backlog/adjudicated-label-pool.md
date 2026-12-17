---
title: "Expand adjudicated equivalent/arid label pool for M v3 FPR resolution"
status: open
labels: []
---

- **Files:** `docs/labels/sample.py`, `docs/labels/adjudicated.ndjson`, `docs/labels/adjudicated-holdout.ndjson` (new)
- **Problem:** The current adjudicated pool (`docs/labels/adjudicated.ndjson`) has only 50 mutants (23 equivalent/unproductive, of which R2b picks only 3), giving ~4.3% step resolution — too coarse to detect individual equivalent-pruning wins like `for i := range` or `x & mask`.
- **Goal:**
  - Sample 250–300 survivors across the 10 corpus repositories (stratified across ROR, COR, SDL, AOR, ERR) using `docs/labels/sample.py`.
  - Label with dual independent LLM raters (Claude + Gemini) using `docs/labels/prompt.md`; auto-accept agreements and adjudicate disagreements, targeting 150–200 equivalent/unproductive negatives (~0.5% FPR resolution).
  - Split into `dev` and `holdout` sets so new rules are tuned on `dev` and verified on unseen `holdout`.
- **Done when:** Both `dev` and `holdout` adjudicated NDJSON files are committed and wired into `M v3` evaluation.
- **Update (2026-12-06):** per `docs/research/the-metric.md` §7 step 6: blind labels and faults live outside the repo and answer one bit; mine faults on all 10 repos (closes #30 and attack A5: 468 mixed lines, 1,011 survivors on bloom, sjson, decimal, xstrings). The Ladder table needs about 10,000 blind items for ε+η of 0.14; today there are 92.
