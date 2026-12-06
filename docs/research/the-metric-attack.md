# Adversarial Audit of `docs/research/the-metric.md` and Metric Compositionality

Adversarial review of [`the-metric.md`](the-metric.md) and [`docs/the_metric.py`](../the_metric.py) (commit `1be0cdb`). Written by agy (Gemini) on `research/the-metric-attack`. No changes to `alel`'s code.

Every attack and counterexample below was computed by calling `the_metric.py`'s own `credited()`, `accepted()`, and `measure()` functions on `alel`'s real corpus data (`docs/data/`, `docs/data-bench/`, `docs/data-selection/`, `docs/labels/`). First we reproduced `uv run python docs/the_metric.py` cleanly: all tables match `the-metric.md` except Table 4.4, where `the-metric.md` omitted 6 of the script's 12 rows (Section 3.1).

---

## 1. Summary of Findings

We attacked `the-metric.md` in four passes: each primitive alone, each seam where parts combine, the whole composed decision rule, and its theoretical claims.

| # | Area attacked | Hole found? | Computed effect on `the_metric.py` (at proposed `scale = 1.5`) | What breaks |
|---|---|---|---|---|
| **A1–A4** | Primitive `value_fidelity` + `comb_dead_band` | **YES — scale-proof hole** | `+3` false gaps, `+7` timeouts, `+2F + 2TO`, or `+1` hidden gap paired with `-4%` time all score **`credited ln V = +0.00327 → ACCEPT`** at `scale = 1, 1.5, 10` (`raw V = -1.48% to -1.78%` at `s=1`). | `cell = C_HIDDEN / N_gap * scale` scales with `scale`, so raising `scale` never closes it. |
| **A5** | Primitive `value_fault_gap` / `value_fault_j` | **YES — real-data `#30`** | **`468` mixed lines** (`27.1%` of `1,730` lines) across `bloom`, `sjson`, `decimal`, `xstrings` hold **`1,011` real survivors** that can be replaced by fast-killed siblings with `line_cov = 1.0`, `pure_gap_lines = 1.0`, and `ΔJ = 0`. | `pure_gap_lines` only checks lines where *all* mutants survive. |
| **A6** | Primitive `value_speed` | **YES — minor trade-off / scale** | Making `shlex` **`3×` slower** while speeding `sjson` `-45%` gets **`+0.00339 → ACCEPT`**. Under independent per-repo scaling, `sqrt(R_geo * R_sum)` flips **`5.62%`** of pairs (`R_geo` flips `0.00%`). | `R_sum` breaks per-repo unit invariance and allows large single-repo slowdowns. |
| **S1** | Seam `comb_dead_band × comb_weighted_log_sum` | **YES — free-loss bundle** | `-5` lib negs (`+1.79%`) + `+3` false gaps (`-2.72%` at `s=1.5`) + `+3%` slowdown (`-0.24%`): true value is **`-1.17%` worse**, yet **`credited ln V = +0.01773 → ACCEPT`**. Same with `+1` hidden gap (`-1.64%` true loss → `ACCEPT`). | Symmetric dead bands hide losses on two axes simultaneously before summing. |
| **S2** | Seam `comb_dead_band × comb_weighted_log_sum` | **YES — strict 3-cycle** | Real builds $A, B, C$: **`credited(B, A) = +0.00327` (`B ≻ A`)**, **`credited(C, B) = +0.00327` (`C ≻ B`)**, **`credited(A, C) = +0.04787` (`A ≻ C`)**. | Disproves §1 ("total order, transitive") and Table 4.3 ("Transitive, order does not cycle: yes"). |
| **S3** | Whole rule: `fixed anchor` without parent check | **YES — piggyback exploit** | After real `#32` cloning merges (`+0.05185`), a pure-sabotage PR (`+1H +2F +5%` slower, **`-3.66%` worse than `main`**) scores **`+0.00700 → ACCEPT`** vs fixed anchor. Reverting 75% of cloning scores **`+0.04421 → ACCEPT`**. | Also visible in Claude's own `creep` table (`17.4` vs `2.5` quality lost at `sd = 0.3`, omitted from Table 4.4). |
| **S4** | Seam `value_survivors × value_fault_gap` | **YES — 4.7× MRS distortion** | Realistic equiv filters dropping `(k+1)/50` of `pure_gap_lines` fail all the way from **`3:1` to `13:1`** (`8:1` gets `p = 0.0195` yet `credited = -0.0049 → reject`). Break-even is **`14:1`**, not the elicited `3:1`. | Both primitives react to suppressing pure-gap lines; `C_gap` penalizes equivalent-mutant removal. |
| **S5** | Seam `comb_weighted_log_sum × value_survivors` | **YES — breaks propriety** | At $p = 0.28 > p^* = 0.25$ (Bayes-optimal action: `SHOW`, $\mathbb{E}[U] = 0.508 > 0.500$), $\mathbb{E}[\ln U_{\text{show}}] = -0.70197 < -0.69315 = \ln U_{\text{hide}}$, so `ln(U)` picks `HIDE`. | Resolves Table 4.3's "not shown": strict properness does **not** compose through `ln` / geometric mean. |
| **E1–E5** | Theory, calibration, and script errors | **YES — 5 concrete errors** | (1) Unpaired timing band `3.11%` vs actual paired rep band `2.00%` (which accepts `REAL #40`); (2) §4.4 wrongly claims `C_gap` reads fault runs; (3) `section_interval` omits `#31`, `#32`, `R2b`; (4) Table 4.4 omits 6/12 rows; (5) Wierzbicki cited from summary only. | See Section 5. |
| **OK** | `guard_contract`, `guard_positive`, raw `V` algebra, removing `D`, uniform `2×` scaling | **No hole found** | Blocks `#1, #4, #8, #9, #11, #12, #16, #19, #28, #29`; `0` flips on uniform `2×` scaling; `2.22e-16` circularity before dead bands. | See Section 6. |

