# The metric: one answer, one proposal, one framework

Date: 2026-12-06. Inputs: [`the-metric-claude.md`](the-metric-claude.md) and [`the-metric-agy.md`](the-metric-agy.md), written independently. Script: `uv run python docs/the_metric.py` (it reads `docs/the_metric_agy.py` for the formula and `docs/the_metric_claude.py` for noise and the older cost form). No change to alel's code.

Rule used here: a claim rests on a source part I read, or on a computation on our data. Claims of agy's that I did not check are listed in section 8 and carry no weight.

## 1. The answer to THE QUESTION

| Criterion | Possible? | What decides it |
|---|---|---|
| (a) trade-offs inside the formula | **Yes**, if the owner's preferences have a few independence properties. Checkable with two or three questions. | Keeney & Raiffa Thm 3.2, 3.3, 3.6; Luce & Suppes on additive conjoint measurement |
| (b) "A better than B" in one look | **Yes.** One number, a total order, transitive. A noise band makes a small gap a tie, and that is honest. | Same theorems. CPI Manual §15.88–15.89 (circularity). Arrow and Gibbard–Satterthwaite do not apply to one owner with cardinal trade-offs. |
| (c) cannot be gamed | **Yes on a closed set of changes. No on the open set of all code edits.** What is left on the closed set is bounded, not zero. | Skalse et al. Thm 1 and Thm 2. Zhuang & Hadfield-Menell Thm 1, Prop 2. Blum–Hardt Thm 3.1 and 3.3. |

**The exact condition that makes (c) impossible.** A proxy P is unhackable on a set Π of changes when no two changes in Π have P ranking one above the other while the true value V ranks them the other way (Skalse Def 1). Then:

- If Π contains an open set and P is not constant, P must equal V in order (Skalse Thm 1).
- If Π is finite, unhackable non-equal proxies exist (Skalse Thm 2).
- If a change can move an attribute that P leaves out, the optimizer pushes it to its minimum (Zhuang & Hadfield-Menell Thm 1).
- If P is measured on n items and changes are picked after seeing P, the error cannot be below order `sqrt(log k / n)` over k queries (Blum–Hardt Thm 3.3).

Scope: Skalse's theorems are about reward functions in finite Markov decision processes. I apply them to alel's changes by analogy. alel's open set (the optimizer may edit anything, including the judge) meets all four. So no formula is unhackable there. The route is to shrink Π with contracts and a trusted judge, put every attribute that matters in the number, and bound the leak from finite data.

**The owner's objection to round 1, answered.** The strongest version is one number plus a mechanical rule. The rule has guards (counts a unit test checks), noise bands (measured), and a fixed anchor. No human decides a PR. The owner acts twice: once to set prices (section 6), and rarely to re-bless the anchor (section 4.4).

## 2. The two reports: where they agree, where they differ, who is right

Both reports reach the same shape independently: a value function for (a) and (b), contracts and blind data for (c), and an honest list of what stays open.

### 2.1 Checks I made on agy's key claims

| Claim in agy's report | Check | Result |
|---|---|---|
| Skalse Thm 1 and Thm 2 as stated | Read the theorems and Def 1 | Holds |
| Zhuang & Hadfield-Menell Thm 1–2: omitted attributes pushed to their minimum, arbitrarily low true utility | Read Thm 1 with proof, Thm 2 statement | Holds |
| Gneiting & Raftery §2.3: "skill scores of the form (8) are generally improper, even if the underlying scoring rule S is proper" | Found the sentence (JASA p. 362) | **Holds. My round-2 report was wrong here.** I wrote that skill scores keep the order of two builds. That is true only when the reference score is a fixed number. When the reference is estimated from the same sample, Murphy (1973) hedging applies. |
| Gneiting & Raftery Thm 1 (Savage) | Read the statement and the text that follows Thm 2 | Holds |
| CPI Manual §15.88–15.89: circularity plus other tests forces a weighted geometric average (Funke–Hacker–Voeller 1979, Konüs–Byushgens 1926) | Read | Holds. The text says "under very weak regularity conditions" and "if it is assumed ... certain properties or tests in addition". It is about price-type ratio indices. |
| Keeney & Raiffa Thm 3.3: additive iff pairwise preferential independence, ≥ 3 essential attributes | Read in the IIASA manuscript WP-75-053 (p. 241–242 of the manuscript) | Holds. The text says it was first proven by Debreu (1960). |
| Blum–Hardt Thm 3.1 and 3.3 | Read | Holds. The intro states the `Ω((log k / n)^{1/2})` lower bound for any estimator. |
| Holmström & Milgrom: zero incentive can be optimal when a task is unmeasured and effort substitutes | Read pp. 33–34 | Holds |
| Dmitriev et al.: OEC and guardrail metrics | Read | Holds |
| Ravallion: 2010 HDI geometric switch cut the implied value of longevity by 25% / 40% / 45% | Could not get the PDF (the World Bank link returns a web page) | **Not checked.** Not needed for the answer. |
| Fluri 2025, Karwowski 2023, Feng 2022, Jacobs & Wallach 2021, Liu & Zhang 2020, Pereira 2024, Anderson & Zachary 2022, Larsen et al. 2023, Bade & Gonczarowski 2017, Daugherty 2012, Wierzbicki WP-80-090, Chen 2026 | Not read by me | **Not checked.** No conclusion below rests on them. |
| agy's script reproduces its tables | Ran `the_metric_agy.py --diagnostics` | Yes. Same numbers as the report. |

