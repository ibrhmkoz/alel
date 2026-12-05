# Metric choice: the two reports compared, and one design

Inputs: [`metric-choice-claude.md`](metric-choice-claude.md) and [`metric-choice-agy.md`](metric-choice-agy.md). They were written independently. Date: 2026-12-05.

Sources I did not check myself: agy's page-level claims (Gneiting–Raftery §2.3 on skill scores, Roelofs et al. on n ≥ 10,000, Feng et al. 2022, Skalse's open-set corollaries). Claude's report says which of its own sources were read in full and which only as summaries. Where a point below rests on one report alone, it says so.

## 1. Where the two agree

| Point | Both say | Strength |
|---|---|---|
| Drop the composite `M` as the thing a loop climbs | A composite is a price list. An optimizer finds the arbitrage. Guardrails add boundaries and new slack. | M (theory from RL and economics; PR #39 as case) |
| Patches create holes | Later holes sit in rules added by earlier fixes. | M (one PR, one red team) |
| No weights | Replace trade-offs with "not worse on any axis". A real trade goes to a human. | M |
| Baseline is a fixed or best-known commit, never the parent | Otherwise small losses add up (bio-creep). | M |
| Same-runner paired timing | Removes the hardware problem (`H5`) with no `T_plain`. | S (arithmetic) |
| Small blind sets cannot be a target | At n ≈ 23–150, Thresholdout does not work. Blind data can only veto large harm. Limit what the agent sees (one bit) and burn the set when a budget is spent. | S (theory), M (practice) |
| Fresh data beats a reused set | New Go faults and new libraries, kept outside the repo. | M |
| Google's mutation testing is the model | No composite. Hard invariants plus developer feedback (15% → 89% productive). | M |
| Contain the judge | Trusted judge from base, isolated runs. `#10`, `#13`, `#23` need this in any design. | S (METR, null-model results) |
| The unbuilt parts are shared | Both designs need the trusted harness, the flake test and a blind referee. Neither removes that work. | — |

## 2. Where they differ, and who is right

| # | Question | Claude | agy | Verdict |
|---|---|---|---|---|
| 1 | What may auto-merge? | Anything that passes a veto of "not worse" checks, including selection changes, if blind faults found do not drop. | Only PRs that emit the **exact same mutant keys** as base, with zero verdict regressions and a measured speedup. Any key change goes to a human. | **agy.** Key parity needs no blind data, so it can ship now. My version needs a referee that does not exist and has n ≈ 79. In my own run, 9 of 34 attack rows passed the veto, and 8 of those were rows `M v3` also cannot prove. Parity routes `#8`, `#14`, `#15`, `#28` to a human instead of relying on a referee. |
| 2 | Audit of what auto-merged | Periodic blind audit on fresh data every ~20 merges. | None for Track 1. Names unseen Go features and `-diff` latency as risks (agy §3.3, items 2–3) but only answers with unit tests. | **Claude.** Parity cannot see a speedup that special-cases the 10 corpus libraries, or a change that breaks generics. The only test is data the loop never saw. Cheap to add: it is agy's blind fault set, run on a schedule. |
| 3 | Must an auto-merge PR show a win? | No. Only "not worse". | Yes: at least 1.5% faster, or strictly fewer errors. | **agy.** In Track 1 the only axes are speed and fidelity, so requiring a win does not invite farming. It stops no-op churn. |
| 4 | Timing statistics | Paired A/B vs best-known commit, one noise band. | Anytime-valid sequential test, plus an anchor commit. | **Open.** The anchor idea is the same as my best-known commit. Whether an e-process is needed depends on A/A variance. Start with the existing 3-then-5 reps and the anchor. Add the e-process if 25 A/A runs show tail risk. |
| 5 | How many holes were fix-induced | 8 of 9 in rounds 2–3. | 5 of 15 overall. | **No real conflict.** agy counts only direct links (R2-1, R2-2, R2-6, R3-1, R3-3). Claude also counts R2-3, R2-4, R3-2. Say "5 to 8 of the 9, depending on how direct a link you demand". Either way, most. |
| 6 | Bounded pressure | A merge window as a damage cap, citing quantilizers. | Taylor §3.3: repeated quantilization costs (1/q)ⁿ. Does not fit a PR loop. | **agy.** Claude's window is an audit cadence, not a quantilizer guarantee. Keep the window, drop the claim. |
| 7 | Skalse | Finite policy sets admit safe proxies, so shrink the action set. | Open policy sets admit none, so code edits are unprotected. | **Both fit the same theorem.** Shrinking what the agent may touch (the harness) is the only formal route. |
| 8 | Constants in `M v3` | 26 counted from the file header. | "~20". | **Claude's count** is from the file. Not important. |
| 9 | Fresh positives | Leave-one-test-out: remove a corpus test, the mutants only it killed become known gaps. No source. | Mine 150–200 recent Go bug-fix commits. | **Both.** The second is the real referee. The first is an unproven cheap extra. Test it (section 5). |
| 10 | Reviewer fatigue | Not named. | Named: if the human stops reading diffs, Goodhart returns at the human layer. | **agy.** Add to the design: the reviewer sees a vector and 10–20 sampled diffs, never a single number. |
| 11 | Label quality | Human spot check. | Check 50 LLM-agreed labels by trying to write killing tests. | **agy's version** is more concrete. |

## 3. Recommended design: two tracks and a drift audit

Principle: one tool per job. A number is never both the target and the safety net.

### Track 1: fast, automatic

A PR may auto-merge only if all hold, per repo, against the best-known commit re-measured in the same run:

1. Trusted harness (see step 1 below).
2. Mutant keys equal base on all 10 repos (default mode, and `-all` on a sample).
3. Verdict counts do not worsen: hidden gaps (with `noBuild` counted as hidden), false gaps, timeouts, builds, unknown. Counts, not rates. Zero tolerance.
4. No repo is slower than the noise band, and also not slower than the anchor commit. The `-diff` latency benchmark is one of the axes.
5. A measured win: faster beyond noise, or strictly fewer verdict errors.

This covers cloning, atomic reach, ordinal classes, `ERR` fidelity (agy's reading of the history; confirm with the replay in section 5, row 1).

### Track 2: slow, human

Any PR that changes keys, or trades one axis for another, cannot auto-merge. CI prepares the case and a human decides.

- Pre-screen on blind data: reject at once if real faults found or useful survivors drop. The loop sees one bit.
- CI prints 10–20 sampled mutants that HEAD dropped or changed, with source.
- The human reads raw numbers as a vector: faults found (paired), shown negatives, verdict errors, time.
- Never a composite.
- On merge the human re-blesses the baseline.

### Drift audit: the part Track 1 lacks

- Every ~20 Track-1 merges, or monthly, run main against the last audited commit on **fresh** libraries and faults the loop never saw.
- Check verdict fidelity, time, `-diff` latency, and faults found. Paired, counts, sign test.
- If an axis got worse, bisect the window and revert.
- Blind sets have a failure budget. When spent, the set becomes dev data and a fresh one replaces it.

### What `M` becomes

A printed number on the PR comment and in the audit. Not a gate, once Track 1 ships. Until then the `M v2` gate stays.

### Why this is not another patch pile

- No weights, no λ, no curves, no stages. About four constants: the time noise band, the anchor ratio, the minimum win, the audit window.
- Every rule is a count or a set with zero tolerance.
- A new hole means a missing axis. The fix is one more check, not a re-tune.
- Bad outcomes have bounded damage: at most one audit window of drift on an unmeasured axis.

### Where it is worse

- Selection, filter and operator PRs always need a human. At n < 500 labels no autonomous gate for them is statistically valid.
- Track 2 can rot into rubber stamps if the reviewer reads one number.
- Both tracks need the harness first. Nothing here shortens that work.

## 4. Steps: backlog changes and PR #39

Order matters. Do 1–3 before any autonomous loop.

| Step | Action | Backlog item | Why |
|---|---|---|---|
| 1 | **Add** trusted harness checks: `-json` equals human output; `Confirm` flake contract test on a synthetic flaky test; one mutant per line in default mode and `default ⊆ -all` on a sample. | new: `bench-contracts` | closes `#5`, `#23` at unit-test cost |
| 2 | **Change** `bench-gate-required`: add what is still open (required checks, the PR cannot skip the bench). Mark done what PR #40 and the recent bench commits did (judge from base, cold caches, per-run directories). | `bench-gate-required` | closes `#10`, `#13` |
| 3 | **Add** Track 1 in `cmd/bench`: key parity, per-repo count non-regression, paired time against an anchor, a win requirement, a `-diff` latency benchmark. Print `M v2` but do not gate on it. | new: `bench-track1` | the autonomous lane |
| 4 | **Add** 25 A/A paired runs on the CI runner, per repo. | new: `bench-aa-variance` | sets the noise band and decides e-process or not |
| 5 | **Add**, inside `bench-track1`: convert PR #39's attack table into regression scenarios for Track 1: each row has an expected pass or fail. Reuse `docs/m_v3.py` data. | `bench-track1` | keeps the 34 attack rows as a test |
| 6 | **Change** item 12: keep a small dev set in the repo. Put the blind pool and fresh Go faults (150–200 recent commits, 20+ repos) outside it. Stratify. Check 50 LLM-agreed labels by hand. Split into three small PRs: label check, fault mining, blind store and one-bit runner. | `12-adjudicated-label-pool` | blind data is the only real referee |
| 7 | **Add** Track 2 tooling: blind pre-screen, 10–20 sampled diffs in the PR comment. | new: `bench-track2` | the human lane |
| 8 | **Add** the drift audit job and the burn rule. | new: `bench-drift-audit` | what Track 1 lacks |
| 9 | **Drop** item 11 and `m-v3-review`. Do not delete the files: ids are never reused. Set `status: done` with "superseded by `bench-track1` and `bench-track2`; no M v3". | `11-m-v3-oec`, `m-v3-review` | no composite to calibrate |
| 10 | **Change** `ROADMAP.md` "The metric" when Track 1 ships: M is shown, the gate is the checks above. Keep the M v2 text as history. | — | |

PR #39: I did not close or merge it. My recommendation to the owner:

- **Do not merge it as the metric.** Its own record shows Stage 0 (no autonomous merges), 8 attack rows unproven, and 26 constants.
- **Keep what is reusable.** `docs/m_v3.py`'s scenarios become step 5. `docs/research/m-v3-design.md` is a good record of the 12-step guide applied.
- Then close it. The owner decides.

## 5. What is still unknown, and what to measure

Merged from both reports. Run in this order. Each has a decision rule.

| # | Unknown | Measure | Decision |
|---|---|---|---|
| 1 | How much of the real work fits Track 1 | Tag the last 30 merged PRs: key-parity or key-change. Replay them through Track 1. Log human minutes for Track 2. | If key-change PRs are more than ~1 in 3, or review takes over 15 min, rethink step 6 (a bigger label pool) |
| 2 | Real timing variance | 25 A/A paired runs on `ubuntu-latest`, per repo (step 4) | Set band per repo. Add e-process only if tails are heavy |
| 3 | Does `-diff` latency track full-repo speed | 10 recent PRs, both measures | If they diverge, `-diff` stays a first-class axis |
| 4 | How fast an agent loop overfits a blind pool | Sandbox: an agent probes a mock gate, one bit vs a number, 30–50 iterations on two disjoint splits | Set the failure budget and the rotation |
| 5 | Are LLM-agreed labels right | 50 labels checked by trying to write killing tests | If false-equivalence > ~5%, require execution checks before a mutant enters the blind pool |
| 6 | Real-fault coupling on fresh Go code | Mine 150–200 faults (step 6). Compute J and its variance | Whether 150–200 faults can support Track 2 pre-screens |
| 7 | Does leave-one-test-out predict real-fault recall | Compare with J on the 6 fault repos | If correlation ≥ 0.7, use it as cheap fresh data in the audit |
| 8 | Is anything of the blind data reaching the agent | Search PR diffs and agent logs for fault paths and label keys | Any hit: move data off the repo before anything else |
| 9 | Is "most holes are fix-induced" general | Count the same on 3–5 other red-teamed PRs | Low priority. A high rate supports stopping patch rounds |
