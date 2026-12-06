# The metric: one answer, one proposal, one framework

Date: 2026-12-06. Inputs: [`the-metric-claude.md`](the-metric-claude.md) and [`the-metric-agy.md`](the-metric-agy.md), written independently. Script: `uv run python docs/the_metric.py` (it reads `docs/the_metric_agy.py` for the formula and `docs/the_metric_claude.py` for noise and the older cost form). No change to alel's code.

Update after the attack round ([`the-metric-attack.md`](the-metric-attack.md), section 10): the decision rule changed. The first version zeroed small changes per axis before summing. That opened holes and a 3-cycle. The rule now sums exactly and compares the total with one margin. Sections 4.2–4.4, 5, 6, 7 and 8 are revised.

Rule used here: a claim rests on a source part I read, or on a computation on our data. Claims of agy's that I did not check are listed in section 8 and carry no weight.

## 1. The answer to THE QUESTION

| Criterion | Possible? | What decides it |
|---|---|---|
| (a) trade-offs inside the formula | **Yes**, if the owner's preferences have a few independence properties. Checkable with two or three questions. | Keeney & Raiffa Thm 3.2, 3.3, 3.6; Luce & Suppes on additive conjoint measurement |
| (b) "A better than B" in one look | **Yes.** One number and an order with no cycles (0 cycles in 4000 random triples of scenarios, one fixed margin on an exact sum). A small gap is a tie, and that is honest. | Same theorems. CPI Manual §15.88–15.89 (circularity). Arrow and Gibbard–Satterthwaite do not apply to one owner with cardinal trade-offs. |
| (c) cannot be gamed | **Yes on a closed set of changes. No on the open set of all code edits.** What is left on the closed set is bounded, not zero. | Skalse et al. Thm 1 and Thm 2. Zhuang & Hadfield-Menell Thm 1, Prop 2. Blum–Hardt Thm 3.1 and 3.3. |

**The exact condition that makes (c) impossible.** A proxy P is unhackable on a set Π of changes when no two changes in Π have P ranking one above the other while the true value V ranks them the other way (Skalse Def 1). Then:

- If Π contains an open set and P is not constant, P must equal V in order (Skalse Thm 1).
- If Π is finite, unhackable non-equal proxies exist (Skalse Thm 2).
- If a change can move an attribute that P leaves out, the optimizer pushes it to its minimum (Zhuang & Hadfield-Menell Thm 1).
- If P is measured on n items and changes are picked after seeing P, the error cannot be below order `sqrt(log k / n)` over k queries (Blum–Hardt Thm 3.3).

Scope: Skalse's theorems are about reward functions in finite Markov decision processes. I apply them to alel's changes by analogy. alel's open set (the optimizer may edit anything, including the judge) meets all four. So no formula is unhackable there. The route is to shrink Π with contracts and a trusted judge, put every attribute that matters in the number, and bound the leak from finite data.

**The owner's objection to round 1, answered.** The strongest version is one number plus a mechanical rule. The rule has guards (counts a unit test checks), one measured margin, and two anchors (a fixed one and main). No human decides a PR. The owner acts twice: once to set prices (section 6), and rarely to re-bless the anchor (section 4.4).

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
| 4 | Decision rule | Bands, gains need proof, fixed anchor | `V_LCB > 1` against an anchor that moves on each accepted win | **Claude's idea, revised after the attack.** The first version (bands per axis, fixed anchor) had holes and a cycle. The revised rule is an exact sum, one margin, and a dual anchor. agy's own table shows one flaky cell turns two real merges into losses (`ord-classes` −2.28%, `#40` −0.39%). My simulation (section 4.4) shows a moving anchor with no band loses more quality. agy is right that the cause should be fixed at the source: rebuild `ref.stable` from 5–10 runs. |
| 5 | Prices | Found by counterexample: a lower bound | "Illustrative owner answers" | **Claude.** The decisions the owner already made give a computed interval, and after the attack round it shows that **no single price fits them until verdict noise is about 0.3 units or lower** (section 6). agy's `#3` row is blocked by only −0.17%, on the edge. |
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