### 2.2 The differences

| # | Question | Claude (round 2) | agy | Verdict, with the evidence |
|---|---|---|---|---|
| 1 | Form of the number | Cost in seconds, prices in seconds | Log-additive ratio to an anchor | **agy.** On a runner 2× slower, the seconds form changes its verdict on 3 rows (script: hardware section). The ratio form changes none. The ratio form is also what the circularity result (CPI §15.89) points to. |
| 2 | `D`, the dominator score | Kept, and credited | Removed from the value | **agy.** D ranks "fewest infected" first and real-fault J ranks it fourth (Spearman +0.60 over 5 rules, `data-selection`). With D credited, attack #28 is accepted. Without it, it is not. Keep D as a diagnostic. |
| 3 | Useful vs noisy survivors | Count prices on a scaled population | Rate `TPR − α·FPR`, with α = (1−π)/(π·k) | **agy.** We derived the same α independently (0.340 for the libraries). The rate form needs no scale-up from the labels to the corpus, and a label flip stays small. In my form one label stands for about 58 survivors and moves the cost by hundreds of seconds. |
| 4 | Decision rule | Bands, gains need proof, fixed anchor | `V_LCB > 1` against an anchor that moves on each accepted win | **Claude, with agy's repair.** agy's own table shows one flaky cell turns two real merges into losses (`ord-classes` −2.28%, `#40` −0.39%). My simulation (section 4.4) shows a moving anchor with no band loses more quality. agy is right that the cause should be fixed at the source: rebuild `ref.stable` from 5–10 runs. |
| 5 | Prices | Found by counterexample: a lower bound | "Illustrative owner answers" | **Claude.** The decisions the owner already made give a computed lower bound, scale ≥ 0.95. agy's choice (scale 1) sits on that edge: its `#3` row is blocked by only −0.17%. |
| 6 | Contracts | 1 mutant per line, unknown keys, hidden cap, lines kept | Also `default ⊆ -all`, pre-pick `choose()` scoring, synthetic flake test | **agy's list is more complete.** Adopt it. |
| 7 | Open rows | #10, #13, #17b, #18, #23, #28 (and #15, #25 if labels are blind) | #10, #13, #15, #18, #23, #25, #30 | **No real conflict.** Same causes: judge integrity, readable labels, flake contract, 4 repos without faults. #28 and #30 are the same hole seen from both sides. |
| 8 | Limits on (c) | Four obstructions | C1–C4 | **Same list** in different words. |

## 3. Can the metric be built from small parts?

The question is open, and I treat it as open. Below: what the sources I read say, for and against, per criterion. Then a computation on our data.

### 3.1 What the literature says, by criterion

