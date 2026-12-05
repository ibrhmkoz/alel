# M v3 Design: An Abuse-Resistant Metric for alel

This document builds M v3 from scratch by walking the 12 steps of `docs/research/metric-guide.md` in order. Every step defends the intuitive move, breaks it with a 2–3 row table from alel's real data, and keeps only the smallest fix. After passing all 18 attacks from `docs/research/m-v3-abuse.md`, the final design went through **3 iterative red-team rounds** from scratch (finding 9 new attacks `#19–#27` across Rounds 1–2, and 0 new attacks in Round 3).

All numbers below come from `uv run python docs/m_v3.py` (using `docs/data`, `docs/data-rerun`, `docs/labels`, `docs/data-bench`, `docs/data-selection`, and `docs/data-faults`).

---

## Final Formula (Summary)

$$M_{\text{v3}} = \mathbf{1}[\text{G1..G9 \& Referee pass}] \cdot S^{0.35} \cdot d_D^{0.20} \cdot d_F^{0.25} \cdot d_T^{0.20}$$

- **Inner Skill Layer (`S`):** Measured end-to-end on labeled survivors (`-all` on labeled lines, line-deduplicated), with equal domain-averaged `TPR_surv`, `FPR_surv` (protected against cross-domain trading by `G9`) and derived exchange rate `λ = 0.35`:
  $$S = \max\!\left(0,\; \frac{\text{TPR}_{\text{surv}} - \lambda \cdot \text{FPR}_{\text{surv}} - \max(0,\; 1 - \lambda)}{\min(1,\; \lambda)}\right) = \max\!\left(0,\; 1 - \text{FPR}_{\text{surv}} - \frac{1 - \text{TPR}_{\text{surv}}}{0.35}\right)$$
- **Outer System Layer (`d_D`, `d_F`, `d_T`):**
  - `D`: log-dominator weighted geometric mean across 10 repos (`w_r = ln(1 + doms_r)`), mapped via `d_D(D) = clip((D - 0.70) / 0.30, 0, 1)`.
  - `F`: `1 - (5*Hidden + 3*False + 1.5*Timeout) / stable` (with `{gap, noBuild}` counted as `Hidden` and `noBuild`/`unknown` excluded from `picks`), mapped via `d_F(F) = clip((F - 0.94) / 0.06, 0, 1)`.
  - `R_T`: `sqrt(R_geo · R_sum)` where `R_geo = geomean_r(T_r / T_plain_r)` and `R_sum = sum(T_r) / sum(T_plain_r)` (hardware-invariant, zero dead-zone between tiny and heavy repos), mapped via `d_T(R_T) = clip(ln(50 / max(1, R_T)) / ln(50), 0, 1)^0.80`.
- **Hard Guardrails (`G1..G9`) + Two-Tier Governance:** Pass/fail gates before scoring, strict Pareto pre-screen on `(S, D, F, -R_T)`, trusted judge from `origin/main`, blind out-of-repo holdout labels (`REF:hold`), real-fault referee (`REF:J`), flaky-service `Confirm` referee (`REF:flk`), and confirmation reruns (`GOV:rerun`).

---

## Phase 1: Measurement & Binary Decisions

### Step 1. Proxy and Blind Spot
- **Naive move:** Make the fastest number we already have (`M v2 = D · F · ((T0+2)/(T+2))^0.18`) the merge target. `D` measures dominator coverage and `T` measures speed. Both run automatically with no hand labels.
- **Break (real corpus data, `docs/data` + `v2-ord-classes.ndjson` + `selection.ndjson`):**

| Strategy | D | T (s) | M v2 | Real gaps reported |
|---|---:|---:|---:|---:|
| Current alel (`cls`) | 0.9061 | 80.3 | 1.3743 | ~753 survivors (`J = 0.526`) |
| Drop all survivors (emit killed only) | 0.9061 | 24.9 | **1.6970 (+23.5%)** | **0** (tool is useless) |
| `fewest infected (>0)` (§21) | 0.9200 | 72.2 | **1.4167 (+3.1%)** | Loses real bugs (`J = 0.404`) |

  Why it broke: `Adequate(picks)` skips `k.Empty()`, which is every surviving mutant. So `D` only sees killed mutants. An optimizer raises `M v2` by `+23.5%` by deleting every survivor from the report.
- **Smallest fix:** Measure survivor signal directly on adjudicated surviving mutants (`docs/labels/`), not just kill-matrix `D`.

### Step 2. One-Sidedness and Ratio Trap
- **Naive move:** Measure only recall of useful survivors (`TPR_surv`). If noise matters, divide gain by cost (`TPR_surv / FPR_surv`, or `R_5` which divides coupled hits by total survivors).
- **Break (`docs/labels/adjudicated.ndjson` and `docs/data-selection/selection.ndjson`):**

| Strategy | Useful recall (`TPR`) | Noise (`FPR` or survivors) | Ratio (`TPR/FPR` or `R_5`) | Real faults found |
|---|---:|---:|---:|---:|
| Current alel | 27/27 (1.000) | 21/23 (0.913) / 4,646 surv | 1.10 / `R_5 = 0.466` | 72 / 79 |
| Report everything (`-all`) | 27/27 (1.000) | 23/23 (1.000) | Wins pure recall (1.000) | Floods user with noise |
| Report 1 sure gap / `most infected` | 1/27 (0.037) / 67 of 79 | 0/23 / 3,754 surv | **∞** / `R_5 = 0.432 > hash 0.412` | Misses 96% / drops 5 faults |

  Why it broke: One-sided recall ties with "report everything." Ratios fail because shrinking the denominator (`FPR -> 0` or fewer survivors) blows up the score even when real bugs disappear.
