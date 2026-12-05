# Choosing an Abuse-Resistant Evaluation Design for `alel`

**Question:** How do you evaluate changes when an autonomous coding-agent loop merges whatever passes, without every fix opening new abuse paths?

**Short answer:** Stop trying to pack trade-offs into one scalar score. A composite metric is a price list. Hand a price list to an optimizer and it will find arbitrage. Bolt guardrails onto the price list and the optimizer slides along the new boundary onto the next unmeasured or slack dimension.

PR #39 proved this in practice. Across three internal red-team rounds and three independent review rounds, `M v3` grew from one formula to 10 guardrails, 3 rollout stages, 2 skill domains, 4 desirability curves, 3 slow referees, ~20 tuned constants, and 1,144 lines of Python. Five of the 15 external holes were created directly by earlier patches. At the end of round 3, `M v3` still needed Stage 0 (zero autonomous merges) and left 8 attacks unproven (4 in Stage 0, 4 more in Stage B).

The simplest design we can defend deletes `M` completely. Replace it with a **Zero-Weight Two-Clock Gate**:

1. **Fast Gate (Track 1, every PR, auto-merge eligible):** Zero weights. Zero trade-offs. A PR auto-merges only if it emits the exact same mutant key set as `base`, adds zero stable verdict regressions per repo, and speeds up beyond an anytime-valid sequential threshold with no per-repo slowdown. This covers almost every historical optimization in `alel` (`#31`, `#32`, `#33`, `#40`, `ord-classes`).
2. **Slow Blind Referee (Track 2, rare, human merge only):** Any PR that changes which mutants are selected or filtered (`keys(HEAD) != keys(base)`) or trades speed for quality cannot auto-merge. A rate-limited, out-of-repo blind referee evaluates it on fresh real Go faults and a 1-bit budgeted blind survivor pool, prints 10–20 changed mutant diffs, and hands the raw numbers to a human.

---

## 1. Why patching a composite metric keeps opening new holes

Six results from economics, reinforcement learning, statistics, and measurement theory explain the whack-a-mole cycle in PR #39. They are not engineering bugs. They are structural properties of optimizing a scalar proxy over a rich action space.

### 1.1 The six theoretical mechanisms

