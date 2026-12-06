---
title: "M v3 — Two-Layer OEC incorporating equivalent/arid FPR & speed saturation"
status: done
labels: []
---

- **Files:** `cmd/bench/`, `ROADMAP.md`, `docs/measurements.py`, `docs/labels/`
- **Problem:** `M v2 = D · F · ((T0 + 2)/(T + 2))^0.18` has a one-sided blind spot: `D` rewards killing dominators (TPR) with no penalty for reporting equivalent/arid survivors (FPR). Equivalent-pruning wins (like range-index and bitmask `&`) are invisible to `M v2`, and unbounded speed exponents allow trading quality for speed even when already fast.
- **Goal:** Design and calibrate `M v3` using a two-layer architecture so every change is again judged by a single abuse-resistant number:
  - **Inner layer (Skill Score `S`):** Combine `D` (TPR) with `FPR` measured on the adjudicated equivalent/arid label sets (`docs/labels/adjudicated.ndjson`, `arid-adjudicated.ndjson`) via a calibrated exchange rate `λ` and shifted baseline `max(0, 1 - λ)` so naive strategies (report everything / report nothing / random) all lock at `0`.
  - **Outer layer (Product + Desirability):** `M_v3 = max(0, S) · F · d_T(T)` with a speed desirability curve `d_T` (floor veto + saturation ceiling) so speed gains beyond "fast enough" cannot buy quality regressions.
  - **OEC stress tests before adoption:** Verify against all 3 naive strategies, deliberate bad-change inverse check, heldout faults (`data-faults-heldout/`), and rep-to-rep noise resolution.
- **Done when:** `M v3` is calibrated, stress-tested, documented in `ROADMAP.md` + `docs/measurements.py`, and wired into `cmd/bench`.
- **Outcome:** Superseded by `bench-v` (docs/research/the-metric.md): no M v3.