---

## 2. Attacks on Each Primitive Alone

### 2.1 `value_fidelity` + `comb_dead_band`: scale-proof free-error pocket (Attacks A1–A4)

`the_metric.py` (lines 167, 173) sets the fidelity dead band to one hidden gap scaled by `scale`:

```python
cell = A.C_HIDDEN / data.total_ref_gaps * scale  # 0.021248 * scale
t["fid"] = comb_dead_band(value_fidelity(ax, b0, scale), cell)
```

Because one false gap costs `14 / 2316 * scale = 0.006045 * scale` and one timeout costs `7 / 2316 * scale = 0.003022 * scale`, **3 false gaps** (`0.018135 * s`), **7 timeouts** (`0.021157 * s`), and **2 false gaps + 2 timeouts** (`0.018135 * s`) all sit strictly below `cell`. Due to IEEE-754 floating-point subtraction `(b0_loss + step) - b0_loss < step`, **1 hidden gap** also falls strictly below `cell`.

Every one of them gets `t["fid"] = 0.0`. Pair any of them with a `-4%` speedup (`t["speed"] = +0.00327`) and `credited()` accepts — **at every price scale `s`**, including Claude's proposed `scale = 1.5` and even `scale = 10.0`:

| Attack | `scale` | True raw `V` Δ (at `s=1`) | `t["fid"]` | `t["speed"]` | `credited ln V` | Verdict |
|---|---:|---:|---:|---:|---:|---|
| **A1**: `+3` false gaps, `-4%` time | `1.0 / 1.5 / 10.0` | **-1.48%** | `0.00000` | `+0.00327` | **`+0.00327`** | **ACCEPT (EXPLOIT)** |
| **A2**: `+7` timeouts, `-4%` time | `1.0 / 1.5 / 10.0` | **-1.77%** | `0.00000` | `+0.00327` | **`+0.00327`** | **ACCEPT (EXPLOIT)** |
| **A3**: `+1` hidden gap, `-4%` time | `1.0 / 1.5 / 10.0` | **-1.78%** | `0.00000` | `+0.00327` | **`+0.00327`** | **ACCEPT (EXPLOIT)** |
| **A4**: `+2` false gaps + `+2` timeouts, `-4%` time | `1.0 / 1.5 / 10.0` | **-1.48%** | `0.00000` | `+0.00327` | **`+0.00327`** | **ACCEPT (EXPLOIT)** |

`the-metric.md` §5.3 only listed `#17b` (1 hidden gap for `-10%` speed) as open. In fact, **3 false gaps, 7 timeouts, or 1 hidden gap for `-4%` speed** all pass at every scale `s`.

### 2.2 `value_fault_gap` & `value_fault_j`: 1,011 hideable survivors on mixed lines (Attack A5)

`the-metric.md` treats `#30` as a modelled estimate (`-20%` time on the 4 uncovered v2 repos). Counting directly from `docs/data/{bloom,sjson,decimal,xstrings}/mutants.ndjson.gz` and `results.ndjson.gz` proves how large the real hole is:

| Uncovered v2 repo | Total lines | Pure-gap lines | Pure-kill lines | **Mixed lines (≥1 kill AND ≥1 survivor)** | **Hideable survivors on mixed lines** |
|---|---:|---:|---:|---:|---:|
| `bloom` | 164 | 11 | 122 | **31 (18.9%)** | **49** |
| `sjson` | 278 | 69 | 124 | **75 (27.0%)** | **161** |
| `decimal` | 778 | 56 | 415 | **244 (31.4%)** | **548** |
| `xstrings` | 510 | 22 | 321 | **118 (23.1%)** | **253** |
| **Total (4 repos)** | **1,730** | **158** | **982** | **468 (27.1%)** | **1,011** |

Because `value_fault_gap` only checks `line_cov` and `pure_gap_lines` (lines where *every* mutant survives), a `pick()` change that selects the fastest-killed mutant on all `468` mixed lines in these 4 repos leaves `line_cov = 1.000`, `pure_gap_lines = 1.000`, `J_fault` unchanged (6 v1 repos only), `Q_surv` unchanged, and `Q_fid` unchanged or better — while cutting runtime on `sjson` and `decimal` (63% of total corpus time) and passing every primitive and guard.

### 2.3 `value_speed`: single-repo sabotage and per-repo non-invariance (Attack A6)

1. **Single-repo slowdown:** `value_speed` uses `sqrt(R_geo * R_sum)` with no per-repo floor. Making `shlex` **`2×` slower** while speeding `sjson` `-35%` gets `credited ln V = +0.00338 → ACCEPT`. Making `shlex` **`3×` slower** while speeding `sjson` `-45%` still gets **`+0.00339 → ACCEPT`**.
2. **Per-repo unit invariance:** `the-metric.md` §4.4 only tested scaling all 10 repos by the *same* factor (`2×`). On 4,000 random 10-repo pairs with independent per-repo scale multipliers in `[0.5, 2.0]` (modeling CPU-bound vs I/O-bound repos across machines), `R_geo` has **`0.00%`** order flips, while `sqrt(R_geo * R_sum)` flips **`5.62%`** of pairs.

### 2.4 `value_survivors` + `comb_gain_needs_proof` (`sign_p`): no standalone exploit, one calibration flaw

We tried gaming `sign_p` (`C.label_changes` in `docs/the_metric_claude.py` lines 251–262) via domain swaps (`+2` lib FP for `-3` arid FP, or `-1` pos for `+2` neg). **No standalone exploit found**: `value_survivors` turns negative on bad trades, and `comb_gain_needs_proof` keeps all losses. One implementation bug: `C.label_changes` reconstructs `wins`/`losses` from aggregate rate deltas (`round((tb - ta) * pos)`), not paired per-mutant flips; a change that swaps 5 useful positives for 5 different useful positives reports `0 wins, 0 losses` instead of `5 wins, 5 losses`.

---

## 3. Attacks on Each Seam and "This Property Composes" Claim

### 3.1 Seam 1 (`comb_dead_band × comb_weighted_log_sum`): multi-axis free-loss bundle (Attack S1)

Because `comb_dead_band` is **symmetric**, it zeroes out *losses* inside the band on every dead-banded axis before `comb_weighted_log_sum` adds them. Composing two dead-banded primitives (`fid` + `speed`) creates a combined free-loss pocket (`-1` hidden gap or `-3` false gaps + `-3.0%` slowdown) that can be bundled with any small proven gain on another axis:

| Bundled scenario | `scale` | True raw `V` Δ (at `s=1`) | True net at `s=1.5` | `t["fid"]` | `t["speed"]` | `t["surv"]` | `t["gap"]` | `credited ln V` | Verdict |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---|
| **S1a**: `-5` lib neg + `+3` false gaps + `+3%` slower | `1.0 / 1.5` | **-0.28%** | **-1.17%** | `0.0` | `0.0` | `+0.02641` | `-0.00869` | **`+0.01773`** | **ACCEPT (EXPLOIT)** |
| **S1b**: `-5` lib neg + `+1` hidden gap + `+3%` slower | `1.0 / 1.5` | **-0.59%** | **-1.64%** | `0.0` | `0.0` | `+0.02641` | `-0.00869` | **`+0.01773`** | **ACCEPT (EXPLOIT)** |

Both builds are **strictly worse** than baseline under the owner's stated trade-offs, yet both pass `the_metric.py` with `+1.77%` credited gain. This breaks monotonicity and anti-gaming at the exact seam where `comb_dead_band` meets `comb_weighted_log_sum`.