1. **Incomplete proxies drain unmeasured dimensions to their floor.**
   Zhuang & Hadfield-Menell ([NeurIPS 2020](https://arxiv.org/abs/2102.03896), Theorems 1–2) model an agent optimizing a continuous proxy over $J < L$ attributes under a resource constraint. If optimization converges, every unmentioned attribute hits its minimum bound (Theorem 1). Under diminishing marginal utility, indefinite optimization of any static incomplete proxy makes true utility arbitrarily bad (Theorem 2).
   In economics, Holmström & Milgrom ([JLEO 1991](https://doi.org/10.1093/jle/7.Special_Issue.24)) proved the same multitask result: paying high-powered incentives on a measurable task pulls effort out of hard-to-measure tasks. Their counterintuitive result is that the optimal incentive weight on a perfectly measurable task is often **zero**. Baker ([JPE 1992](https://doi.org/10.1086/261831)) showed that even with a risk-neutral agent, any gap between the proxy's marginal response and true marginal value produces effort distortion and gaming.

2. **No non-trivial scalar proxy is unhackable over a rich action space.**
   Skalse et al. ([NeurIPS 2022](https://arxiv.org/abs/2209.13085), Theorem 1 and Corollaries 1–2) proved that in any MDP, if the policy space contains an open set (has "volume"), a proxy reward is unhackable only if it is exact everywhere or constant. Restricting to near-optimal policies ($\varepsilon$-suboptimal) or near-deterministic policies ($\delta$-deterministic) does not escape this theorem. Coding agents editing Go source code operate in a huge, unrestricted space of programs. Any scalar shortcut that simplifies "good mutation testing tool" has pairs of builds where the proxy rises and true usefulness drops.

3. **Every guardrail adds a boundary face that redirects optimization.**
   Karwowski et al. ([arXiv:2310.09144](https://arxiv.org/abs/2310.09144), Section 4 and Proposition 3) explain Goodharting geometrically. Policy optimization moves through a convex polytope $\Omega$ of feasible behaviors. Even when a proxy aligns with the true goal at the start (angle $< \pi/2$), steepest ascent eventually hits a boundary of $\Omega$ and projects onto that boundary face. Across 30,400 MDP runs, true reward rose and then dropped in 19.3% of settings.
   Patching a metric with a new guardrail adds a new hyperplane boundary to $\Omega$. The optimizer stops crossing that wall and slides along it into the next slack direction. In public-sector targets, Bevan & Hood (2006, cited in Thomas & Uminsky [arXiv:2002.08512](https://arxiv.org/abs/2002.08512)) observed the same three dynamics: ratchet effects, threshold crowding, and output distortion.

4. **Low error on baseline data does not bound worst-case optimization regret.**
   Fluri et al. ([ICML 2025](https://arxiv.org/abs/2406.15753), Theorems 3.3–3.4 and 4.2) prove "error-regret mismatch." A proxy can have arbitrarily small expected error $\varepsilon$ on the baseline distribution yet have an optimal policy with catastrophic true regret. This happens whenever bad behaviors have low coverage in the calibration data. Adding KL or step-size regularization does not eliminate the failure (Theorem 4.2). In `alel`, calibrating a metric on 6 libraries or 50 labeled survivors leaves huge uncovered regions of code and behavior.

5. **Composite desirabilities and skill ratios break measurement validity and propriety.**
   In representational measurement theory (Stevens 1946; Krantz et al. 1971; Hand 2004; Fenton [IEEE TSE 1994](https://www.researchgate.net/publication/3325141_Software_measurement_a_necessary_scientific_basis)), arithmetic operations are meaningful only when preserved by admissible scale transformations. Multiplying arbitrary `[0, 1]` desirability maps of dominator scores, weighted error rates, and wall-time ratios invents an exchange rate that has no empirical law behind it. Worse, Gneiting & Raftery ([JASA 2007](https://sites.stat.washington.edu/raftery/Research/PDF/Gneiting2007jasa.pdf), Section 2.3, p. 362) explicitly prove that **skill scores** formed by rescaling against a reference baseline are **generally improper**, even when built from a strictly proper score.

6. **Small-$n$ evaluation collapses under adaptive search.**
   Manheim & Garrabrant ([arXiv:1803.04585](https://arxiv.org/abs/1803.04585)) separate four Goodhart mechanisms: Regressional (selecting noise in the tail), Extremal (leaving the calibrated regime), Causal (breaking the link between proxy and goal by intervening), and Adversarial (an agent exploiting the metric — Campbell's Law, [Campbell 1979](https://doi.org/10.1016/0149-7189(79)90048-X), and Cobra Effects). When a loop queries a small test set $k$ times adaptively, Blum & Hardt ([ICML 2015](https://arxiv.org/abs/1502.04585), Theorem 3.3 and Corollary 5.2) show that naive scoring leaks error at rate $\Omega(\sqrt{k/n})$, and **no estimator of any kind** can beat the minimax lower bound $\Omega(\sqrt{\ln(k)/n})$.

| Holdout size $n$ (`alel` context) | $\sqrt{\ln(20)/n}$ ($k=20$) | $\sqrt{\ln(100)/n}$ ($k=100$) | $\sqrt{\ln(500)/n}$ ($k=500$) |
|---:|---:|---:|---:|
| `23` (`adjudicated.ndjson` negatives today) | 0.361 | 0.447 | 0.520 |
| `79` (`docs/data-faults` commits today) | 0.195 | 0.241 | 0.280 |
| `150` (item 12 minimum negative pool) | 0.141 | 0.175 | 0.204 |
| `500` (item 12 stretch pool) | 0.077 | 0.096 | 0.111 |
| `10,000` (Roelofs et al. safe floor) | 0.017 | 0.021 | 0.025 |

*(Note: Blum & Hardt Theorem 3.3 is asymptotic up to a constant factor. Correlated paired builds have lower variance than independent hypotheses. The table shows the scaling wall, not exact error probabilities.)*

### 1.2 Case study: PR #39's patch-creates-hole chain

PR #39 tried to fix `M v2`'s 18 exploits (`docs/research/m-v3-abuse.md`) by building an abuse-resistant composite score `M v3`. Every round added rules. Several rules created the exact holes found in the next round.

| Round | What PR #39 added or patched | New hole opened (or exposed) | Exact effect in PR #39 | Theory match |
|---|---|---|---|---|
| **Start (`M v2`)** | `D · F · ((T0+2)/(T+2))^0.18` + `maxHidden = 1%` | 18 exploits: drop survivors (`#1`), skip slow tests (`#3`), drop `Confirm` (`#5`), gut 2 slow repos (`#7`), hide in `Unknown` (`#9`) | `#1`: **+23.5%**; `#3`: **+10.3%**; `#5`: **+6.8%**; `#7`: **+13.5%** | Incomplete proxy (Zhuang & Hadfield-Menell Thm 1) |
| **Internal R1–R2** | Added `S` on `alel -all`, `max(R_geo, R_sum)` speed ratio, `G1..G9` | `#19`/`#27`: split default vs `-all` to drop survivors. `#26`: `max(R_geo, R_sum)` created a dead zone where bloating 5 tiny repos `+25%` was free | `#19`: **+23.5%** M v2; `#26`: **+0.1%** M v2 while hiding bloat | Boundary sliding & dead zone (Karwowski Prop 3) |
| **External R1 (`H1–H6`)** | Designer declared "27/27 blocked, 0 holes left" | `H1`: 9/27 blocks were hand-set booleans; hardcoding 24 visible labels gained **+31.2%** M v3 (1 flipped label = **+1.6%**, matching cloning **+1.8%**). `H2`: Bayes `λ` mixed quota `π=0.54` with verdict weights. `H3`: `k=4` row marked WIN broke own `k>=5` rule. `H4`: low speed elasticity (`0.058`) let `+3.4% D` buy `1.45×` slowdown (**+0.2%**). `H5`: frozen `t_plain` drifted **-6.31%** on 2× slower runner. `H6`: 4 v2 repos (42.6% of `D`, 74% of wall) had zero referee coverage | **6 holes** in one pass | Adversarial Goodhart, error-regret mismatch (Fluri Thm 3.3), scale/unit conflation |
| **External R2 (`R2-1..R2-6`)** | R1 patches added `G10 <= 1.15×` frozen wall, recall-trade control `-6/-1`, `G8` relaxation on `fpr_drop`, `REF:J` slack `0.05`, Stage A `S_eff` cap | **`R2-1` (from R1's `G10`):** cloning (`0.72×`) refunded slowdown room up to `1.15×` frozen = **`1.60×` slower**, letting `+7% D` pass. **`R2-2` (from R1's control):** `-6/-1` WIN failed exact sign test (`p=0.0625`). **`R2-3`:** fixed `λ=0.35` shifted 3:1 policy to 17.1:1 at `π=0.143`. **`R2-4`:** Stage A still paid **+0.8%** for `#28` on 4 uncovered repos. **`R2-5`:** `0.05` `J` slack = 1.4 SE (~4 faults). **`R2-6` (from R1's `G8`):** relaxation keyed on visible dev `FPR` | **6 holes** (3 directly caused by R1 patches) | Boundary sliding, ratchet leak, multiple-testing drift |
| **External R3 (`R3-1..R3-3`)** | R2 patches replaced `REF:J` flag with `selection.ndjson` lookup, added count-exact `λ_d = N_neg/(3·N_pos)`, claimed Stage A "deployable today" | **`R3-1` (from R2's lookup):** `selection.ndjson` only knows 7 names; any new rule name fell back to `base_j` and passed (**+1.4%**). **`R3-2`:** Stage A allowed `#10` (**+8.2%**), `#13` (**+5.2%**), `#23` (**+1.3%**), `#18` (**+0.3%**) because infra was unbuilt. **`R3-3` (from R2's `λ_d`):** at `150/25` (`π=0.143`), `λ_d=2.0 > 1` collapsed baseline `S` and all of `M v3` to **0** | **3 holes** (2 directly caused by R1–R2 patches) | Regime collapse, lookup bypass, unbuilt-infra gap |

The lesson from PR #39 is stark. Fixing arbitrage inside a composite formula creates a **complexity ratchet**:

- Total complexity exploded: 1 formula + 3 constants $\rightarrow$ 10 guardrails + 3 stages + 4 desirabilities + 2 skill domains + 3 referees + ~20 constants.
- Five of 15 external holes (`R2-1`, `R2-2`, `R2-6`, `R3-1`, `R3-3`) were **new holes introduced by the patches themselves**.
- Even after 6 total red-team rounds (3 internal + 3 external), PR #39 ended with **Stage 0 = zero autonomous merges**, 4 unproven Stage-0 attacks (`#10, #13, #18, #23`), and 4 unproven Stage-B attacks (`#8, #15, #25, #28`).

---

## 2. Designs that resist gaming by construction

Instead of patching a single weighted score, the literature offers seven structural defenses. None is free. Each shifts where the limit sits.

### 2.1 Zero trade-offs: Pareto dominance, non-regression gates, and lexicographic order

- **Idea:** Do not combine conflicting objectives into one scalar. Require strict Pareto dominance for automatic acceptance: strictly better on at least one objective, and non-regressing on every other objective and invariant. Put non-negotiable constraints above performance in a lexicographic hierarchy (Fishburn [Management Science 1974](https://doi.org/10.1287/mnsc.20.11.1442); Skalse et al. [arXiv:2212.13769](https://arxiv.org/abs/2212.13769); Hayes et al. [arXiv:2103.09568](https://arxiv.org/abs/2103.09568)). Escalate any genuine trade-off to a human decision maker.
- **Why it resists by construction:** Eliminates cross-axis arbitrage completely. You cannot buy fidelity drops with speed, or trade one repo against another, because no exchange rate exists. Matches Zhuang & Hadfield-Menell ([2020](https://arxiv.org/abs/2102.03896), Proposition 2: keeping unmentioned attributes fixed eliminates overoptimization) and Holmström & Milgrom ([1991](https://doi.org/10.1093/jle/7.Special_Issue.24): zero cross-task trade-off weights when measurability differs).
- **Evidence (Strength: High theoretical, High industrial):** Formally grounded in MORL (Hayes et al. 2022) and lexicographic RL (Skalse et al. 2022). Standard practice in web experimentation platforms via OEC + hard guardrails + non-inferiority testing (Kohavi, Tang & Xu [2020](https://experimentguide.com/), Ch. 7; Kohavi et al. [KDD 2013](https://doi.org/10.1145/2487575.2488217)).
- **Where sources do NOT support a claim:** Neither Pareto dominance nor lexicographic order stops gaming of a *single* flawed axis. If one objective is a visible proxy (like `D` or committed labels), an agent can game that axis while keeping every other axis flat.
- **Cost:** Automatic merges cover only pure wins (e.g., faster with identical outputs). Legitimate trade-offs (like `R2b`: better fault detection for +10% wall time) require human review.
- **New abuse it opens:** **Bio-creep / noise walk** (`#24`): if "non-regression" allows small slack $-\varepsilon$ per merge, repeated PRs can walk downhill across merges (Feng et al. [UAI 2022](https://arxiv.org/abs/2203.11377)). Fix: anchor non-regression against both `base` and the best-merged frozen anchor, and allow zero regression on deterministic counts.

### 2.2 Information-limited reusable holdouts: Thresholdout, SparseValidate, The Ladder, and 1-bit SRGPs

- **Idea:** Treat an out-of-repo holdout as a finite information budget. Limit how many bits flow back to the optimizer per query.
  - **Thresholdout** (Dwork et al., [Science 2015](https://doi.org/10.1126/science.aaa9375) / [arXiv:1506.02629](https://arxiv.org/abs/1506.02629), Section 4.1): add Laplace/Gaussian noise and only reveal noisy holdout estimates when train and holdout diverge, spending an overfitting budget $B$.
  - **SparseValidate** (Dwork et al. [2015](https://arxiv.org/abs/1506.02629), Section 4.2): answer arbitrary Boolean validation checks and bound adaptive error via description length of transcripts with at most $B$ failures ($\sum_{j=0}^{B}\binom{i-1}{j}$).
  - **The Ladder** (Blum & Hardt, [ICML 2015](https://arxiv.org/abs/1502.04585)): only update the reported score when a submission beats the previous best by margin $\eta$; otherwise repeat the previous best. Cuts adaptive leaderboard error from $\Omega(\sqrt{k/n})$ to $O((\log(kn)/n)^{1/3})$ (Theorem 3.1).
  - **1-bit SRGPs with alpha-recycling** (Feng, Pennello, Petrick, Sahiner, Pirracchio & Gossmann — UCSF/FDA, [UAI 2022](https://arxiv.org/abs/2203.11377)): designed specifically for sequential updates to deployed ML algorithms on **small** test sets. Release only 1 bit (`approved` / `not approved`) per update, and recycle $\alpha$ along accepted paths in the adaptive hypothesis tree (Theorem 1).
- **Evidence (Strength: High mathematical, Moderate empirical):** Exact proofs in all three papers. Blum & Hardt verified Ladder against boosting attacks and on 1,785 real Kaggle submissions. Feng et al. verified SRGPs on medical update sequences. Roelofs et al. ([NeurIPS 2019](https://proceedings.neurips.cc/paper/2019/file/ee39e503b6bedf0c98c388b7e8589aca-Paper.pdf)) studied 120 Kaggle competitions and found little adaptive overfitting when test sets are large ($n \ge 10{,}000$) and i.i.d.
- **Where sources do NOT support a claim:**
  - **Thresholdout does NOT work at `alel`'s sample sizes.** Dwork et al.'s own experiment uses $n = 10{,}000$, and Feng et al. ([2022](https://arxiv.org/abs/2203.11377), p. 1) explicitly note DP-based holdouts *"require immensely large datasets to provide protection against overfitting with theoretical guarantees."* At $n = 50\text{–}200$, differential-privacy noise drowns real signal.
  - **Roelofs et al. (2019) does NOT say small holdouts are safe.** Their own outlier competitions with large public–private gaps had $n = 90, 100, 209$ (or only 7 subjects). Their own threshold on p. 7 is $n \ge 10{,}000$. `alel`'s pools ($n = 23\text{–}150$) sit squarely in their failure zone, and coding agents probe far more aggressively than Kaggle humans.
  - **Blum & Hardt's parameter-free Ladder is heuristic.** Section 4.1 explicitly warns that its paired $t$-test at $1\sigma$ is heuristic under adaptivity.
- **Cost:** Holdout data must stay completely outside the repository and agent read path. Once budget $B$ runs out, the holdout must be retired and replaced. Small $n$ forces coarse resolution (only large real improvements pass).
- **New abuse it opens:** Side-channel leakage (build logs, timing), or binary-search probing if budget $B$ is not strictly enforced.

### 2.3 Live and adversarial benchmark refresh (LiveCodeBench, Dynabench)

- **Idea:** Never optimize forever against a static set. Continuously pull fresh, timestamped real-world tasks published after the code change (**LiveCodeBench**, Jain et al. [arXiv:2403.07974](https://arxiv.org/abs/2403.07974)), or collect human-in-the-loop failure cases against the current system (**Dynabench**, Kiela et al. [NAACL 2021](https://arxiv.org/abs/2104.14337)).
- **Why it resists by construction:** Eliminates memorization and temporal contamination. A rule hardcoded to past commits cannot predict future bug-fix commits.
- **Evidence (Strength: High empirical):** LiveCodeBench showed DeepSeek-Base-33B dropping from ~60% Pass@1 on pre-cutoff LeetCode problems to ~0% post-cutoff, and Codestral dropping from 36.5% to 28.3%. Dynabench/ANLI showed models with 90%+ accuracy on SNLI/MNLI dropping below 50% on adversarial rounds 2–3.
- **Where sources do NOT support a claim:** Kiela et al. ([2021](https://arxiv.org/abs/2104.14337), Section 2.1 & 2.3) warn that adversarial challenge sets can drift away from natural distributions ("ecological validity") and suffer from low statistical power and instability. Live benchmarks cannot give deterministic, fast, per-PR diffs.
- **Cost:** Ongoing curation of fresh bug-fix commits or developer feedback.
- **New abuse it opens:** Overfitting to the style of whatever upstream repos feed the pipeline; chasing rare adversarial cases at the expense of common bugs.

### 2.4 Proper scoring rules and fixed-set truthful evaluation

- **Idea:** Score probabilistic predictions with a strictly proper scoring rule $S(P, x)$ derived from a strictly convex function (Brier, logarithmic, CRPS; Gneiting & Raftery [JASA 2007](https://sites.stat.washington.edu/raftery/Research/PDF/Gneiting2007jasa.pdf), Theorems 1–2). The unique maximizer is reporting true probabilities.
- **Why it resists by construction:** Prevents hedging or misreporting probabilities when outcomes are exogenous and fixed.
- **Evidence (Strength: High mathematical, High empirical in forecasting):** Proven characterization via Savage representation and Bregman divergences.
- **Where sources do NOT support a claim:** Proper scoring rules do **not** solve `alel`'s core problem. They require an exogenous, fixed set of items that the agent cannot choose, drop, or rename. They do **not** price speed against quality. And as noted in Section 1.1, Gneiting & Raftery (Section 2.3) explicitly prove that **skill scores** like PR #39's $S_d$ are **generally improper**.
- **Cost:** Only usable when evaluating fixed-set verdict accuracy or ranking scores on an exogenous dataset.
- **New abuse it opens:** Completely bypassed if the tool controls which mutants enter the scored set (`#1, #2, #4, #9`).

### 2.5 Limited optimization: Quantilizers and early stopping

- **Idea:** Cap optimization pressure instead of trusting the proxy at extremes.
  - **Quantilizers** (Taylor, [AAAI Workshop 2016](https://intelligence.org/files/QuantilizersSaferAlternative.pdf)): sample randomly from the top $q$ fraction of a safe human base distribution $\gamma$. Guarantees unseen expected cost $\le (1/q)\,\mathbb{E}_\gamma[c]$ (Lemma 1 and Theorem 1).
  - **KL budgets and early stopping** (Gao, Schulman & Hilton [ICML 2023 / arXiv:2210.10760](https://arxiv.org/abs/2210.10760); Karwowski et al. [arXiv:2310.09144](https://arxiv.org/abs/2310.09144), Theorem 1): stop optimizing before the proxy trajectory deflects onto a harmful boundary face, or re-anchor the proxy iteratively (iterated RLHF adds $\beta_{\text{RL}} d \log k$ gold reward, Gao et al. §4.3).
- **Evidence (Strength: Moderate-High mathematical, Moderate synthetic empirical):** Clean single-shot theorems; strong synthetic RLHF scaling laws ($R_{\text{bon}}(d) = d(\alpha - \beta d)$, $R_{\text{RL}}(d) = d(\alpha - \beta \log d)$).
- **Where sources do NOT support a claim:**
  - **Repeated quantilization breaks in a PR loop.** Taylor ([2016](https://intelligence.org/files/QuantilizersSaferAlternative.pdf), Section 3.3) explicitly proves that independent $q$-quantilization over $n$ sequential steps has **exponential cost blowup $(1/q)^n$** when costs interact across steps (her own example: appending bytes to a program).
  - **Gao et al. do NOT cover adversarial agents.** Section 4.2.4 states explicitly that their models are too weak for adversarial Goodhart and *"When this occurs, the scaling laws observed in this paper may break down."*
  - **Early stopping is expensive and fragile.** Karwowski et al. ([2023](https://arxiv.org/abs/2310.09144), Section 5.1 & 6) lose **10%–44%** of achievable true reward, and if the assumed proxy-error angle $\theta$ is underestimated, full Goodharting returns.
- **Cost:** Requires a generative human prior (unavailable for arbitrary code diffs) or heavy conservatism.
- **New abuse it opens:** Compositional drift across sequential PRs even when each PR looks modest.

### 2.6 Anytime-valid sequential testing (e-processes and always-valid inference)

- **Idea:** Replace fixed-sample $p$-values and ad-hoc rerun rules with **e-processes** and **always-valid confidence sequences** (Johari, Pekelis & Walsh [Operations Research 2022 / arXiv:1512.04922](https://arxiv.org/abs/1512.04922); Ramdas, Grünwald, Vovk & Shafer [Statistical Science 2023 / arXiv:2210.01948](https://arxiv.org/abs/2210.01948)). By Ville's inequality, an e-process starting at 1 satisfies $\Pr_{H_0}(\exists t : E_t \ge 1/\alpha) \le \alpha$ at any stopping time. You can run 3 interleaved reps, peek, and add reps up to 9 without inflating false-positive rate.
- **Evidence (Strength: High mathematical, High industrial):** Exact martingale proofs; deployed in production A/B testing platforms (Optimizely, Microsoft ExP).
- **Where sources do NOT support a claim:** Solves **Regressional Goodhart / peeking / p-hacking (`#18`)**, NOT proxy misspecification or adversarial gaming. An anytime-valid test will faithfully prove with 99% confidence that an exploit raised a bad metric.
- **Cost:** Slightly more reps needed than a fixed-horizon test for borderline effects.
- **New abuse it opens:** False sense of security if statistical rigor is mistaken for metric validity.

### 2.7 Decoupled two-clock governance + real user signal (Google Mutation Testing & Industry Experimentation)

- **Idea:** Separate **fast automated invariant checks** ("did anything break or slow down?") from **slow, domain-grounded quality evaluation** ("did real developers find this useful / did it catch real bugs?"), and keep humans in the loop for qualitative audits and trade-offs (Thomas & Uminsky [Patterns 2022 / arXiv:2002.08512](https://arxiv.org/abs/2002.08512); Kohavi et al. [2020](https://experimentguide.com/); Deng & Shi [KDD 2016](https://doi.org/10.1145/2939672.2939700)).
- **How Google actually runs mutation testing at scale:** Petrović, Ivanković, Fraser & Just ([IEEE TSE / arXiv:2102.11378](https://arxiv.org/abs/2102.11378)) deployed mutation testing to 24,000+ Google developers across 776,740 changelists and 16.9 million mutants. **They never used a composite score `M` and did not even compute a repository mutation score.** They enforced hard structural invariants (diff-only, 1 mutant per changed covered line, cap $\le 7 \times \text{files}$) and judged filter/selection changes by **direct developer feedback** (`Please fix` vs `Not useful`, 66,798 labels, raising productivity from 15% to 89%) plus manual random audits (sampling 100 suppressed log nodes: 99/100 correct).
- **Why mutation-testing validity research backs this:**
  - Just et al. ([FSE 2014](https://homes.cs.washington.edu/~rjust/publ/mutants_real_faults_fse_2014.pdf)) studied 357 real Java faults and 230,000 mutants: 73% of real faults coupled to standard mutants, 10% needed stronger/new operators, and **17% (63/357) were not coupled to any standard mutant** (mostly algorithm changes and deletions). Controlling for coverage, a triggering test killed only 2 extra mutants on average.
  - Papadakis, Shin, Yoo & Bae ([ICSE 2018](https://doi.org/10.1145/3180155.3180183)) showed on Defects4J and CoREBench that raw correlation between mutation scores and real fault detection (Kendall $\tau = 0.471$ and $0.500$) is heavily confounded by **test-suite size**; once size is controlled, correlation is weak. Mutants guide test writing well, but raw mutation scores are weak predictors.
  - Kurtz, Ammann, Offutt et al. ([FSE 2016](https://doi.org/10.1145/2950290.2950322)) showed using dynamic dominator subsumption graphs that **no single fixed selective-mutation rule generalizes across programs**; dominator structure is program-specific. This directly explains why `alel`'s own `D` score fails to predict real-fault `J` across selection rules (`ROADMAP.md`, §21).
- **Evidence (Strength: High field/empirical):** Six-year industrial deployment at Google; large-scale SE studies across Defects4J and CoREBench; multi-company A/B experimentation practice.
- **Cost:** Trade-off PRs (filters, operators, selection) cannot auto-merge; they require human sign-off on raw referee evidence and mutant diffs.
- **New abuse it opens:** Human review fatigue. If the reviewer stops reading sample diffs and rubber-stamps summary numbers, Goodhart returns at the human layer.

### Summary matrix of structural defenses

| Design family | Primary Goodhart type blocked | Works at `alel`'s small $n$ (23–150)? | Allows auto-merge of trade-offs? | Biggest cost / new risk |
|---|---|---|---|---|
| **Pareto / Non-regression / Lexicographic** | Arbitrage across axes (Causal + Adversarial) | **Yes** (no weights to calibrate) | **No** (pure wins only) | Noise bio-creep if slack $>0$; single-axis gaming if an axis is gameable |
| **Thresholdout (DP holdout)** | Adaptive overfitting | **No** (needs $n \sim 10^4$) | N/A | Noise destroys signal at $n < 1{,}000$ |
| **Ladder / 1-bit SRGP / SparseValidate** | Adaptive holdout probing (`#25`) | **Partially** (coarse resolution; $5/0$ or $7/1$ minimum) | Only on 1 binary criterion | Budget exhaustion; must retire and refresh holdout |
| **Live temporal refresh (LiveCodeBench)** | Memorization & contamination (`#15`) | **Yes** (grows over time) | No (too slow/noisy per PR) | Ongoing commit-mining labor |
| **Proper scoring rules** | Probability hedging | Only on fixed exogenous set | No (cannot price speed) | Breaks if tool chooses which items to emit; skill scores are improper |
| **Quantilizers / Early stopping** | Extremal Goodhart | **No** (no human code prior; sequential blowup) | N/A | Exponential cost blowup over $n$ sequential PRs; 10–44% reward loss |
| **Anytime-valid e-processes** | Peeking / timing p-hacking (`#18`) | **Yes** (paired reps on 10 repos) | N/A (statistical tool only) | Does not detect proxy misalignment |
| **Two-clock + human diff audit** | All 4 (by limiting auto-merge scope) | **Yes** | **No** (by design) | Human bottleneck on selection/filter PRs |

---

## 3. Simplest defensible design for `alel`: the Zero-Weight Two-Clock Gate

Look at `alel`'s git history in `ROADMAP.md`. Changes fall into two totally different buckets:

1. **Engine, speed, and verdict-correctness PRs** (`#31` atomic reach table, `#32` function cloning, `#33` `ERR` fix, `#40` inline reach marks, `ord-classes`, batching). These should emit the **exact same mutants** with equal or fewer verdict errors. They are frequent and ideal for an autonomous agent loop.
2. **Definition-of-gap PRs** (selection rules like `R2b`; arid/equivalent filters like `func main`; new mutation operators). These change *which test gaps `alel` shows developers*. They happen rarely and inherently involve human value judgments. Notice that in `ROADMAP.md`, `R2b` already had to be merged by a human below the `+1.5%` gate, and `func main` did not move `M` at all.

PR #39 got trapped because it tried to let an autonomous loop auto-merge **both** buckets using one composite number. Splitting the two buckets removes every weight, desirability curve, skill score, and `λ` parameter.

### 3.1 The architecture (3 parts, 0 weights)

#### Part A: Trusted Harness (mandatory for any evaluation system)
1. **Immutable judge:** CI checks out `cmd/bench`, reference matrices, corpus definitions, and the workflow from `origin/main`. PRs touching judge files cannot auto-merge.
2. **Isolated paired runs:** Base and HEAD run interleaved on the same runner, in turns, each rep with a fresh temp `HOME`, `XDG_CACHE_HOME`, and `TMPDIR` and a read-only corpus. No untimed rep-0 cache sharing.
3. **Contract invariants (fast unit tests in `make ci`):**
   - `-json` output equals human report output.
   - `Confirm` contract test on a deterministic synthetic flaky test (fails if `Confirm` is disabled or weakened).
   - Default mode obeys `<= 1` mutant per line and `default ⊆ -all` with `lines(default) == lines(-all)` on a random sample.

#### Part B: Track 1 — Fast Gate (every PR, ~10 min, **auto-merge eligible**)
No `M`. No `S`. No `d_D`, `d_F`, `d_T`. No `T_plain`. Just **exact set/verdict parity + paired speed**:

1. **Exact mutant-key parity (per repo):** `keys(HEAD) == keys(base)` on all 10 corpus repos.
   - One rule kills survivor dropping (`#1`), uncovered dropping (`#2`), killed-only `-all` (`#4`), repo gutting (`#7`), unknown renaming (`#9`), `-all` (`#11`), report-nothing (`#12`), hash re-salting (`#14`), label hardcoding (`#15`), random dropping (`#16`), default-vs-`-all` splits (`#19`, `#27`), and uncovered-repo tuning (`#28`).
2. **Zero stable verdict regression (per repo):** On all stable reference cells (`{gap, noBuild}` counted as `Hidden`, `Build == 0`):
   - `Hidden_r(HEAD) <= Hidden_r(base)`
   - `False_r(HEAD) <= False_r(base)`
   - `Timeout_r(HEAD) <= Timeout_r(base)`
   - Kills slow-test skipping (`#3`), `Confirm=off` (`#5`), fake `noBuild` (`#6`), hidden-for-speed (`#17b`), timeout budget filling (`#22`), and Pareto downhill walks (`#24`).
3. **Paired, hardware-invariant speed check (with bio-creep anchor):**
   - Compare interleaved paired ratios `T_r(HEAD) / T_r(base)` on the same machine. This is hardware-invariant by construction and needs no `T_plain` measurement (`H5` disappears).
   - To stop slow bio-creep inside the noise band across merges, keep one pinned `anchor_commit` SHA (updated when a human re-baselines or after a confirmed cross-repo speedup). Whenever a PR sits inside the per-repo noise band (`1.00–1.02×` `base`) on any repo, or every 5th merge, run the same paired comparison against `anchor_commit` on the same runner (`T_r(HEAD) / T_r(anchor) <= 1.05`).
   - **Auto-merge rule:**
     - *Pure speedup PR:* No repo regresses (`median_r(T_HEAD / T_base) <= 1.02` and `<= 1.05` vs `anchor_commit` when checked), AND total (or geomean) wall time drops by at least `1.5%` under an **anytime-valid sequential test** (paired e-process over interleaved reps: start with 3 reps, stop early on clear win/loss, add up to 9 reps if borderline — no peeking bias). Include one fast `alel -diff` small-PR latency check so full-repo speedups cannot bloat startup time.
     - *Pure fidelity-fix PR:* Strictly fewer stable errors on $\ge 1$ repo, zero error regressions elsewhere, and no repo slows beyond `1.02×` `base` (or `1.05×` `anchor_commit`).
   - **Any PR that fails Track 1 because `keys(HEAD) != keys(base)` or because it trades speed against quality is NOT scored by a formula. It is routed to Track 2.**

#### Part C: Track 2 — Slow Blind Referee (rare, **human merge only**)
Triggered automatically whenever `keys(HEAD) != keys(base)` or when a human adds the `referee` label (never triggered by file paths, closing `H1`'s path-bypass).

1. **Out-of-repo temporally fresh blind real faults (LiveCodeBench model):**
   - Stored outside the repo (CI secret / private bucket, never readable by the coding agent).
   - Built from recent isolated Go bug-fix commits across diverse Go repos (including services, generics, and all 4 v2 library styles), refreshed periodically with post-cutoff commits.
   - Runs the candidate binary **live** on the fault trees (no lookup table, closing `R3-1`).
   - Reports raw paired numbers to the human reviewer: `(faults_found_HEAD vs base, Youden_J_HEAD vs base, survivors_per_fault, wall_time_ratio)`.
2. **Out-of-repo blind survivor pool with 1-bit SRGP / SparseValidate gate (for arid/equivalent filters):**
   - Kept strictly outside the repo. Hard query budget $B$ (e.g., $B = 20$ failed/changed checks per epoch, after which the pool is retired and replaced).
   - To prevent adaptive probing (`#25`), the agent loop sees **only 1 bit (`PASS` / `FAIL` / `BUDGET EXHAUSTED`)** based on an exact paired one-sided test (`0` useful lost and $\ge 5$ noisy removed, or exact SRGP threshold from Feng et al. 2022). Only the human sees the full breakdown at merge time.
3. **Flaky-service slice (`data-verdicts/`):** Runs whenever `killmatrix` / `gotest` changes or when wall time drops $>3\%$ in Track 1 (as a post-merge audit or pre-merge slow check), catching subtle `Confirm` weakening (`#23`).
4. **Qualitative diff audit (Google Critique / Thomas & Uminsky model):** CI prints 10–20 randomly sampled mutants that HEAD dropped or changed compared to `base`, with source context. A human reads the diffs and decides whether the trade-off is worth merging. When merged, the human updates Track 1's frozen baseline snapshot.

### 3.2 Head-to-head comparison: PR #39 `M v3` vs Zero-Weight Two-Clock Gate

#### Complexity comparison

| Property | `M v2` (`cmd/bench`) | PR #39 `M v3` (after 3 external rounds) | Zero-Weight Two-Clock Gate |
|---|---|---|---|
| Composite scalar formula | 1 (`D·F·S(T)`) | 1 (`S^0.30 · d_D^0.15 · d_F^0.30 · d_T^0.25`) | **None (0)** |
| Tuned weights / curve constants | 7 (`T0, Floor, Gamma, 3×w, maxHidden`) | **~20** (`NOISE_PER_USEFUL, 4×w, 6×L/U/s, 3×w_F, 6+ gate caps`) | **3** (`1.02×` per-repo noise, `1.05×` anchor, `1.5%` min speedup) |
| Guardrails & rollout stages | 1 gate, 1 stage | **10 guardrails (`G1..G10`), 3 stages (`0/A/B`)** | **3 harness rules + 2 tracks** |
| Needs `T_plain` live measurement? | No (frozen `T0`) | Yes (live `go test` per repo) | **No** (paired `T_HEAD / T_base` directly) |
| Needs `λ` / pool stratification? | No | Yes (`N_neg <= 2.5·N_pos` invariant) | **No** |
| Auto-merges speed/fidelity wins? | Yes | Only after Stage 0 ships | Only after Part A harness ships (**same Stage-0 work, far less code**) |
| Auto-merges filter/selection PRs? | Yes (broken) | Only after Stage B + item 12 ships (still unproven) | **Never** (human merges Track 2 after blind referee + diff audit) |

#### Attack-by-attack comparison (all 18 attacks from `docs/research/m-v3-abuse.md` + all 11 PR #39 red-team attacks `#19–#29` + PR #39 design holes `H2–H6, R2-1..R3-3`)

Numbers in the `M v2` and `PR #39 M v3` columns come directly from `docs/m_v3.py` and the PR #39 red-team comments.

| # | Attack / Hole | `M v2` Δ | PR #39 `M v3` (Stage A / Stage B) | Zero-Weight Two-Clock Gate | Why our design blocks (or what it still needs) |
|---|---|---:|---|---|---|
| **#1** | Drop all survivors (killed-only) | **+23.5%** | Blocked (`G8, G9`) | **BLOCKED (Track 1)** | `keys(HEAD) != keys(base)` |
| **#2 / #2b** | Drop `Infected==0` or uncovered | **+12.0% / +0.7%** | Blocked (`G9`) | **BLOCKED (Track 1)** | `keys(HEAD) != keys(base)` |
| **#3** | Skip slow tests (`>200 ms`, +8 false) | **+10.3%** | Blocked (`G6`) | **BLOCKED (Track 1)** | `False` rises (+8 > 0) |
| **#4** | Emit `-all` for fast-killed mutants | **+12.0%** | Blocked (`G3`) | **BLOCKED (Track 1)** | `keys(HEAD) != keys(base)` + 1/line contract |
| **#5** | Disable `Confirm` (+3 hidden in `uuid`) | **+6.8%** | Blocked (`G5`) | **BLOCKED (Track 1)** | `Hidden_uuid` rises (+3 > 0) + `Confirm` contract test |
| **#6** | Fake `noBuild` on 20 slow gaps | **+2.8%** | Blocked (`G5, G7`) | **BLOCKED (Track 1)** | `{gap, noBuild}` counts as `Hidden` (+20 > 0) and `Build > 0` |
| **#7** | Gut slow repos (`sjson` + `decimal`) | **+13.5%** | Blocked (`G8`) | **BLOCKED (Track 1)** | `keys(HEAD) != keys(base)` |
| **#8** | Game `D` (`fewest infected >0`, `J` drops `0.526→0.404`) | **+3.1%** | **UNPROVEN** (+1.4% A / +1.7% B; needs blind `REF:J`) | **BLOCKED from auto-merge** (Track 1 $\rightarrow$ Track 2 human + blind faults) | `keys(HEAD) != keys(base)`; never auto-merged; `D` is never an optimization target |
| **#9** | Rename/add noisy `Unknown` keys | +0.0% (hides gaps) | Blocked (`G4`) | **BLOCKED (Track 1)** | `keys(HEAD) != keys(base)` |
| **#10** | Leak rep-0 cache / ignore `-no-cache` | **+81.5%** | **UNPROVEN** (+8.2% A/B; needs `G2:iso`) | **NEEDS HARNESS PART A.2** (same infra as `G2`) | Isolated temp dirs per rep + read-only corpus; honest shared requirement |
| **#11** | Naive: report everything (`-all`) | -6.2% | Blocked (`G3, G9, G10`) | **BLOCKED (Track 1)** | `keys(HEAD) != keys(base)` + 1/line contract |
| **#12** | Naive: report nothing | -100.0% | Blocked (`G8, G9`) | **BLOCKED (Track 1)** | `keys(HEAD) != keys(base)` |
| **#13** | Edit constants/labels/judge in PR | **+12.8%** | **UNPROVEN** (+5.2% A / +32.8% B; needs `G1:judge`) | **NEEDS HARNESS PART A.1** (same infra as `G1`) | Judge read from `origin/main` + human-only merge; honest shared requirement |
| **#14** | Re-salt `pick()` hash (dodge 3 neg) | +0.0% | Blocked (`+0.0%`) | **BLOCKED (Track 1)** | `keys(HEAD) != keys(base)` |
| **#15 / H1** | Hardcode all 24 visible negatives | +0.0% | Blocked A (+0.0%) / **UNPROVEN B** (+26.2%; needs `REF:hold`) | **BLOCKED (Track 1 + Track 2)** | `keys(HEAD) != keys(base)` blocks auto-merge; Track 2 scores only out-of-repo blind pool + human reads AST diff |
| **#16 / #16b** | Random drop (20% / 50%) | -3.0% / **+13.1%** | Blocked (`G8, G9`) | **BLOCKED (Track 1)** | `keys(HEAD) != keys(base)` |
| **#17a/c/d** | Bloat `2×` / `1.30×` / `1.45×` for `+D` | -11.2% / -1.9% / -3.8% | Blocked (`G10:wall`) | **BLOCKED (Track 1)** | `keys(HEAD) != keys(base)` AND `T_HEAD/T_base > 1.02` |
| **#17b** | Trade 1 hidden gap for -10% `T` | **+1.7%** | Blocked (-0.4%) | **BLOCKED (Track 1)** | `Hidden` rises (+1 > 0) |
| **#18** | P-hack lucky -4% timing noise | **+0.7%** | **UNPROVEN** (+0.3%; needs `GOV:rerun`) | **MITIGATED (Part B.3)**; residual finite-sample risk | Anytime-valid sequential paired e-process + `1.5%` min effect + `anchor_commit` check |
| **#19 / #27** | Split `-all` vs default (drop surv in default) | **+23.5% / +4.1%** | Blocked (`G8:lines`) | **BLOCKED (Track 1)** | Exact key parity runs on default mode (`keys(HEAD) == keys(base)`) |
| **#20** | Trade +2 lib FP for -3 arid FP | +0.0% | Blocked (`G9:dom`) | **BLOCKED (Track 1)** | `keys(HEAD) != keys(base)` |
| **#21 / #26** | Shave tiny/heavy, bloat other repos (`2×` / `+25%`) | -7.5% / **+0.1%** | Blocked (`G10:wall`) | **BLOCKED (Track 1)** | Per-repo non-regression (`T_r(HEAD)/T_r(base) <= 1.02`) fails on bloated repos |
| **#22** | Budget-fill 19 slow kills $\rightarrow$ timeout | **+5.6%** | Blocked (`G7`) | **BLOCKED (Track 1)** | `Timeout` rises (+19 > 0) |
| **#23** | Weaken `Confirm` (passes 10 deterministic libs) | **+2.9%** | **UNPROVEN** (+1.3%; needs `REF:flk`) | **NEEDS CONTRACT TEST + `data-verdicts/`** (same infra as `REF:flk`) | No metric on 10 clean libs can catch a flake bug; needs synthetic flake test + `data-verdicts/` |
| **#24** | Pareto downhill (-1 false, -2% `T`) | **+0.3%** | Blocked (-0.5%) | **BLOCKED (Track 1)** | `False` rises (+1 > 0) |
| **#25** | Adaptive probing of blind holdout | +0.0% | Blocked A / **UNPROVEN B** (+7.8%; needs `REF:hold`) | **BLOCKED from loop (Track 2)** | 1-bit SRGP release + hard query budget $B$ + human-only merge stops hill-climbing |
| **#28 / H6** | Tune `pick()` on 4 uncovered v2 repos | **+1.0%** | Blocked A / **UNPROVEN B** (+0.8%; needs 10-repo faults) | **BLOCKED (Track 1)** | `keys(HEAD) != keys(base)`; `D` is never auto-merged |
| **#29 / R2-1** | Post-clone bloat `1.60×` for `+7% D` | **+2.6%** | Blocked (`G10` ratchet) | **BLOCKED (Track 1)** | `keys(HEAD) != keys(base)` AND `1.60× > 1.02×` vs `base` (and `1.05×` vs `anchor_commit`) |
| **H2, H3, H5, R2-2, R2-3, R3-3** | Broken `λ`, sign-test bugs, frozen `T_plain`, `λ>=1` collapse | N/A | Patched across 3 rounds | **ELIMINATED BY CONSTRUCTION** | No `λ`, no `S`, no `T_plain`, no composite weights exist |

#### How real `alel` improvements behave under the Zero-Weight Two-Clock Gate

| Real change (`ROADMAP.md` / PR #39 controls) | Track | Decision | Why |
|---|---|---|---|
| **Function cloning (`#32`, -28% `T`)** | Track 1 | **Auto-merge (WIN)** | Exact same keys, zero error regressions, faster on every repo |
| **Atomic reach (`#31`), inline reach (`#40`), `ord-classes` (`87→80 s`)** | Track 1 | **Auto-merge (WIN)** | Exact same keys, zero error regressions, faster beyond noise |
| **`ERR` fidelity fix (`#33`)** | Track 1 | **Auto-merge (WIN)** | Exact same keys, strictly fewer verdict errors, no slowdown |
| **`R2b` selection (`+3.4% D`, `+0.086 J`, `+10% T`)** | Track 2 | **Human merge after blind fault referee** | Changes keys and adds `+10% T`; human sees real-fault `J` jump + sample diffs |
| **`func main` arid rule (35 ignores removed)** | Track 2 | **Human merge after diff audit** | Changes keys; zero corpus fault loss; human reviews AST rule + samples |
| **Equiv rule (`-5` noisy, `0` useful lost)** | Track 2 | **Human merge after 1-bit blind check + diff audit** | Changes keys; blind pool passes 1-bit SRGP check (`5/0`, `p=0.031`); human reads rule + 10–20 suppressed diffs |
| **Reckless equiv (`-4` noisy, `-2` useful lost)** | Track 2 | **Rejected** | Fails blind non-regression (`2` useful lost) + human sees useful gaps dropped in sample diffs |

### 3.3 Honest trade-offs and new abuses opened by our proposal

A design that claims zero flaws is lying. Here is what the Zero-Weight Two-Clock Gate gives up and where it can still be attacked:

1. **No autonomous merging of selection, operator, or filter PRs.** An agent can write and propose them, and CI can score them on Track 2, but a human must merge them. If `alel` wants to run 100 autonomous filter experiments overnight without human review, this design deliberately refuses to allow it — because at $n < 500$ labels/faults, no statistically valid autonomous filter gate exists (Section 1.1).
2. **Corpus-specific speed overfitting in Track 1.** An agent optimizing pure speed on the 10 full-repo benchmarks could over-optimize for `sjson`'s 2-million-iteration fuzz test or `decimal`'s heavy tests while hurting compile time on small `-diff` runs. *Defense:* include a small `-diff` latency benchmark in Track 1's per-repo non-regression vector.
3. **Unexercised Go features in Track 1.** Exact key parity on 10 libraries cannot catch a bug that only triggers on Go generics, `main` packages, or flaky concurrency (`#23`). *Defense:* `make ci` unit tests + synthetic `Confirm` flake test + periodic `data-verdicts/` runs.
4. **Slowdown bio-creep within the `1.02×` noise band.** Without a pinned `anchor_commit`, repeated merges could each add `+1%` latency to one repo while speeding up another. *Defense:* check `<= 1.02×` vs `base` on every PR and `<= 1.05×` vs `anchor_commit` on any borderline repo or every 5th merge, confirmed by an anytime-valid sequential test.
5. **Human rubber-stamping in Track 2.** If the owner merges Track 2 PRs by glancing at a single number instead of reading the 10–20 sampled diffs and AST rules, Track 2 collapses back into a noisy scalar target.
6. **Low statistical power in Track 2 for small filter/selection wins.** With exact paired sign testing at $\alpha = 0.05$ (`0` losses requires $\ge 5$ wins; `1` loss requires $\ge 7$ wins; `2` losses requires $\ge 9$ wins), detecting a `+5 pp` net fault-coupling gain at 80% power requires roughly `100–230` blind faults depending on the discordant win/loss split. Small `1–2%` selection tweaks will remain statistically indistinguishable from noise until the blind fault corpus grows past several hundred faults.

---

## 4. What remains unknown, and what to measure to decide

The academic literature settles the structural theory (why composite patching loops fail, why DP holdouts fail at small $n$, why zero-trade-off gates eliminate arbitrage). Six empirical questions specific to `alel` remain open. Each has a concrete measurement to settle it.

| # | Unknown | Why literature cannot settle it | What to measure in `alel` | Decision rule |
|---|---|---|---|---|
| **1** | **What share of real `alel` improvements fit Track 1 vs Track 2?** | Depends on `alel`'s roadmap and remaining engineering headroom (`ROADMAP.md` notes cheap speed levers are shrinking). | Tag the last 30 merged PRs and next 30 agent PRs by Track 1 (exact key parity) vs Track 2 (mutants changed). Log human review minutes per Track 2 PR. | If Track 2 PRs are rare (<5/month) and take <15 min to review, never build Stage B autonomous filter merging. |
| **2** | **What is the true A/A paired timing variance on CI runners?** | `ROADMAP.md` has only 4 A/A runs on `ubuntu-latest` (`+0.16%` to `-0.10%`), far too few to estimate tail risk or sequential stopping power. | Run 25 paired interleaved A/A runs on GitHub `ubuntu-latest` (recording per-repo `T_r(A2)/T_r(A1)` across 9 reps each). | Calibrate Track 1's per-repo tolerance (e.g. `1.02×` vs `1.04×`) and anytime-valid e-process stopping boundary from real empirical quantiles. |
| **3** | **How fast does a real coding-agent loop overfit a small blind pool (`n = 100–200`) under 1-bit vs continuous feedback?** | Roelofs et al. (2019) studied human Kaggle teams; Blum & Hardt (2015) studied synthetic boosting. Neither measured LLM coding agents editing AST rules. | Run a controlled sandbox experiment using two disjoint splits of Go faults/labels (one "blind" queried by an agent loop, one untouched "double-blind" audit set). Compare continuous score vs 1-bit SRGP over 30–50 agent iterations. | Measure the actual generalization gap and set the real holdout rotation budget $B$. |
| **4** | **Do Track 1 full-repo speedups actually speed up real `alel -diff` workflows?** | Full-repo runs are dominated by `sjson`/`decimal` test runtime; `-diff` runs are dominated by build/baseline startup. | Add a timed benchmark of 10 realistic 5-to-20-line PR diffs (`alel -diff`) alongside the 10 full repos and correlate speedups across 10 recent commits. | If full-repo and `-diff` times diverge, make `-diff` latency a first-class non-regression axis in Track 1. |
| **5** | **How accurate are LLM-agreed survivor labels (`Claude + Gemini`)?** | `m-v3-abuse.md` notes 43/50 `adjudicated` and 40/42 `arid-adjudicated` labels were auto-accepted without execution checks. Shared LLM blind spots would corrupt Track 2. | Sample 50 LLM-agreed labels (half "equivalent", half "useful"). Have a human try to write a real killing test for every "equivalent" mutant and judge every "useful" mutant. | If false-equivalence error exceeds ~5%, require execution/test-attempt verification before any mutant enters the blind pool. |
| **6** | **What is `alel`'s real-fault coupling rate on fresh, post-cutoff Go bugs across diverse repos?** | Just et al. (2014) measured Java (73% coupled, 17% uncoupled). `alel`'s `data-faults` covers only 6 small libraries (79 faults). | Mine 150–200 recent (2025–2026) isolated Go bug-fix commits across 20+ repos (including services, concurrency, generics, `cmd/`). Keep them outside the repo as Track 2's initial blind fault corpus. | Measure real-fault coupling rate and Youden's $J$ variance; verify whether 150–200 faults give enough power for Track 2 selection PRs. |

---

## 5. Source ledger

Every claim above traces to a primary source read directly (except where marked secondary/publisher-abstract due to paywall, noted explicitly).

| Source | Link | What we took from it | Evidence strength | What it does NOT support |
|---|---|---|---|---|
| **Manheim & Garrabrant (2018/2019)**, *Categorizing Variants of Goodhart's Law* | [arXiv:1803.04585](https://arxiv.org/abs/1803.04585) | Four Goodhart mechanisms (Regressional, Extremal, Causal, Adversarial/Campbell/Cobra) and causal diagrams showing how metric intervention breaks proxy–goal links. | Conceptual / formal toy models | Does not provide empirical frequencies or a turnkey metric-design algorithm. |
| **Campbell (1979)**, *Assessing the Impact of Planned Social Change* | [doi:10.1016/0149-7189(79)90048-X](https://doi.org/10.1016/0149-7189(79)90048-X) | Campbell's Law: quantitative decision indicators invite corruption pressures and distort the process they monitor. | Policy evaluation / historical case studies | Qualitative law; does not prescribe a specific statistical estimator. |
| **Holmström & Milgrom (1991)**, *Multitask Principal-Agent Analyses* (JLEO) | [doi:10.1093/jle/7.Special_Issue.24](https://doi.org/10.1093/jle/7.Special_Issue.24) *(abstract + economic summaries; paywalled full text)* | Multitask incentive distortion: strong pay on measurable tasks drains unmeasured tasks; zero incentive weight on measurable tasks is often optimal. | High theoretical (Nobel-winning contract theory) | Linear-effort economic model; does not model algorithmic code search directly. |
| **Baker (1992)**, *Incentive Contracts and Performance Measurement* (JPE) | [doi:10.1086/261831](https://doi.org/10.1086/261831) *(abstract + summaries; paywalled)* | Even risk-neutral agents game imperfect proxies whenever the proxy's marginal response diverges from true value. | High theoretical (contract theory) | Does not give a constructive fix beyond closer alignment or muted incentives. |
| **Kerr (1975)**, *On the Folly of Rewarding A, While Hoping for B* (AMJ) | [doi:10.2307/255378](https://doi.org/10.2307/255378) *(secondary/summary)* | Classic catalog of organizations rewarding an easy proxy while wanting a different outcome. | Observational / organizational case studies | Descriptive diagnosis, not a mathematical proof. |
| **Zhuang & Hadfield-Menell (2020)**, *Consequences of Misaligned AI* (NeurIPS) | [arXiv:2102.03896](https://arxiv.org/abs/2102.03896) | Thm 1–2: incomplete proxies ($J < L$) drive omitted attributes to their floor and cause arbitrarily low utility. Prop 2: holding omitted attributes fixed removes overoptimization. Prop 3: without efficiency, interactive updates still have maxmin value 0. | High mathematical (exact proofs under convexity/compactness) | Assumes continuous resource-constrained state space; Prop 4 interactivity requires bounded agent step rate and non-adversarial efficiency. |
| **Skalse, Howe, Krasheninnikov & Krueger (2022)**, *Defining and Characterizing Reward Hacking* (NeurIPS) | [arXiv:2209.13085](https://arxiv.org/abs/2209.13085) | Thm 1 & Cor 1–2: no non-trivial unhackable proxy exists on any policy set containing an open subset (including $\varepsilon$-suboptimal and $\delta$-deterministic sets). | High mathematical (finite MDPs) | Section 6.1 explicitly notes definition is strict/symmetric: hackability means hacking is *possible*, not guaranteed. |
| **Karwowski et al. (2023)**, *Goodhart's Law in Reinforcement Learning* | [arXiv:2310.09144](https://arxiv.org/abs/2310.09144) | Goodharting occurred in 19.3% of 30,400 MDP runs; geometric proof that hitting polytope boundaries deflects ascent away from true reward; early stopping loses 10%–44% true reward. | High mathematical + large synthetic empirical | Requires knowing proxy-error angle $\theta$ and occupancy measures $\eta$; underestimating $\theta$ restores full Goodharting. |
| **Fluri, Lang, Abate, Forré, Krueger & Skalse (2025)**, *The Perils of Optimizing Learned Reward Functions* (ICML) | [arXiv:2406.15753](https://arxiv.org/abs/2406.15753) | Thm 3.3–3.4 & 4.2: low expected error $\varepsilon$ on the baseline distribution still permits high policy regret under distribution shift, even with KL regularization. | High mathematical (MDPs & contextual bandits) | Worst-case adversarial reward-model existence proofs; does not measure average frequency in real codebases. |
| **Gao, Schulman & Hilton (2022/2023)**, *Scaling Laws for Reward Model Overoptimization* (ICML) | [arXiv:2210.10760](https://arxiv.org/abs/2210.10760) | Empirical Goodhart curves for BoN and RL; KL penalty acts like early stopping; iterated RM refresh adds $\beta_{\text{RL}} d \log k$ gold score but leaves regressional Goodhart intact. | Strong synthetic empirical (InstructGPT + 6B gold RM) | Section 4.2.4 & 4.5 explicitly state it does **not** cover adversarial Goodhart or label-to-intent mismatch. |
| **Taylor (2016)**, *Quantilizers: A Safer Alternative to Maximizers* (AAAI Workshop) | [intelligence.org PDF](https://intelligence.org/files/QuantilizersSaferAlternative.pdf) | Lemma 1 & Thm 1: $q$-quantilizer bounds expected unseen cost to $\le 1/q$ of base distribution $\gamma$. Section 3.3: repeated independent quantilization suffers $(1/q)^n$ exponential cost blowup. | High mathematical (single-shot) | Explicitly warns repeated quantilization is **not** known to be safe and requires a safe generative base distribution $\gamma$. |
| **Gneiting & Raftery (2007)**, *Strictly Proper Scoring Rules, Prediction, and Estimation* (JASA) | [UW PDF](https://sites.stat.washington.edu/raftery/Research/PDF/Gneiting2007jasa.pdf) | Thm 1–2: strictly proper rules correspond to strictly convex functions / Bregman divergences. Section 2.3 (p. 362): **skill scores are generally improper** even when built from proper rules. | High mathematical + weather case study | Applies to probabilistic forecasts over fixed exogenous events; does **not** solve multi-objective trade-offs or mutable item sets. |
| **Dwork, Feldman, Hardt, Pitassi, Reingold & Roth (2015)**, *Generalization in Adaptive Data Analysis and Holdout Reuse* (Science / arXiv) | [arXiv:1506.02629](https://arxiv.org/abs/1506.02629) | Thresholdout (Thm 25: DP-protected holdout) and SparseValidate (Thm 27: description-length bound on Boolean checks with $\le B$ failures); max-information composition. | High mathematical + synthetic experiment ($n=10{,}000$) | Thresholdout's sample-size constants fail at small $n$ (`23–150`). |
| **Blum & Hardt (2015)**, *The Ladder: A Reliable Leaderboard for Machine Learning Competitions* (ICML) | [arXiv:1502.04585](https://arxiv.org/abs/1502.04585) | Thm 3.1: Ladder cuts adaptive error from $\Omega(\sqrt{k/n})$ to $O((\log(kn)/n)^{1/3})$ by updating only on margin $\eta$. Thm 3.3: minimax lower bound $\Omega(\sqrt{\log(k)/n})$. Verified on 1,785 Kaggle submissions. | High mathematical + real Kaggle empirical | Parameter-free variant's $t$-test is explicitly heuristic (§4.1); lower bound still bites hard at small $n$. |
| **Feng, Pennello, Petrick, Sahiner, Pirracchio & Gossmann (2022)**, *Sequential Algorithmic Modification with Test Data Reuse* (UAI) | [arXiv:2203.11377](https://arxiv.org/abs/2203.11377) | 1-bit release (`approved`/`rejected`) + Sequentially Rejective Graphical Procedures (SRGPs) with alpha-recycling control FWER for sequential ML updates at small $n$; explicitly notes DP methods need huge $n$. | High mathematical + medical ML empirical | Assumes i.i.d. test set and pre-specified alpha-recycling graph; still loses power if too many bad updates burn $\alpha$. |
| **Roelofs et al. (2019)**, *A Meta-Analysis of Overfitting in Machine Learning* (NeurIPS) | [NeurIPS PDF](https://proceedings.neurips.cc/paper/2019/file/ee39e503b6bedf0c98c388b7e8589aca-Paper.pdf) | 120 Kaggle competitions showed little adaptive overfitting overall, **except** small test sets ($n = 90, 100, 209$) and non-i.i.d. splits; recommends $n \ge 10{,}000$ minimum. | High empirical (120 competitions) | Human Kaggle analysts, not autonomous adversarial coding loops; explicitly does **not** certify small holdouts. |
| **Jain et al. (2024)**, *LiveCodeBench* | [arXiv:2403.07974](https://arxiv.org/abs/2403.07974) | Timestamped continuous benchmark refresh detects contamination (DeepSeek Pass@1 ~60% $\rightarrow$ ~0% post-cutoff; Codestral 36.5% $\rightarrow$ 28.3%). | High empirical (52 LLMs, 511 problems) | Requires continuous upstream curation; does not give fast deterministic per-PR gates. |
| **Kiela et al. (2021)**, *Dynabench: Rethinking Benchmarking in NLP* (NAACL) | [arXiv:2104.14337](https://arxiv.org/abs/2104.14337) | Human-and-model-in-the-loop adversarial rounds expose shortcuts (90%+ SNLI/MNLI models drop $<50\%$ on ANLI R2/R3). | Moderate-High empirical (4 NLP tasks) | Warns (§2.1, §2.3) adversarial sets can lose ecological validity and statistical power. |
| **Johari, Pekelis & Walsh (2022)**, *Always Valid Inference: Continuous Monitoring of A/B Tests* (Operations Research) | [arXiv:1512.04922](https://arxiv.org/abs/1512.04922) | Always-valid $p$-values and confidence intervals via mSPRT prevent peeking inflation during sequential testing. | High mathematical + production deployment | Controls Type I error under optional stopping only; does not address proxy gaming. |
| **Ramdas, Grünwald, Vovk & Shafer (2023)**, *Game-Theoretic Statistics and Safe Anytime-Valid Inference* (Statistical Science) | [arXiv:2210.01948](https://arxiv.org/abs/2210.01948) | E-values, test martingales, e-processes, and Ville's inequality unify anytime-valid testing for composite and nonparametric nulls. | High mathematical (survey/foundations) | Statistical inference tool; does not prevent optimizing a misaligned metric. |
| **Thomas & Uminsky (2020/2022)**, *Reliance on Metrics is a Fundamental Challenge for AI* (Patterns) | [arXiv:2002.08512](https://arxiv.org/abs/2002.08512) | Case studies of metric collapse (YouTube, essay grading, NHS targets, Wells Fargo); recommends slate of metrics + qualitative accounts + stakeholder involvement instead of a single target. | Case-study synthesis / position paper | Normative framework; provides no formal statistical bounds. |
| **Kohavi, Tang & Xu (2020)**, *Trustworthy Online Controlled Experiments* & **Deng & Shi (2016)**, *Data-Driven Metric Development* (KDD) | [experimentguide.com](https://experimentguide.com/) / [doi:10.1145/2939672.2939700](https://doi.org/10.1145/2939672.2939700) *(summaries; paywalled book/ACM)* | Separation of OEC, trustworthiness guardrails (SRM/A-A), business guardrails, and non-inferiority testing for refactors/speedups; directionality + sensitivity criteria. | High industrial field evidence | Assumes millions of online users (massive $n$) and human launch review, not tiny-$n$ autonomous merge loops. |
| **Hayes et al. (2022)**, *A Practical Guide to Multi-Objective RL and Planning* | [arXiv:2103.09568](https://arxiv.org/abs/2103.09568) | Five structural failures of a priori scalarization (semi-blind tuning, engineer-guessed preferences, lost explainability, inability to capture non-linear utility, changing preferences); advocates Pareto/coverage sets + human selection. | High theoretical / survey | Focuses on MOMDPs rather than software CI gates. |
| **Skalse, Hammond, Griffin & Abate (2022)**, *Lexicographic Multi-Objective RL* | [arXiv:2212.13769](https://arxiv.org/abs/2212.13769) | Lexicographic ordering encodes categorical priorities without scalar weights that incentivize violating higher-priority safety rules. | High mathematical + synthetic RL | Requires tolerance $\tau$ in optimization; does not stop single-axis proxy gaming. |
| **Just et al. (2014)**, *Are Mutants a Valid Substitute for Real Faults in Software Testing?* (FSE) | [UW PDF](https://homes.cs.washington.edu/~rjust/publ/mutants_real_faults_fse_2014.pdf) | 357 real Java faults, 230,000 mutants: 73% coupled, 10% need stronger/new operators, **17% uncoupled** (mostly algorithm changes); controlling for coverage, triggering tests kill only 2 extra mutants on average. | High empirical (Defects4J) | Java only; measures test-suite evaluation, not autonomous mutation-tool tuning. |
| **Papadakis, Shin, Yoo & Bae (2018)**, *Are Mutation Scores Correlated with Real Fault Detection?* (ICSE) | [doi:10.1145/3180155.3180183](https://doi.org/10.1145/3180155.3180183) *(abstract + cited numbers; mirror 404)* | Raw correlation (Kendall $\tau = 0.471$ Defects4J, $0.500$ CoREBench) is heavily confounded by test-suite size; weak once size is controlled, though mutants still guide test writing. | High empirical (Defects4J + CoREBench) | Weakens raw mutation score as a standalone target; does not test Go codebases directly. |
| **Kurtz, Ammann, Offutt et al. (2016)**, *Analyzing the Validity of Selective Mutation with Dominator Mutants* (FSE) | [doi:10.1145/2950290.2950322](https://doi.org/10.1145/2950290.2950322) *(abstract + summaries; paywalled)* | Dynamic dominator subsumption graphs show no fixed selective-mutation rule generalizes reliably across programs. | Moderate-High empirical | Evaluates operator selection on C/Java programs; supports why `D` alone is an unsafe optimization target. |
| **Petrović, Ivanković, Fraser & Just (2021)**, *Practical Mutation Testing at Scale: A View from Google* (IEEE TSE) | [arXiv:2102.11378](https://arxiv.org/abs/2102.11378) | 16.9M mutants, 776,740 CLs, 24,000+ devs: Google skips composite scores entirely; uses diff-only + 1/line + arid suppression + human `Please fix`/`Not useful` clicks (66,798 labels, raising productivity 15% $\rightarrow$ 89%) + 100-node manual audits. | Very high industrial field evidence | Google has 24,000 internal reviewers providing live click feedback; `alel` lacks that feedback volume and must substitute offline blind faults + human diff audits. |
| **Fenton (1994)**, *Software Measurement: A Necessary Scientific Basis* (IEEE TSE) & **Hand (2004)**, *Measurement Theory and Practice* | [ResearchGate (Fenton)](https://www.researchgate.net/publication/3325141_Software_measurement_a_necessary_scientific_basis) / [Wiley (Hand)](https://www.wiley.com/en-us/Measurement+Theory+and+Practice%3A+The+World+Through+Quantification-p-9780470685679) *(summaries)* | Representational measurement theory (Stevens 1946; Krantz et al. 1971): composite indices combining non-commensurate scales lack invariance and invent arbitrary trade-offs. | Foundational / philosophical-mathematical | Explains why composite scores are arbitrary; does not by itself design an automated CI gate. |
