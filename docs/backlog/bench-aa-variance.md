---
title: Measure paired timing noise on the CI runner
status: in-progress
assignee: bench-aa-variance
labels: [metric, ci]
---

- **Files:** `.github/workflows/bench.yml`, `docs/data-bench/`, `ROADMAP.md`
- **Problem:** `docs/research/the-metric.md` §7 step 4. The metric's margin uses the paired time sd: 1.7% per rep from 12 local files. The gate's 0.5% band looks too tight. The CI runner was never measured with enough runs.
- **Goal:** 25 A/A paired runs (base against base) per repo on `ubuntu-latest`, kept as ndjson, with a DuckDB query giving sd per repo and its tail.
- **Done when:** the ndjson and query are in the repo; ROADMAP and the metric's margin use the measured sd; heavy tails, if found, are reported.