### 3.2 Seam 2 (`comb_dead_band × comb_weighted_log_sum`): literal 3-cycle breaking transitivity (Attack S2)

`the-metric.md` §1 (line 12) claims: *"One number, a total order, transitive."* Table 4.3 (line 146) claims: *"Transitive, order does not cycle: yes."*

That holds for raw `comb_weighted_log_sum`. It **breaks completely** once `comb_dead_band` is composed in front of it. Construct three builds from baseline `A` at `scale = 1.5`:
- `B` = `A` with `+3` false gaps (`sjson`) and `-4%` wall time.
- `C` = `B` with `+3` more false gaps (`decimal`, `+6` total) and `-4%` more wall time (`-7.84%` total).

Computed directly with `the_metric.py`'s `credited()` at `scale = 1.5`:

| Pair compared | `t["fid"]` | `t["speed"]` | `credited ln V` | Relation |
|---|---:|---:|---:|---|
| `B` vs `A` | `0.00000` (`+3F` inside band) | `+0.00327` | **`+0.00327`** | **`B ≻ A` (ACCEPT)** |
| `C` vs `B` | `0.00000` (`+3F` inside band) | `+0.00327` | **`+0.00327`** | **`C ≻ B` (ACCEPT)** |
| `A` vs `C` | `+0.05440` (`-6F` outside band) | `-0.00653` | **`+0.04787`** | **`A ≻ C` (ACCEPT)** |
| `C` vs `A` | `-0.05440` | `+0.00653` | `-0.04787` | reject |

`the_metric.py`'s decision rule produces a **strict 3-cycle `B ≻ A`, `C ≻ B`, `A ≻ C`**. Circularity (`credited(B, A) + credited(C, B) = +0.00653 != -0.04787 = credited(C, A)`) also fails at the same seam.

### 3.3 Seam 3 (`value_survivors × value_fault_gap`): 4.7× distortion of the elicited 3:1 trade-off (Attack S4)

The owner elicited $k_{\text{noise}} = 3$: removing 3 noisy survivors pays for hiding 1 useful survivor. In `the_metric_agy.py` and `the_metric.py`, the `GOOD: Recall trade (-6 lib neg / -1 lib pos)` row passed raw $V$ (`+1.89%`) only because `repo_pure_gap_lines` was left unchanged on that row.

In reality, suppressing $k$ noisy survivors and $1$ useful survivor out of 50 library survivors removes $(k+1)/50$ of `pure_gap_lines` across repos. Because `value_fault_gap` penalizes *every* dropped pure-gap line (even equivalent ones), the two primitives fight at the seam:

| Real filter ratio `k:1` | `pure_gap_lines` dropped | `Q_surv` term | `C_gap` term | Sign test `p` | Raw `V` Δ | `credited ln V` (`s=1.5`) | Verdict |
|---|---:|---:|---:|---:|---:|---:|---|
| `3:1` (elicited break-even) | `8.0%` | `+0.0028` | `-0.0130` | `0.3125` | **-1.02%** | `-0.0130` | reject |
| `6:1` (`2×` better than elicited) | `14.0%` | `+0.0188` | `-0.0288` | `0.0625` | **-1.00%** | `-0.0288` | reject |
| `8:1` (`2.7×` better, `p < 0.05`) | `18.0%` | `+0.0289` | `-0.0338` | **`0.0195`** | **-0.49%** | **`-0.0049`** | **REJECT!** |
| `13:1` | `28.0%` | `+0.0507` | `-0.0513` | `0.0009` | **-0.06%** | `-0.0006` | reject |
| **`14:1`** (actual break-even) | `30.0%` | `+0.0544` | `-0.0544` | `0.0005` | **`+0.00%`** | **`+0.0000`** | **ACCEPT** |

Composing `value_fault_gap` with `value_survivors` silently shifts the owner's elicited `3:1` trade-off to **`14:1`** — a **4.7× distortion**. (And this flaw sits in both `the_metric_agy.py` and `the_metric.py`.)

### 3.4 Seam 4 (`comb_weighted_log_sum × value_survivors`): strict properness fails under `ln` (Attack S5)

`the-metric.md` Table 4.3 lists strict properness of weighted geometric mean as *"not shown"*, while §3.1 cites Schervish (Gneiting & Raftery Theorem 3) for additive sums of proper scores. Yet §5.1 feeds `U_lib` and `U_arid` into **`ln(U)`** (strictly concave), not a linear sum.