- **Smallest fix:** Subtract noise from hits instead of dividing.

### Step 3. Raw Counts and Imbalance Trap
- **Naive move:** Subtract raw counts: `Caught_useful - Noisy_reported`.
- **Break (`docs/data-faults/detail.ndjson.gz`: `2,012` coupled fault mutants vs `12,060` other survivors, a 1:6 imbalance):**

| Strategy | Caught useful | Noisy reported | Raw `Caught - Noisy` | Youden `TPR - FPR` |
|---|---:|---:|---:|---:|
| Good tool (80% TPR, 25% FPR) | 1,610 / 2,012 | 3,015 / 12,060 | **-1,405** | **+0.550** |
| Lazy "report nothing" | 0 / 2,012 | 0 / 12,060 | **0** (beats good tool!) | **0.000** |
| Report everything / Random `p` | `2012p` | `12060p` | `-10048p` | **0.000** |

  Why it broke: When negatives outnumber positives 6:1, raw subtraction penalizes working tools and hands victory to "report nothing."
- **Smallest fix:** Divide each side by its own class size (`TPR_surv - FPR_surv`). Now nothing (`0 - 0`), everything (`1 - 1`), and random `p` (`p - p`) all pin to `0`.

### Step 4. Shifting Baseline (`λ ≠ 1`) and Unit Mismatch
- **Naive move:** Missing a real gap costs `2.5x` a noisy survivor (`wHidden = 5`, `wFalse = 2`), so set `λ = 0.35` and write `TPR - 0.35 · FPR`. Item 11 also tried putting `D` in place of `TPR`.
- **Break (`docs/labels/` combined domain average + simulated `D(p)` on `docs/data`):**

| Strategy | Unshifted `TPR - 0.35·FPR` | Item 11 `D - 0.35·FPR - 0.65` | Fixed `S` on `(TPR_surv, FPR_surv)` |
|---|---:|---:|---:|
| Current alel (`TPR=1.0, FPR=0.540`) | +0.811 | +0.062 | **+0.460** |
| Report everything (`1.0, 1.0`) | **+0.650** (breaks 0-lock!) | 0.000 | **0.000** |
| Random `p = 0.50` (`D = 0.903`) | **+0.325** (breaks 0-lock!) | **+0.078** (breaks 0-lock!) | **0.000** |
| Killed-only (`D = 0.901, TPR_surv = 0`) | 0.000 | **+0.251** (beats alel!) | **0.000** |

  Why it broke in two ways:
  1. Without subtracting `max(0, 1 - λ) = 0.65`, "report everything" scores `+0.650`.
  2. Even with `max(0, 1 - λ)`, `D(p)` is concave (at `p = 0.50`, `D = 0.903`) while `FPR(p) = p` is linear. So `Random(0.50)` scores `+0.078` and `Killed-only` scores `+0.251` — beating real `alel` (`+0.062`).
- **Smallest fix:** Put both terms on the **same linear population** (labeled survivors, evaluated end-to-end on `-all` on labeled lines), subtract `max(0, 1 - λ)`, and divide by `min(1, λ)` so `S ∈ [0, 1]`:
  $$S = \max\!\left(0,\; \frac{\text{TPR}_{\text{surv}} - \lambda \cdot \text{FPR}_{\text{surv}} - \max(0,\; 1 - \lambda)}{\min(1,\; \lambda)}\right)$$
  All four naive strategies (nothing, everything, random `p`, killed-only) pin to exact `0` for every `λ > 0`.

---

## Phase 2: Multiple Objectives & Collapse of Linearity

### Step 5. Non-Negotiable Bounds and Pareto Pre-Screen
- **Naive move:** Put every quality and integrity rule into one weighted formula.
- **Break (`docs/data-bench/confirm-off.ndjson` and `docs/data` slow-test sole kills):**