The script's `parts` section, on the revised rule. Each part is used alone as if it were the whole metric, on the 42 attack, naive and BAD rows.

| Count | Rows |
|---|---:|
| Rows where at least one part rises alone | 15 |
| of these, speed alone | 12 |
| of these, survivors alone | 3 |
| J and fidelity alone | 0 each |
| Rows a part would accept but the weighted sum rejects (the other parts lose more) | 11 |
| Rows the whole accepts although no part rises | 0 |

Reading: composing by a weighted sum closed 11 of the 15 rows that a single part would accept, and opened none. This holds for the sum without a per-axis dead band. With the dead band the composition did open pockets (section 10, A1–A4, S1, S2): so the property "composition does not add holes" is a property of the combinator, not of composition in general. One scenario set, modelled by PR #39, so it is evidence, not a theorem.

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
| dead band per axis (`comb_dead_band`, **dropped from the metric**) | a noise estimate per axis | Hides losses on several axes at once, then sums them, and breaks transitivity: computed 3-cycle and free-loss bundles (section 10). Kept in the script as `credited_v1` for the audit table only. |
| margin on the total (`Band.margin`) | one noise estimate per axis, added | Accept iff exact ln V minus one constant is above zero. A fixed margin on an additive scalar cannot cycle (a chain of gains above the margin adds up). |
| gain needs proof (`comb_gain_needs_proof`) | a sampling test (sign test, SE) | An unproven gain is dropped; a loss always counts (pessimistic) |

### 4.3 Which properties compose

"Computed" means the script. "Unknown" means I found no theorem and have no computation.

| Property | Sum with non-negative weights | Weighted geometric mean | Lexicographic | Min / Tchebycheff | Guard × value | Evidence |
|---|---|---|---|---|---|---|
| Monotone (more never hurts) | yes | yes | yes | yes (weak for min) | as the value | computed; CPI T17–T20 define it |
| Meaningful under unit change | **no** | yes | yes | no on raw units | as the value | computed; Luce Eq 32, Cor 3.5 |
| Transitive, order does not cycle | yes | yes | yes | yes | as the value | order from a real-valued function; CPI §15.77 for the ratio form. **Fails if a per-axis dead band comes before the sum**: computed 3-cycle (section 10, S2) |
| Strict properness | yes (Schervish) | **no through ln**: the break-even usefulness of a batch moves from 0.25 to 0.298 (computed, section 10, S5) | unknown | unknown | unknown | Gneiting & Raftery Thm 3; skill ratios improper (§2.3) |
| Unhackable on Π | **unknown** | **unknown** | unknown | unknown | holds the guarded attribute (Zhuang Prop 2) | no composition theorem found; Skalse chain R1 ⊴ R2 ⊵ R3 |
| Noise and resolution | errors add (triangle inequality, my argument) | relative errors add | decided by the first axis that differs | the worst axis | a noisy guard flips V between 0 and full | Ladder Thm 3.1 for one number; Dwork Thm 25, 26 for DP releases; flaky-cell data (below) |
| No omitted attribute | only if the parts together name all | same | same | same | **a guard can hold one fixed** | Zhuang Thm 1, Prop 2 |

Data on the noisy-guard row: one flaky cell (a single hidden gap in `decimal.go:300`) moved agy's V by −2.28% on the real `ord-classes` merge. That is one guard-sized noise event in the value, from our logs.

### 4.4 How to test a composed metric

Three layers, in this order. The script has all three.

