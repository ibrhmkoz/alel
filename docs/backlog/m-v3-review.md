---
title: Review M v3 for abuse holes, then make it the gate's metric
status: open
labels: [metric]
---

- **Files:** `docs/backlog/11-m-v3-oec.md`, `ROADMAP.md`, `cmd/bench/`, `docs/labels/`
- **Problem:** The bench gate (ADR-0011) merges only changes that keep M. M v2 has a one-sided hole (item 11): reporting equivalent or arid survivors costs nothing, and speed has no ceiling. Agents in a self-feeding loop will find any hole the metric leaves. So the metric must have none we know of before the loop runs at scale.
- **Goal:** Go over item 11's two-layer design once more with agy before it is calibrated. For each way to raise M v3 without making alel better (report everything, report nothing, skip slow repos, overfit the label sets, trade F for T near the ceiling, game the dominator set, change the corpus or constants), say whether the design blocks it and how. Fix the design in item 11 where it does not. Then do item 11 and switch `cmd/bench` and the bench gate to M v3.
- **Done when:** a table of abuse cases, each blocked with the reason or recorded as an accepted risk, is in ROADMAP beside the metric; item 11 is done; the bench gate reads M v3.
