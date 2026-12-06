---
title: Drift audit on fresh data, and re-blessing the anchor
status: open
labels: [metric]
---

- **Files:** `.github/workflows/`, `cmd/bench/`
- **Problem:** `docs/research/the-metric.md` §7 step 7. Each merge may lose up to one noise band on what the metric does not see. Over many merges this adds up.
- **Goal:** every ~20 merges or monthly, run main against the last audited commit on fresh libraries and faults the loop never saw. If an axis got worse, bisect and revert. Write when and how the owner re-blesses the fixed anchor.
- **Depends on:** bench-v, item 12's blind data.
- **Done when:** the audit job runs on a schedule and reports per axis; the re-bless rule is in ROADMAP.