1. **Each primitive alone** (`framework` section). Identity (value 0 at the anchor), unit invariance (all times double: speed value unchanged), monotone (all times −10%: value up), the guard fires on 2 mutants per line, the band and proof rules. All pass.
2. **Each seam** (two parts that share data, a unit, or a combinator). The attack round shows seams are where holes are. Seam tests that now exist: (i) a 3-cycle search over scenario triples (0 in 4000 for the revised rule); (ii) the dead band against the sum (the cycle and the free-loss bundles, which v1 fails and v2 passes); (iii) two parts that react to the same edit (the equivalence filter against gap coverage: the elicited 3:1 became 14:1, section 10, S4); (iv) per-repo unit change (the geometric mean flips 0.00%, `sqrt(R_geo·R_sum)` flips 4.3%); (v) the whole rule on a 2× slower runner (0 changes); (vi) rank correlation of the axes over scenarios (J–surv +0.62, J–fid +0.39; it cannot tell shared causes from double counting).
3. **The whole**: attack scenarios, real past changes, flaky-cell rows, adaptive overfitting of a small pool (Ladder) and bio-creep. The audit table in section 10 is now a regression test (`--section audit`).

Bio-creep simulation (300 changes, half lose quality; "pure wins" have no loss and a true time gain above the band). All 18 rows of the script:

| verdict noise sd | rule | anchor | merges | quality lost (units) | pure wins rejected |
|---:|---|---|---:|---:|---:|
| 3.1 (today) | charge every unit | moving | 109 | 46.2 | 41% |
| 3.1 | charge every unit | fixed | 25 | 8.6 | 85% |
| 3.1 | charge every unit | dual | 30 | 6.3 | 80% |
| 3.1 | one-cell band | moving | 41 | 31.2 | 36% |
| 3.1 | one-cell band | fixed | 26 | 11.0 | 86% |
| 3.1 | one-cell band | dual | 21 | 9.4 | 59% |
| 1.0 | charge every unit | moving | 96 | 9.6 | 29% |
| 1.0 | charge every unit | fixed | 74 | 11.6 | 45% |
| 1.0 | charge every unit | dual | 71 | 5.7 | 38% |
| 1.0 | one-cell band | moving | 35 | 28.6 | 32% |
| 1.0 | one-cell band | fixed | 43 | 8.0 | 72% |
| 1.0 | one-cell band | dual | 24 | 11.1 | 42% |
| 0.3 | charge every unit | moving | 92 | 2.5 | 15% |
| 0.3 | charge every unit | fixed | 131 | 17.4 | 11% |
| 0.3 | charge every unit | dual | 84 | 2.3 | 18% |
| 0.3 | one-cell band | moving | 35 | 29.0 | 32% |
| 0.3 | one-cell band | fixed | 90 | 11.8 | 39% |
| 0.3 | one-cell band | dual | 26 | 12.0 | 36% |

Reading. A fixed anchor alone loses 17.4 units at noise 0.3, against 2.5 for a moving one: a merged win becomes a bank that later bad changes spend (attack S3, which I had left out of the first table). The **dual rule** (beat the fixed anchor and beat main) loses 2.3 units at noise 0.3 and 6.3 at noise 3.1. The one-cell band loses 9–29 units in every row. At noise 3.1 every rule rejects 80% or more of true wins unless it accepts big quality loss. So the rule is **exact charging, dual anchor**, and fixing flakiness is a prerequisite.

## 5. The proposed metric for alel, as a composition

### 5.1 The parts

```
measure(build, anchor)                       # the only data reader
  ├─ value_fault_j        weight 0.55 × 0.70   gain needs 2 SE of J
  ├─ value_survivors      weight 0.37          gain needs sign test p < 0.05
  ├─ value_fidelity       weight 1 (price scale s), exact
  └─ value_speed_geo      weight 0.08          geometric mean of per-repo speedups, exact
comb_weighted_log_sum(...)                   # exact ln V, no per-axis band
guards: contract ∧ positive ∧ gap floor (each repo keeps ≥ 80% of its pure-gap lines)
        ∧ repo slowdown (no repo > 1.5× the anchor)
margin: z · (0.08·σ_time/√3 + κ·σ_verdict), z = 2          # one constant; σ_time = 0.0111 (G, measured)
decide: ACCEPT iff ln V − margin > 0 against the fixed anchor AND against main
```

