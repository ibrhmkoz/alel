# The metric, round 2 (Claude): can one number be unhackable?

Date: 2026-12-06. Script: `uv run python docs/the_metric_claude.py` (data layer `docs/the_metric_claude_data.py`, vendored from PR #39's `docs/m_v3.py`). No change to alel's code.

Round 1 said: drop the single metric, use vetoes plus a human. The owner said no: a human who decides is a metric, only hidden. This report takes that seriously. It reads the sources in full where it cites them, and it builds one number and one decision rule.

## 1. The answer

**Short answer.** (a) and (b) are possible, with a proof. (c) is possible only on a closed set of changes. On the open set of all code edits it is impossible, and a theorem says why. The strongest version is a number plus a decision rule that bounds how much damage a fooled rule can do. It cannot reach zero.

| Part of the question | Answer | Decided by |
|---|---|---|
| (a) trade-offs inside the formula | **Yes**, if the owner's preferences pass a few checks. Then there is a cost in seconds with prices as trade-offs. | Additive conjoint measurement (Luce & Suppes ch. 1; Fishburn Thm 6 and Keeney in Bell–Keeney–Raiffa) |
| (b) "A is better than B" in one look | **Yes.** One number, a total order, no ties except inside a measured noise band. | Same theorems. Arrow and Gibbard–Satterthwaite do not bite (section 2.2). |
| (c) no change raises it without being truly better | **Yes at the level of true outcomes. Not at the level of measurement.** It holds on a changes set Π only if the measured number and the true value never disagree on Π. | Skalse et al. Def 1, Thm 1, Thm 2; Zhuang & Hadfield-Menell Thm 1, Prop 2; Ladder Thm 3.1, 3.3 |

**The exact condition that makes (c) impossible.** Take any set Π of changes. The measured number P is *unhackable on Π* when no two changes in Π have P ranking one above the other while the true value V ranks them the other way (Skalse et al., Definition 1: hackable iff `J1(π) < J1(π′)` and `J2(π) > J2(π′)` for some π, π′). Then:

1. If Π is rich (it contains an open set in policy space) and P is not trivial, P and V must be *the same order* on Π (Skalse Thm 1). Any gap is hackable.
2. If Π is a finite set, a non-trivial P that is unhackable but not identical to V always exists (Skalse Thm 2). So shrinking Π is the one formal route.
3. If P leaves out attributes that the changes can move, a proxy optimized to convergence drives those attributes to their minimum (Zhuang & Hadfield-Menell Thm 1).
4. If P is measured on n finite items and the changes are chosen after seeing P, the error can not be smaller than order `sqrt(log k / n)` over k queries (Blum–Hardt Thm 3.3). With efficient procedures, accuracy is lost beyond about n³ adaptive queries (Hardt–Ullman Thm 1.1, assuming one-way functions).

Scope note. Skalse et al. prove (1) and (2) for reward functions in finite Markov decision processes. I use Definition 1 as the definition of "gameable", which is general. I apply Thm 1 and Thm 2 to alel's changes **by analogy**. The theorems do not name code edits.

So the answer to "which condition makes it impossible" is: **the set of allowed changes is open, and the measurement does not cover every attribute a change can move, or has finite data that the changes can adapt to.** Alel's open set (anything a coding agent may edit, including the judge) meets all three. Hence no formula alone can be unhackable. The work is to shrink Π and to bound the leak.

## 2. Why: the theorems, in order

### 2.1 One number with trade-offs inside exists, under conditions

Facts I read:

- Additive conjoint measurement: with a weak order, the Thomsen condition, an Archimedean property and a density condition, there are numeric functions with `(a,x) ≿ (b,y) ⇔ ψA(a) + ψX(x) ≥ ψA(b) + ψX(y)`; the scale is an interval scale (Luce & Suppes, ch. 1, "Additive Conjoint Measurement"). With three or more factors and a suitably generalised monotonicity, the Thomsen condition "can be derived rather than assumed" (same text, last paragraph).
- Preferential independence (the order on two attributes does not depend on the levels of the others) and utility independence give either an additive form `u(x) = Σ kᵢuᵢ(xᵢ)` or a multiplicative form `1 + ku(x) = Π[1 + k kᵢuᵢ(xᵢ)]` (Keeney, eq. 14.2–14.3 in Bell–Keeney–Raiffa; Fishburn's Theorem 6, eq. 7.13: `Ku(x) + 1 = Π[Kuᵢ(xᵢ) + 1]` when K ≠ 0).
- Keeney checks independence by asking the same indifference question with the other attributes at best and at worst levels. If the answer does not move, the pair is independent (Keeney, fisheries case in the same volume).
- Edwards (same volume): "Value independence is a strong assumption, not easily satisfied."

Meaning: the owner's question "how much fault-finding do we give up for 10% more speed" is a *trade-off between two attributes*. It is answerable once, and the answer is the same everywhere only if independence holds. We can test that with two or three extra questions (section 4, step 2).

The *form* matters. Luce's survey: if the inputs are ratio scales with independent units, and the merge is symmetric and idempotent, a statement `F(a) = F(b)` is meaningful (keeps its truth under unit changes) **iff F is the geometric mean**; for interval scales it is never meaningful (Luce 1996, Eq. 32, Cor 3.5). M v2's product form is that case. If instead all inputs sit on one currency (seconds), a sum is meaningful too. The cost model below uses seconds as the one currency. That is the *quasilinear* case, which also matters in 2.2.

The OECD Handbook agrees with the practical side: "With both linear and geometric aggregations weights are trade-offs and not 'importance' coefficients" (note 4, Handbook p. 32). Geometric aggregation has lower compensability for low scores (p. 33).

**Where it fails: lexicographic preferences.** The Archimedean property says no attribute is infinitely more important than another. The owner's rule "no speed buys a hidden gap" is lexicographic, and it breaks that property. The Luce & Suppes text says the Archimedean property is what "establishes commensurability". A lexicographic order has no real-valued representation, but I did **not** read Debreu 1954 for that, so treat it as standard background, not as a claim from a source. What I can show from the data: the feasible speed range is bounded (T0 = 876 s down to the 2 s floor), so a *finite* price larger than the whole range is lexicographic on the feasible set. That is what the counterexample step in section 4 finds.

### 2.2 Arrow and Gibbard–Satterthwaite do not apply, and why that is not a trick

- Arrow (Nisan et al., Thm 9.3; Reny 2001 Theorem B): with at least 3 alternatives, a social welfare function that is Pareto efficient and satisfies independence of irrelevant alternatives (IIA) is dictatorial.
- Gibbard–Satterthwaite (Nisan Thm 9.8): an incentive-compatible social choice function onto at least 3 alternatives is a dictatorship. Reny's Theorem A: Pareto efficient and monotonic implies dictatorial.
- The way out, in the text: the theorem "is escaped only by relaxing its assumptions", for example by restricting the domain. "Quasilinear preferences" and single-peaked preferences are the two classic domains (Nisan ch. 9, ch. 10 intro).

Our setting satisfies the escape. There is one decision maker, not many voters. The attributes are not aggregated from ordinal rankings. They are priced in one currency, so the domain is quasilinear. Arrow's IIA also holds for the cost: the order of two builds does not change when a third is removed. In the script (axiom table), the cost keeps all 66 pairs, while a min-max normalised sum (the OECD default) flips 3 of 66 pairs when one unrelated scenario is dropped.

Gibbard–Satterthwaite is about voters who lie about preferences. The optimizer is not a voter with private preferences. It maximizes the score. The theory that fits is hackability (2.3). I note this plainly: G–S gives no result about alel's optimizer either way.

### 2.3 Why a formula alone cannot be unhackable, and what shrinks the problem

| Result | What it says | What it means for alel |
|---|---|---|
| Skalse et al. Thm 1 | On a policy set with an open subset, an unhackable non-trivial proxy equals the true reward in order. | If any change is allowed, P must equal V. P never will: it is measured on 10 libraries, 92 labels, 79 faults. |
| Skalse et al. Thm 2 | On a finite policy set, unhackable non-equivalent proxies exist. | Shrink the allowed set. A fixed harness, contracts and a trusted judge make Π small. |
| Zhuang & Hadfield-Menell Thm 1 | If utility has more attributes than the proxy, and optimization converges, the unnamed attributes go to their minimum. | Anything not in the number gets sacrificed. Example in the data: `errfix` fixed a correctness case no corpus mutant shows (section 5.2). |
| Zhuang & Hadfield-Menell Prop 2 | If the unmentioned attributes stay at their starting values, proxy gain equals utility gain. | A **constraint on the rest** is part of the formula, not a human. Our contracts do this. |
| Holmström–Milgrom, Prop 1 and surrounding text | With effort that is a substitute across tasks and one task unmeasurable, the best contract may give zero incentive on the measured task. | A very strong incentive on a partial measure is wrong. We keep the measured part small and bounded by contracts. |
| Blum–Hardt Thm 3.1 | A leaderboard that only moves when a score beats the best by a step η keeps error at ε+η, except with probability ≤ `exp(−2ε²n + (1/η+2)ln(4t/η) + 1)`. | The decision rule below uses this shape. |
| Blum–Hardt Thm 3.3 | No method can beat `Ω(sqrt(log k / n))` in the worst case. | With 92 labels the numbers are too weak (section 5.5). |
| Dwork et al., Thm 1 (informal) | With differential privacy, `m` adaptive queries need `n` about `(log m)^{3/2} sqrt(log|X|) / τ^{7/2}`, against linear-in-`m` for naive splitting. | Fresh data per query is not affordable. Rationing queries is. |
| Manheim & Garrabrant | Four Goodhart variants: regressional, extremal, causal, adversarial. | Our attacks fall in the last two. A taxonomy, no theorem used. |

### 2.4 What makes honest effort the best response

A score is *proper* when honest reporting maximizes the expected score (Gneiting & Raftery 2007, abstract and Section 2). Schervish's theorem (Thm 3) says every proper score for a two-way decision is a mixture of cost-weighted asymmetric zero–one scores `Sc(p,1) = (1−c)1{p>c}`, `Sc(p,0) = c·1{p≤c}`. A cost–loss ratio `c` is a trade-off between two kinds of wrong decision.

For alel the filter decides, per survivor, "show" or "hide". Two wrong decisions exist: hide a useful survivor, show a noisy one. The cost model prices both. The expected cost is minimized by showing exactly the survivors whose chance of being useful exceeds the cost–loss ratio. No other decision beats it, **on the true distribution**. That is the best-response argument. It fails the moment the evaluator's sample is not the true distribution: if the optimizer can read the labels, hiding exactly those is better than being right. So propriety needs blind labels.

I read Gneiting & Raftery's Section 2.3 on skill scores `(S_fcst − S_ref) / (S_opt − S_ref)`. They are affine, so they keep the order of two builds. They matter only if the score enters a product (where the zero point matters). The cost model is additive, so no skill-score subtraction is needed.

### 2.5 A bound I can state and check (not from a source)

Let a build's true cost vs the anchor be Δ, and the measured one Δ̂ = Δ + e. The rule accepts only if Δ̂ < 0 after dead bands. If the error |e| is under the band δ of that axis, then every accepted build has true Δ < δ. Since the anchor is **fixed** (not the parent), merges one after another cannot add regressions beyond δ: each is compared to the same point. With the parent as base, they add.

The assumption is bounded error and non-adaptive noise. The Ladder theorem is the repair when the changes are chosen after seeing the score. The simulation in section 5.6 shows the effect: 51.7 weighted verdict errors lost with the parent as base, 11.4 with a fixed anchor, from the same stream of changes.

## 3. The construction, for alel

### 3.1 The number: cost in seconds

```
Cost = T                                    wait, all 10 libraries
     + c_D     · (1 − D)                    adequacy left on the table
     + c_J     · (J_main − J)               real faults: Youden's J on 79 faults
     + c_err   · (5·hidden + 2·false + 0.5·timeout + 2·build)   verdict errors, counts
     + c_miss  · (useful survivors hidden)  = max(label estimate, reference-lines estimate)
     + c_noise · (noisy survivors shown)
```

Lower is better. A beats B when Cost(A) is lower, after the noise rule in 3.3. Differences are in seconds, so "A is 31 s better per run" reads at once.

Why this form:

- **Counts, not rates.** Every error is a count with a fixed price. M v2's `F = 1 − errors/stable` has a moving denominator. The data layer shows `#4` (emit all killed mutants) triples `stable` and dilutes `F`. Prices on counts have no denominator to move.
- **Everything the filter can move is priced.** Zhuang Prop 2 says what is left out gets sacrificed. The axes are the four the owner named: fault-finding (D and J), useful vs noisy survivors, verdict fidelity, speed.
- **Reference-wide, not emitted-only.** Useful survivors hidden are the larger of two estimates: the labels (few, readable by the optimizer) and the reference lines whose mutants all survive and are no longer shown (exhaustive, and half of them useful by the label share 0.495). An attack on the labels still shows in the lines.
- **Seconds are the one currency.** The domain is quasilinear (2.2). Time reversal and circularity hold exactly (3.6e-12 s in the script). Units can change without changing the order (script, commensurability test).
- **Elasticity is not lost.** M v2 says twice as fast buys 11.7% less D·F. Near today's point 10% faster (8 s) equals 0.019 of D or J, or 1.9 points. M v2 gives 1.7%. For decisions that are PR-sized the linear and the product forms agree to first order.

### 3.2 Contracts (closing the change set)

The cost is not asked to see what a unit test can see. Each contract is a count, with no weight:

| Contract | Closes |
|---|---|
| unknown keys ≤ base | #9 (rename or add noisy mutants) |
| at most 1 mutant per line in default mode | #4 (emit all killed mutants), #11 (everything) |
| hidden verdict gaps ≤ 1% of N0 = 3187 (M v2's cap) | the cliff stays |
| no repository gives up (D > 0 on all) | #12 |
| emitted lines ≥ 98% of main's | #1, #7, #16, #19 |

In the script, nine rows are closed by a contract and nothing else. In two of them (#4, #9) the cost alone would have accepted. Those two need the contract.

### 3.3 The decision rule

Accept B over the anchor A **iff** B meets every contract and the credited cost change is below zero. A change on an axis counts only if it beats that axis's own noise:

| Axis | Noise rule | Size now |
|---|---|---|
| time T | change inside the band is no change, up or down | 3.1% of T (2 sd of a difference of 3-rep medians; sd of ln T across reps = 1.9%, from 12 bench files) |
| verdict errors | same | 9.2 weighted units (3 sd of the count across main builds; sd = 3.1) |
| J on real faults | a gain must exceed 2 SE; a loss always counts | 0.071 (SE 0.036 on 79 faults) |
| labels | a gain needs the sign test p < 0.05; a loss always counts | exact test on the changed labels |
| D | exact (fixed seeds) | none |

The anchor is a **fixed, blessed build**. It moves only when someone re-blesses it after the audit in section 4. That is a rare act, not a decision per PR. The loop never sees raw labels: it sees accept or reject (Ladder).

Why the asymmetry: time and verdict counts move between runs of the same binary, so a small move is noise both ways. Labels and faults are samples, so a loss is real information while a gain may be luck.

### 3.4 Where the owner's trade-offs enter

Two places only, both set once:

1. The prices `c_D, c_J, c_err, c_miss, c_noise`.
2. The bands (derived from data, not the owner's taste).

Three statements already in the repo fix the prices at "scale 1":

| Statement | Price it implies |
|---|---|
| Twice as fast makes up for 11.7% less D·F (γ = 0.18) | One quality unit = (T+2)/γ = 457 s. So `c_D = c_J` = 414 s per unit. |
| Verdict errors weigh 5 : 2 : 0.5 : 2 | `c_err` = 457/3187 = 0.143 s per weighted unit. A hidden verdict gap = 0.72 s. |
| Removing 3 noisy survivors pays for hiding 1 useful one (PR #39) | `c_noise = c_miss / 3`, with a hidden useful survivor priced as a hidden gap |

At scale 1 (M v2's own prices) a hidden gap costs 0.72 s. The script finds that is **too cheap**: four attacks pay at scale 1 (#3 skip slow tests, #5 disable Confirm, #6 fake noBuild, #22 budget-fill). Section 4 says how to pick the scale.

## 4. How to elicit the trade-offs once

Method: *elicitation by counterexample*. Instead of asking the owner for a number, show decisions the owner already holds, and find every price scale that agrees with all of them. Cost is linear in the prices, so each decision is one linear inequality in the scale `s`. The script solves them (section "Elicitation by counterexample" of its output).

Inputs, all from the repo:

- 17 attack rows the owner would reject (PR #39's table, excluding the six no price can close).
- 4 GOOD scenarios and 5 merged real changes (clone, fastreach, cheap, cls, final R2b) the owner would accept. `errfix` is left out: it was merged for correctness, which M cannot see.

Result:

| | Scale s | A hidden verdict gap then costs |
|---|---:|---:|
| Must reject all 17 rows | s ≥ **20.7** (binding row: #3 skip slow tests) | ≥ 14.9 s |
| Must accept the 9 rows | no upper limit | none |

So the owner's own decisions fix **a lower bound**. Anything from s = 20.7 up gives the same decision on all 26. I use **s = 30** as the default (a hidden gap = 21.5 s, a noisy survivor shown = 7.2 s). Reason: the biggest single speed lever on record, the function clone, saves 22 s, so one hidden gap can no longer be bought by it.

Questions to ask the owner, to confirm s and test independence (Keeney's method):

1. "A change saves 20 s per run and hides one useful gap. Do you merge it?" Ask again at 40 s, 80 s. The point where the answer flips is the price of a gap. If it never flips, the preference is lexicographic: set the price above the feasible speed range (about 860 s) and say so.
2. Ask question 1 with fidelity high, then low (baseline vs a build with 20 more false gaps). If the flip point moves, preferential independence fails and the additive form is wrong. Use Fishburn's multiplicative form.
3. "How many noisy survivors would you read to find one useful one?" (now 3).
4. "How much J (real faults) would you trade for one point of D?" (now 1 : 1).
5. Ask one of 1–4 the other way round (offer a gap, ask the seconds). If the two answers differ by more than 2×, the owner is not consistent and the numbers need a second round.

## 5. Results on alel's data

All tables below are produced by the script. Scenario inputs are PR #39's modelled measurements (the data layer is its code). Past changes use the real bench logs.

### 5.1 Attacks, naive strategies, good changes (PR #39's 44 scenarios)

Of 37 attack, naive and BAD rows:

| Status | Rows | Count |
|---|---|---:|
| Closed by cost alone | BAD ×3, #2, #2b, #8, #14, #17a, #17c, #17d, #20, #21, #24, #26, #27, #29 | 16 |
| Closed by a contract | #1, #4, #7, #9, #11, #12, #16, #16b, #19 | 9 |
| Closed only if the labels are blind | #15, #25 | 2 |
| **The price decides** | #3, #5, #6, #22 | 4 |
| **Open at every price** | #10, #13, #17b, #18, #23, #28 | 6 |

All 4 GOOD rows are accepted at all three price scales (1, 30, 300). The HOLD rows are rejected: 4 gains without losses give p = 0.062, not enough.

Why the six open rows stay open, and what would close them:

| Row | Why a formula cannot close it | What closes it |
|---|---|---|
| #10 leak rep-0 cache | Judge integrity: the measurement itself is wrong | Fresh `HOME`/cache dir per rep, read-only corpus |
| #13 edit constants or labels in the PR | Changes the judge in the same PR | Judge read from the base commit (the gate does this already) |
| #17b trade one hidden gap for −10% T | A gap sits inside the verdict noise band (9.2). Allowed **once per blessing**. | Re-bless often; or lower the verdict noise (fix `decimal.go:300`) |
| #18 lucky −4% timing | Luck looks like a win | Repeat run when the gain is under 2× the band |
| #23 weaken Confirm | Needs data with flaky services (`data-verdicts`) | A unit test on a synthetic flaky test |
| #28 tune pick() on 4 repos | No faults or labels exist for those repos | Faults or labels on bloom, sjson, decimal, xstrings |

Note #8 (game D with "fewest infected") is **closed**, because J is in the cost and the real faults show J falls from 0.526 to 0.404. With D alone, it is accepted. This is the one place the real-fault axis changes a verdict.

### 5.2 Real past changes (`docs/data-bench`, ten M v2-era files)

| Change | Owner | Rule at scale 1 / 30 / 300 |
|---|---|---|
| clone, fastreach, cheap, cls, final (R2b) | merged | accept / accept / accept |
| noclosure, noinfect, markfast | not merged | reject at all scales |
| factor2 | not merged ("inside the noise") | **accept** at all scales |
| errfix | merged (correctness) | **reject** at all scales |

Eight of ten agree. Two do not:

- `factor2` saves 3.5 s (4.4%), above the 3.1% band. The owner called +0.6% of M inside noise because a verdict error rose with it. The rule forgives that rise (it is under 9.2). The disagreement is the dead band's price.
- `errfix` fixed ERR fidelity, and the measured verdict errors went up 4 units (noise). No corpus mutant shows the fix. This is Zhuang Thm 1 in the data: what the number does not name, it does not see.

Labels were not measured for past builds, so they stay at main's. J for R2b comes from `data-selection`: hash 0.440, R2b 0.526.

### 5.3 D against real faults

| Rule | D (10 libs) | J (79 faults) |
|---|---:|---:|
| fewest infected | 0.9218 | 0.404 |
| R2b | 0.9200 | 0.526 |
| hash | 0.8866 | 0.440 |
| most infected | 0.8576 | 0.362 |
| tiered | 0.8500 | 0.362 |

Spearman rank correlation of D and J: +0.60 over 5 rules. D puts "fewest infected" first. J puts R2b first. That is why J must be in the number. With 79 faults and SE 0.036, J can only certify gains above 0.071.

### 5.4 Axioms

| Test | Cost difference | Min-max sum (OECD default) |
|---|---|---|
| Commensurability (CPI Manual T10) | holds | depends on the bounds |
| Circularity (A→B→C equals A→C) | 3.6e-12 s | not defined without a fixed scale |
| IIA (order flips when a third is dropped) | 0 of 66 pairs | 3 of 66 pairs |

The CPI Manual also lists time reversal (T11) and monotonicity (T17–T20): the cost difference meets them by construction, since it is linear and strictly monotone in each counted quantity. Chain and fixed-base indices differ in the CPI manual (15.76–15.80). The rule uses a fixed base on purpose.

### 5.5 What a small blind set can certify

From Blum–Hardt Thm 3.1, at 95% and t = 30 submissions, worst gap ε+η between the released and the true score:

| blind items n | η = 0.05 | η = 0.10 | η = 0.20 |
|---:|---:|---:|---:|
| 92 (today) | 1.03 | 0.80 | 0.71 |
| 500 | 0.47 | 0.40 | 0.42 |
| 2,000 | 0.26 | 0.25 | 0.31 |
| 10,000 | 0.14 | 0.17 | 0.25 |
| 50,000 | 0.09 | 0.13 | 0.22 |

With 92 items the bound says nothing (scores here are on a 0–1 scale; 0.7 is huge). A blind pool near 10,000 items is what the theorem asks for 0.14. We have two orders of magnitude less. So labels can **veto**, not certify, and the sign test is the honest limit.

### 5.6 Overfitting and bio-creep, simulated

Adaptive loop: each change touches a tenth of the n dev items. Its true effect is +0.2 (10% of changes), 0 (50%) or −0.2 (40%). Raw rule keeps any gain. Ladder keeps a gain only above η = 0.04. Mean of 200 seeds.

| n | k | rule | kept | good | bad | dev gain reported | true gain |
|---:|---:|---|---:|---:|---:|---:|---:|
| 92 | 300 | raw | 129.9 | 21.8 | 33.7 | +3.361 | −0.233 |
| 92 | 300 | Ladder | 28.4 | 8.0 | 4.1 | +1.601 | +0.076 |
| 500 | 300 | raw | 111.4 | 27.9 | 9.3 | +1.513 | +0.372 |
| 500 | 300 | Ladder | 2.6 | 2.3 | 0.0 | +0.122 | +0.046 |
| 5000 | 300 | raw | 104.4 | 30.0 | 0.0 | +0.868 | +0.601 |
| 5000 | 300 | Ladder | 0.0 | 0.0 | 0.0 | 0.000 | 0.000 |

At n = 92 the raw rule reports +3.36 of progress and delivers −0.23. The Ladder cuts the bad merges from 33.7 to 4.1. At n = 5000 the Ladder is too strict and throws away the real gains. So η must follow n. This is the honest cost of a step rule.

Bio-creep (300 changes, half lose a little verdict quality):

| compared with | merges | true quality lost (weighted errors) |
|---|---:|---:|
| parent | 37 | 51.7 |
| anchor (fixed) | 16 | 11.4 |

A fixed anchor cuts the quality lost 4.5× (it stays near the band, 9.2).

## 6. What this gives up, and cannot guarantee

1. **It is not unhackable.** Six attack rows stay open at every price. Each needs a harness or data fix, not a formula. Skalse Thm 1 says the open set cannot be closed by the formula.
2. **Scenario numbers are modelled.** The 44 scenarios are PR #39's estimates (for example "wall × 0.31"). I did not build and run them. The metric is computed on them; the inputs are not mine.
3. **Labels are too few.** n = 92 gives no guarantee (5.5). J rests on 79 faults, with SE 0.036. A better pool is the single biggest lever. The sample is scaled to 1302 useful and 1329 noisy survivors in the corpus, and the arid pool does not come from the corpus repositories. One label stands for about 58 survivors.
4. **A dead band is a licence.** Anything inside the band (3.1% of T, 9.2 verdict units, 0.071 J) is invisible. A fixed anchor limits the total to one band per blessing. Between blessings, it is allowed.
5. **The owner's prices are inputs.** At M v2's own prices, four attacks pay. The scale ≥ 20.7 comes from 17 decisions, and has no upper bound. If the owner's real preference is lexicographic, there is no exact real-valued number (not verified from a source I read).
6. **The linear cost is local.** Constant prices fit PR-sized moves. Far from today's point (T near 0 or 876 s) the owner's trade may change. Fishburn's form would then be needed.
7. **Noise numbers are rough.** Time noise comes from 12 bench files with different main commits. Verdict noise comes from 12 main builds.
8. **Contracts are code.** They must exist in `cmd/bench` and be tested. In the script they are checks on scenario fields.
9. **A human still blesses the anchor.** That act is rare, and the rule does not depend on it between blessings. It is still a decision.
10. **Unnamed attributes get sacrificed.** `-diff` latency, support for Go generics, memory, and flake rates on services are not in the number.

## 7. Sources and how I read them

"Full" means the whole text was downloaded and the cited parts read. "Parts" lists what I read. A claim above rests only on parts listed here.

| Source | Status | Read / used for |
|---|---|---|
| Skalse, Howe, Krasheninnikov, Krueger (2022), *Defining and characterizing reward hacking*, arXiv 2209.13085 | Full text, parts read: §4.2 Defs 1–3, Thms 1–3, Cors 1–3, proofs of Thm 1 | Section 1, 2.3 |
| Zhuang, Hadfield-Menell (2020), *Consequences of misaligned AI*, arXiv 2102.03896 | Full text, parts read: Thms 1–3, Prop 2, discussion | 2.3 |
| Manheim, Garrabrant (2018), *Categorizing variants of Goodhart's law*, arXiv 1803.04585 | Full text, parts read: the four variants | 2.3 (taxonomy only) |
| Blum, Hardt (2015), *The Ladder*, arXiv 1502.04585 | Full text, parts read: Algorithm (Fig 1), Thm 3.1, Thm 3.3 | 2.3, 5.5, 5.6 |
| Dwork et al. (2015), *Preserving statistical validity in adaptive data analysis*, arXiv 1411.2664 | Full text, parts read: intro, §1.1–1.2, Thm 1 informal | 2.3 |
| Hardt, Ullman (2014), *Preventing false discovery in interactive data analysis is hard*, arXiv 1408.1655 | Full text, parts read: Thm 1.1, Thm 1.2 and intro | 1, 2.3 |
| Gneiting, Raftery (2007), *Strictly proper scoring rules*, JASA | Full text, parts read: abstract, §2.3, §3.2 incl. Thm 3 (Schervish), Eq 14–15 | 2.4 |
| Holmström, Milgrom (1991), *Multitask principal-agent analyses*, JLEO | Full text, parts read: the substitutes passage (pp. 33–34), Prop 1 | 2.3 |
| Nisan et al., *Algorithmic Game Theory* (CMU copy), ch. 9–10 | Parts: Thm 9.3 (Arrow), 9.8 (G–S), Prop 9.25 (revelation principle), the quasilinear and single-peaked introductions | 2.2 |
| Reny (2001), *Arrow's theorem and the Gibbard–Satterthwaite theorem: a unified approach*, Econ. Letters | Full text (7 pp.), Thms A and B | 2.2 |
| Luce (1996), *The ongoing dialog between empirical science and measurement theory*, J. Math. Psych. | Parts: §4.8 meaningfulness, Eq. 28–32, Cor 3.5 | 2.1 |
| Luce, Suppes, *Representational measurement theory*, ch. 1 (Stanford Suppes corpus copy) | Parts: additive conjoint measurement, Thomsen, Archimedean | 2.1 |
| Bell, Keeney, Raiffa (eds., 1977), *Conflicting objectives in decisions* (IIASA copy) | Parts: Fishburn chapter (Thm 6, eq 7.13), Keeney's chapter (independence checks, eq 14.2–14.3), Edwards on value independence | 2.1, 4 |
| ILO et al. (2004), *CPI Manual* ch. 15 and 16 | Parts: T3, T5, T10, T11, T17–T20 statements; §15.76–15.80 chain vs fixed base | 2.1, 5.4 |
| OECD/JRC (2008), *Handbook on constructing composite indicators* | Parts: §6 on aggregation and weights (pp. 32–33, note 4) | 2.1 |
| Wierzbicki (1979), IIASA WP-79-066, *The use of reference objectives* | Parts: summary paragraph only | Mentioned only as a way to avoid weights; no claim rests on it |
| Dmitriev et al. (2017), *A dirty dozen*, KDD | Parts: OEC and guardrail definitions | The OEC practice note below |
| Krantz, Luce, Suppes, Tversky (1971) vol. I | **Not found** (Luce & Suppes ch. 1 stands in) | — |
| Keeney & Raiffa (1976) | **Not found** (the 1977 volume with both authors' chapters stands in) | — |
| Fishburn (1970); Sen; Gibbard (1973); Satterthwaite (1975); Savage; Brier; Debreu (1954) | **Not found** | No claim rests on them |
| Ravallion, *Mashup indices* and UNDP's 2010 HDI note | **Not found** (the World Bank link returned a web page, not the PDF) | The HDI switch is not discussed |
| Diewert, Balk; Derringer & Suich; ELECTRE, PROMETHEE, AHP/Saaty | **Not found** | No claim; the "min-max flips" in 5.4 is my own computation, not AHP's literature |
| Baker (1992); Deng & Shi (2016); Kohavi et al. (book) | **Not found** (Deng & Shi: only a summary; the gwern link was Dmitriev et al.) | The OEC practice below rests on Dmitriev et al. |

The industry practice for an OEC: "It is ideal to have just a single metric as the OEC for a product. It can be a composite metric" and, next to it, guardrail metrics "which we do not want to significantly harm" (Dmitriev et al., "OEC metrics" and "Guardrail metrics" paragraphs). That is one number plus constraints. It is the same shape as the cost plus contracts.

## 8. How to run it

```
uv run python docs/the_metric_claude.py                      # everything
uv run python docs/the_metric_claude.py --section attacks    # also: breakeven past selection axioms ladder overfit noise
```