| Criterion | Evidence that parts compose | Evidence that they do not, or only under conditions | Source part read |
|---|---|---|---|
| (a) trade-offs | An additive value function over attributes exists iff pairs of attributes are preferentially independent of their complements (≥ 3 attributes). Independence is closed under union, intersection and difference (Gorman): if Y and Z overlap and each is independent of its complement, so are Y∪Z, Y∩Z, Y−Z, Z−Y. That cuts the checks to n−1. There is a result for hierarchies of attributes (Thm 6.18). | Needs the independence. With two attributes the condition is "corresponding tradeoffs" (Thm 3.2). A lexicographic preference fails the Archimedean property the additive representation needs. | K&R Thm 3.2, 3.3, 3.6, 3.7, 6.18 (IIASA WP-75-053); Luce & Suppes ch. 1 (Thomsen, Archimedean; "with three or more factors the Thomsen condition can be derived") |
| (a) scale | If every part is a ratio scale with an independent unit, the symmetric idempotent merges that stay meaningful are the geometric mean; for interval scales none is meaningful. | A plain sum of parts in independent units is not meaningful. | Luce 1996, Eq. 32 and Cor 3.5 |
| (b) one-look order | A weighted geometric ratio is circular: the chain A→B→C equals A→C. Under very weak conditions it is the only circular price-type index. | Arrow: with ≥ 3 alternatives, parts that only rank cannot be merged without a dictator. So the parts must carry cardinal information. | CPI Manual §15.77–15.89; Nisan Thm 9.3; Reny Thm B |
| (c) strict properness | A score is proper iff it is a mixture, with a non-negative measure, of cost-weighted elementary scores (Schervish). Two such mixtures added give a mixture with the added measure. So a non-negative sum of proper scores of this kind is proper (my derivation from Thm 3). | Skill-score ratios are "generally improper" when the reference is estimated. | Gneiting & Raftery Thm 3, §2.3 |
| (c) strategyproofness, sequential parts | Properties such as anonymity, non-bossiness, Pareto optimality hold for a sequential mechanism iff they hold for each local mechanism (common importance order). Strategyproof parts compose into a strategyproof whole under separable lexicographic preferences, or under a common order plus non-bossy parts. | With lexicographic preferences and different importance orders, strategyproof parts do **not** necessarily compose (Prop 1, with a counterexample). Setting: resource allocation, not metrics. | Sikdar et al. 2021, Thm 1, 2, Prop 1, 2 |
| (c) incentives across tasks | — | When effort in two tasks is a substitute and one task is not measured, the best incentive on the measured task can be zero. Incentives for one task depend on the incentives for the others. | Holmström & Milgrom pp. 33–34 |
| (c) unhackability | If R1 and R3 are both simplifications of R2 (R1 ⊴ R2 ⊵ R3), then R1 and R3 are unhackable w.r.t. each other. | The reverse chain (R1 ⊵ R2 ⊴ R3) need not be (a trivial R2 is a counterexample). Unhackability itself "is not transitive". On an open policy set a non-trivial proxy is unhackable only if it equals the truth in order. I found **no theorem** that gives unhackability of a sum or product from unhackability of its parts. One web search for it found none either. **Unknown.** | Skalse Def 1, 2, Thm 1, 2, footnotes 4 and 5 |
| (c) omitted attributes | Holding the unnamed attributes at their start values makes proxy gain equal utility gain (Prop 2). A guard that holds an attribute fixed is a part. | The parts must together name every attribute a change can move. If they do not, the optimizer pushes the rest to the minimum (Thm 1). | Zhuang & Hadfield-Menell Thm 1, Prop 2 |
| (c) noise and reuse | Differential privacy "enjoys strong post-processing and composition guarantees", a "calculus for building up complex algorithms" that generalize. Basic composition: ε adds (Thm 25). Adaptive composition of k mechanisms: `ε' = sqrt(2k ln(1/δ'))·ε + kε(eᵉ−1)` (Thm 26). | The guarantee is for DP mechanisms. A noisy guard, a band, or a plain sum of scores is not DP. For a plain released score, the Ladder bounds one number; no theorem I read composes several. | Dwork et al. intro, Thm 25, 26; Blum–Hardt Thm 3.1 |

### 3.2 A computation on our data

The script's `parts` section. Each part is used alone as if it were the whole metric, on the 42 attack, naive and BAD rows.

| Count | Rows |
|---|---:|
| Rows where at least one part rises alone | 18 |
| of these, speed alone | 15 |
| of these, survivors alone | 3 |
| J, gap coverage, fidelity alone | 0 each |
| Rows a part would accept but the weighted sum rejects (the other parts lose more) | 10 |
| Rows the whole accepts although no part rises | 0 |
| Rows the whole accepts (the open rows) | 8 |