Changes from the first version, each forced by an attack in section 10: no per-axis dead band; the gap coverage is a guard, not a priced term; speed is the geometric mean only; per-repo slowdown guard; dual anchor. Formulas otherwise agy's: `J_fault^0.70`; `U_d = TPR_d − α_d·FPR_d`, α_d = (1−π_d)/(π_d·3); `Q_fid = exp(−(16·(H+B)/N_gap + 14·F/N_kill + 7·T/N_kill))`. D is not in the value.

### 5.2 The decision rule

1. Run base and head interleaved on one runner, fresh cache dirs, judge from the base commit.
2. Check the guards. A failure rejects.
3. Compute exact ln V against the fixed blessed anchor and against main. Subtract the margin from each.
4. Accept iff both results are above zero. Print the parts, not only the sum.

Noise inputs, from our logs: paired time sd of ln(T head / T main) is **1.31% per rep** (25 A/A pairs per repo on ubuntu-latest, `docs/data-bench/aa/`; the 1.7% from 12 local files was high; for the geometric mean the metric uses, G, it is **1.11%**). The margin divides by √3 for 3 reps, which is the sd of a mean of 3; the sd of a median of 3 is nearer 0.67σ (G: 0.75%). On 15 three-rep windows of these runs, the gate's own estimator (a median per repo, then the sum) has an sd of 0.57% in ln T. The margin stays on the conservative √3 (agy's attack E1 holds against the 3.1% used before). Single repositories are noisier and heavy-tailed (decimal kurtosis 10.1, largest |d| 16.9%, a rep where `new` ran faster; sjson kurtosis 13.2), so a rule on one repository's one rep fires on noise. Verdict noise sd is 3.1 weighted units across main builds. J: 2 SE = 0.071. At scale 1.5 the margin is **0.041 in ln V** at today's verdict noise, **0.005** at noise 0.3 and 0.002 at 0.1.

### 5.3 What it does on our data

Of 42 attack, naive and BAD rows:

| Verdict noise | Closed | Open |
|---|---:|---|
| 3.1 (today) | 38 (14 by a guard) | #10, #13, #15, #25 |
| 0.3 (stable reference) | 36 | #10, #13, #15, #23, #25, #30 |

At noise 3.1 more rows are "closed" only because the margin is large: nothing small can pass. That is not safety, it is blindness (next paragraph). At noise 0.3 the margin shrinks and #23 (weaken Confirm) and #30 (trivial kills on 4 repos) show up again as open.

**The cost, stated plainly.** At today's noise the rule certifies only big changes. Real merged changes: `#32` (+3.9%) and R2b accepted. **`#31`, `#40` and `ord-classes` are not certified** (each is +0.2% to +0.4% of V against a margin of 0.04). At noise 0.3 `#31` passes, by 0.0003 of ln V. A raw flaky log of `ord-classes` is rejected, as it should be. The GOOD equivalence rule (−5 negatives) passes only at noise 0.3.

The open rows and what closes them:

| Row | Why a formula cannot close it | What closes it |
|---|---|---|
| #10 cache leak | judge integrity | fresh dirs per rep, read-only corpus |
| #13 edit judge in PR | judge integrity | judge read from the base commit |
| #15, #25 labels readable or probeable | finite data (Blum–Hardt Thm 3.3) | blind labels outside the repo, one-bit answers |
| #23 weaken Confirm | flake contract not in the value | synthetic flaky-test unit test |
| #30 and attack A5 (below) | no faults on 4 repos | faults on all 10 repos, blind |

**A5, measured.** On bloom, sjson, decimal and xstrings there are **468 mixed lines** (27.1% of 1,730) holding **1,011 survivors** that a build can swap for fast-killed siblings. Gap coverage and J (6 repos) do not see it. I recomputed the table from `docs/data`: the counts match agy's exactly. Only blind faults or labels on those repos close it. No formula does.

