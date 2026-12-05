---
title: How many review rounds a PR needs, from its risk
status: open
labels: [flow, research, metric]
---

- **Files:** `docs/adr/0011-backlog-flow.md`, a new `docs/data-reviews/`
- **Problem:** Every PR gets one agy review today, whatever its size or risk. A one-line docs change and a change to how mutants run cost the same review. We do not know how often a review finds a real bug, or when a second review would pay.
- **What is known (to read in full):**
  - LLM review precision is low. On SWR-Bench, 1000 real PRs, precision was about 8-10% and recall 14-21%; aggregating 10 sampled runs raised the score over 43% and doubled recall: [SWR-Bench](https://arxiv.org/abs/2509.01494). So more passes can pay, and the cost is false positives.
  - Just-in-time defect prediction ranks changes by risk per review effort; with 20% of the effort it found 35% of defect-inducing changes: [JIT quality assurance (TSE)](https://sail.cs.queensu.ca/data/pdfs/TSE_ALarge-ScaleEmpiricalStudyOfJust-in-TimeQualityAssurance.pdf), [calibration of JIT models](https://arxiv.org/pdf/2504.12051), [feature sets](https://arxiv.org/pdf/2209.13978).
  - Human review: larger changes get slower reviews with fewer comments; splitting a change cut false positives but not defects found; fewer reviewers went with more later bug fixes in two of three systems: [Bavota & Russo, ICSME 2015](https://people.lu.usi.ch/bavotg/papers/icsme2015_code_review.pdf), [Krutauz et al. 2020](https://arxiv.org/pdf/2005.09217), [distributed review study](https://jserd.springeropen.com/articles/10.1186/s40411-018-0058-0).
  - Agent reviews reach decisions faster but carry review smells more often: [1.02M PRs study](https://arxiv.org/html/2607.13196v1). AI reviewers can be fooled by adaptive revisions: [attacks on AI PR reviewers](https://arxiv.org/pdf/2610.05399).
  - Not found: a study that sets review depth by predicted risk and measures escaped defects. That is the gap.
- **Goal:** Measure on our own PRs, then set a rule. For each review point record: PR features (lines, files, packages, touches a mutant path, alel survivors before the fix), and the outcome (fixed with a commit = true, answered as wrong = false, later bug in that code = missed). From that, pick the number of reviewers or sampled passes per risk tier, and whether a second model (Claude and agy) beats a second pass of one. alel's own survivors are a check that needs no LLM: a review point that a mutant would also have shown adds less.
- **Done when:** `docs/data-reviews/` holds the records for at least 30 PRs as ndjson with a DuckDB query that reproduces the numbers; ADR-0011's review step uses the tier rule; the papers above are read and cited with what we took from each.
