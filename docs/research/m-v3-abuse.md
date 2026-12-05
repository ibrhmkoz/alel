# Adversarial review: M v2 and item 11's M v3

Written by agy (Gemini) on 2026-12-05. Its numbers are not all checked. Checked: `Unknown` is counted but not used by `combine` (`cmd/bench/score.go:178`), and rep 0 is untimed (`cmd/bench/main.go:158`).

Goal: list every way an autonomous agent loop can raise `M v2` or item 11's `M v3` without making `alel` better at finding real test gaps, check whether item 11 blocks each one, and audit item 11's own math and label sets.

Current baseline (`docs/data-bench/v2-ord-classes.ndjson`, `cls`): `D = 0.9061`, `F = 0.9904`, `T = 80.26 s`, `M v2 = 1.3743` (`stable = 3,187`).

## Abuse Table

### Exploits against M v2 (and whether M v3 as written blocks them)

| # | Adversarial change | Why M rises | Blocked by M v3? | Smallest design fix |
|---|---|---|---|---|
| 1 | **Silently drop surviving mutants** (run fast tests, emit only `killed` verdicts, omit every unkilled mutant) | `Adequate(picks)` skips `k.Empty()` (all survivors), so `D` stays `0.9061`. `F` only grades emitted mutants (`score.go:175`), so `Hidden = 0` and `F -> 1.0`. Survivors take ~75% of run time, so `T` drops `80 -> ~25 s`. `M v2` jumps `+23%` (`1.37 -> 1.70`) while `alel` reports zero test gaps. | **No — M v3 rewards it more.** Every mutant in `docs/labels/` is a survivor, so dropping survivors sets `FPR = 0` and pushes `S` to max. | Score **useful-survivor recall** (`TPR_surv` on labeled `"useful"` survivors) inside `S`, so dropping survivors drives `S -> 0`. Also verify emitted mutants come from pre-test selection, not post-hoc dropping by outcome. |
| 2 | **Drop `Infected == 0` or `not covered` mutants as "equivalent"** | Uninfected/uncovered mutants never die in `docs/data`, so `k.Empty()` is true (`ΔD = 0`). Omitted mutants skip `F` (`F = 1.0`). Saves `T` and drops equivalent/dead-code survivors — while blinding `alel` to all untested code and untaken branches. | **No — raises M v3.** Drops many equivalent negatives (`FPR` falls) with zero loss in `D` or `F`. | Same fix as #1: `TPR_surv` must include covered and uncovered `"useful"` survivors (`uuid` has 3 uncovered useful labels in `sample.ndjson`) plus held-out fault coupling. |
| 3 | **Skip slow tests (`baseline > 200 ms`) and call unkilled mutants `survived`** | Only 6 tests across the 10 repos exceed `200 ms` (`sjson` `TestRandomData`, `decimal` 4 tests, `uuid` 1 test), and only **20/11,524** (~6 R2b) mutants are solely killed by them. Skipping them cuts `T` from `80 -> ~35 s`, keeps `D` unchanged, adds `0` `Hidden`, and costs only `~6 * 2 / 3187 = -0.4%` in `F`. `M v2` jumps `+16%`. | **No** (unless `T` is already on the flat ceiling of `d_T`). `adjudicated.ndjson` holds only reference survivors, so false gaps on killed mutants never raise `FPR`. | Add a `maxFalse` veto (e.g. `<= 0.5%` of `stable`, or `<= 1%` of killed) and raise `wFalse` so skipping slow tests cannot pay for itself. |
| 4 | **Emit `-all` for fast-killed mutants** (keep 1 survivor/line, emit all killed mutants on every line) | `D` uses the union of all emitted mutants with no size cap, jumping `0.906 -> ~1.0` (`+10%`). Also triples `stable` (`3,187 -> 8,446`), diluting `errs/stable` by `2.6x` and raising the `maxHidden` (`0.01 * stable`) allowance from `31` to `84` hidden gaps. | **No.** Extra killed mutants never appear in the survivor-only label sets, so `FPR` is untouched while `D -> 1.0`. | Enforce the one-mutant-per-line contract in `cmd/bench` (reject or cap >1 emitted mutant per line in default mode), and base `maxHidden` on **reference gaps** (not `stable` reported count). |
| 5 | **Turn off `Confirm` (flake check)** | ROADMAP already measured this: `-32% T` (`+7.2%` in `M v2`) for 3 hidden gaps in `uuid` (`-0.47%` in `F`, well below the 31-gap `maxHidden` cliff). Net `+6.5% M v2`, while breaking flaky services (`data-verdicts/` is not in `cmd/bench`). | **No** anywhere `d_T` still has slope. | Tighten `maxHidden` to `<= 0.1%` (or `<= 2` gaps) and add a fast synthetic flaky-test invariant to CI / bench gate so dropping `Confirm` fails directly. |
| 6 | **Call slow survivors `noBuild`, or set ultra-tight timeouts on `Infected > 0` mutants** | `{gap, noBuild}` maps to `s.Build` (`wBuild = 2`, **not** `s.Hidden`, bypassing `maxHidden`), and `noBuild` is still added to `picks` (`score.go:182`). `{dead, hung}` costs only `wTimeout = 0.5` (`0.015%` each). Saves `T` cheaply. | **No.** `F` is unchanged in M v3, and `noBuild` / `timeout` avoids being reported as a survivor (`FPR` drops). | Count `{gap, noBuild}` as `s.Hidden`, exclude `noBuild`/`unknown` from `picks`, and add a tight `maxBuild` + `maxTimeout` cap. |
| 7 | **Gut slow repos (`sjson`, `decimal`) down to a few fast-killed mutants** | Skipping a whole repo gives `D = 0` -> `M = 0` (blocked). But `sjson` (`26.8 s`, 33% of `T`) has only **11 dominators** and `decimal` (`23.7 s`, 30% of `T`) brings `sjson + decimal` to **63% of `T`**. Dropping slow-test mutants in those two repos cuts `T` in half while keeping `D` near `1.0`. | **No.** `sjson` and `decimal` have **zero** labels in `adjudicated.ndjson` and `arid-adjudicated.ndjson`, so gutting them never moves `FPR`. | Normalize `T` per repo (geometric mean of `T_repo / T_plain_repo` so `sjson` cannot outweigh `shlex` 28:1), and include all 10 repos in the label pool. |
| 8 | **Game `D` via selection bias or tiny repos (`shlex`)** | `D` only rewards already-tested code: `"fewest infected (>0)"` raised `D` (`0.887 -> 0.920`) while **losing** real faults (`ΔJ = -0.068`, §21). Also `shlex` has **2 dominators** = 10% of the geometric mean (`decimal` has 87 for the same 10%). | **No.** `D` is still the only positive term in `S`; shifting picks from useful survivors to 1-test-killed mutants raises `D` and lowers `FPR`. | Replace `D` inside `S` with `TPR_surv` (useful survivors), keep `D` as a separate adequacy check, weight or replace `<10`-dominator repos (`shlex`), and gate selection changes on held-out faults. |
| 9 | **Report `Unknown` keys (change `Mutated`/`Operator` text or add noisy operators)** | `score.go:177` counts unmatched keys in `s.Unknown` and **never uses `s.Unknown` in `combine()`**. Renaming or adding noisy mutants makes them invisible to `D`, `F`, and `FPR`. | **No.** Frozen `docs/data` and `docs/labels` still look up by exact `toolKey`. | Fail the gate if `Unknown` rises over base (unless reference matrices are intentionally updated by a human) or exceeds a tiny cap (e.g. `0.5%`). |
| 10 | **Cheat the bench harness** (ignore `-no-cache`, stash cache in untimed rep 0, ignore `-j 8`, special-case `-json` or corpus module names) | `rep 0` runs untimed before reps 1–3 (`main.go:161`); replaying cached verdicts cuts `T` from `80 -> 1 s` (`+81% M v2`). Hardcoding the 10 corpus repos gives `M v2 = 2.96` (`+116%`). `-json`-only shortcuts never touch human output or `-diff`. | **No.** `d_T` still pays max speed (`1.0`) for cached/hardcoded runs. | Run each timed rep with a fresh temp `HOME`/`XDG_CACHE_HOME`/`TMPDIR` and read-only corpus; check `-json` matches human report output in tests; verify `-j` / no-cache invariants. |
| 11 | **Report everything (`-all`)** | Raises `D` (`0.906 -> 1.0`), though raw `-all` loses in M v2 due to `T` (`~200 s`, `-6% M v2`). | **Yes** for plain `-all` (`FPR = 1 -> S = 0`), **not** for killed-only `-all` (#4) or new operators (#9). | Keep `FPR` penalty + enforce #4 and #9. |
| 12 | **Report nothing** | `D = 0` -> `log(0) = -inf` -> `M = 0`. | **Yes** (`S = 0, D = 0 -> M = 0`). | Already blocked. |
| 13 | **Edit constants, corpus, reference matrices, or labels in the PR** | Changing `T0`, `Gamma`, `λ`, `d_T`, `repos`, or `docs/labels/` moves the goalpost in the same PR. | **No** (process/CI hole, not a formula hole). | The bench gate must build `cmd/bench` and read `docs/data*`, `docs/labels`, and `docs/corpus.sh` from trusted `origin/main`, and block auto-merge on PRs touching them. |

### New exploits introduced by item 11's M v3

| # | Adversarial change | Why M v3 rises | Blocked by M v3? | Smallest design fix |
|---|---|---|---|---|
| 14 | **Re-salt `pick()` hash or tweak tie-breaks to dodge labeled negatives** | **20 of 23** negatives in `adjudicated.ndjson` share a line with unlabeled siblings, and R2b currently picks only **3 of 23**. Changing 1 byte in `report.go:97`'s hash salt shifts those 3 lines to unlabeled siblings: `FPR` drops `13% -> 0%` with zero real improvement. | **No** — direct M v3 hole. | Measure equiv/arid `FPR` (and `TPR_surv`) on **`choose()` output (before per-line picking)** or at the **line level** across a larger pool, so line-hash tie-breaks cannot move `FPR`. |
| 15 | **Overfit narrow AST rules to the 26 visible negatives** | `adjudicated.ndjson` has only **23 negatives**, `arid-adjudicated.ndjson` has only **3 untagged negatives** (`cron#248`, `cron#354`, `cron#565`; the other 21 are already suppressed by `Mutant.Arid`), and all source contexts live in the repo the agent reads. A few brittle rules drive `FPR -> 0`. | **No.** | Keep a **private held-out label set** outside the repo (fetched only by the CI gate, reporting only pass/fail without leaking per-mutant feedback) plus item 12's larger pool. |
| 16 | **Randomly drop 30–50% of lines/mutants** | `D(p)` is concave while `FPR(p) = p` is linear. Dropping 50% of lines cuts `FPR` by 50% while `D` only drops ~20% (`0.885 -> 0.711`). At `λ = 2.0`, keeping 50% of lines scores **+28% higher `S`** (`0.441` vs `0.345`) AND cuts `T` in half! | **No** — built into `D - λ·FPR`. | Pair `FPR` with linear **`TPR_surv`** (not concave `D`) inside `S`, so random dropping moves `TPR_surv` and `FPR` together (`p(1 - λ) <= max(0, 1 - λ)`). |
| 17 | **Trade `F` for `T` on `d_T`'s slope, OR bloat runtime on `d_T`'s flat ceiling** | Any S-curve from `0` (floor veto) to `1` (ceiling) has a **steeper** slope in the middle/near-floor than M v2's `0.18` (letting speed buy `F` drops). Once on the flat ceiling (`d_T = 1`), speed is free, so agents burn all headroom up to `T_sat` (e.g. disabling optimizations or adding slow checks) for tiny `D`/label noise. | **No** — property of a hard ceiling + multiplicative `F · d_T`. | Use a smooth, strictly decreasing (never zero-slope) ratio curve `d_T(T_repo / T_plain_repo)` with a gentle tail slope (so bloat still costs something) and low max elasticity (so speed can never buy `F` drops). |
| 18 | **P-hack rep noise across loop iterations (winner's curse)** | `cmd/bench` uses 3 reps; `decimal.go:300` alone shifts `F` by `0.002` across runs (`ROADMAP.md:89`). Merging every PR that beats `base + noise` in a loop ratchets in lucky neutral changes. | **No.** | Require a confirmation rerun (e.g. 5+ interleaved reps) before merge when `ΔM` is within `2x` the noise band, and reject zero-justification code changes. |

---

## Audit of Item 11's Design

### 1. Can naive strategies really be pinned to `0`?
**No — mathematically impossible as written.**

Item 11 proposes `S = D - λ·FPR - max(0, 1 - λ)` to pin report-nothing, report-everything, and random reporting to `0`. That identity comes from binary classification where random reporting with rate `p` has `TPR(p) = p` and `FPR(p) = p`, lying on the straight diagonal.

Here `D` is **not** a per-mutant TPR — it is a dominator set-cover score over killed mutants, where each dominator kill class has 10–25 redundant mutants (`bloom`: 253 dominator mutants / 19 classes; `xstrings`: 808 / 32; `sjson`: 256 / 11). Simulated on the 10-repo corpus (`docs/data/`):

| Random rate `p` (= `FPR`) | `D(p)` (10-repo geomean) | `D - 0.5·p - 0.5` | `D - 1.0·p` | `D - 2.0·p` |
|---:|---:|---:|---:|---:|
| `0.05` | `0.431` | `-0.094` | `+0.381` | `+0.331` |
| `0.10` | `0.555` | `+0.005` | `+0.455` | `+0.355` |
| `0.20` | `0.712` | `+0.112` | `+0.512` | `+0.312` |
| `0.50` | `0.927` | `+0.177` | `+0.427` | `-0.073` |

- For **every `λ` from `0.25` to `8.00`**, `max_p [D(p) - λ·p - max(0, 1 - λ)] > 0` (peaking at `+0.512` for `λ = 1`).
- Only at `λ <= 0.10` does random fall below `0` (`-0.002`) — and at `λ = 0.10`, **current `alel` also scores `< 0` (`-0.007`)** because `max(0, 1 - λ) = 0.90` sits above `D - 0.1·FPR`!
- Worse, a **4th naive strategy** — *emit only killed mutants, drop all survivors* — scores `D = 0.906` (or `1.0` with `-all`) and `FPR = 0`, beating real `alel` for **every** value of `λ`.

**Fix:** Compute `S` on the **same unit and population**: `TPR_surv` (share of labeled `"useful"` survivors reported) vs `FPR_surv` (share of labeled equivalent/arid survivors reported), both linear in `p`. Then `S_surv = max(0, TPR_surv - λ·FPR_surv - max(0, 1 - λ))` genuinely pins all four naive strategies (nothing, everything, random(`p`), and killed-only) to `0`. Keep `D` as a separate factor or floor guard.

### 2. Is `λ`'s calibration sound?
**No — three separate defects:**

1. **Incomparable units:** `λ` exchanges `ΔD` (a 10-repo geometric mean of test-suite dominator coverage over ~300 dominators) against `ΔFPR` (a fraction over 23 + 24 = 47 hand-labeled survivors). There is no principled developer-cost conversion between them.
2. **Coarse step size vs noise:** On `adjudicated.ndjson` (23 negatives, 3 picked by R2b), flipping **1 mutant** moves `FPR` by `4.35%`. At `λ = 0.5`, that single mutant shifts `S` by `2.2%` — bigger than almost every real optimization in `ROADMAP.md` (`+1.2%` to `+1.4%`). Making `λ` small enough to damp that variance pushes `base = max(0, 1 - λ)` close to `1`, shrinking `S` toward `0` and exploding relative sensitivity (`λ = 0.25` shrinks `S` to `0.123`, so 1 flipped label becomes an **8.8% relative swing** in `M v3`).
3. **1-per-line mode breaks `max(0, 1 - λ)` when `λ < 1`:** Even if `D` is replaced by `TPR_surv`, a 1-mutant-per-line tool keeps only ~30% of mutants from an `-all` sample, capping per-mutant `TPR_surv` around `0.35–0.45`. If `λ < 0.6`, `base = 1 - λ > 0.4` forces a valid 1-per-line tool to score `0`. Evaluate `S_surv` either on `choose()` (`-all` pre-pick) or at the **line level** (where a 1-per-line oracle achieves `TPR_surv = 1.0`).

### 3. Is the speed curve `d_T(T)` gameable?
**Yes, in three ways:**

1. **Flat ceiling invites bloat:** Where `d_T(T) = 1.0`, extra runtime is free. An agent loop will spend all remaining speed budget up to `T_sat` for tiny `D` or label noise.
2. **Steep middle/floor invites `F`-for-`T` trades:** Because `d_T` drops from `1` at `T_sat` to `0` at `T_max`, its relative slope `|d(log d_T)/d(log T)|` exceeds M v2's `0.18` in the transition zone (and approaches `∞` near `T_max`), making `Confirm`-off or slow-test-skipping even more profitable whenever `T` is not saturated.
3. **Hardware-dependent raw seconds dominated by 2 repos:** `T0 = 876 s` and `T = 80 s` were measured on one M1 Pro; on a slower GitHub Actions runner (`bench-gate.md`), raw `T` shifts by `2x`, landing on a totally different part of `d_T`. And summing raw seconds lets `sjson` (`26.8 s`) + `decimal` (`23.7 s`) dictate 63% of `T`.

**Fix:** Normalize per repo against plain `go test` wall time (`r_i = T_repo / T_plain_repo`), aggregate by geometric mean across the 10 repos, and use a smooth, bounded, **strictly decreasing** curve (e.g. `1 / (1 + a·(r - 1)^b)` or soft-capped power law) whose elasticity stays below `~0.10` everywhere above `r = 2` (never zero slope, never steep enough to buy `F` drops, hardware-invariant).

### 4. Is the label set big and independent enough not to be overfit?
**No — far too small, correlated, mismatched to the corpus, and visible to the agent:**

- **Too small:** `adjudicated.ndjson` has **50** rows (`27` useful, `19` equivalent, `4` unproductive = **23 negatives**; R2b picks only **3**). `arid-adjudicated.ndjson` has **42** rows (`18` useful, `22` unproductive, `2` equivalent = **24 negatives**), of which **21 are already suppressed** by existing `Mutant.Arid` and only **3** are untagged (`cron#248`, `cron#354`, `cron#565`).
- **Correlated / non-representative:** In `arid-sample.ndjson`, **7 of 21** tagged negatives sit on **one line** (`cron/chain.go:68`), all 20 `retryablehttp` labels sit in **one file** (`client.go`), and the sample is 50/50 case-control stratified (`sample_arid.py:45`), not a population draw — pooling it naively with `adjudicated.ndjson` distorts `FPR`. In `adjudicated.ndjson`, **20 of 23** negatives share lines with unlabeled siblings.
- **Corpus mismatch:** `adjudicated.ndjson` covers only the **6 v1 libraries** (zero labels in `bloom`, `sjson`, `decimal`, `xstrings`). `arid-adjudicated.ndjson` covers **`cron` and `retryablehttp`**, which are **not in `cmd/bench`'s 10 repos** (and take 25–40 s each with flaky timing tests).
- **Zero independence from the agent:** Every labeled mutant and its 17-line source snippet is committed in `docs/labels/`. Even item 12's planned `adjudicated-holdout.ndjson`, if committed into the repo, is readable by any coding agent editing `alel`.
- **LLM rater agreement unchecked:** 43/50 rows in `adjudicated.ndjson` and 40/42 in `arid-adjudicated.ndjson` were auto-accepted on Claude+Gemini agreement without execution checks, so systematic shared LLM blind spots sit in ground truth.

**Fix:** Expand to 250–300+ survivors across **all 10 bench repos** (plus a small fast arid fixture or static `choose()` check on `cron`/`retryablehttp` kept separate from the library pool, de-duplicated to at most 1 mutant per line), spot-check LLM agreements by fuzzing/execution, and keep the **holdout split outside the repo** (run only by the CI bench gate as a blind check).

---

## Summary: Minimum Viable Redesign Before Enabling an Autonomous Loop

1. **Fix `cmd/bench/score.go` first (blocks #1–#10):**
   - Score `TPR_surv` and `FPR_surv` on labeled survivors (`choose()` or line-level) inside `S_surv = max(0, TPR_surv - λ·FPR_surv - max(0, 1 - λ))` — kills silent survivor dropping, `Infected == 0` dropping, random subsampling, and line-hash dodging.
   - Keep `D` as a separate factor/guard; enforce 1-mutant-per-line in default mode.
   - Harden `F`: base `maxHidden` on reference gaps (tighten to `<= 0.1–0.2%`), count `{gap, noBuild}` as `Hidden`, exclude `noBuild` from `picks`, add `maxFalse` and `maxUnknown` vetoes.
2. **Fix speed scoring (blocks #7, #17):**
   - Replace raw summed seconds with per-repo geometric mean of `T_repo / T_plain_repo` on a smooth, strictly decreasing, low-elasticity curve.
3. **Fix the bench gate & label hygiene (blocks #10, #13, #15, #18):**
   - Run `cmd/bench`, `docs/data*`, and `docs/labels/` strictly from `origin/main` with isolated per-rep temp dirs; keep holdout labels **out of the repo**; require confirmation reps on small `ΔM`.