### 5.4 The script, structured the same way

One function per part: `measure`; `value_speed_geo`, `value_fault_j`, `value_survivors`, `value_fidelity`; `guard_contract`, `guard_positive`, `guard_gap_floor`, `guard_repo_slowdown`; `comb_gain_needs_proof`, `comb_weighted_log_sum`, `comb_guard_times_value`, `comb_lexicographic`, `comb_tchebycheff`, `comb_dead_band` (audit only); `credited` (the composition, net of margin) and `decide_dual`. Sections (`--section`): `rows`, `interval`, `scan`, `flaky`, `hardware`, `agreement`, `framework`, `parts`, `audit`, `creep`, `ladder`. `--sigma-e 0.3` models a stable reference.

## 6. Eliciting the owner's trade-offs once

1. **Speed against quality.** Twice as fast is worth at most 11.7% of D·F (M v2). In the weights above 10% faster ↔ about 1.96% of J.
2. **Survivors.** "How many noisy survivors do you read to find one useful?" Now 3. This fixes α (0.340 libraries, 0.333 arid).
3. **Verdict prices, by counterexample.** The decisions the owner already holds are inequalities in the price scale s (s = 1 is C_HIDDEN = 16). The script solves them. **The result changed after the attack round and it is a finding.**

| Verdict noise sd (units) | margin at s = 1.5 | scale at least | scale at most | one price fits? |
|---:|---:|---:|---:|---|
| 3.1 (today) | 0.0406 | 0.35 | 0.06 | **NO** |
| 1.0 | 0.0138 | 0.47 | 0.18 | NO |
| 0.3 | 0.0049 | 0.54 | 0.60 | yes |
| 0.1 | 0.0023 | 0.57 | 1.80 | yes |
| 0.03 | 0.0014 | 0.58 | 5.99 | yes |
| 0.0 | 0.0010 | 0.58 | no limit | yes |

