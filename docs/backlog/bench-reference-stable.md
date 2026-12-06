---
title: A stable reference so the metric can see small wins
status: in-progress
assignee: bench-reference-stable
labels: [metric]
---

- **Files:** `docs/data*`, `docs/corpus.sh`, `cmd/bench/score.go`
- **Problem:** `docs/research/the-metric.md` §5.3 and §6. Verdict noise is about 3.1 weighted units today. So the margin is 0.041 in ln V, and real merged wins (+0.2% to +0.4%: #31, #40, ord-classes) are not certified. No single verdict price fits the owner's past decisions until noise is ≤ 0.1 units.
- **Goal:** rebuild the reference from 5–10 exhaustive runs; drop cells that flip between runs; take each verdict in the bench as the majority of the paired reps.
- **Done when:** verdict noise sd across main builds is measured and ≤ 0.1 units (or the lowest reached, with why); `docs/the_metric.py --sigma-e <new>` rerun and its tables updated in `the-metric.md`.