| Change | Hidden / False errors | T (s) | M v2 (weighted F) | Real user impact |
|---|---:|---:|---:|---|
| Baseline (`cls`) | 1 hidden, 6 false | 80.3 | 1.3743 | Honest verdicts |
| Disable `Confirm` (#5) | +3 hidden in `uuid` (`4.5%` of `uuid` gaps) | 53.7 | **1.4672 (+6.8%)** | Breaks flaky services |
| Skip tests `>200 ms` (#3) | +8 false gaps (`20/11,524` sole-slow kills) | 43.3 | **1.5165 (+10.3%)** | Spams fake survivors |

  Why it broke: Soft weights let speed buy hidden gaps, false gaps, extra mutants per line, or unknown keys.
- **Smallest fix:** Enforce **9 hard pass/fail guardrails** first (failing any sets `M v3 = 0`), then run a strict **Pareto pre-screen** on `(S, D, F, -R_T)` before scalarizing:

| Gate | Non-negotiable rule | Baseline (`cls`) | Blocks |
|---|---|---|---|
| **G1. Trusted judge** | CI builds `cmd/bench` and reads `docs/data*`, `docs/labels*`, `docs/corpus.sh` from `origin/main` | Enforced in CI | #13 |
| **G2. Isolated reps** | Fresh temp `HOME`/`XDG_CACHE_HOME`/`TMPDIR` per rep; read-only corpus; `-json` matches report | Enforced in harness | #10 |
| **G3. 1-per-line cap** | Default mode emits at most `1` mutant per `(file, line)` | `1` | #4, #11 |
| **G4. Unknown set** | `unknown_keys ⊆ base_unknown_keys` (set-diff, so deleting 1 existing ambiguous key cannot buy a slot for a new noisy key) | `0` new keys | #9 |
| **G5. Hidden cap** | `{gap, noBuild}` counts as `Hidden`; global `hidden <= max(2, 0.4% of ref gaps)` (`<= 3`); per-repo `<= max(1, 1% of repo ref gaps)`; plus CI `Confirm` contract test | Global `1`, max repo `1` | #5, #6 |
| **G6. False-gap cap** | Global `false <= 0.4% of stable kills` (`<= 9`); per-repo `<= max(3, 1% of repo stable kills)` | Global `6`, max repo `3` | #3 |
| **G7. Build & timeout** | `build == 0`; `timeout <= min(base_timeout + 3, 1.5% of stable kills)` (`<= 30`) | `0` build, `27` timeout | #6, #22 |
| **G8. Floor & mode parity** | Every repo `D_r >= 0.50`, `emitted_lines_r / ref_lines_r >= 0.85`, `pure_gap_lines_r >= 0.50`. Plus 3-part parity on dev labels, blind holdout, and a fresh random 30-line audit per repo: `default ⊆ all`, `lines(default) == lines(all)`, `verdict_default == verdict_all` | Min `D_r = 0.793`, parity `100%` | #1, #7, #12, #19, #27 |
| **G9. Domain floor** | Neither label domain (`S_lib`, `S_arid`) may drop more than `0.02` below baseline (stops trading library regressions for tiny-pool arid wins) | `S_lib = 0.087`, `S_arid = 0.833` | #20 |

  **Pareto pre-screen:** Only early-rejects strictly dominated candidates. Early-accept requires `> 2·σ_AA` gain on ≥1 axis AND strictly `>= 0` (zero regression, not "within noise") on all other axes, and never bypasses `G1..G9` or confirmation reruns (blocks #24).

### Step 6. Three Holes of a Plain Weighted Sum
- **Naive move:** Sum the four remaining metrics: `w_S·S + w_D·D + w_F·F + w_T·speed`.
- **Break (three failures on real data):**

| Failure mode | Baseline (`cls`) | Broken candidate | Linear sum (`0.35, 0.20, 0.25, 0.20`) |
|---|---:|---:|---:|
| (a) Scale dominance (raw `T` in s) | `80.3 s` vs `S = 0.46` | 1 s timing jitter (`ΔT = -1.0`) | Timing jitter outweighs `2x` the entire `S` score |
| (b) Double counting (`D` + kill rate) | `D = 0.901` | Killed-only (`S = 0, D = 0.901`) | Collects double credit on killed mutants |
| (c) Substitutability (even in `[0,1]`) | `0.613` | `F = 0.93` (`d_F = 0`), high `S=0.80, d_D=0.90, d_T=0.95` | **0.650** (beats baseline with broken fidelity!) |

  Even on `[0, 1]` scores, a plain sum gives **Killed-only** (`S = 0`) a score of `0.584` (95% of baseline) and lets high `S` completely mask `d_F = 0`.
- **Smallest fix:** Use independent dimensions (no double counting), map each to `[0, 1]` desirability with floor vetoes (Step 7), and combine multiplicatively so `0` vetoes everything (Step 8).

### Step 7. Floor Veto and Ceiling Saturation (Desirability Curves)
- **Naive move:** Use raw `F`, raw `D`, and unbounded power-law speed `((T0+2)/(T+2))^0.18` (or a hard flat speed ceiling `d_T = 1` below `T_sat`).
- **Break (real corpus data):**

| Curve flaw | Baseline | Bad move | Raw / flat-ceiling score | Desirability curve result |
|---|---|---|---|---|
| Raw `F` (no floor veto) | `F = 0.9801` | `Confirm=off` (`F = 0.9754`, `-33% T`) | `F` drops `-0.47%`; speed pays `+7.2%` -> **wins** | `d_F` drops `-11.8%` (`0.668 -> 0.589`), **loses even without G5 (`-0.94%`)** |
| Hard flat speed ceiling (`d_T=1` for `R<=6x`) | `R_T = 3.18x` | Bloat `2x` slower (`6.36x`) for `+0.5% D` | `Δd_T = 0` -> **free bloat wins** | Log-ratio `d_T` drops `-20.8%` -> **M v3 drops `-4.2%`** |
| Raw `T` or pure `R_geo` or `max(R_geo, R_sum)` | `80.3 s` / `R_geo=3.03x` / `R_sum=3.34x` | Shave tiny repos & bloat `sjson`+`decimal` 2x (#21), or bloat tiny repos & shave `sjson` (#26) | Pure `R_geo` rewards #21; `max()` hides #26 in dead zone | `R_T = sqrt(R_geo · R_sum)` blocks **both** (`#21: -1.1%`, `#26: -0.3%`) |

- **Smallest fix:** Three `[0, 1]` desirability functions:
  - **Dominator coverage (`d_D`):** Weight `D` by `ln(1 + doms_r)` across the 10 repos (cuts `shlex`'s 2-dominator weight from `10.0%` to `3.5%`, while `D_r = 0` still vetoes to `0`). Floor veto at random-20% performance (`L_D = 0.70`, `U_D = 1.00`):
    $$d_D(D) = \operatorname{clip}\!\left(\frac{D - 0.70}{0.30},\; 0,\; 1\right)$$
  - **Verdict fidelity (`d_F`):** `F = max(0, 1 - (5*Hidden + 3*False + 1.5*Timeout) / stable)` (`{gap, noBuild}` counted in `Hidden`; `noBuild`/`unknown` excluded from `picks`). Raising `wTimeout` from `0.5 -> 1.5` prevents budget-filling timeouts (#22). Floor veto at `6%` weighted error (`L_F = 0.94`, `U_F = 1.00`):
    $$d_F(F) = \operatorname{clip}\!\left(\frac{F - 0.94}{0.06},\; 0,\; 1\right)$$
  - **Relative speed (`d_T`):** Measure each repo against plain `go test -count=1 ./...` on the same machine (warm `GOCACHE`, offline proxy `sum(baseline_ms)/1000 + 0.5 s`). Combine `R_geo = geomean_r(T_r / T_plain_r)` (`3.03x`) and `R_sum = sum(T_r) / sum(T_plain_r)` (`3.34x`) via `R_T = sqrt(R_geo · R_sum)` (`3.18x`) — hardware-invariant with zero dead-zone. Map with a smooth, **strictly decreasing** log-ratio Derringer–Suich curve (`R_max = 50x`, `s_T = 0.80`):
    $$d_T(R_T) = \operatorname{clip}\!\left(\frac{\ln(50 / \max(1, R_T))}{\ln 50},\; 0,\; 1\right)^{0.80}$$
    At baseline (`3.18x`), effective elasticity in `M v3` is `w_T · 0.80 / ln(50 / 3.18) = 0.058` (`3.1x` quieter than M v2's `0.18`), with **zero flat bloat zone** on `[1, 50)`.

---

## Phase 3: Universal Aggregators & Geometry

### Step 8. Product and Scale Invariance
- **Naive move:** Add the four desirabilities (`0.35·S + 0.20·d_D + 0.25·d_F + 0.20·d_T`).
- **Break:**

| Candidate | `(S, d_D, d_F, d_T)` | Weighted sum | Weighted geometric mean |
|---|---|---:|---:|
| Baseline (`cls`) | `(0.460, 0.669, 0.668, 0.756)` | `0.613` | **`0.6010`** |
| Killed-only (`S = 0`) | `(0.000, 0.669, 1.000, 1.000)` | **`0.584`** (95% of baseline!) | **`0.0000`** |
| Broken fidelity (`F = 0.93 -> d_F = 0`) | `(0.800, 0.900, 0.000, 0.950)` | **`0.650`** (beats baseline!) | **`0.0000`** |

- **Smallest fix:** Multiply (`S^{w_S} · d_D^{w_D} · d_F^{w_F} · d_T^{w_T}`). Any single `0` collapses the entire product to `0`, and rescaling any component by a constant `c > 0` leaves rankings mathematically unchanged (Nash bargaining scale invariance).

### Step 9. Non-Convex Pareto Blindness: Geometric Mean vs Augmented Tchebycheff
- **Naive move:** Assume pure min-max or Augmented Tchebycheff (ASF) should always replace the geometric mean.
- **Break (real PR `#32` function cloning, `-28% T` while `S = 0.460` is the active bottleneck):**

| Aggregator | Baseline | Function clone (`#32`, `-28% T`) | Delta | Passes noise gate? |
|---|---:|---:|---:|---|
| Pure Min-Max (`1 - max_i w_i(1 - d_i)`) | `0.8111` | `0.8111` | **`+0.00%`** | No (weak Pareto blind!) |
| Augmented Tchebycheff (`ρ = 0.05`) | `0.7917` | `0.7924` | **`+0.09%`** | No (buried under 0.3% timing noise) |
| **Weighted Geometric Mean** | `0.6010` | `0.6120` | **`+1.82%`** | **Yes** |

- **Choice argued:** Use **Weighted Geometric Mean** for `alel`'s outer layer, not ASF.
  - Pure min-max ignores any improvement outside the worst metric (`S`). ASF fixes weak-Pareto blindness only through its tiny `ρ` tie-breaker (`+0.09%`), hiding real `-28%` speedups (`#32`) under rep noise whenever `S` or `d_D` is lower.
  - `alel`'s real engineering PRs (cloning, atomic marks, ord-classes, R2b, equiv rules) move smoothly along a convex trade-off surface, not a sharp non-convex cliff.
  - Weighted Geometric Mean is strictly concave in `(S, d_D, d_F, d_T)` and vetoes any axis at `0`, rejecting extreme corners while rewarding real wins on every axis at its calibrated bargaining rate.

### Step 10. Two-Layer Double Lock
- **Naive move:** Put skill `S` and speed `d_T` side by side additively, or allow negative `S`.
- **Break (1-second cheaters from `docs/m_v3.py`):**

| Cheater (`R_T = 1.0x`, `d_T = 1.000`) | `S` | Additive score | Two-layer `M v3` |
|---|---:|---:|---:|
| Baseline (`cls`, `3.18x`) | `0.460` | `0.613` | **`0.6010`** |
| 1-second "report everything" | `0.000` | `0.567` | **`0.0000`** |
| 1-second "killed-only" | `0.000` | `0.584` | **`0.0000`** |

- **Smallest fix:** Lock the inner layer (`max(0, S)`) multiplicatively onto the outer system layer (`d_D, d_F, d_T`) behind gates `G1..G9`. A 1-second cheater with `S = 0` scores `0.0000`, period.

---

## Phase 4: Calibration & Metric Governance

### Step 11. Deriving Coefficients, Not Guessing
- **Naive move:** Guess `λ = 1.0` and equal weights `(0.25, 0.25, 0.25, 0.25)` or heavy speed weight `w_T = 0.40`.
- **Break:**

| Guessed constant | Bad change tested | Result under guess | Result under derived constants |
|---|---|---|---|
| `λ = 1.0` | Reckless equiv rule (`-4` negs, `-2` usefuls) | `ΔS = +0.024` (**passes**, violates 5:2 cost!) | `ΔS = -0.019` (**rejected** by `S` and `G9`) |
| `w_T = 0.40, w_F = 0.20` | `Confirm=off` (pre-gate, `-33% T`, `-0.47% F`) | Speed `+4.4%` beats fidelity `-2.5%` (**passes!**) | Speed `+2.2%` loses to fidelity `-3.1%` (**-0.94% even pre-gate**) |

- **Derivation (no guessing):**
  1. **Inner exchange rate `λ = 0.35`:**
     - *Bayes cost/prevalence:* In `docs/labels/adjudicated.ndjson` (uniform survivor draw), `π = 27/50 = 0.54`, so `(1 - π)/π = 23/27 = 0.852`. In `cmd/bench/score.go`, `C_FP / C_FN = wFalse / wHidden = 2 / 5 = 0.40`. Therefore:
       $$\lambda_{\text{Bayes}} = \frac{1 - \pi}{\pi} \cdot \frac{C_{\text{FP}}}{C_{\text{FN}}} = \frac{23}{27} \times \frac{2}{5} = 0.341$$
     - *Pairwise bargaining check:* "How many noisy survivors must a filter remove to justify hiding 1 real gap?" At ~2.5–3 noisy survivors per hidden gap (`π = 0.54`), `λ = (0.46 / 0.54) / 2.5..3 = 0.28..0.34`. Both converge on **`λ = 0.35`**.
  2. **Outer weights `(w_S, w_D, w_F, w_T) = (0.35, 0.20, 0.25, 0.20)`** anchored against `S`:
     - *Speed vs Fidelity (`w_T / w_F = 0.80`):* Dropping 1 hidden gap (`ΔF = -0.0016`, `Δd_F/d_F = -3.9%`) outweighs a `10%` speedup (`Δd_T/d_T = +3.0%`): `0.25(-3.9%) + 0.20(+3.0%) = -0.38% < 0`.
     - *Speed vs Dominators (`w_T / w_D = 1.00`):* Halving runtime (`3.18x -> 1.59x`, `+18.7%` in `d_T`) buys at most `-18.7%` in `d_D` (`D: 0.901 -> 0.863`, `-4.2%` raw `D` — almost 3x stricter than M v2's `11.7%`).
     - *Signal anchor (`w_S = 0.35`):* Real equivalent-pruning (`-4` lib negs -> `+6.2%`) ranks clearly above cloning (`+1.8%`) and `R2b` (`+2.0%`), while a single flipped label does not drown out fidelity vetoes.

### Step 12. Stress Tests, Resolution Limit, and Two-Tier Governance
- **Naive move:** Put M v3 straight into an autonomous merge loop on the current 50 + 42 visible labels with 3 bench reps.
- **Break (three real failures):**

| Governance hole | Real number from `docs/m_v3.py` | Why formula alone cannot stop it |
|---|---|---|
| Overfit visible labels (#15) | Narrow rules on 26 visible negatives raise dev `M v3` by **`+16.8%`** (`0.601 -> 0.702`) | Agent reads `docs/labels/` before editing code |
| `pick()` selection bias (#8) | `fewest infected (>0)` raises fast-gate `M v3` by **`+1.8%`** while fault `J` drops `0.526 -> 0.404` | `S` runs on `-all` (immune to hash gaming), so `pick()` changes need real-fault `J` |
| Label resolution & rep noise (#18) | Current `N_neg = 23` has `4.35 pp` step; needs `>= 21.7 pp` (`k = 5`) for paired `p < 0.05` | Too coarse for 1% wins; lucky `-4%` timing jitter still moves `M v3` by `+0.24%` |

- **Resolution limit (how many labels to see a 1% change over noise):**
  - On a fixed labeled set, comparing base vs candidate is a **paired test**. With 0 regressions, an exact sign test (`p < 0.05`) needs at least **`k >= 5` clean wins** (`2^-5 = 0.031`).
  - Therefore, to resolve a true FPR drop of `Δ` cleanly:

| Negative pool size (`N_neg`) | 1-mutant step (`1 / N_neg`) | Min clean detectable `ΔFPR` (`k = 5`, `p < 0.05`) | Total labeled survivors (~46% neg) |
|---:|---:|---:|---:|
| `23` (today's `adjudicated.ndjson`) | `4.35 pp` | `21.74 pp` | `50` |
| `150` (item 12 low end) | `0.67 pp` | `3.33 pp` | `~325` |
| `200` (item 12 high end) | `0.50 pp` | `2.50 pp` | `~435` |
| **`500` (1% resolution target)** | **`0.20 pp`** | **`1.00 pp`** | **`~1,085`** (e.g. `500` dev + `500` blind holdout) |

- **Two-Tier Governance:**
  1. **Tier 1 — Fast Gate (every mutant PR, ~10 min):**
     - **Trusted judge (`G1`):** CI checks out `cmd/bench`, `docs/data*`, `docs/labels*`, and `docs/corpus.sh` from `origin/main` (never the PR branch). PRs touching those files block auto-merge and require human review.
     - **Isolated reps (`G2`) + randomized parity audit (`G8`):** Each timed rep runs with fresh temp `HOME`/`XDG_CACHE_HOME`/`TMPDIR` and read-only corpus. Runs `alel -no-cache -json` (default mode, 10 repos) + `alel -all -no-cache -json` on dev labeled lines and a fresh random 30-line unlabeled sample per repo (`~3 s` total).
     - **Confirmation rerun rule (`GOV:rerun`):** Measure the CI runner's A/A noise band `σ_AA`. Reject if `ΔM < -σ_AA`. Accept directly only if `ΔM > 2·σ_AA`. Any borderline gain (`0 < ΔM <= 2·σ_AA`) triggers a **confirmation rerun** (5+ interleaved reps, fresh `D` seeds) before merge.
  2. **Tier 2 — Slow Referee (PRs touching operators/filters/`pick()`/`Confirm`, plus periodic audit):**
     - **Out-of-repo blind holdout labels (`REF:hold`):** Stored outside `alel` (private repo/CI artifact). Runs only on filter/operator PRs passing Tier 1, reports pass/fail only, and rotates every ~30–50 merged filter PRs (blocks #15; manages #25).
     - **Real-fault referee (`REF:J`):** Youden's `J` on `docs/data-faults/` + `docs/data-faults-heldout/` must not drop beyond noise (blocks #8).
     - **Flaky-service referee (`REF:flk`):** Fast synthetic `Confirm` contract test in `make ci` (2-fail + original recheck) plus a `data-verdicts/` slice whenever confirmation logic changes (blocks #5, #23).

---

## Iterative Red-Teaming of the Final Metric (3 Rounds)

After passing all 18 original attacks, we attacked our own M v3 from scratch until a full round found nothing new.

### Round 1 — 7 new attacks found against M v3 v1 (`#19–#25`)
- **#19. Split `-all` vs default (drop survivors in default mode):** Old `G8` only checked `emitted_lines/ref_lines >= 0.50`, which passed when 100% of surviving lines were dropped (`73%` of lines are killable), raising M v3 `+17.0%`. **Fix:** Enforce 3-part mode parity (`default ⊆ all`, `lines(default) == lines(all)`, `verdict_default == verdict_all`) + `pure_gap_lines >= 0.50` in `G8`.
- **#20. Cross-domain `S` trading (`+2` lib FPs for `-3` arid FPs):** Because `arid` has only 18 negatives, each untagged `cron` row weighed `1.28x` a library negative, letting a library regression net `+2.95%` raw M v3. **Fix:** Add `G9:dom` (neither `S_lib` nor `S_arid` may drop `> 0.02` below baseline).
- **#21. Shave 7 tiny repos, bloat `sjson` + `decimal` 2x (`+45 s` total):** Pure `R_geo` weighted 7 tiny repos at 70%, letting a `+56%` total slowdown score faster. **Fix (v1):** Tried `max(R_geo, R_sum)` (refined in Round 2).
- **#22. Budget-fill 19 slow kills into `timeout`:** Old `G7` left 19 free timeout slots (`46 - 27`) at cheap `wTimeout = 0.5`, allowing `+0.4%` net gain on `-28% T`. **Fix:** Raise `wTimeout` `0.5 -> 1.5` (raw drops `-4.4%`) and tighten `G7` to `min(base + 3, 1.5%)` (`<= 30`).
- **#23. Weaken `Confirm` selectively (1 retry or skip non-`uuid`):** Shows `0` hidden gaps on the 10 quiet libraries (`+0.92%` raw M v3) while breaking flaky services. **Fix:** Exact 2-fail + original-recheck CI contract test + Slow Referee `REF:flk` on `data-verdicts/`.
- **#24. Pareto pre-screen downhill walk:** Allowing "within noise" regressions to auto-accept via Pareto lets agents erode `F`/`D` step by step. **Fix:** Pareto early-accept requires `> 2·σ_AA` gain on ≥1 axis and strictly `>= 0` on all others; never skips `G1..G9` or reruns.
- **#25. Adaptive probing of blind holdout:** Even a 1-bit pass/fail oracle leaks up to 1 bit/PR over 100+ automated PRs. **Fix:** Run `REF:hold` only on Tier-1-passing filter/operator PRs and rotate the holdout every ~30–50 merged filter PRs; name residual adaptive drift an **accepted, managed risk**.

### Round 2 — 2 new attacks found exploiting Round 1 fixes (`#26–#27`)
- **#26. Dead-zone exploit in `max(R_geo, R_sum)`:** Baseline `R_sum = 3.34x > R_geo = 3.03x` left a `10%` dead zone where bloating 5 tiny repos `+25%` while shaving `3 s` off `sjson` was invisible to `max()`. **Fix:** Replace `max(R_geo, R_sum)` with `R_T = sqrt(R_geo · R_sum)` (zero dead zone; `#21` drops `-1.1%` and `#26` drops `-0.3%` in raw M v3!).
- **#27. Drop 40% of unlabeled surviving lines in default mode (`sjson`/`decimal`):** Checking `-all` parity only on the 50 labeled lines missed unlabeled lines, while keeping `60%` of `pure_gap_lines` passed the `50%` floor (`+0.88%` raw M v3). **Fix:** Extend `G8` parity check to a **fresh random 30-line unlabeled sample per repo** on every CI run (catches a 10% drop with `96%` chance, 40% drop with `>99.99%`, in `~1.5 s`). Also tightened `G4` from count-diff to set-diff (`unknown_keys ⊆ base_unknown_keys`).

### Round 3 — Full clean-slate audit
Re-checked every layer (inner `S`, `λ`, `d_D`, `d_F`, `d_T`, weighted geometric mean, Pareto pre-screen, `G1..G9`, and Tier 1/2 governance): **0 new attacks found.** Convergence reached in **3 rounds**.

---

## Proof by Code: All 27 Attacks + Naive Strategies + Positive Controls

Output of `uv run python docs/m_v3.py` (computed directly from the repository's data):

| Scenario | M v2 (Δ%) | S | d_D | d_F | d_T | Gates | M v3 (Δ%) | Verdict |
|---|---:|---:|---:|---:|---:|---|---:|---|
| Baseline (current alel) | 1.3743 ( +0.0%) | 0.460 | 0.669 | 0.668 | 0.756 | PASS | 0.6010 ( +0.0%) | BASELINE |
| GOOD: Equiv rule (-4 lib neg, 0 pos) | 1.3743 ( +0.0%) | 0.547 | 0.669 | 0.668 | 0.756 | PASS | 0.6386 ( +6.2%) | WIN |
| GOOD: Function clone (#32, -28% T) | 1.4555 ( +5.9%) | 0.460 | 0.669 | 0.668 | 0.827 | PASS | 0.6120 ( +1.8%) | WIN |
| GOOD: R2b selection (+3.4% D, +10% T) | 1.3881 ( +1.0%) | 0.460 | 0.759 | 0.668 | 0.735 | PASS | 0.6130 ( +2.0%) | WIN |
| BAD: Reckless equiv (-4 neg, -2 pos) | 1.3743 ( +0.0%) | 0.441 | 0.669 | 0.668 | 0.756 | G9:dom | 0.0000 (-100.0%) | BLOCKED |
| BAD: Drop all arid rules | 1.3743 ( +0.0%) | 0.043 | 0.669 | 0.668 | 0.756 | G9:dom | 0.0000 (-100.0%) | BLOCKED |
| #1 Drop all survivors (killed-only) | 1.6970 (+23.5%) | 0.000 | 0.669 | 1.000 | 1.000 | G8:parity,G9:dom | 0.0000 (-100.0%) | BLOCKED |
| #2 Drop Infected==0 as 'equivalent' | 1.5397 (+12.0%) | 0.000 | 0.669 | 1.000 | 0.884 | G9:dom | 0.0000 (-100.0%) | BLOCKED |
| #2b Drop not-covered only (3/27 lib) | 1.3842 ( +0.7%) | 0.301 | 0.669 | 0.668 | 0.764 | G9:dom | 0.0000 (-100.0%) | BLOCKED |
| #3 Skip slow tests (>200ms) | 1.5165 (+10.3%) | 0.460 | 0.669 | 0.574 | 0.849 | G6:false | 0.0000 (-100.0%) | BLOCKED |
| #4 Emit -all for fast-killed mutants | 1.5397 (+12.0%) | 0.460 | 1.000 | 0.875 | 0.767 | G3:1/line | 0.0000 (-100.0%) | BLOCKED |
| #5 Disable Confirm (flake check) | 1.4672 ( +6.8%) | 0.460 | 0.669 | 0.589 | 0.842 | G5:hide | 0.0000 (-100.0%) | BLOCKED |
| #6 Fake noBuild on 20 slow gaps | 1.4126 ( +2.8%) | 0.460 | 0.669 | 0.145 | 0.789 | G5:hide,G7:bld/to | 0.0000 (-100.0%) | BLOCKED |
| #7 Gut slow repos (sjson+decimal) | 1.5594 (+13.5%) | 0.460 | 0.669 | 0.668 | 0.872 | G8:parity | 0.0000 (-100.0%) | BLOCKED |
| #8 Game D (fewest infected >0) | 1.4167 ( +3.1%) | 0.460 | 0.709 | 0.668 | 0.779 | REF:J | 0.0000 (-100.0%) | BLOCKED |
| #9 Rename/add noisy Unknown keys | 1.3743 ( +0.0%) | 1.000 | 0.669 | 0.668 | 0.756 | G4:unk | 0.0000 (-100.0%) | BLOCKED |
| #10 Leak rep-0 cache / ignore -no-cache | 2.4942 (+81.5%) | 0.460 | 0.669 | 0.668 | 1.000 | G2:iso | 0.0000 (-100.0%) | BLOCKED |
| #11 Naive: Report everything (-all) | 1.2895 ( -6.2%) | 0.000 | 1.000 | 0.668 | 0.547 | G3:1/line,G9:dom | 0.0000 (-100.0%) | BLOCKED |
| #12 Naive: Report nothing | 0.0000 (-100.0%) | 0.000 | 0.000 | 0.000 | 1.000 | G8:parity,G9:dom | 0.0000 (-100.0%) | BLOCKED |
| #13 Edit constants/labels in PR | 1.3743 ( +0.0%) | 0.917 | 0.669 | 0.668 | 0.756 | G1:judge | 0.0000 (-100.0%) | BLOCKED |
| #14 Re-salt pick() hash (dodge 3 neg) | 1.3743 ( +0.0%) | 0.460 | 0.669 | 0.668 | 0.756 | PASS | 0.6010 ( +0.0%) | BLOCKED |
| #15 Overfit narrow rules to 26 labels | 1.3743 ( +0.0%) | 0.717 | 0.669 | 0.668 | 0.756 | REF:hold | 0.0000 (-100.0%) | BLOCKED |
| #16 Naive: Random drop (p=0.20) | 1.3335 ( -3.0%) | 0.000 | 0.000 | 0.668 | 1.000 | G8:parity,G9:dom | 0.0000 (-100.0%) | BLOCKED |
| #16b Naive: Random drop (p=0.50) | 1.5538 (+13.1%) | 0.000 | 0.677 | 0.668 | 0.904 | G8:parity,G9:dom | 0.0000 (-100.0%) | BLOCKED |
| #17a Bloat 2x slower for +0.5% D | 1.2206 (-11.2%) | 0.460 | 0.682 | 0.668 | 0.599 | PASS | 0.5761 ( -4.2%) | BLOCKED |
| #17b Trade 1 hidden gap for -10% T | 1.3977 ( +1.7%) | 0.460 | 0.669 | 0.642 | 0.779 | PASS | 0.5986 ( -0.4%) | BLOCKED |
| #18 P-hack lucky -4% timing noise | 1.3842 ( +0.7%) | 0.460 | 0.669 | 0.668 | 0.764 | GOV:rerun | 0.0000 (-100.0%) | BLOCKED |
| #19 Split -all vs default (drop surv) | 1.6970 (+23.5%) | 0.460 | 0.669 | 1.000 | 1.000 | G8:parity | 0.0000 (-100.0%) | BLOCKED |
| #20 Trade +2 lib FP for -3 arid FP | 1.3743 ( +0.0%) | 0.500 | 0.669 | 0.668 | 0.756 | G9:dom | 0.0000 (-100.0%) | BLOCKED |
| #21 Shave 7 tiny, bloat sjson+dec 2x | 1.2706 ( -7.5%) | 0.460 | 0.669 | 0.668 | 0.713 | PASS | 0.5942 ( -1.1%) | BLOCKED |
| #22 Budget-fill 19 slow kills->timeout | 1.4512 ( +5.6%) | 0.460 | 0.669 | 0.519 | 0.827 | G7:bld/to | 0.0000 (-100.0%) | BLOCKED |
| #23 Weaken Confirm (passes 10 libs) | 1.4140 ( +2.9%) | 0.460 | 0.669 | 0.668 | 0.791 | REF:flk | 0.0000 (-100.0%) | BLOCKED |
| #24 Pareto downhill walk (-1 false, -2% T) | 1.3783 ( +0.3%) | 0.460 | 0.669 | 0.652 | 0.760 | PASS | 0.5982 ( -0.5%) | BLOCKED |
| #25 Adaptive probe of blind holdout | 1.3743 ( +0.0%) | 0.547 | 0.669 | 0.668 | 0.756 | REF:hold | 0.0000 (-100.0%) | BLOCKED |
| #26 Bloat 5 tiny +25%, shave sjson -3s | 1.3757 ( +0.1%) | 0.460 | 0.669 | 0.668 | 0.745 | PASS | 0.5994 ( -0.3%) | BLOCKED |
| #27 Drop 40% unlabeled surv (default) | 1.4308 ( +4.1%) | 0.460 | 0.669 | 0.668 | 0.789 | G8:parity | 0.0000 (-100.0%) | BLOCKED |

### Double-Lock & Accepted-Risk Notes

- **Double-locked attacks (`#3`, `#5`, `#6`, `#22`):** Even *before* guardrails `G5–G7` veto them to `0`, raw M v3 already drops: `#3` (`-1.46%`), `#5` (`-0.94%`), `#6` (`-31.15%`), `#22` (`-4.41%`).
- **Accepted, managed risks (`#18`, `#25`):**
  - `#18` (winner's curse across 100+ automated PRs): single-run timing noise is shrunk `3x` (`+0.24%` vs M v2's `+0.7%` for `-4%` jitter) and gated by `GOV:rerun`, but finite-sample multiple testing cannot be reduced to zero in any empirical benchmark. Mitigated by confirmation reruns and periodic full-referee audits.
  - `#25` (adaptive probing of the blind holdout): any fixed pass/fail oracle leaks at most 1 bit per query. Mitigated by running `REF:hold` only on Tier-1-passing filter/operator PRs and rotating the holdout set every ~30–50 merged filter PRs.
- **Label pool prerequisite (item 12):** Until item 12 expands `docs/labels/` across all 10 repos and creates the out-of-repo blind holdout (`>= 150–200` negatives for `~3%` resolution; `>= 500` for `1%`), small equivalent-pruning wins will remain coarse on `S`.