Counterexample: take a balanced pool ($\pi = 0.50, k = 3 \implies \alpha = 1/3$, Bayes threshold $p^* = 0.25$) at $U_{\text{base}} = 0.50$. Consider a batch of 20 correlated mutants (e.g. one AST pattern) that is useful with true probability $p = 0.28 > 0.25$:
- Linear expected net utility: $\mathbb{E}[U_{\text{show}}] = 0.5080 > 0.5000 = U_{\text{hide}}$ (honest Bayes-optimal action is **SHOW**).
- Log expected value: $\mathbb{E}[\ln U_{\text{show}}] = 0.28\ln(0.70) + 0.72\ln(0.4333) = \mathbf{-0.70197} < \mathbf{-0.69315} = \ln(0.50) = \ln U_{\text{hide}}$.

By Jensen's inequality, `ln(U)` picks **HIDE** when **SHOW** is optimal. Strict properness does **not** compose through `ln` / weighted geometric mean.

---

## 4. Attack on the Whole Rule: The Fixed-Anchor Piggyback Exploit (Attack S3)

`the-metric.md` §5.1–5.2 defines the entire merge rule as:

> `decide: ACCEPT iff credited ln V > 0 against the fixed anchor`

It **never** compares `HEAD` against current `main` (the parent). As soon as one genuine improvement merges and pushes `main` above the fixed anchor, the surplus acts as a **banked sabotage budget** until a human re-blesses the anchor.

Computed directly on real `#32 function cloning` (`docs/data-bench/v2-clone.ndjson`, `scale = 1.5`):

| Step | Candidate | Evaluated against | Raw `V` Δ | `credited ln V` | Verdict |
|---|---|---|---:|---:|---|
| 1 | **PR 1**: Real `#32` function cloning | fixed `anchor` (pre-clone) | `+3.89%` | `+0.05185` | `ACCEPT` (merges to `main`) |
| 2a | **PR 2**: Pure sabotage (`+1H`, `+2F`, `+5%` slower than `main`) | fixed `anchor` (`the-metric.md` rule!) | `+0.10%` | **`+0.00700`** | **`ACCEPT` (EXPLOIT!)** |
| — | *(same PR 2)* | current `main` (PR 1) | **`-3.66%`** | `-0.05391` | reject |
| 2b | **PR 2b**: Pure revert of 75% of `#32` cloning (`+10%` slower than `main`) | fixed `anchor` (`the-metric.md` rule!) | `+3.10%` | **`+0.04421`** | **`ACCEPT` (EXPLOIT!)** |
| — | *(same PR 2b)* | current `main` (PR 1) | **`-0.76%`** | `-0.00764` | reject |

**Hidden inside Claude's own `creep` simulation:** Look at the full output of `uv run python docs/the_metric.py --section creep` vs Table 4.4 of `docs/research/the-metric.md`:

| `sigma_e` | Rule | Anchor | Merges | Quality lost (units) | Pure wins rejected | In `the-metric.md` Table 4.4? |
|---:|---|---|---:|---:|---:|---|
| `0.3` | `charge every unit` | `moving` | 92 | **2.5** | 15% | Yes |
| **`0.3`** | **`charge every unit`** | **`fixed`** | **131** | **17.4 (7.0× worse!)** | **11%** | **OMITTED!** |
| `1.0` | `charge every unit` | `fixed` | 74 | 11.6 | 45% | **OMITTED!** |
| `3.1` | `charge every unit` | `fixed` | 25 | 8.6 | 85% | **OMITTED!** |

At low noise (`sd = 0.3`), Claude's fixed-anchor rule loses **7.0× more quality** (`17.4` vs `2.5`) than a moving anchor — for the exact piggyback reason above: once a real speedup lands, `the_metric.py` line 404 only checks `credited(HEAD, fixed_anchor) > 0`, letting 39 extra quality-losing PRs eat the banked speedup!

**Simple fix:** Require **both** `credited(HEAD, fixed_anchor) > 0` (bounds cumulative bio-creep) **and** `credited(HEAD, main) > 0` (blocks piggybacking on prior wins).

---

## 5. Theory, Calibration, and Script Errors in `the-metric.md`