Reading, from data only: in this set, composing the parts by a weighted sum closed 10 of the 18 rows that a single part would have accepted. It opened none. Every one of the 8 remaining rows is a case where one part rises (speed by a cache leak or a lucky run; survivors by readable labels) and nothing in the formula can see why. That is a measurement fault, not a seam fault. This is one scenario set (PR #39's, modelled), so it is evidence, not a theorem.

The guards add nothing on this set once D is out of the value: with the guards off the rule accepts the same 8 rows. The guards still matter as a statement of Π (Zhuang Prop 2), and for rows outside this set.

### 3.3 Answer to the composition question

**Partly yes. Two criteria compose with theorems. The third composes for some properties and is unknown for the rest.**

- **(a) trade-offs: composes, with conditions.** Build the whole from single-attribute value functions if the attributes are mutually preferentially independent (K&R Thm 3.3, 3.6). Independence checks compose (Thm 3.7). Nested groups need the hierarchical conditions (Thm 6.18). The parts must be ratio scales with a true zero for the geometric merge to be meaningful (Luce Eq 32).
- **(b) one-look order: composes, with conditions.** The merge must be a weighted geometric ratio to a fixed anchor. Then the order is transitive (CPI §15.77, 15.89) and unit free. Parts that only rank cannot be merged (Arrow).
- **(c) not gameable: no general composition theorem exists in what I read.** What composes: strict properness under non-negative sums (Schervish); validity under adaptive reuse when each release is differentially private (Dwork Thm 25, 26); omitted attributes, when a guard holds them fixed (Zhuang Prop 2); unhackability along a chain R1 ⊴ R2 ⊵ R3 (Skalse). What can fail on composition: strategyproofness of sequential parts when agents differ in priorities (Sikdar Prop 1); incentives when efforts are substitutes (Holmström–Milgrom); unhackability along the other chain direction (Skalse fn 5). What is unknown: unhackability of a sum or product of parts.

So the general method is sound for (a) and (b). For (c) it is a **checklist per property, not one theorem**. A composed metric can keep every criterion only when each condition in the table holds, and the sources show that the conditions are real: they fail in named cases.

## 4. The framework: parts, combinators, conditions, tests

### 4.1 Primitives

Each primitive has a contract. The script has one function per primitive.

**Value functions** (return ln of a ratio to the anchor; 0 means "same as the anchor"):

| Primitive (function) | Direction | Scale | Unit | Domain | Reads | Who can change the data |
|---|---|---|---|---|---|---|
| speed (`value_speed`) | up when faster | ratio | none (ratio to anchor) | T > 0 per repo | bench timings, paired on one runner | the build under test: needs isolated runs |
| fault finding J (`value_fault_j`) | up | ratio (0 = no skill) | none | J > 0 | real-fault runs (79 faults, 6 repos) | the repo today: needs a blind store |
| gap coverage (`value_fault_gap`) | up | ratio | none | (0, 1] | exhaustive reference matrices | frozen reference; must come from the base commit |
| useful vs noisy (`value_survivors`) | up | ratio (0 = nothing useful shown) | none | U > 0 | labels (92 today) | the repo today: needs blind labels |
| fidelity (`value_fidelity`) | up when fewer errors | log, constant price per error | ln V per error | counts ≥ 0 | verdict counts vs frozen reference | the build under test; flaky cells add noise |

**Guards** (pass or fail, no scale): `guard_contract` (1 mutant per line, unknown keys, `default ⊆ -all`), `guard_positive` (no axis or repo gives up). They read the build's output and are judged by code from the base commit.

**Measurement procedures** (`measure`): the only function that reads data. Contract: deterministic given the data; the optimizer cannot write what it reads.

### 4.2 Combinators

| Combinator (function) | Needs from its inputs | Guarantees (source or computation) |
|---|---|---|
| weighted log sum = weighted geometric mean (`comb_weighted_log_sum`) | ratio scales with true zero; mutual preferential independence | Unit change flips 0.0% of pair orders (computed, 4000 pairs); meaningful (Luce Eq 32); circular (CPI §15.89); any zero part gives V = 0 |
| sum, arithmetic | common unit, additive independence | Unit change flips 9.9% of pair orders (computed): not meaningful across independent units (Luce Cor 3.5) |
| lexicographic (`comb_lexicographic`) | a strict priority order | Unit change flips 0.0% (computed). No trade-offs, so no real-valued V on the general domain (Archimedean fails: standard fact, not read by me) |
| min / augmented Tchebycheff (`comb_tchebycheff`) | an aspiration point; parts on a common scale | Reaches Pareto points only (Wierzbicki WP-79-066 summary). Flips 13.4% of orders under unit change on raw units, so feed it anchor ratios. On agy's data it rejects R2b (−0.0057) and the −5 equivalent-mutant filter (−0.0078): it acts as a veto. |
| guard × value (`comb_guard_times_value`) | guards on data the optimizer cannot write | V = 0 outside the feasible set; holds attributes fixed (Zhuang Prop 2) |
| dead band (`comb_dead_band`) | a noise estimate per axis | A change below the band is no change. With a fixed anchor, accepted drift is bounded by one band (my argument, tested in 4.4) |
| gain needs proof (`comb_gain_needs_proof`) | a sampling test (sign test, SE) | An unproven gain is dropped; a loss always counts (pessimistic) |

### 4.3 Which properties compose

"Computed" means the script. "Unknown" means I found no theorem and have no computation.

| Property | Sum with non-negative weights | Weighted geometric mean | Lexicographic | Min / Tchebycheff | Guard × value | Evidence |
|---|---|---|---|---|---|---|
| Monotone (more never hurts) | yes | yes | yes | yes (weak for min) | as the value | computed; CPI T17–T20 define it |
| Meaningful under unit change | **no** | yes | yes | no on raw units | as the value | computed; Luce Eq 32, Cor 3.5 |
| Transitive, order does not cycle | yes | yes | yes | yes | as the value | order from a real-valued function; CPI §15.77 for the ratio form |
| Strict properness | yes (Schervish) | not shown | unknown | unknown | unknown | Gneiting & Raftery Thm 3; skill ratios improper (§2.3) |
| Unhackable on Π | **unknown** | **unknown** | unknown | unknown | holds the guarded attribute (Zhuang Prop 2) | no composition theorem found; Skalse chain R1 ⊴ R2 ⊵ R3 |
| Noise and resolution | errors add (triangle inequality, my argument) | relative errors add | decided by the first axis that differs | the worst axis | a noisy guard flips V between 0 and full | Ladder Thm 3.1 for one number; Dwork Thm 25, 26 for DP releases; flaky-cell data (below) |
| No omitted attribute | only if the parts together name all | same | same | same | **a guard can hold one fixed** | Zhuang Thm 1, Prop 2 |

Data on the noisy-guard row: one flaky cell (a single hidden gap in `decimal.go:300`) moved agy's V by −2.28% on the real `ord-classes` merge. That is one guard-sized noise event in the value, from our logs.

### 4.4 How to test a composed metric

Three layers, in this order. The script has all three.

1. **Each primitive alone** (`framework` section, unit tests). Identity (value 0 at the anchor), unit invariance (all times double: speed value unchanged), monotone (all times −10%: value up), the guard fires on 2 mutants per line, the band and proof rules. All pass.
2. **Each seam** (two parts that share data or share a unit). Double counting: rank correlation of credited terms over the 44 scenarios (J–gap +0.73, J–surv +0.70, fid–surv +0.50, speed with any other −0.06 to −0.18). Positive values here mix shared causes (one attack hurts several axes) with double counting, so the table cannot separate them. It flags J and gap, which both read the fault runs, as the pair to watch. Hardware: the whole rule on a 2× slower runner (0 changes for the ratio form). Parts-versus-whole (section 3.2).
3. **The whole**: the attack scenarios (section 5.3), the real past changes (`docs/data-bench`), the flaky-cell rows, and two simulations: adaptive overfitting of a small pool (Ladder), and bio-creep.

Bio-creep simulation (300 changes, half lose quality; "pure wins" have no loss and a true time gain above the band). From the script:

| verdict noise sd (units) | rule | anchor | quality lost | pure wins rejected |
|---:|---|---|---:|---:|
| 3.1 (today) | charge every unit | moving | 46.2 | 41% |
| 3.1 | one-cell band | fixed | 11.0 | 86% |
| 1.0 | charge every unit | moving | 9.6 | 29% |
| 0.3 | charge every unit | moving | 2.5 | 15% |
| 0.3 | one-cell band | moving | 29.0 | 32% |
| 0.3 | one-cell band | fixed | 11.8 | 39% |

Reading: at today's noise (3.1) no rule is good. Charging every unit loses 46 units of quality with a moving anchor. A band with a fixed anchor loses 11 but rejects 86% of true wins. At noise 0.3, exact charging with a moving anchor loses 2.5 units and rejects 15%. So **fixing flakiness comes first**: `ref.stable` from 5–10 runs. The band rule is the stop-gap until then.

## 5. The proposed metric for alel, as a composition

### 5.1 The parts

```
measure(build, anchor)                       # the only data reader
  ├─ value_fault_j        weight 0.55 × 0.70   ratio scale, J gain needs 2 SE
  ├─ value_fault_gap      weight 0.55 × 0.30   exact
  ├─ value_survivors      weight 0.37          gain needs sign test p < 0.05
  ├─ value_fidelity       weight 1 (price scale s)   inside one flaky cell = no change
  └─ value_speed          weight 0.08          inside 3.1% of T = no change
comb_weighted_log_sum(...)                   # ln V
comb_guard_times_value(guard_contract ∧ guard_positive, ln V)
decide: ACCEPT iff credited ln V > 0 against the fixed anchor
```

Formulas of the parts are agy's (`the_metric_agy.py`): `J_fault^0.70 · C_gap^0.30`; `U_d = TPR_d − α_d·FPR_d` with α_d = (1−π_d)/(π_d·3); `Q_fid = exp(−(16·(H+B)/N_gap + 14·F/N_kill + 7·T/N_kill))`; speed from `sqrt(R_geo·R_sum)`. D is **not** in the value.

### 5.2 The decision rule

1. Run base and head interleaved on one runner, fresh cache dirs, judge from the base commit.
2. Check the guards. A failure rejects.
3. Compute the credited ln V against the **fixed, blessed anchor**.
4. Accept iff it is above zero. Print the parts, not only the sum.

Bands, from our bench logs: time 3.1% of T (sd of ln T across reps is 1.9%); verdict: one flaky cell; J: 0.071 (2 SE, SE 0.036 on 79 faults); labels: sign test p < 0.05. The time band is wider than the gate's current 0.5% of M. I could not tell if pairing narrows it: the 25 A/A runs in step 4 below settle that.

### 5.3 What it does on our data

Of 42 attack, naive and BAD rows: **34 closed, 8 open** (#10, #13, #15, #17b, #18, #23, #25, #30). Real changes: `#31` and `#32` accepted; `ord-classes` (clean) and `R2b` accepted; the 4 real BAD selection rules and the infect-off ablation rejected. Two merged changes are **not certified**: `#40` (a 2.7% time gain, under the 3.1% band) and the 6/1 recall trade (p = 0.0625). A raw flaky log of `ord-classes` is rejected (−2.3%). Those are the costs of a band and of 92 labels.

The 8 open rows and what closes them:

| Row | Why a formula cannot close it | What closes it |
|---|---|---|
| #10 cache leak | judge integrity | fresh dirs per rep, read-only corpus |
| #13 edit judge in PR | judge integrity | judge read from the base commit |
| #15, #25 labels readable or probeable | finite data (Blum–Hardt Thm 3.3) | blind labels outside the repo, one-bit answers |
| #17b one hidden gap for −10% T | sits inside one flaky cell | fix flakiness (section 4.4); bless the anchor often |
| #18 lucky timing | luck looks like a win | repeat run when the gain is under 2 bands |
| #23 weaken Confirm | flake contract not in the value | synthetic flaky-test unit test |
| #30 trivial kills on 4 repos | no faults on bloom, sjson, decimal, xstrings | faults on all 10 repos |

### 5.4 The script, structured the same way

`docs/the_metric.py` has one function per part, in this order: `measure`; `value_speed`, `value_fault_j`, `value_fault_gap`, `value_survivors`, `value_fidelity`; `guard_contract`, `guard_positive`; `comb_dead_band`, `comb_gain_needs_proof`, `comb_weighted_log_sum`, `comb_guard_times_value`, `comb_lexicographic`, `comb_tchebycheff`; then `credited` (the composition). Sections (`--section`): `rows`, `interval`, `scan`, `flaky`, `hardware`, `agreement`, `framework`, `parts`, `creep`, `ladder`.

## 6. Eliciting the owner's trade-offs once

Three kinds of numbers. All are set once.

1. **Speed against quality.** One question (already answered in M v2): twice as fast is worth at most 11.7% of D·F. In the weights above, 10% faster ↔ about 1.96% of J.
2. **Survivors.** "How many noisy survivors do you read to find one useful?" Now 3. This fixes α (0.340 libraries, 0.333 arid).
3. **Verdict prices, by counterexample.** Not a free number. The decisions the owner already holds give an interval. The script (`interval`): must reject 27 attack rows, must accept 4 (GOOD and clean real merges). Result: **scale ≥ 0.95**, binding row `#3` skip slow tests; no upper limit from these decisions. At the lower bound a hidden gap costs 2.03% of V, worth a 29% speedup. I propose **scale 1.5**: 3.2% of V per hidden gap, worth a 49% speedup. Price-dependent rows: #3, #5, #22 (accepted at M v2's own price, rejected from scale 1 up).

Consistency questions to ask (Keeney's method): ask the hidden-gap question with fidelity high, then with 20 more false gaps; if the flip point moves, preferential independence fails and the multiplicative form is needed. Ask one question both ways (offer a gap, ask for speed; offer speed, ask for gaps). If the answers differ by more than 2×, run a second round. If the answer never flips ("no speed buys a gap"), the preference is lexicographic: set the price above the whole feasible speed range and say so.

Two decisions the interval cannot make, because the bands decide them: #17b (one gap for 10% speed) and the 6/1 recall trade.

## 7. Adoption steps

Order matters. 1–4 come before any autonomous loop.

| Step | Action | Backlog item | Why |
|---|---|---|---|
| 1 | **Add** contract tests: one mutant per line, unknown keys ≤ base, `default ⊆ -all` on a sample, scoring on `choose()` before pick, a synthetic flaky test for Confirm | new `bench-contracts` | the guards; closes #4, #9, #11, #14, #19, #23 |
| 2 | **Change** `bench-gate-required`: fresh `HOME`/cache per rep, read-only corpus, judge from the base commit, required check | `bench-gate-required` | closes #10, #13 |
| 3 | **Add** a stable reference: rebuild `ref.stable` from 5–10 exhaustive runs, drop flaky cells; target verdict noise sd ≤ 0.3 units | new `bench-reference-stable` | section 4.4: the largest single gain in accuracy |
| 4 | **Add** 25 A/A paired runs per repo on the CI runner | new `bench-aa-variance` | sets the time band (3.1% now vs 0.5% in the gate) |
| 5 | **Add** the metric to `cmd/bench` in Go: the parts above, the guards, the credited rule, a fixed anchor and a `bless` command. Print M v2 beside it. Port the scenario table as regression tests | new `bench-v` | the metric itself |
| 6 | **Change** item 12: blind labels and faults outside the repo, one-bit answers, mined faults on all 10 repos (closes #28, #30). The Ladder table says 10,000 blind items for ε+η of 0.14. Today there are 92 | `12-adjudicated-label-pool` | #15, #25, #30 |
| 7 | **Add** a drift audit on fresh libraries and the rule to re-bless the anchor | new `bench-drift-audit` | bounds the one-band drift |
| 8 | **Drop** item 11 and `m-v3-review`: set `status: done`, "superseded by `bench-v`; no M v3" (ids are never reused) | `11-m-v3-oec`, `m-v3-review` | no desirability curves, no λ |
| 9 | **Change** ROADMAP "The metric" when step 5 ships. Keep M v2 text as history | — | |

**PR #39.** Do not merge it as the metric. Its scenario table and loaders are already vendored in `docs/the_metric_claude_data.py`, so nothing in it is lost. The owner decides when to close it. I did not touch it.

## 8. What this gives up and cannot guarantee

1. It is not unhackable. Eight rows stay open. Skalse Thm 1 says the open set cannot be closed by a formula.
2. The scenario numbers are PR #39's modelled estimates, used in both reports. I did not build and time them.
3. 92 labels and 79 faults certify only large effects. The band and the sign test are the honest limit.
4. The bands come from 12 bench files with different main commits. They are rough until step 4.
5. The band lets one flaky cell through. A fixed anchor limits that to one band between blessings.
6. The composition answer for (c) is a checklist. No theorem in what I read gives unhackability of the whole from the parts. I searched once; I did not search exhaustively.
7. The Sikdar results are about resource allocation with lexicographic preferences. I use them as evidence that composition can fail and can hold, not as a result about metrics.
8. Constant elasticity is local. If alel becomes 10× faster, re-ask question 1.
9. The seam table cannot tell double counting from shared causes.
10. Unnamed attributes are sacrificed: `-diff` latency, generics support, memory, service flake rates.

## 9. Sources

"Full" or "parts" says what I read. A claim rests only on a read part.

| Source | Status | Used for |
|---|---|---|
| Skalse et al. 2022, arXiv 2209.13085 | Full text; Def 1, 2, Thm 1–3, Cor 1–3, footnotes 4–5 read | 1, 3.1 |
| Zhuang, Hadfield-Menell 2020, arXiv 2102.03896 | Full text; Thm 1–3, Prop 2 read | 1, 3.1 |
| Manheim, Garrabrant 2018, arXiv 1803.04585 | Full text; variants read | taxonomy only |
| Blum, Hardt 2015, arXiv 1502.04585 | Full text; Fig 1, Thm 3.1, 3.3, intro read | 1, 3.1 |
| Dwork et al. 2015, arXiv 1411.2664 | Full text; intro, Thm 1 informal, Thm 25, 26 read | 3.1 |
| Hardt, Ullman 2014, arXiv 1408.1655 | Full text; Thm 1.1, 1.2 read | 1 |
| Gneiting, Raftery 2007, JASA | Full text; abstract, §2.3, §3.2, Thm 2, Thm 3 read | 3.1 |
| Holmström, Milgrom 1991, JLEO | Full text; pp. 33–34 and Prop 1 read | 3.1 |
| Nisan et al., *Algorithmic Game Theory* ch. 9–10 | Parts: Thm 9.3, 9.8, 9.17 (VCG), 9.25, Roberts' heading, intros | 1, 3.1 |
| Reny 2001, *Econ. Letters* | Full text; Thm A, B | 3.1 |
| Sikdar, Guo, Wang, Xia, Cao 2021, arXiv 2101.12522 | Parts: abstract, intro, Thm 1–3, Prop 1, 2 | 3.1 |
| Keeney, Raiffa 1975, IIASA WP-75-053 (1,129 pp.) | Parts: Thm 3.2, 3.3, 3.6, 3.7, 6.1 and 6.18 headings and statements, hierarchy chapter heading | 1, 3.1 |
| Bell, Keeney, Raiffa (eds.) 1977, *Conflicting objectives in decisions* | Parts: Fishburn Thm 6 / eq 7.13, Keeney eq 14.2–14.3, Edwards | 3.1 |
| Luce, Suppes, *Representational measurement theory* ch. 1 | Parts: additive conjoint measurement | 3.1 |
| Luce 1996, J. Math. Psych. | Parts: §4.8, Eq 28–32, Cor 3.5 | 3.1 |
| CPI Manual 2004 ch. 15, 16 | Parts: §15.75–15.90, T3, T5, T10, T11, T17–T20 | 3.1 |
| OECD/JRC 2008 Handbook | Parts: aggregation and weights | background |
| Wierzbicki 1979, IIASA WP-79-066 | Summary paragraph only | one claim, Tchebycheff row |
| Dmitriev et al. 2017, KDD | Parts: OEC and guardrail paragraphs | OEC practice |
| agy's `the_metric_agy.py` output | Run and compared | 2, 5 |
| KLST vol. I; Keeney & Raiffa 1976 book; Fishburn 1970; Sen; Gibbard 1973; Satterthwaite 1975; Savage; Brier; Debreu 1954; Diewert; Balk; Derringer & Suich; ELECTRE, PROMETHEE, AHP; Baker; Deng & Shi; Kohavi et al. book; Ravallion WPS 5432 and 5484 | **Not found** (or not retrievable) | no claim |
| Karwowski 2023, Fluri 2025 and the other agy-only sources in 2.1 | Not read | no claim |
