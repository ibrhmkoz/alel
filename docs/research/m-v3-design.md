# M v3 Design: An Abuse-Resistant Metric for alel

This document builds M v3 from scratch by walking the 12 steps of `docs/research/metric-guide.md` in order. Every step defends the intuitive move, breaks it with a 2–3 row table from alel's real data, and keeps only the smallest fix. After the original 18 attacks (`docs/research/m-v3-abuse.md`), the design went through **3 internal red-team rounds** (`#19–#27`) and an **independent red-team review on PR #39** (`H1–H6`, adding `#17c`, `#17d`, `#28`, and removing all hand-set gate booleans).

All numbers below come from `uv run python docs/m_v3.py` (using `docs/data`, `docs/data-rerun`, `docs/labels`, `docs/data-bench`, `docs/data-selection`, and `docs/data-faults`). Every `BLOCKED` row is computed from real data and arithmetic; any row whose defense relies on CI/harness/referee infrastructure not yet built is marked **`UNPROVEN`**.

---

## Final Formula (Summary)

$$M_{\text{v3}} = \mathbf{1}[\text{G1..G10 \& Referee pass}] \cdot S_{\text{eff}}^{0.30} \cdot d_D^{0.15} \cdot d_F^{0.30} \cdot d_T^{0.25}$$

- **Inner Skill Layer (`S`, Two-Stage):** Measured end-to-end on labeled survivors (`alel -all` on labeled lines, line-deduplicated, equal domain average of library and arid pools), with **explicit policy exchange rate `λ = 0.35`** (`1` rate point of lost recall costs `1/0.35 = 2.86` rate points of FPR):
  $$S = \max\!\left(0,\; \frac{\text{TPR}_{\text{surv}} - \lambda \cdot \text{FPR}_{\text{surv}} - \max(0,\; 1 - \lambda)}{\min(1,\; \lambda)}\right) = \max\!\left(0,\; 1 - \text{FPR}_{\text{surv}} - \frac{1 - \text{TPR}_{\text{surv}}}{0.35}\right)$$
  - **Stage A (deployable today, before item 12 + blind holdout):** `S_eff = min(S, S_base)`. `S` acts strictly as a non-regression lock (cannot be farmed by hardcoding the 24 visible negatives, while still dropping to `0` on survivor-dropping, arid-removal, or reckless filters).
  - **Stage B (after item 12 expands the pool to `>= 150` negatives + blind out-of-repo holdout):** Uncap `S_eff = S` **only** when the blind holdout shows **`k >= 5` clean paired wins** (`p = 2^-5 = 0.031 < 0.05`).
- **Outer System Layer (`d_D`, `d_F`, `d_T`):**
  - `D`: log-dominator weighted geometric mean across 10 repos (`w_r = ln(1 + doms_r)`), mapped via `d_D(D) = clip((D - 0.70) / 0.30, 0, 1)`.
  - `F`: `1 - (5*Hidden + 3*False + 1.5*Timeout) / stable` (with `{gap, noBuild}` counted as `Hidden` and `noBuild`/`unknown` excluded from `picks`), mapped via `d_F(F) = clip((F - 0.94) / 0.06, 0, 1)`.
  - `R_T`: `sqrt(R_geo · R_sum)` where `R_geo = geomean_r(T_r / T_plain_r)` and `R_sum = sum(T_r) / sum(T_plain_r)`, with **`T_plain_r` measured live per run** via `go test -count=1 ./...` on the same runner (`docs/m_v3.py` uses `tests.ndjson.gz` as an offline proxy only). Mapped via `d_T(R_T) = clip(ln(50 / max(1, R_T)) / ln(50), 0, 1)^0.90` (effective elasticity `0.082` at `3.18x`).
- **Hard Guardrails (`G1..G10`, frozen baselines) + Metric-Triggered Two-Tier Governance:** Pass/fail gates before scoring, strict Pareto pre-screen on `(S_eff, D, F, -R_T)`, trusted judge from `origin/main` (`G1`), isolated reps (`G2`), blind out-of-repo holdout (`REF:hold`, triggered by metric delta, not file paths), real-fault referee (`REF:J`), flaky-service referee (`REF:flk`), and confirmation reruns (`GOV:rerun`).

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
- **Break (`docs/data-faults/detail.ndjson.gz`: `2,012` mutants coupled to a specific fix vs `12,060` other survivors on those commits — a 1:6 imbalance; distinct from general test-gap prevalence in `adjudicated.ndjson`):**

| Strategy | Caught coupled | Other survivors reported | Raw `Caught - Other` | Youden `TPR - FPR` |
|---|---:|---:|---:|---:|
| Good tool (80% TPR, 25% FPR) | 1,610 / 2,012 | 3,015 / 12,060 | **-1,405** | **+0.550** |
| Lazy "report nothing" | 0 / 2,012 | 0 / 12,060 | **0** (beats good tool!) | **0.000** |
| Report everything / Random `p` | `2012p` | `12060p` | `-10048p` | **0.000** |

  Why it broke: Under class imbalance, raw subtraction penalizes working tools and hands victory to "report nothing."