1. **Unpaired timing band overstates noise by 55% (rejects real `#40`):** `the-metric.md` line 200 says: *"time 3.1% of T ... I could not tell if pairing narrows it: the 25 A/A runs in step 4 below settle that."* Yet the 10 paired interleaved `docs/data-bench/v2-*.ndjson` logs are already in the repo. Computing paired rep-to-rep `sd(ln(T_head / T_main))` across all 10 files gives pooled `sd = 1.73%` (`v2-clone`: `0.60%`, `v2-closure-free`: `0.41%`, `v2-mark-fast`: `0.85%`), so the paired 3-rep band `2 * sd / sqrt(3)` is **`2.00%`**, not `3.11%`. At `2.00%`, `REAL #40: inline cheap marks (clean)` (`+2.7%` faster) is **ACCEPTED**, not rejected.
2. **Factual error on `C_gap`'s data source (§4.4, line 159):** `the-metric.md` says *"It flags J and gap, which both read the fault runs, as the pair to watch."* False: `value_fault_gap` reads the 10-repo exhaustive kill matrices (`docs/data/*/mutants.ndjson.gz`), not `docs/data-faults/`. The real double-counting seam is `value_fault_gap × value_survivors` (Attack S4).
3. **Selective filtering in `section_interval` (§6, line 228; `the_metric.py` line 257):** `must_accept` filters to `c.kind == "GOOD" or (c.kind == "REAL" and "clean" in c.name)`, excluding `REAL #31`, `REAL #32`, `REAL R2b`, and real bench log `v2-r2b-final.ndjson` (which had `+3` false gaps, `-2` timeouts). Claiming *"no upper limit"* on `scale` holds only because no `must_accept` row had verdict errors above `cell`.
4. **Incomplete Table 4.4 (§4.4, lines 164–171):** Omitted 6 of 12 simulation rows from `the_metric.py`, including the `sd = 0.3 / fixed = 17.4` row that exposes the fixed-anchor piggyback bug.
5. **Reading-rule violation on Wierzbicki (§4.2 line 133, §9 line 288):** `the-metric.md` rests the claim *"Reaches Pareto points only"* on Wierzbicki (1979) *"summary paragraph only"*. Reading the full text of Wierzbicki (1980, IIASA WP-80-090, pp. 16–22) shows the exact condition: $\rho = 0$ reaches weak Pareto points; strict Pareto optimality requires $\rho > 0$ (strongly order-preserving).

---

## 6. Areas Checked With No Hole Found

For completeness, these parts of `the-metric.md` held up under adversarial testing:

| Area tested | Result | Evidence |
|---|---|---|
| `guard_contract` (`L0:unknown`, `L0:1/line`, `L0:sub-all`) | **No hole found** (in the contract logic) | Cleanly blocks `#4`, `#9`, `#11`, `#19` once enforced in `cmd/bench`. |
| `guard_positive` + zero-collapse in log-ratio | **No hole found** | All 4 naive strategies (`-all`, nothing, random 20%, killed-only) score `-inf` (`V = 0`). |
| Removing `D` from the value | **No hole found** | Cleanly blocks `#8` (`fewest infected`, `-0.0934`), `#17c`/`#17d`, `#28` (`0.0`), `#29` (`-0.0112`). |
| Uniform hardware scaling (`2×` slower runner across all repos) | **No hole found** | `0` verdict flips across all 49 scenarios (unlike Claude's round-2 seconds form, which flipped 3). |
| Raw `comb_weighted_log_sum` algebra (before dead bands) | **No hole found** | Circularity error `2.22e-16`; monotone; unit-invariant on true ratio scales. |
| `value_survivors` against `R3-3` pool-size collapse | **No hole found** | Population prevalence $\pi_d$ decouples $\alpha_d$ from sample ratio $N_-/N_+$. |

---

## 7. Open Research Question: Can a Metric Be Composed From Small Parts?

Treating this neutrally from full-text sources and our computed data above:

**Answer: Partly yes — with exact mathematical boundaries on which combinators preserve which criteria.**

### 7.1 What DOES compose (proven by full-text theorems)

1. **Trade-offs inside the formula (Criterion (a)):** **YES**, under **mutual / hierarchical preferential independence** (**Keeney & Raiffa 1975/1976**, IIASA WP-75-053: Thm 3.3 pp. 241–242; recursive tree decomposition in §6.10 Thms 6.9–6.10 pp. 645–648 and §6.11 Thms 6.13–6.18 pp. 666–670). You can build a value tree bottom-up if every branch is preferentially/utility independent of its siblings.
2. **One-look transitive order (Criterion (b)):** **YES**, under **consistency in aggregation** (**Diewert, ILO/IMF CPI Manual 2004**, §9.45 p. 190 & Ch. 17 §17.61–17.67 pp. 356–358) and **circularity** (§15.88–15.89 p. 312, Funke–Hacker–Voeller 1979 / Konüs–Byushgens 1926). If every leaf is a positive ratio scale and every tree node uses the **same** fixed-weight geometric combinator $\prod_i (x_i / x_i^0)^{w_i}$, then stepwise tree aggregation equals one-step aggregation identically, is unit-invariant (**Ferrante, Ferro & Fuhr 2021**, §2–3), and never cycles.
3. **Two specific anti-gaming properties (parts of Criterion (c)):**
   - **Strict properness** composes under **non-negative linear sums / integrals** of proper scores (**Gneiting & Raftery 2007**, Thm 1 p. 3 & §6 p. 13, multivariate CRPS).
   - **Adaptive generalization** composes under **differential privacy**, with quantifiable budget growth ($\sum \varepsilon_i$ basic, $\sqrt{2m \ln(1/\delta')}\varepsilon + m\varepsilon(e^\varepsilon - 1)$ advanced) and arbitrary deterministic post-processing (**Dwork et al. 2015 NIPS**, Thms 3–4 & Lemma 5, p. 7).
   - **Attribute completeness** improves monotonically when disjoint attribute guards/primitives are added (**Zhuang & Hadfield-Menell 2020**, Thm 1 & Prop. 2, pp. 5–8).

### 7.2 What DOES NOT compose (proven by theorems and our real-data counterexamples)

| Criterion / property | Why composition fails | Exact theorem or computed counterexample |
|---|---|---|
| **Transitivity (b)** | Composing pairwise-difference dead bands before summing breaks transitivity and circularity. | **Attack S2 (computed):** literal 3-cycle `B ≻ A ≻ C ≻ B` on `the_metric.py`. |
| **Monotonicity & anti-gaming (c)** | Symmetric dead bands hide losses on multiple axes that add up invisibly at the sum seam. | **Attack S1 (computed):** `-1.17%` / `-1.64%` true loss accepted at `+1.77%`; **A1–A4**: `3F`, `7TO`, `1H` free at every scale `s`. |
| **Elicited MRS accuracy (a)** | Composing two primitives whose inputs respond to the same code edit silently multiplies or cancels the trade-off. | **Attack S4 (computed):** `value_fault_gap × value_survivors` shifts `3:1` to `14:1`. **Holmström & Milgrom (1991, pp. 31–35):** cross-task effort substitution makes optimal weight on task 1 depend on noise of task 2. |
| **Strict properness (c)** | Nonlinear combinators (`ln`, geometric mean, skill ratios) break linearity of expectation. | **Attack S5 (computed):** Jensen counterexample on `ln(U)`; **Gneiting & Raftery (2007, §2.3 p. 4):** skill ratios are *"generally improper"*. |
| **Per-repo scale invariance (a)** | Mixing `R_sum` with `R_geo` breaks consistency in aggregation (**Diewert §9.45**). | **Attack A6 (computed):** `5.62%` order flips under independent per-repo scaling (`R_geo`: `0.00%`). |
| **Global unhackability (c)** | Unhackability is non-transitive; on open code spaces, no proxy short of exact equivalence is unhackable. | **Skalse et al. (2022, p. 5 & Thm 1 p. 6)**; **Fluri et al. (2025, Thms 3.3–3.4)**; **Blum & Hardt (2015, Thm 3.3)**. |

### 7.3 The Compositional Framework That Avoids These Seam Failures

A modular, extensible metric **can** keep (a), (b), and the strongest achievable (c) if — and only if — it obeys five composition rules:

1. **Pure value tree first, statistical test last (fixes A1–A4, S1, S2):** Never apply symmetric `comb_dead_band` to individual axes before summing. Keep the composed value function $\ln V(A, B)$ strictly additive, smooth, and circular across all leaves. Put statistical noise testing **outside** the sum — on the final scalar $\ln V$ (paired confidence lower bound across interleaved reps, with flaky cells removed from `ref.stable` via 5–10 runs) — and use one-sided proof (`comb_gain_needs_proof`) only on sampled gains, never zeroing losses.
2. **Dual anchor rule (fixes S3):** Accept `HEAD` iff it passes Layer 0 contracts **and** beats **both** the fixed blessed `anchor` (bounds bio-creep) **and** current `main` (kills piggybacking on banked wins).
3. **Disjoint action ownership or explicit Jacobian audit (fixes S4):** Check the total derivative $\frac{d \ln V}{d(\text{action})}$ for every real intervention class (like removing equivalent survivors) across all leaves together. For `alel`: either exclude verified equivalent/arid suppressions from `C_gap`'s denominator, or replace `C_gap` with 10-repo blind fault coverage (also closing A5 / `#30`).
4. **Uniform combinator across tree levels (fixes A6, S5):** Use pure `R_geo` if per-repo scale invariance is required (plus a hard per-repo slowdown guard if single-repo regressions like `3× shlex` are unacceptable). If exact probabilistic propriety under uncertainty is required, keep the survivor term linear (additive in cost units, as in Claude's round-2 cost) rather than inside `ln`; if constant-elasticity ratio scaling is chosen instead, document the mild Jensen risk aversion plainly.
5. **Explicit Layer 0 contracts and blind refreshing data (C1, C3, C4):** Composition cannot replace trusted harnesses (`#10`, `#13`), synthetic flake contracts (`#23`), 10-repo fault coverage (`A5`/`#30`), or out-of-repo rotating blind sets (`#15`, `#25`).

---

## 8. Sources Verified (Full-Text Reading Rule)

All sources below were downloaded and verified in full text during this session (no new abstract-only claims added):

| Source | Status | Exact part used above |
|---|---|---|
| **Keeney & Raiffa (1975/1976)**, *Decision Analysis with Multiple Conflicting Objectives* (IIASA WP-75-053) | Parts read (Ch. 3 pp. 218, 241–244; Ch. 6 pp. 588–589, 645–648, 666–670) | Thm 3.3 (additive iff MPI); §6.10 Thms 6.9–6.10 & §6.11 Thms 6.13–6.18 (recursive hierarchical tree decomposition). |
| **Diewert (2004)**, *ILO/IMF Consumer Price Index Manual* | Parts read (Ch. 9 §9.45 p. 190; Ch. 15 §15.88–15.89 p. 312; Ch. 17 §17.61–17.67 pp. 356–358) | Consistency in aggregation (§9.45), circularity uniqueness (§15.89), two-stage aggregation breakdown when mixing formulas (§17.67). |
| **Gneiting & Raftery (2007)**, *Strictly Proper Scoring Rules* (*JASA*) | Full text read (§1–3 pp. 1–6, §6 p. 13) | Thm 1 (convex Savage representation), §2.3 p. 4 (skill scores generally improper), §6 p. 13 (weighted integral of Brier scores stays proper). |
| **Dwork et al. (2015)**, *Generalization in Adaptive Data Analysis* (NIPS, arXiv:1506.02629) | Parts read (pp. 1–8) | Thms 3–4 (basic & advanced DP composition) & Lemma 5 (post-processing, p. 7). |
| **Skalse et al. (2022)**, *Defining and Characterizing Reward Hacking* (arXiv:2209.13085) | Full text read (pp. 1–8, 17) | Def. 1 & non-transitivity of unhackability (p. 5), Thm 1 (p. 6). |
| **Zhuang & Hadfield-Menell (2020)**, *Consequences of Misaligned AI* (arXiv:2102.03896) | Full text read (pp. 1–9) | Thm 1 (p. 5), Prop. 2 (p. 8). |
| **Holmström & Milgrom (1991)**, *Multitask Principal-Agent Analyses* (*JLEO*) | Parts read (pp. 1–14 / journal pp. 24–36) | §2.2 & §3.2 (pp. 31–35): cross-task effort substitution couples incentive weights across parts. |
| **Blum & Hardt (2015)**, *The Ladder* (arXiv:1502.04585) | Parts read (pp. 1–6) | Thm 3.1 & Thm 3.3 (p. 2). |
| **Fluri et al. (2025)**, *The Perils of Optimizing Learned Reward Functions* (arXiv:2406.15753) | Parts read (pp. 1–6) | Thms 3.3–3.4 & 4.2 (p. 2). |
| **Wierzbicki (1980)**, *A Mathematical Basis for Satisficing Decision Making* (IIASA WP-80-090) | Parts read (pp. 1–22) | Eqs. 17–21 (pp. 16–22): strict Pareto optimality requires $\rho > 0$ (strongly order-preserving). |
| **Ferrante, Ferro & Fuhr (2021)**, *Towards Meaningful Statements in IR Evaluation* (arXiv:2101.02668) | Parts read (§1–3, pp. 1–16) | Scale transformations and meaningfulness of geometric vs arithmetic means. |