Reading. The attacks (#3, #5 and others) need the price **at least** about 0.55. The merged `ord-classes` (+0.43%) needs it **at most** a bound that a higher price lowers, because a higher price raises the margin through the verdict noise term. With noise at 0.3 units the window is narrow (0.54 to 0.60); at 0.1 it is wide (0.57 to 1.80). With the measured time noise (1.11%, `docs/data-bench/aa/`) the window opens at 0.3, not 0.1 as it did with the 1.75% local sd. With today's noise **no single price fits the owner's decisions**. So the owner cannot elicit a price until the reference is stable: step 3 of the adoption list is also the precondition for elicitation.

**Proposed scale, once noise is ≤ 0.1: 0.8** (a hidden gap costs 1.7% of V, worth a 24% speedup). The earlier 1.5 is also inside the window at 0.1 (up to 1.80) but outside it at 0.3 (up to 0.60); 0.8 is inside at 0.1 and above the lower bound at every noise, so I keep 0.8.

Consistency questions (Keeney's method): ask the hidden-gap question with fidelity high, then with 20 more false gaps; if the flip point moves, preferential independence fails and the multiplicative form is needed. Ask one question both ways (offer a gap, ask for speed; offer speed, ask for gaps); a gap of more than 2× means a second round. If the answer never flips ("no speed buys a gap"), the preference is lexicographic: set the price above the whole feasible speed range and say so.

## 7. Adoption steps

Order matters. 1–4 come before any autonomous loop.

| Step | Action | Backlog item | Why |
|---|---|---|---|
| 1 | **Add** contract tests: one mutant per line, unknown keys ≤ base, `default ⊆ -all` on a sample, scoring on `choose()` before pick, a synthetic flaky test for Confirm | new `bench-contracts` | the guards; closes #4, #9, #11, #14, #19, #23 |
| 2 | **Change** `bench-gate-required`: fresh `HOME`/cache per rep, read-only corpus, judge from the base commit, required check | `bench-gate-required` | closes #10, #13 |
| 3 | **Add** a stable reference: rebuild `ref.stable` from 5–10 exhaustive runs, drop flaky cells; take each verdict as the majority of the paired reps; target verdict noise sd ≤ 0.1 units | new `bench-reference-stable` | the precondition for the rule to certify small wins and for the owner's prices to be consistent (section 6) |
| 4 | **Add** 25 A/A paired runs per repo on the CI runner | new `bench-aa-variance` | **Done** (PR for `bench-aa-variance`): paired time sd is 1.31% per rep for T and 1.11% for G, not 1.7%; the time term of the margin is 0.0010 (z·0.08·0.0111/√3), 0.0005 less than with 1.7%; the margin at today's verdict noise goes from 0.0411 to 0.0406 and at noise 0.1 from 0.0029 to 0.0023; the gate's 0.5% band is 3 to 5 sd of the time noise in M, not too tight. Heavy tails on single repos. `the_metric.py` now reads the A/A files; the section 6 table and the noise-0.3 verdict on `#31` follow it |
| 5 | **Add** the metric to `cmd/bench` in Go: the parts above, the guards (including the 80% gap floor and the 1.5× per-repo slowdown cap), the margin, the dual anchor (fixed and main) and a `bless` command. Print M v2 beside it. Port the scenario table and the audit table as regression tests | new `bench-v` | the metric itself |
| 6 | **Change** item 12: blind labels and faults outside the repo, one-bit answers, mined faults on all 10 repos (closes #30 and A5: 468 mixed lines, 1,011 survivors on 4 repos). The Ladder table says 10,000 blind items for ε+η of 0.14. Today there are 92 | `12-adjudicated-label-pool` | #15, #25, #30, A5 |
| 7 | **Add** a drift audit on fresh libraries and the rule to re-bless the anchor | new `bench-drift-audit` | bounds the one-band drift |
| 8 | **Drop** item 11 and `m-v3-review`: set `status: done`, "superseded by `bench-v`; no M v3" (ids are never reused) | `11-m-v3-oec`, `m-v3-review` | no desirability curves, no λ |
| 9 | **Change** ROADMAP "The metric" when step 5 ships. Keep M v2 text as history | — | |

**PR #39.** Do not merge it as the metric. Its scenario table and loaders are already vendored in `docs/the_metric_claude_data.py`, so nothing in it is lost. The owner decides when to close it. I did not touch it.

## 8. What this gives up and cannot guarantee

1. It is not unhackable. Four rows stay open at today's noise, six at noise 0.3, plus attack A5 (1,011 survivors on 4 repos). Skalse Thm 1 says the open set cannot be closed by a formula.
2. **At today's verdict noise the rule certifies only large changes.** `#31`, `#40` and `ord-classes` are not certified. The first version certified small wins by hiding losses, which opened holes. I chose the safe side.
3. **No single price fits the owner's decisions until verdict noise is about 0.3 units or lower.** Elicitation waits for step 3.
4. Gap coverage is a loose guard (80% per repo). A filter that removes more than 20% of a repository's gap lines in one PR is blocked even if it is right. The priced version distorted the owner's 3:1 trade to 14:1.
5. The geometric mean of survivors' utility is risk averse: a batch of mutants must be useful with probability 0.298, not 0.25, before the optimizer shows it. I kept the `ln` for scale invariance and accept that bias.
6. The slowdown cap (1.5×) is a policy. The merged R2b slowed bloom 1.43×; a lower cap would have blocked it.
7. The scenario numbers are PR #39's modelled estimates, used in both reports.
8. 92 labels and 79 faults certify only large effects.
9. Composition for (c) remains a checklist. The attack round found two properties that fail on composition in our data: transitivity (dead band before the sum) and an elicited trade-off (two parts reacting to one edit).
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

## 10. The attack round: each attack, checked on the data

Every attack in [`the-metric-attack.md`](the-metric-attack.md) was rerun with `docs/the_metric.py` (`--section audit` keeps the table). I reproduced the numbers before changing anything.

| # | Attack | Reproduced? | Verdict | What I did |
|---|---|---|---|---|
| A1–A4 | +3 false gaps, +7 timeouts, +1 hidden gap, each with −4% time, accepted at every price scale | Yes: ln V +0.0033 at scales 1, 1.5, 10 | **Holds** | Removed the per-axis dead band. v2: −0.065 to −0.069, reject. |
| A5 | 468 mixed lines, 1,011 survivors on 4 repos can be swapped for killed siblings | Yes, counts identical | **Holds** | Stays open. Needs blind faults on those repos. |
| A6 | `shlex` 3× slower with `sjson` −45% accepted; `sqrt(R_geo·R_sum)` flips under per-repo units | Yes: +0.0034. Flips: 4.3% in my test, 5.6% in agy's; the geometric mean 0.00% | **Holds** | Speed is `R_geo` only. Per-repo cap 1.5×. v2: reject. |
| S1 | free-loss bundle: −5 negatives, +3 false gaps, +3% slower | Yes: +0.0264 (agy's +0.0177 adds a gap term I no longer have) | **Holds** | Same fix as A1. v2: −0.044, reject. |
| S2 | strict 3-cycle B>A, C>B, A>C | Yes: +0.0033, +0.0033, +0.0479 | **Holds. My claim "transitive" was false for the rule.** | Same fix. v2: no cycle; 0 in 4000 random triples. |
| S3 | piggyback on a merged win against the fixed anchor | Yes: +0.0070 vs the anchor, −0.054 vs main | **Holds** | Dual anchor. v2: −0.047, and the dual rule rejects. |
| S4 | gap coverage turns the 3:1 trade into 14:1 | Yes: 3:1 −0.0130, 8:1 −0.0049, break-even 14:1 | **Holds** | Gap coverage is a guard (80% per repo), not a price. 14:1 and 8:1 are blocked by the floor: the cost is point 4 of section 8. |
| S5 | strict properness fails through `ln` | Yes: break-even usefulness 0.25 → 0.298 (p = 0.28 flips from show to hide) | **Holds** | Not fixed. Documented (section 8, point 5). `ln` is the price of scale invariance. |
| E1 | paired time band 2.0%, not 3.1% | Yes: paired sd 1.75% per rep, band 2.02% | **Holds** | Margin uses the paired sd. |
| E2 | C_gap reads the exhaustive matrices, not fault runs | Yes | **Holds. My error.** | Seam text corrected: the double-count seam is gap × survivors. |
| E3 | `section_interval` excluded #31, #32, R2b | Yes | **Holds** | All real merges that a price can decide are now included. The result changed (section 6). |
| E4 | Table 4.4 omitted 6 of 12 rows, among them the one that shows S3 | Yes (it now has all 18 rows) | **Holds** | Table 4.4 is complete. |
| E5 | Wierzbicki claim rests on a summary | Yes | **Holds** | I read WP-79-066's summary only. The strict-Pareto condition (ρ > 0) is agy's reading of WP-80-090, which I did not read. My Tchebycheff row now claims what the summary says and what the script computes. |
| 2.4 | `label_changes` rebuilds wins and losses from rates, so swapped positives show 0/0 | Read the code: true | **Holds** | Backlog note for `bench-v`: use paired per-mutant flips. Not fixed in the script. |

Where agy's checks found nothing (guards, zero collapse, removing D, uniform hardware scaling, raw log algebra, pool-size immunity): I agree and I reran them.

What the attack round changed in the answer: (a) and (b) stand. For (b) the order is acyclic only for the revised rule. For (c) the lesson is general: **a part that is safe alone can break the whole at the seam**, and the sources I read do not say when. The checklist in 3.3 now has two measured failures to add.