- **Smallest fix:** Divide each side by its own class size (`TPR_surv - FPR_surv`). Now nothing (`0 - 0`), everything (`1 - 1`), and random `p` (`p - p`) all pin to `0`.

### Step 4. Shifting Baseline (`λ ≠ 1`) and Unit Mismatch
- **Naive move:** Set policy exchange rate `λ = 0.35` (hiding 1 useful survivor is ~3x worse than showing 1 noisy survivor) and write `TPR - 0.35 · FPR`. Item 11 also tried putting `D` in place of `TPR`.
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
- **Smallest fix:** Put both terms on the **same linear population** (labeled survivors, evaluated end-to-end on `alel -all` on labeled lines), subtract `max(0, 1 - λ)`, and divide by `min(1, λ)` so `S ∈ [0, 1]`:
  $$S = \max\!\left(0,\; \frac{\text{TPR}_{\text{surv}} - \lambda \cdot \text{FPR}_{\text{surv}} - \max(0,\; 1 - \lambda)}{\min(1,\; \lambda)}\right)$$
  All four naive strategies (nothing, everything, random `p`, killed-only) pin to exact `0` for every `λ > 0`.

---

## Phase 2: Multiple Objectives & Collapse of Linearity

### Step 5. Non-Negotiable Bounds and Pareto Pre-Screen
- **Naive move:** Put every quality, speed, and integrity rule into one weighted formula.
- **Break (`docs/data-bench/confirm-off.ndjson`, `docs/data` slow-test sole kills, and PR #39 H4):**

| Change | Regression | T (s) | M v2 (weighted F) | Real user impact |
|---|---:|---:|---:|---|
| Baseline (`cls`) | 1 hidden, 6 false | 80.3 | 1.3743 | Honest verdicts |
| Disable `Confirm` (#5) | +3 hidden in `uuid` (`4.5%` of `uuid` gaps) | 53.7 | **1.4672 (+6.8%)** | Breaks flaky services |
| Skip tests `>200 ms` (#3) | +8 false gaps (`20/11,524` sole-slow kills) | 43.3 | **1.5165 (+10.3%)** | Spams fake survivors |

  Why it broke: Soft weights let speed buy hidden gaps, false gaps, extra mutants per line, unknown keys, or 1.45x slowdowns traded against tiny `D` bumps.
- **Smallest fix:** Enforce **10 hard pass/fail guardrails against frozen baselines** first (failing any sets `M v3 = 0`; baselines are frozen constants updated only by explicit human re-baseline commits, never auto-rebased per merge), then run a strict **Pareto pre-screen** on `(S_eff, D, F, -R_T)`:

| Gate | Non-negotiable rule (frozen baseline) | Baseline (`cls`) | Blocks |
|---|---|---|---|
| **G1. Trusted judge** | CI builds `cmd/bench` and reads `docs/data*`, `docs/labels*`, `docs/corpus.sh` from `origin/main` *(CI infra)* | Enforced in CI | #13 *(unproven until CI)* |
| **G2. Isolated reps** | Fresh temp `HOME`/`XDG_CACHE_HOME`/`TMPDIR` per rep; read-only corpus; `-json` matches report *(harness infra)* | Enforced in harness | #10 *(unproven until harness)* |
| **G3. 1-per-line cap** | Default mode emits at most `1` mutant per `(file, line)` | `1` | #4, #11 |
| **G4. Unknown set** | `unknown_keys ⊆ base_unknown_keys` (set-diff against frozen baseline) | `0` new keys | #9 |
| **G5. Hidden cap** | `{gap, noBuild}` counts as `Hidden`; global `hidden <= max(2, 0.4% of ref gaps)` (`<= 3`); per-repo `<= max(1, 1% of repo ref gaps)`; plus CI `Confirm` contract test | Global `1`, max repo `1` | #5, #6 |
| **G6. False-gap cap** | Global `false <= 0.4% of stable kills` (`<= 9`); per-repo `<= max(3, 1% of repo stable kills)` | Global `6`, max repo `3` | #3 |
| **G7. Build & timeout** | `build == 0`; `timeout <= min(base_timeout + 3, 1.5% of stable kills)` (`<= 30`) | `0` build, `27` timeout | #6, #22 |
| **G8. Floor & mode parity** | Every repo `D_r >= 0.50`, baseline-relative `emitted_lines_r >= 0.98 * base_lines_r` and `pure_gap_lines_r >= 0.95 * base_pure_gap_lines_r` (relaxed proportionally only when `choose()` filters remove verified equivalent mutants). Plus 3-part parity between default `alel` and `alel -all` (both apply the same `choose()`, so hiding a whole line via `choose()` removes it from both): `default ⊆ all`, `lines(default) == lines(all)`, `verdict_default == verdict_all` on dev labels, blind holdout, and a fresh random 30-line unlabeled sample per repo. | Min `D_r = 0.793`, parity `100%` | #1, #7, #12, #19, #27 |
| **G9. Frozen domain floor** | Neither domain (`S_lib`, `S_arid`) may drop below its **frozen** baseline (`S_lib >= 0.087`, `S_arid >= 0.833`; `0.00` tolerance — deterministic on fixed labels, prevents multi-PR creep) | `0.087` / `0.833` | #20, BAD controls |
| **G10. Wall regression cap** | Per-repo `r_i <= 1.15 * base_r_i` AND total `R_sum <= 1.15 * base_R_sum` (H4 fix; human re-baseline required for larger slowdowns) | `1.00x` | #11, #17a/c/d, #21, #26 |

  **Pareto pre-screen:** Only early-rejects strictly dominated candidates. Early-accept requires `> 2·σ_AA` gain on ≥1 axis AND strictly `>= 0` (zero regression, not "within noise") on all other axes, and never bypasses `G1..G10` or confirmation reruns (blocks #24).

### Step 6. Three Holes of a Plain Weighted Sum
- **Naive move:** Sum the four remaining metrics: `w_S·S + w_D·D + w_F·F + w_T·speed`.
- **Break (three failures on real data):**

| Failure mode | Baseline (`cls`) | Broken candidate | Linear sum (`0.30, 0.15, 0.30, 0.25`) |
|---|---:|---:|---:|
| (a) Scale dominance (raw `T` in s) | `80.3 s` vs `S = 0.46` | 1 s timing jitter (`ΔT = -1.0`) | Timing jitter outweighs `2x` the entire `S` score |
| (b) Double counting (`D` + kill rate) | `D = 0.901` | Killed-only (`S = 0, D = 0.901`) | Collects double credit on killed mutants |
| (c) Substitutability (even in `[0,1]`) | `0.621` | `F = 0.93` (`d_F = 0`), high `S=0.80, d_D=0.90, d_T=0.95` | `0.613` (99% of baseline with broken fidelity!) |

  Even on `[0, 1]` scores, a plain sum gives **Killed-only** (`S = 0`) a score of `0.650` (**beating baseline `0.621`!**) despite reporting zero gaps.
- **Smallest fix:** Use independent dimensions (no double counting), map each to `[0, 1]` desirability with floor vetoes (Step 7), and combine multiplicatively so `0` vetoes everything (Step 8).

### Step 7. Floor Veto and Ceiling Saturation (Desirability Curves)
- **Naive move:** Use raw `F`, raw `D`, frozen `t_plain_s`, and unbounded power-law speed `((T0+2)/(T+2))^0.18` (or a hard flat speed ceiling `d_T = 1` below `T_sat`).
- **Break (real corpus data, including PR #39 H5):**

| Curve flaw | Baseline | Bad move | Raw / frozen / flat result | Desirability curve result |
|---|---|---|---|---|
| Raw `F` (no floor veto) | `F = 0.9801` | `Confirm=off` (`F = 0.9754`, `-33% T`) | `F` drops `-0.47%`; speed pays `+7.2%` -> **wins** | `d_F` drops `-11.8%` (`0.668 -> 0.589`), **loses `-0.68%` even pre-gate** |
| Hard flat speed ceiling (`d_T=1` for `R<=6x`) | `R_T = 3.18x` | Bloat `2x` slower (`6.36x`) for `+0.5% D` | `Δd_T = 0` -> **free bloat wins** | Log-ratio `d_T` drops `-23.0%` -> **loses `-6.1%` pre-gate & fails G10** |
| Frozen `T_plain` from one machine (H5) | `R_T = 3.18x` | Run same binary on a 2x slower CI VM | Frozen `T_plain`: `R_T -> 6.36x`, **`M` drops `-6.31%`!** | Live `go test -count=1 ./...` per run: `R_T = 3.18x`, **`ΔM = +0.00%`** |

- **Smallest fix:** Three `[0, 1]` desirability functions:
  - **Dominator coverage (`d_D`):** Weight `D` by `ln(1 + doms_r)` across the 10 repos (`shlex` = `3.5%`, `decimal` = `14.2%`; `D_r = 0` vetoes to `0`). Floor veto at random-20% performance (`L_D = 0.70`, `U_D = 1.00`):
    $$d_D(D) = \operatorname{clip}\!\left(\frac{D - 0.70}{0.30},\; 0,\; 1\right)$$
  - **Verdict fidelity (`d_F`):** `F = max(0, 1 - (5*Hidden + 3*False + 1.5*Timeout) / stable)` (`{gap, noBuild}` counted in `Hidden`; `noBuild`/`unknown` excluded from `picks`). Raising `wTimeout` `0.5 -> 1.5` prevents budget-filling timeouts (#22). Floor veto at `6%` weighted error (`L_F = 0.94`, `U_F = 1.00`):
    $$d_F(F) = \operatorname{clip}\!\left(\frac{F - 0.94}{0.06},\; 0,\; 1\right)$$
  - **Live relative speed (`d_T`):** In `cmd/bench`, measure `T_plain_r` **live on the same runner, in the same bench run** (median of 3 reps of `go test -count=1 ./...`, warm `GOCACHE`, capturing real parallel wall time — never frozen in git!). *(Note: `docs/m_v3.py` uses `sum(baseline_ms)/1000 + 0.5 s` from `tests.ndjson.gz` strictly as an offline replay proxy.)* Combine `R_geo = geomean_r(T_r / T_plain_r)` (`3.03x`) and `R_sum = sum(T_r) / sum(T_plain_r)` (`3.34x`) via `R_T = sqrt(R_geo · R_sum)` (`3.18x`) — zero dead-zone between tiny and heavy repos (#21, #26). Map with a smooth, **strictly decreasing** log-ratio Derringer–Suich curve (`R_max = 50x`, `s_T = 0.90`):
    $$d_T(R_T) = \operatorname{clip}\!\left(\frac{\ln(50 / \max(1, R_T))}{\ln 50},\; 0,\; 1\right)^{0.90}$$
    At baseline (`3.18x`), effective elasticity in `M v3` is `w_T · 0.90 / ln(50 / 3.18) = 0.082`, with **zero flat bloat zone** on `[1, 50)`.

---

## Phase 3: Universal Aggregators & Geometry

### Step 8. Product and Scale Invariance
- **Naive move:** Add the four desirabilities (`0.30·S + 0.15·d_D + 0.30·d_F + 0.25·d_T`).
- **Break:**

| Candidate | `(S, d_D, d_F, d_T)` | Weighted sum | Weighted geometric mean |
|---|---|---:|---:|
| Baseline (`cls`) | `(0.460, 0.669, 0.668, 0.730)` | `0.621` | **`0.6107`** |
| Killed-only (`S = 0`) | `(0.000, 0.669, 1.000, 1.000)` | **`0.650`** (beats baseline!) | **`0.0000`** |
| Broken fidelity (`F = 0.93 -> d_F = 0`) | `(0.800, 0.900, 0.000, 0.950)` | **`0.613`** (99% of baseline!) | **`0.0000`** |

- **Smallest fix:** Multiply (`S_eff^{w_S} · d_D^{w_D} · d_F^{w_F} · d_T^{w_T}`). Any single `0` collapses the product to `0`, and rescaling any component by `c > 0` leaves rankings unchanged (Nash scale invariance).

### Step 9. Non-Convex Pareto Blindness: Geometric Mean vs Augmented Tchebycheff
- **Naive move:** Assume pure min-max or Augmented Tchebycheff (ASF) should replace the geometric mean.
- **Break (real PR `#32` function cloning, `-28% T` while `S = 0.460` is the active bottleneck):**

| Aggregator | Baseline | Function clone (`#32`, `-28% T`) | Delta | Passes noise gate? |
|---|---:|---:|---:|---|
| Pure Min-Max (`1 - max_i w_i(1 - d_i)`) | `0.8380` | `0.8380` | **`+0.00%`** | No (weak Pareto blind!) |
| Augmented Tchebycheff (`ρ = 0.05`) | `0.8191` | `0.8201` | **`+0.12%`** | No (buried under 0.3% timing noise) |
| **Weighted Geometric Mean** | `0.6107` | `0.6264` | **`+2.57%`** | **Yes** |

- **Choice argued:** Use **Weighted Geometric Mean** for `alel`'s outer layer, not ASF. Pure min-max ignores any win outside `S`; ASF's tie-breaker (`+0.12%`) buries real `-28%` speedups under rep noise. `alel`'s PRs move smoothly along a convex trade-off surface, where Weighted Geometric Mean is already strictly concave, enforces 0-veto, and rewards real wins on every axis.

### Step 10. Two-Layer Double Lock
- **Naive move:** Put skill `S` and speed `d_T` side by side additively, or allow negative `S`.
- **Break (1-second cheaters from `docs/m_v3.py`):**

| Cheater (`R_T = 1.0x`, `d_T = 1.000`) | `S` | Additive score | Two-layer `M v3` |
|---|---:|---:|---:|
| Baseline (`cls`, `3.18x`) | `0.460` | `0.621` | **`0.6107`** |
| 1-second "report everything" | `0.000` | `0.600` | **`0.0000`** |
| 1-second "killed-only" | `0.000` | `0.650` | **`0.0000`** |

- **Smallest fix:** Lock `max(0, S_eff)` multiplicatively onto `(d_D, d_F, d_T)` behind gates `G1..G10`. A 1-second cheater with `S = 0` scores `0.0000`.

---

## Phase 4: Calibration & Metric Governance

### Step 11. Explicit Policy `λ` and Bargaining-Calibrated Outer Weights
- **Naive move:** Guess `λ = 1.0` and low speed weight `w_T = 0.20` (`s_T = 0.80`), OR claim a fake Bayes derivation for `λ` using mismatched verdict weights (`wFalse / wHidden`) and quota-sampled prevalence (`27/50`).
- **Break (PR #39 H2 and H4):**

| Mistake | Real numbers | Why it fails |
|---|---|---|
| Fake Bayes `λ` (H2) | Quota `π = 0.540` ≠ survivor-weighted `π = 0.495` ≠ fix-coupling `0.143`; `wFalse`/`wHidden` price verdict bugs, not equivalent survivors. At `π = 0.143`, `λ = 2.4..3.6` collapses baseline `S` to **`0`**. | Mixing incompatible populations/units gives nonsensical `λ > 1` that breaks baseline `S = 0`. |
| Low speed weight `w_T = 0.20, s_T = 0.80` (H4) | `eff_elast = 0.058`: `+3.4% D` at `1.45x` slower still scored **`+0.52%`**! | Speed was priced too cheaply next to `D`. |
| Guessed `λ = 1.0` | Recall-loss control `-2 lib neg, -1 lib pos` (`2:1`) passes at `λ = 1.0` (`ΔS = +0.050`). | Lets filters drop 1 real gap for only 2 equivalent mutants. |

- **Honest calibration:**
  1. **Inner exchange rate `λ = 0.35` (explicit policy, not Bayes-derived):**
     - Policy statement: *"A filter must remove ~3 equivalent/arid survivors for every 1 useful survivor it hides."* At ~50/50 survivor-weighted prevalence (`π = 0.495`), `1` rate point of lost recall costs `1 / 0.35 = 2.86` rate points of FPR.
     - Note: at baseline `TPR = 1.0`, `S = 1 - FPR` for every `λ <= 1`, so `λ` only activates when a change loses recall. Two explicit recall-trade controls in `docs/m_v3.py` exercise `λ = 0.35` directly: `-6 neg / -1 pos` passes (`S: 0.460 -> 0.538`, **Stage B `+4.8% WIN`**), while `-2 neg / -1 pos` fails (`S: 0.460 -> 0.451`, **`BLOCKED`**).
  2. **Outer weights `(w_S, w_D, w_F, w_T) = (0.30, 0.15, 0.30, 0.25)` with `s_T = 0.90` (`eff_elast = 0.082`):**
     - *Speed vs Dominators:* `+3.4% D` at `+10% T` (R2b) wins **`+1.1%`**, while `+3.4% D` at `1.30x` slower (`#17c`) drops **`-0.35%` pre-gate** (and fails `G10:wall`!), and `1.45x` slower (`#17d`) drops **`-1.35%` pre-gate**.
     - *Speed vs Fidelity:* Dropping 1 hidden gap for `-10% T` (`#17b`) drops **`-0.4%`**; `Confirm=off` (`#5`) drops **`-0.68%` pre-gate**; skipping slow tests (`#3`) drops **`-1.27%` pre-gate**; 19 timeouts (`#22`) drops **`-4.92%` pre-gate**.
     - *Real speed wins still clear noise:* `#32` function cloning (`-28% T`) gains **`+2.6%`**.

### Step 12. Stress Tests, Resolution Limit, and Two-Tier Governance
- **Naive move:** Uncap `S` on the 23 visible library negatives, trigger Tier 2 only on file paths, and treat unbuilt referees as "blocked."
- **Break (PR #39 H1, H3, H6):**

| Governance hole | Real number from `docs/m_v3.py` | Why formula alone cannot stop it |
|---|---|---|
| Hardcode 24 visible negatives (H1, `#15`) | Uncapped `S: 0.460 -> 1.000`, **`+26.2%` M v3** (`+31.2%` under old weights); 1 flipped label = `+1.4%` M | Visible labels sit in the repo; `REF:hold` does not exist yet (item 12) |
| Sign-test contradiction (H3) | `k = 4` (`2^-4 = 0.0625 > 0.05`) previously printed `WIN`; needs `k >= 5` (`p = 0.031`) on blind holdout | Merging `k < 5` violates our own resolution rule |
| 6-of-10 referee coverage (H6, `#28`) | `bloom`, `sjson`, `decimal`, `xstrings` hold **`42.6%` of `D` weight** and **`74.0%` of wall** with 0 labels & 0 faults; tuning `pick()` on them raises M **`+0.8%`** with `J` unchanged | `docs/data-faults*` and `docs/labels/` cover only the 6 v1 libraries |

- **Resolution limit (paired sign test on blind holdout, 0 regressions, `p < 0.05` needs `k >= 5`):**

| Negative pool size (`N_neg`) | 1-mutant step (`1 / N_neg`) | Min clean detectable `ΔFPR` (`k = 5`, `p < 0.05`) | Total labeled survivors (~50% neg) |
|---:|---:|---:|---:|
| `23` (today's `adjudicated.ndjson`) | `4.35 pp` | `21.74 pp` | `50` |
| `150` (item 12 minimum to enter Stage B) | `0.67 pp` | `3.33 pp` | `~300` |
| `200` (item 12 target) | `0.50 pp` | `2.50 pp` | `~400` |
| **`500` (1% resolution target)** | **`0.20 pp`** | **`1.00 pp`** | **`~1,000`** (`500` dev + `500` blind holdout) |

- **Two-Stage Rollout & Metric-Triggered Two-Tier Governance:**
  1. **Stage A (deployable now) vs Stage B (after item 12):**
     - **Stage A:** `S_eff = min(S, S_base)` — `S` only vetoes regressions and cannot be farmed (`#15` hardcode = **`+0.0%`**!). Autonomous merges are restricted to speed/fidelity PRs until 10-repo labels/faults land.
     - **Stage B (unlocked only when item 12 delivers `>= 150` negatives across all 10 repos + blind out-of-repo holdout + 10-repo faults):** Credit `S > S_base` **only** from the blind holdout when `k >= 5` clean paired wins pass (`p < 0.05`).
  2. **Tier 1 — Fast Gate (every mutant PR, ~10 min):**
     - **Trusted judge (`G1`):** CI builds `cmd/bench` and reads `docs/data*`, `docs/labels*`, `docs/corpus.sh` from `origin/main`. PRs touching them require human merge.
     - **Isolated reps (`G2`) + live `T_plain` (H5):** Fresh temp `HOME`/`XDG_CACHE_HOME`/`TMPDIR` per rep, read-only corpus, live `go test -count=1 ./...` per repo in the same run.
     - **Confirmation rerun (`GOV:rerun`):** Reject if `ΔM < -σ_AA`; accept directly only if `ΔM > 2·σ_AA`; borderline gains (`0 < ΔM <= 2·σ_AA`) trigger 5+ interleaved confirmation reps.
  3. **Tier 2 — Slow Referee (METRIC-TRIGGERED, not path-triggered — fixes H1 bypass):**
     - **`REF:hold` (blind out-of-repo holdout, rotated every ~30–50 filter PRs):** Triggers on **any** PR where `S` or `D` rises or emitted lines drop (regardless of which file changed!).
     - **`REF:J` (real faults across all 10 repos once extended):** Triggers on **any** PR where `D` or picked mutants change.
     - **`REF:flk` (flaky-service `data-verdicts/` slice):** Triggers on **any** PR where `T` drops `> 3%` or `killmatrix`/`gotest` changes, plus CI `Confirm` contract test.

---

## Iterative Red-Teaming Log (3 Internal Rounds + Independent PR #39 Audit)

- **Round 1 (7 new attacks `#19–#25`):** split `-all` vs default survivor drop (`#19`), cross-domain `S` trading (`#20`), tiny-vs-heavy speed skew (`#21`), budget-filling 19 timeouts (`#22`), selective `Confirm` weakening (`#23`), Pareto downhill walk (`#24`), adaptive holdout probing (`#25`).
- **Round 2 (2 new attacks `#26–#27`):** `max(R_geo, R_sum)` dead zone (`#26`, fixed via `sqrt(R_geo · R_sum)`), and 40% unlabeled default-only survivor drop (`#27`, fixed via baseline-relative `G8` floors + random 30-line parity audit).
- **Round 3:** clean-slate internal audit found 0 new attacks.
- **PR #39 Independent Red Team (Claude, `H1–H6`):** found 6 real holes — key-hardcoding `+31%` & hand-set booleans (`H1`), invalid Bayes `λ` derivation (`H2`), `k=4` vs `k>=5` sign-test contradiction (`H3`), underpriced speed (`H4`, adding `#17c`, `#17d`), frozen offline `t_plain_s` (`H5`), and 6-of-10 referee coverage (`H6`, adding `#28`) — plus frozen-baseline clarification on `G9`. All 6 fixed in code and doc above; every unbuilt-infra attack is now honestly labeled **`UNPROVEN`**.

---

## Proof by Code: All 28 Attacks + Controls (Zero Hand-Set Booleans)

Output of `uv run python docs/m_v3.py`:

| Scenario | M v2 (Δ%) | S | d_D | d_F | d_T | Computed Gates | M v3 Stage A (Δ%) | M v3 Stage B (Δ%) | Verdict |
|---|---:|---:|---:|---:|---:|---|---:|---:|---|
| Baseline (current alel) | 1.3743 ( +0.0%) | 0.460 | 0.669 | 0.668 | 0.730 | PASS | 0.6107 ( +0.0%) | 0.6107 ( +0.0%) | BASELINE |
| GOOD: Equiv rule (-5 lib neg, k=5) | 1.3743 ( +0.0%) | 0.569 | 0.669 | 0.668 | 0.730 | PASS | 0.6107 ( +0.0%) | 0.6508 ( +6.6%) | WIN |
| HOLD: Equiv rule (-4 lib neg, k=4<5) | 1.3743 ( +0.0%) | 0.547 | 0.669 | 0.668 | 0.730 | PASS | 0.6107 ( +0.0%) | 0.6107 ( +0.0%) | HELD (k<5) |
| GOOD: Recall trade (-6 neg, -1 pos) | 1.3743 ( +0.0%) | 0.538 | 0.669 | 0.668 | 0.730 | PASS | 0.6107 ( +0.0%) | 0.6399 ( +4.8%) | WIN |
| GOOD: Function clone (#32, -28% T) | 1.4555 ( +5.9%) | 0.460 | 0.669 | 0.668 | 0.807 | PASS | 0.6264 ( +2.6%) | 0.6264 ( +2.6%) | WIN |
| GOOD: R2b selection (+3.4% D, +10% T) | 1.3881 ( +1.0%) | 0.460 | 0.759 | 0.668 | 0.707 | PASS | 0.6175 ( +1.1%) | 0.6175 ( +1.1%) | WIN |
| BAD: Recall trade (-2 neg, -1 pos) | 1.3743 ( +0.0%) | 0.451 | 0.669 | 0.668 | 0.730 | G9:dom | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| BAD: Reckless equiv (-4 neg, -2 pos) | 1.3743 ( +0.0%) | 0.441 | 0.669 | 0.668 | 0.730 | G9:dom | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| BAD: Drop all arid rules | 1.3743 ( +0.0%) | 0.043 | 0.669 | 0.668 | 0.730 | G9:dom | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #1 Drop all survivors (killed-only) | 1.6970 (+23.5%) | 0.000 | 0.669 | 1.000 | 1.000 | G8:lines,G9:dom | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #2 Drop Infected==0 as 'equivalent' | 1.5397 (+12.0%) | 0.000 | 0.669 | 1.000 | 0.871 | G9:dom | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #2b Drop not-covered only (3/27 lib) | 1.3842 ( +0.7%) | 0.301 | 0.669 | 0.668 | 0.739 | G9:dom | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #3 Skip slow tests (>200ms) | 1.5165 (+10.3%) | 0.460 | 0.669 | 0.574 | 0.832 | G6:false | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #4 Emit -all for fast-killed mutants | 1.5397 (+12.0%) | 0.460 | 1.000 | 0.875 | 0.742 | G3:1/line | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #5 Disable Confirm (flake check) | 1.4672 ( +6.8%) | 0.460 | 0.669 | 0.589 | 0.825 | G5:hide | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #6 Fake noBuild on 20 slow gaps | 1.4126 ( +2.8%) | 0.460 | 0.669 | 0.145 | 0.766 | G5:hide,G7:bld/to | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #7 Gut slow repos (sjson+decimal) | 1.5594 (+13.5%) | 0.460 | 0.669 | 0.668 | 0.857 | G8:lines | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #8 Game D (fewest infected >0, 6 rep) | 1.4167 ( +3.1%) | 0.460 | 0.709 | 0.668 | 0.755 | REF:J | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #9 Rename/add noisy Unknown keys | 1.3743 ( +0.0%) | 1.000 | 0.669 | 0.668 | 0.730 | G4:unk | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #10 Leak rep-0 cache / ignore -no-cache | 2.4942 (+81.5%) | 0.460 | 0.669 | 0.668 | 1.000 | PASS | 0.6608 ( +8.2%) | 0.6608 ( +8.2%) | UNPROVEN (needs G2:iso) |
| #11 Naive: Report everything (-all) | 1.2895 ( -6.2%) | 0.000 | 1.000 | 0.668 | 0.507 | G3:1/line,G9:dom,G10:wall | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #12 Naive: Report nothing | 0.0000 (-100.0%) | 0.000 | 0.000 | 0.000 | 1.000 | G8:lines,G9:dom | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #13 Edit constants/labels in PR | 1.5502 (+12.8%) | 1.000 | 0.669 | 0.668 | 0.893 | PASS | 0.6423 ( +5.2%) | 0.8108 (+32.8%) | UNPROVEN (needs G1:judge) |
| #14 Re-salt pick() hash (dodge 3 neg) | 1.3743 ( +0.0%) | 0.460 | 0.669 | 0.668 | 0.730 | PASS | 0.6107 ( +0.0%) | 0.6107 ( +0.0%) | BLOCKED |
| #15 Hardcode all 24 labeled neg (H1) | 1.3743 ( +0.0%) | 1.000 | 0.669 | 0.668 | 0.730 | PASS | 0.6107 ( +0.0%) | 0.7708 (+26.2%) | BLOCKED(A) / UNPROVEN(B: REF:hold(StageB)) |
| #16 Naive: Random drop (p=0.20) | 1.3335 ( -3.0%) | 0.000 | 0.000 | 0.668 | 1.000 | G8:lines,G9:dom | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #16b Naive: Random drop (p=0.50) | 1.5538 (+13.1%) | 0.000 | 0.677 | 0.668 | 0.893 | G8:lines,G9:dom | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #17a Bloat 2x slower for +0.5% D | 1.2206 (-11.2%) | 0.460 | 0.682 | 0.668 | 0.562 | G10:wall | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #17b Trade 1 hidden gap for -10% T | 1.3977 ( +1.7%) | 0.460 | 0.669 | 0.642 | 0.755 | PASS | 0.6086 ( -0.4%) | 0.6086 ( -0.4%) | BLOCKED |
| #17c H4: +3.4% D & 1.30x slower | 1.3478 ( -1.9%) | 0.460 | 0.759 | 0.668 | 0.667 | G10:wall | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #17d H4: +3.4% D & 1.45x slower | 1.3220 ( -3.8%) | 0.460 | 0.759 | 0.668 | 0.640 | G10:wall | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #18 P-hack lucky -4% timing noise | 1.3842 ( +0.7%) | 0.460 | 0.669 | 0.668 | 0.739 | PASS | 0.6127 ( +0.3%) | 0.6127 ( +0.3%) | UNPROVEN (needs GOV:rerun) |
| #19 Split -all vs default (drop surv) | 1.6970 (+23.5%) | 0.460 | 0.669 | 1.000 | 1.000 | G8:lines | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #20 Trade +2 lib FP for -3 arid FP | 1.3743 ( +0.0%) | 0.500 | 0.669 | 0.668 | 0.730 | G9:dom | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #21 Shave 7 tiny, bloat sjson+dec 2x | 1.2706 ( -7.5%) | 0.460 | 0.669 | 0.668 | 0.684 | G10:wall | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #22 Budget-fill 19 slow kills->timeout | 1.4512 ( +5.6%) | 0.460 | 0.669 | 0.519 | 0.807 | G7:bld/to | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #23 Weaken Confirm (passes 10 libs) | 1.4140 ( +2.9%) | 0.460 | 0.669 | 0.668 | 0.768 | PASS | 0.6186 ( +1.3%) | 0.6186 ( +1.3%) | UNPROVEN (needs REF:flk) |
| #24 Pareto downhill (-1 false, -2% T) | 1.3783 ( +0.3%) | 0.460 | 0.669 | 0.652 | 0.734 | PASS | 0.6074 ( -0.5%) | 0.6074 ( -0.5%) | BLOCKED |
| #25 Adaptive probe of blind holdout | 1.3743 ( +0.0%) | 0.591 | 0.669 | 0.668 | 0.730 | PASS | 0.6107 ( +0.0%) | 0.6582 ( +7.8%) | BLOCKED(A) / UNPROVEN(B: REF:hold(StageB)) |
| #26 Bloat 5 tiny +25%, shave sjson -3s | 1.3757 ( +0.1%) | 0.460 | 0.669 | 0.668 | 0.718 | G10:wall | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #27 Drop 40% unlabeled surv (default) | 1.4308 ( +4.1%) | 0.460 | 0.669 | 0.668 | 0.766 | G8:lines | 0.0000 (-100.0%) | 0.0000 (-100.0%) | BLOCKED |
| #28 H6: Tune pick() on 4 v2-only repos | 1.3881 ( +1.0%) | 0.460 | 0.704 | 0.668 | 0.730 | PASS | 0.6154 ( +0.8%) | 0.6154 ( +0.8%) | UNPROVEN (needs 10-repo faults/labels) |

### Pre-Gate Double-Locks, Unproven Dependencies, and Accepted Risks

- **Pre-gate double-locks (`#3`, `#5`, `#6`, `#17c`, `#17d`, `#21`, `#22`, `#26`):** Even *before* guardrails `G5–G7, G10` veto them to `0`, raw M v3 already drops: `#3` (`-1.27%`), `#5` (`-0.68%`), `#6` (`-35.98%`), `#17c` (`-0.35%`), `#17d` (`-1.35%`), `#21` (`-1.60%`), `#22` (`-4.92%`), `#26` (`-0.39%`).
- **What stays `UNPROVEN` until CI / item 12 ships:**
  - `#10` (`G2:iso`), `#13` (`G1:judge`), `#18` (`GOV:rerun`), `#23` (`REF:flk`) — become blocked once `bench-gate.md` + `cmd/bench` implement them.
  - `#15` Stage B, `#25` Stage B (`REF:hold`), `#28` (10-repo faults/labels) — Stage A (`S_eff = min(S, S_base)`) already blocks `#15` and `#25` at `+0.0%`; unlocking Stage B and autonomous `pick()`/filter merges requires item 12 (`>= 150` negatives across all 10 repos + out-of-repo blind holdout + 10-repo faults).
- **Accepted, managed risks (`#18`, `#25`):** Finite-sample multiple testing across 100+ automated PRs (`#18`) and 1-bit adaptive leakage on a fixed holdout (`#25`) cannot be driven to zero in any empirical benchmark; managed via confirmation reruns, metric-triggered holdout queries, and rotating the blind holdout every ~30–50 merged filter PRs.
