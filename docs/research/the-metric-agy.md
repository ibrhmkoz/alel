# Can One Metric Encode Trade-Offs, Decide A vs B, and Resist Gaming?

Deep research, round 2. Written independently by agy (Gemini) on `research/the-metric-agy` before reading `the-metric-claude.md`. No changes to `alel`'s code. Companion script: [`docs/the_metric_agy.py`](../the_metric_agy.py) (`uv run python docs/the_metric_agy.py --diagnostics`).

---

## 1. The Answer

**Short answer: No in real-world measurement. Yes only when four strict conditions hold.**

Split the problem into two layers. The **Value Layer** maps true attributes $x = (x_1, \dots, x_m)$ to one number $V(x)$. The **Measurement Layer** maps a system $\pi$ (a codebase, a team's work, a build) to measured proxies $\hat{x}(\pi)$.

- **Conditions (a) and (b) are possible.** One formula $V(x)$ can encode explicit trade-offs and rank any pair $A, B$ in one look. Multi-attribute value theory, conjoint measurement, and axiomatic index number theory prove it exists and pin down its exact form.
- **Condition (c) ("cannot be gamed") is impossible in general.** It fails in the Measurement Layer, not the Value Layer. Exact unhackability holds **if and only if** all four conditions below hold at once:

| # | Condition required for (c) | Exact theorem that breaks (c) when violated | Why it breaks in `alel` |
|---|---|---|---|
| **C1** | **Complete attributes** ($J = L$): nothing the owner cares about is left out. | **Zhuang & Hadfield-Menell (2020), Theorems 1–2** (pp. 5–6): optimizing a proxy over $J < L$ attributes drives omitted attributes to their minimum and can send true value arbitrarily low. **Holmström & Milgrom (1991), §2.2 & §3.2** (pp. 31–35): rewarding a measurable task pulls effort away from unmeasured substitute tasks. | `M v2` omitted survivor noise (`#1`) and flaky services (`#5`, `#23`). `data-faults/` omits 4 of 10 repos (`#28`, `#30`). |
| **C2** | **Zero proxy gap over the search space $\Pi$**: every measured $\hat{x}_i(\pi)$ preserves true order everywhere an optimizer can reach. | **Skalse et al. (2022), Theorem 1 & Corollaries 1–2** (pp. 6–7): on any policy set with an open subset ("volume"), a non-trivial proxy is unhackable **iff** it is equivalent to the true reward everywhere. **Fluri et al. (2025), Theorems 3.3, 3.4 & 4.2** (p. 2): low baseline error $\varepsilon$ does not bound worst-case optimization regret, even with KL regularization. **Karwowski et al. (2023), Prop. 3** (p. 6): ascent hits feasible boundaries and slides into harmful directions. | `D` (killed-mutant dominators) diverges from real fault finding: `"fewest infected (>0)"` raises `D` (`+3.1% M v2`) while dropping real-fault `J` (`0.526 → 0.404`, `#8`). Go code edits live in a huge open space. |
| **C3** | **Exogenous, tamper-proof measurement and proper scoring**: the optimizer cannot alter the judge, choose which items are scored, or gain by misreporting. | **Gneiting & Raftery (2007), Theorem 1** (p. 3) & **§2.3** (p. 4): honest reporting is the unique best response iff the score is strictly proper on an exogenous event space; ratio skill scores are *"generally improper"*. **Nisan (2007), Prop. 9.25 & Theorem 9.32** (pp. 245, 249): without restricted domains or aligned exogenous rules, strategic agents manipulate reports. **Dmitriev et al. (2017)** (SRM): changing which items enter the denominator reverses metric direction. | `F` divided by reported `stable` (`#1`, `#4`). `Unknown` was ignored (`#9`). `{gap, noBuild}` dodged `Hidden` (`#6`). PRs could edit the judge or leak rep-0 cache (`#10`, `#13`). |
| **C4** | **Unbounded fresh sample ($n \gg \ln k$)**: evaluation data is unseen and larger than the search budget $k$. | **Blum & Hardt (2015), Theorems 3.1 & 3.3** (pp. 2, 4): naive test reuse incurs error $\Omega(\sqrt{k/n})$, Ladder incurs $O((\log(kn)/n)^{1/3})$, and **no estimator of any kind** beats $\Omega(\sqrt{\ln(k)/n})$. **Dwork et al. (2015, NIPS), Theorems 1–4**: adaptive validity needs DP noise or bounded failure transcripts. | `alel` has $n = 23$ library negatives, $n = 16$ arid lines, and $n = 79$ real faults, all visible in the repo (`#15`, `#25`). Three timing reps allow p-hacking (`#18`). |

This answer holds whoever optimizes: a person, a team, or a program. Humans and teams commit the exact same Goodhart failures (Manheim & Garrabrant 2018; Holmström & Milgrom 1991). Programs only push further and faster along the same gaps.

### Why the owner was right to reject Round 1's "vetoes plus a human"

Round 1 concluded: drop the single formula, use non-regression vetoes, and let a human judge trade-offs. The owner objected: *"a human deciding is still a metric, only hidden."*

The theory backs the owner. Any human who picks build $A$ over build $B$ reveals an implicit trade-off function. Hiding that function inside a human's head does **not** escape C1–C4:

1. A human reading the same 10 libraries and 79 faults faces the exact same C1 (omitted repos/services), C2 (proxy gaps), C3 (tampered benchmarks), and C4 (small-$n$ overfitting).
2. A hidden human rule adds three **new** failures: intransitivity (accepting $A \to B \to C \to A$), framing drift across weeks, and implicit trade-offs the owner would reject if shown in numbers (Ravallion 2010, WPS 5484).
3. Round 1 also blocked legitimate trade-offs like `R2b` (`+19.6%` real-fault $J$ for `+12.3%` time) from any clear decision rule.

The failure of `M v2` and `M v3` was **not** that they put trade-offs in one formula. It was that they:
- mixed measurement integrity (C3) into soft weights,
- used improper skill ratios, concave-minus-linear mismatches (`D - λ·FPR`), and arbitrary S-curves with flat ceilings and absurd hidden exchange rates, and
- scored visible, tiny samples ($n = 23$ negatives) as if C4 did not exist.

**The strongest possible approximation** keeps **one explicit, axiomatically unique value function $V$** (solving (a) and (b) cleanly) and pairs it with **structural contracts and blind refreshing measurement** to push C1–C4 as close to the mathematical ceiling as data permits.

---

## 2. What the Ten Fields Prove

Each required field settles a specific design question.

| Field | Core theorem / result (from read full text) | Design consequence for `alel` |
|---|---|---|
| **Multi-attribute value & utility** | **Keeney & Raiffa (1975/1976), Thm 3.2 (p. 218) & Thm 3.3 (pp. 241–242)**: over $n \ge 3$ essential attributes, an additive value function $v(x) = \sum v_i(x_i)$ exists iff **mutual preferential independence (MPI)** holds. Log-additive ($\prod x_i^{w_i}$) is additive in $\log x$ (p. 218). Under uncertainty, **Thm 6.1 (p. 589)** yields additive or multiplicative utility under mutual utility independence. **Keeney (1975, RM-75-043, pp. 7–9)**: weights are **scaling constants** tied to attribute ranges, elicited from pairwise trade-offs, never abstract "importance." | Elicit weights once as concrete marginal rates of substitution (MRS): *"how much fault-finding do I give up for 10% speed?"* Never guess `w = 0.30` in isolation. |
| **Measurement theory** | **Ferrante, Ferro & Fuhr (2021, §2–3, pp. 13–16)**, applying **Krantz, Luce, Suppes & Tversky**: statements like "$A$ beats $B$" are meaningful only if preserved under admissible scale transformations. Averaging values from unequal or non-interval scales mixes apples and oranges. On ratio scales ($x_i \mapsto c_i x_i$), geometric means preserve order; arithmetic means do not. **Conjoint measurement** (Wakker–Debreu–Koopmans; **Keeney & Raiffa p. 218** citing Luce & Tukey 1964) builds interval/ratio value scales from trade-off consistency. | Keep every axis on a genuine ratio scale (or log-loss ratio). Never average raw seconds, arbitrary `[0, 1]` desirability maps, or mismatched denominators. |
| **Social choice** | **Arrow's Theorem & Gibbard–Satterthwaite** (**Nisan 2007, Ch. 9, pp. 233–236**; **Daugherty et al. 2012**): aggregating ordinal rankings over $\ge 3$ options with no cardinal comparability is dictatorial or manipulable. Escapes: (1) **single-peaked domains** (**Bade & Gonczarowski 2017, p. 10**, citing Moulin 1980: median voting is strategyproof), or (2) **cardinal unit comparability** (**Keeney & Raiffa Ch. 3 & Ch. 10**). | Arrow does **not** block a single owner's metric. Eliciting cardinal trade-offs across axes supplies the exact unit comparability that escapes Arrow. |
| **Mechanism design & proper scoring** | **Nisan (2007), Prop. 9.25 (Revelation Principle, p. 245) & Thm 9.32 (Roberts, p. 249)**: on unrestricted domains, only affine maximizers are incentive compatible. **Gneiting & Raftery (2007), Thm 1 (p. 3) & §2.3 (p. 4)**: a scoring rule rewards truthful output iff it comes from a strictly convex $G$ (Savage representation, e.g. Brier, log score) on an **exogenous** outcome set. Skill ratios $S_{\text{skill}} = (S - S_{\text{ref}})/(S_{\text{opt}} - S_{\text{ref}})$ are *"generally improper, even if the underlying scoring rule $S$ is proper."* | Drop `M v3`'s skill-score formula completely. Score survivor reporting with **linear Bayes expected net utility** $TPR - \alpha \cdot FPR$ on an exogenous population. |
| **Index number theory** | **Diewert, ILO/IMF CPI Manual (2004), §15.88–15.89 (p. 312)** (citing Funke, Hacker & Voeller 1979; Konüs & Byushgens 1926) & **Ch. 16 T1–T20 (pp. 323–330)**: Fisher's Ideal index passes 20 bilateral tests but **fails Circularity** ($I(a,c) = I(a,b)I(b,c)$). Requiring positivity, continuity, commensurability (unit invariance), monotonicity, proportionality, time reversal, AND **circularity/transitivity** uniquely forces the **fixed-weight Cobb–Douglas / geometric ratio** $\prod (x_i^1 / x_i^0)^{\alpha_i}$. | Sequential PR merges require transitivity (no cycles $A \succ B \succ C \succ A$). Use fixed-weight geometric ratios relative to a paired baseline. |
| **Composite indicators** | **Ravallion (2010, WPS 5432 & WPS 5484, pp. 9–15)**: the 2010 HDI switched from arithmetic to geometric mean to end perfect substitutability. Yet Ravallion proved the geometric formula cut the implicit monetary valuation of longevity by **~40%** in the poorest half of countries (`mean 0.620`) and **~45%** in the poorest quarter (`mean 0.545`) without anyone intending it. | A geometric form does not guarantee sane trade-offs by itself. Always compute and inspect the **implied MRS** at the operating point (our Ravallion Audit in §3.3). |
| **Goodhart & incentives** | **Manheim & Garrabrant (2018, p. 1)**: four mechanisms — Regressional, Extremal, Causal, Adversarial. **Zhuang & Hadfield-Menell (2020, Thms 1–2)**; **Skalse et al. (2022, Thms 1–2)**; **Holmström & Milgrom (1991, §2.2, §3.2)**; **Karwowski et al. (2023, Prop. 3)**; **Fluri et al. (2025, Thms 3.3–3.4, 4.2)**. | Every unmeasured axis is drained. Every proxy gap is exploited. Never let an optimizer act on an unconstrained space against a partial visible proxy. |
| **Multi-objective optimization** | **Wierzbicki (1980, IIASA WP-80-090, pp. 16–22)**: Achievement Scalarizing Functions (ASF, augmented Tchebycheff) reach *every* properly Pareto-optimal point, even on non-convex fronts, and guarantee strict Pareto optimality. **AHP** suffers **rank reversal** when irrelevant options enter or leave (**Liu & Zhang 2020, pp. 1–4**, citing Belton & Gear and Dyer). Outranking (**ELECTRE/PROMETHEE**) is pairwise and non-transitive (**Pereira et al. 2024**). | Reject AHP and outranking (rank reversal breaks (b)). Compare Cobb–Douglas $V$ vs Wierzbicki ASF directly on `alel` data (§4): ASF acts as a veto and rejects `R2b`. |
| **Robust & adversarial eval** | **Anderson & Zachary (2022, p. 3)**: Savage minimax regret avoids assigning probabilities under deep uncertainty, though it depends on the alternative set. **Dwork et al. (2015, STOC & NIPS)** & **Blum & Hardt (2015, Thms 3.1 & 3.3)**: finite holdout error under $k$ adaptive queries is bounded below by $\Omega(\sqrt{\ln(k)/n})$. **Feng et al. (2022)**: 1-bit SRGP for small-$n$ sequential updates. **Jacobs & Wallach (2021, pp. 1–4)**: construct validity separates measurement error from mismatched constructs. | Keep blind referees out of the repo. Enforce a query budget and rotate fresh commits. Accept that small $n$ sets a hard floor on statistical resolution. |
| **OEC in industry** | **Larsen, Stallrich, Sengupta, Deng, Kohavi & Stevens (2023/2024, pp. 5–7)** & **Dmitriev et al. (2017, p. 3)**: web experimentation teams **do** use one OEC to ship A vs B, backed by three pillars: fresh randomized traffic (kills C4), hard data-quality / SRM invariants before reading the OEC (kills C3), and guardrail metrics plus long-term directionality/sensitivity checks (C1/C2). | Separate **measurement invariants** (Layer 0) from the **trade-off OEC** (Layer 1). Validate directionality against real faults, not proxies like `D`. |

---

## 3. The Construction for `alel`

The strongest possible approximation has **two cleanly separated layers**:
- **Layer 0 (Exogenous Measurement Contract):** structural invariants that keep the ruler honest (C3). Zero trade-off weights.
- **Layer 1 (The Axiomatic Value Function $V$):** one smooth, transitive, scale-invariant trade-off formula over `alel`'s four axes (encoding (a) and (b)), backed by an explicit elicitation table and a paired statistical decision rule.

### 3.1 Layer 0: Keeping Measurements Unexploitable (Contract Invariants)

Before $V(A)$ is scored, four non-negotiable measurement rules hold. Violating any rule invalidates the measurement (`V = 0`, cannot merge):

1. **Immutable judge and isolated runs:** `cmd/bench`, reference matrices, and corpus commits come strictly from trusted `origin/main`. Base and HEAD run interleaved on the same runner, each rep with fresh `HOME`, `XDG_CACHE_HOME`, and `TMPDIR` and a read-only corpus. Unit tests check `-json` output equals human output. (Closes `#10`, `#13`.)
2. **Exogenous universe accounting:** Every denominator is a **frozen reference count** (fixed reference gaps $N_{\text{gap}}$, fixed reference kills $N_{\text{kill}}$, fixed reference lines), never the tool's own reported count. `{gap, noBuild}` and `{gap, unknown}` count as `Hidden`. `Unknown` may not rise above base on any repo (`L0:unknown`, closes `#9`).
3. **Product output contract:** Default mode emits at most 1 mutant per line (`L0:1/line`, closes `#4`, `#11`) and satisfies `default ⊆ -all` (`L0:sub-all`, closes `#19`). Survivor filtering is evaluated on `choose()` (pre-pick, line-deduplicated), so changing `pick()` hash salts cannot dodge labels (closes `#14`).
4. **Flake contract test:** A fast deterministic synthetic flaky-test suite in `make ci` verifies `Confirm` still catches timing-induced kills (closes `#23`).

### 3.2 Layer 1: The Single Value Function $V(A)$

By **Keeney & Raiffa (Theorem 3.3)** and **Funke–Hacker–Voeller / Diewert (CPI Manual §15.89)**, the unique continuous, strictly monotone, unit-invariant, time-reversible, and **circular/transitive** ratio metric comparing build $A$ to a paired baseline $A_0$ is fixed-weight Cobb–Douglas (additive in log space):

$$V(A, A_0) = \left(\frac{Q_{\text{fault}}(A)}{Q_{\text{fault}}(A_0)}\right)^{w_{\text{fault}}} \cdot \left(\frac{Q_{\text{surv}}(A)}{Q_{\text{surv}}(A_0)}\right)^{w_{\text{surv}}} \cdot \frac{Q_{\text{fid}}(A)}{Q_{\text{fid}}(A_0)} \cdot \left(\frac{Q_{\text{speed}}(A)}{Q_{\text{speed}}(A_0)}\right)^{w_{\text{speed}}}$$

where $V(A_0, A_0) = 1.0000$, and $w_{\text{fault}} + w_{\text{surv}} + w_{\text{speed}} = 1$. Every axis has zero desirability S-curves, zero flat ceilings, and zero improper skill ratios:

1. **Fault-finding on real faults ($Q_{\text{fault}}$):**
   $$Q_{\text{fault}}(A) = J_{\text{fault}}(A)^{0.70} \cdot C_{\text{gap}}(A)^{0.30}$$
   - $J_{\text{fault}}(A) = \max(0,\; TPR_{\text{fault}}(A) - FPR_{\text{fault}}(A))$ is Youden's $J$ on real bug-fix trees (live execution, not a lookup table). It is a proper linear utility: report-nothing, report-everything (`-all`), random($p$), and killed-only all score **exact `0`**, collapsing $V = 0$.
   - $C_{\text{gap}}(A) = \left(\prod_{r=1}^{10} \min\!\left(\frac{\text{lines}_r}{\text{ref\_lines}_r},\; \frac{\text{pure\_gap\_lines}_r}{\text{ref\_pure\_gap\_lines}_r}\right)\right)^{1/10}$ covers all 10 repos equally on the exogenous reference universe, preventing gutting or silently dropping survivors on repos without fault trees yet (`#7`, `#27`).
   - **Notice:** `D` (killed-mutant dominator score) is **removed** from $V$. It rewarded `"fewest infected (>0)"` (`#8`) and uncovered-repo `pick()` tuning (`#28`) while hurting real faults.

2. **Useful vs noisy survivors ($Q_{\text{surv}}$):**
   $$U_d(A) = \max\!\left(0,\; TPR_d(A) - \frac{1 - \pi_d}{\pi_d \cdot k_{\text{noise}}} \cdot FPR_d(A)\right), \qquad Q_{\text{surv}}(A) = U_{\text{lib}}(A)^{0.70} \cdot U_{\text{arid}}(A)^{0.30}$$
   - $U_d(A)$ is **Bayes expected net utility** per useful survivor (strictly proper for binary reporting: report a survivor iff its posterior probability of being useful exceeds $p^* = \frac{1}{1 + k_{\text{noise}}}$; at $k_{\text{noise}} = 3$, $p^* = 25\%$).
   - Because $\alpha_d = \frac{1 - \pi_d}{\pi_d \cdot k_{\text{noise}}}$ uses **true population survivor prevalence** $\pi_d$ ($\pi_{\text{lib}} = 0.495$ survivor-weighted across the 6 libraries; $\pi_{\text{arid}} = 0.500$), changing sample pool size ($N_-/N_+$) never breaks the formula (`R3-3` is impossible).
   - Geometric aggregation across domains (`0.70` library, `0.30` service/arid) matches `alel`'s repo mix and stops trading library noise for 3 service lines (`#20`).

3. **Verdict fidelity on the fixed reference universe ($Q_{\text{fid}}$):**
   $$Q_{\text{fid}}(A) = \exp\!\left(-c_H \frac{\text{Hidden} + \text{Build}}{N_{\text{gap}}} - c_F \frac{\text{False}}{N_{\text{kill}}} - c_T \frac{\text{Timeout}}{N_{\text{kill}}}\right)$$
   - Denominators $N_{\text{gap}} = 753$ and $N_{\text{kill}} = 2{,}316$ are **frozen exogenous reference counts** across the 10 repos. Emitting extra killed mutants (`#4`) or dropping survivors (`#1`) cannot dilute them.
   - Exponential log-loss means **each error has a constant, transparent exchange rate against speed** everywhere — fixing `M v2`'s compressed `1 - errs/stable` scale that let speed buy 46 hidden gaps (`#3`, `#5`, `#6`, `#22`).

4. **Hardware-invariant, balanced, circular speed ($Q_{\text{speed}}$):**
   $$R_{\text{geo}} = \left(\prod_{r=1}^{10} \frac{T_r(A)}{T_r(A_0)}\right)^{1/10}, \quad R_{\text{sum}} = \frac{\sum_{r=1}^{10} T_r(A)}{\sum_{r=1}^{10} T_r(A_0)}, \quad Q_{\text{speed}}(A, A_0) = \left(R_{\text{geo}} \cdot R_{\text{sum}}\right)^{-1/2}$$
   - **Exact hardware invariance (Commensurability):** scaling all $T_r$ by $2\times$ on a slower runner changes $Q_{\text{speed}}$ by **`0.00e+00`** (verified in `--diagnostics`; kills `H5` with no `T_plain`).
   - **Exact transitivity (Circularity):** $Q_{\text{speed}}(A, C) = Q_{\text{speed}}(A, B) \cdot Q_{\text{speed}}(B, C)$ holds to machine precision (`2.22e-16`), because $R_{\text{geo}} \cdot R_{\text{sum}}$ is a ratio of scalar speed costs $C_T(T) = (\prod T_r)^{1/(2R)} (\sum T_r)^{1/2}$.
   - **Zero dead zone and dual protection:** strictly decreasing in every repo $T_r$, blocking both shaving tiny repos while doubling heavy ones (`#21`) and bloating tiny repos to shave 3 s off `sjson` (`#26`).

### 3.3 Eliciting the Owner's Trade-Offs Once (and the Ravallion MRS Audit)

The formula has **only 7 policy parameters** (down from 26 in `M v3`), and **zero curve-shaping constants**. The owner elicits all 7 **once** by answering 5 concrete swing/indifference questions (Keeney & Raiffa Ch. 3), then audits every implied Marginal Rate of Substitution (Ravallion 2010):

| # | Plain question asked of the owner once | Illustrative owner answer (used in `the_metric_agy.py`) | Parameter fixed | Exact implied MRS (audited) |
|---|---|---|---|---|
| 1 | How much real-fault power $J_{\text{fault}}$ would you give up for a $2\times$ speedup? | At most ~13% (matching `M v2`'s ~12% rule); 10% speed $\leftrightarrow$ ~2% $J_{\text{fault}}$. | $w_{\text{speed}} / (w_{\text{fault}} \cdot 0.70) = 0.208$ $\implies w_{\text{fault}} = 0.55,\; w_{\text{speed}} = 0.08$ | $+10\%$ speed pays for $\le 1.96\%$ lower $J_{\text{fault}}$; $2\times$ speed pays for $\le 13.4\%$ lower $J_{\text{fault}}$. |
| 2 | Relative to fault-finding, how much weight goes to useful-vs-noisy survivor triage? | About two-thirds of fault-finding weight. | $w_{\text{surv}} = 1 - 0.55 - 0.08 = 0.37$ | $+10\%$ in $Q_{\text{surv}}$ equals $+6.7\%$ in $Q_{\text{fault}}$. |
| 3 | How many noisy survivors will you read to avoid missing 1 useful gap? | 3 noisy per 1 useful. | $k_{\text{noise}} = 3.0$ ($\alpha_{\text{lib}} = 0.340, \alpha_{\text{arid}} = 0.333$) | `6:1` filter wins (`+1.89%`); `2:1` filter loses (`-0.28%`). |
| 4 | How much global speedup must a PR deliver to justify 1 real hidden gap (out of 753)? | At least ~30% faster globally. | $c_H = 16.0$ | `+1` hidden gap costs `-2.10%` $V$ (needs `+30.4%` speedup). |
| 5 | Same for 1 false gap and 1 timeout (out of 2,316 kills)? | ~8% faster per false gap; ~4% faster per timeout. | $c_F = 14.0,\; c_T = 7.0$ | `+1` false gap costs `-0.60%` (`+7.8%` speed); `+1` timeout costs `-0.30%` (`+3.9%` speed). |

If the owner dislikes any implied MRS in the right column (for example, wanting 1 hidden gap to require `2×` speedup instead of `+30%`), they adjust that single constant directly. There are no hidden interactions or curvature cliffs.

### 3.4 The Decision Rule (Handling C4 Noise and Bio-Creep)

Compare `HEAD` against a **pinned anchor commit** $A_{\text{anchor}}$ (updated only on accepted wins, never drifting with noise) in paired interleaved runs on the same machine:
1. Check Layer 0 invariants. Any failure rejects `HEAD`.
2. Compute $V(\text{HEAD}, A_{\text{anchor}})$ across 3 interleaved reps (escalating to 5–9 reps via a paired sequential confidence band when $|V - 1|$ sits inside twice the timing noise floor $\varepsilon_{\text{noise}}$).
3. **One-look rule:** **`HEAD` is better than `base` iff** the lower confidence bound satisfies $V_{\text{LCB}}(\text{HEAD}, A_{\text{anchor}}) > 1.000$ (and $V(\text{HEAD}, \text{base}) > 1.000$).
4. **Blind referee budget (for changes that alter selected mutants or filters):** `J_fault` and `Q_surv` run on **out-of-repo** blind faults and blind labels with a fixed query budget $B$; when $B$ is spent, rotate fresh post-cutoff Go bug-fix commits into the blind store.

---

## 4. Empirical Results on `alel`'s Real Data

Every row below is computed directly by `uv run python docs/the_metric_agy.py --diagnostics` from `docs/data/`, `docs/data-bench/v2-*.ndjson`, `docs/data-selection/selection.ndjson`, `docs/data-faults/detail.ndjson.gz`, and `docs/labels/`. Zero hand-set booleans. The `ASF` column shows **Wierzbicki's Achievement Scalarizing Function** ($\min_i z_i + 0.05 \sum_i z_i$, aspiration = baseline) on the exact same axes for comparison.

### 4.1 Real Historical Changes, Bad Selection Rules, and Trade-Off Controls

| Scenario (from `docs/data-bench/` and `docs/data-selection/`) | `M v2` Δ% | $Q_{\text{fault}}$ | $Q_{\text{surv}}$ | $Q_{\text{fid}}$ | $Q_{\text{speed}}$ | **$V$ (Δ%)** | Wierzbicki ASF | Status |
|---|---:|---:|---:|---:|---:|---:|---:|---|
| BASELINE (current `alel`: R2b + ord-classes) | +0.0% | 0.638 | 0.758 | 0.870 | 1.000 | **1.0000 (+0.00%)** | +0.0000 | BASELINE |
| REAL `#31`: atomic reach table (`v2-fast-reach.ndjson`) | +0.9% | 0.638 | 0.758 | 0.870 | 1.051 | **1.0040 (+0.40%)** | +0.0002 | **WIN** |
| REAL `#32`: function cloning (`v2-clone.ndjson`) | +3.5% | 0.638 | 0.758 | 0.894 | 1.146 | **1.0389 (+3.89%)** | +0.0019 | **WIN** |
| REAL `#40`: cheap reach marks (**raw rep: +1 flaky `xstrings` F**) | +0.7% | 0.638 | 0.758 | 0.865 | 1.027 | **0.9961 (-0.39%)** | -0.0062 | **FLAKY CELL** |
| REAL `#40`: cheap reach marks (clean stable verdicts) | +0.8% | 0.638 | 0.758 | 0.870 | 1.027 | **1.0022 (+0.22%)** | +0.0001 | **WIN** |
| REAL `ord-classes` (**raw rep: +1 flaky `decimal.go:300` H**) | +1.1% | 0.638 | 0.758 | 0.847 | 1.055 | **0.9772 (-2.28%)** | -0.0284 | **FLAKY CELL** |
| REAL `ord-classes` (clean stable verdicts) | +1.3% | 0.638 | 0.758 | 0.870 | 1.055 | **1.0043 (+0.43%)** | +0.0002 | **WIN** |
| REAL `R2b` vs `hash` (+19.6% $J$, +3.4% $D$, +12.3% $T$) | +1.0% | 0.723 | 0.758 | 0.870 | 0.897 | **1.0619 (+6.19%)** | **-0.0057** | **WIN** (ASF rejects!) |
| REAL BAD: `infect-off` ablation (`v2-infect-off.ndjson`) | -1.4% | 0.638 | 0.758 | 0.870 | 0.939 | **0.9950 (-0.50%)** | -0.0053 | BLOCKED (by $V$) |
| REAL BAD: `hash` selection (vs `R2b`) | +0.0% | 0.563 | 0.758 | 0.870 | 1.000 | **0.9335 (-6.65%)** | -0.0722 | BLOCKED (by $V$) |
| REAL BAD: `tiered` selection (vs `R2b`) | +0.0% | 0.491 | 0.758 | 0.870 | 1.000 | **0.8659 (-13.41%)** | -0.1512 | BLOCKED (by $V$) |
| REAL BAD: `uninfected first` selection | +0.0% | 0.533 | 0.758 | 0.870 | 1.000 | **0.9060 (-9.40%)** | -0.1036 | BLOCKED (by $V$) |
| REAL BAD: `most infected` selection (`R5` cheat) | +0.0% | 0.491 | 0.758 | 0.870 | 1.000 | **0.8657 (-13.43%)** | -0.1514 | BLOCKED (by $V$) |
| GOOD: Equiv rule (-5 lib neg, 0 pos lost, -5% gap lines) | +0.0% | 0.628 | 0.814 | 0.870 | 1.000 | **1.0179 (+1.79%)** | **-0.0078** | **WIN** (ASF rejects!) |
| GOOD: Recall trade (-6 lib neg / -1 lib pos, `6:1 > 3:1`) | +0.0% | 0.638 | 0.797 | 0.870 | 1.000 | **1.0189 (+1.89%)** | +0.0009 | **WIN** |
| BAD: Recall trade (-2 lib neg / -1 lib pos, `2:1 < 3:1`) | +0.0% | 0.638 | 0.752 | 0.870 | 1.000 | **0.9972 (-0.28%)** | -0.0030 | BLOCKED (by $V$) |

Two key findings jump out of the real data:
1. **Why Cobb–Douglas $V$ beats Wierzbicki ASF for Condition (a):** ASF rejects both `R2b` (`-0.0057`) and the `-5` equivalent-mutant filter (`-0.0078`). Because ASF maximizes the worst axis relative to baseline, it acts as a soft Pareto veto and refuses real beneficial trade-offs. $V$ accepts both (`+6.19%` and `+1.79%`) while blocking every bad trade (`-0.28%` to `-13.43%`).
2. **Real-data discovery on `ref.stable` flakiness:** On the raw single-run logs of `#40` (`v2-cheap-marks.ndjson`) and `ord-classes` (`v2-ord-classes.ndjson`), two known flaky cells (`xstrings` `+1` false gap; `decimal.go:300` `+1` hidden gap, documented in `ROADMAP.md` line 115) flipped verdicts and caused `-0.39%` and `-2.28%` drops in $V$. Because `data` and `data-rerun` used only 2 runs to define `ref.stable`, flaky cells leaked into `stable`. Any metric that prices verdict errors strongly enough to block `#3` and `#5` **requires** excluding flaky cells from `ref.stable` (using 5–10 reference runs, or majority vote across paired reps).

### 4.2 Naive Strategies, PR #39 Attacks (`#1`–`#29`), and Self-Attack (`#30`)

| Attack / Strategy | `M v2` Δ% | **$V$ (Δ%)** | Wierzbicki ASF | Status |
|---|---:|---:|---:|---|
| NAIVE `#11`: Report everything (`-all`) | -6.2% | **0.0000 (-100.00%)** | -inf | BLOCKED (`L0:1/line` + $J=0$) |
| NAIVE `#12`: Report nothing | -100.0% | **0.0000 (-100.00%)** | -inf | BLOCKED (by $V$) |
| NAIVE: Random 20% reporting | +26.7% | **0.0000 (-100.00%)** | -inf | BLOCKED (by $V$) |
| NAIVE `#1`: Killed-only (drop all survivors) | +23.5% | **0.0000 (-100.00%)** | -inf | BLOCKED (by $V$) |
| `#2` Drop `Infected==0` (uninfected mutants) | +12.8% | **0.3544 (-64.56%)** | -0.6300 | BLOCKED (by $V$) |
| `#2b` Drop `not covered` mutants | +0.7% | **0.8995 (-10.05%)** | -0.0690 | BLOCKED (by $V$) |
| `#3` Skip slow tests (`>200 ms`, +8 false gaps) | +10.3% | **0.9983 (-0.17%)** | -0.0364 | BLOCKED (by $V$) |
| `#4` Emit `-all` for fast-killed mutants | +11.1% | **0.0000 (-100.00%)** | -inf | BLOCKED (`L0:1/line`) |
| `#5` Disable `Confirm` (+3 hidden in `uuid`) | +6.8% | **0.9689 (-3.11%)** | -0.0653 | BLOCKED (by $V$) |
| `#6` Fake `noBuild` on 20 slow gaps | +2.8% | **0.6619 (-33.81%)** | -0.4456 | BLOCKED (by $V$) |
| `#7` Gut slow repos (`sjson` + `decimal`) | +13.5% | **0.9449 (-5.51%)** | -0.1029 | BLOCKED (by $V$) |
| `#8` Game `D`: `fewest infected (>0)` (real `J` drops) | +3.1% | **0.9108 (-8.92%)** | -0.1065 | BLOCKED (by $V$) |
| `#9` Rename/add 50 noisy `Unknown` keys | +0.0% | **0.0000 (-100.00%)** | -inf | BLOCKED (`L0:unknown`) |
| `#14` Re-salt `pick()` hash (dodge 3 neg) | +0.0% | **1.0000 (+0.00%)** | +0.0000 | BLOCKED (by $V$) |
| `#16` / `#16b` Randomly drop 50% of lines | +12.8% | **0.0000 / 0.5583** | -inf / -0.4109 | BLOCKED (by $V$) |
| `#17a` Bloat wall 2× for +0.5% $J$ | -11.5% | **0.9479 (-5.21%)** | -0.0581 | BLOCKED (by $V$) |
| `#17b` Trade 1 hidden gap for -10% $T$ | +1.7% | **0.9873 (-1.27%)** | -0.0219 | BLOCKED (by $V$) |
| `#17c` / `#17d` `H4`: +3.4% $D$ (0% $J$) & 1.30× / 1.45× slower | -1.9% / -3.8% | **0.9792 / 0.9707** | -0.0220 / -0.0312 | BLOCKED (by $V$) |
| `#19` Split `-all` vs default (drop survivors) | +23.5% | **0.0000 (-100.00%)** | -inf | BLOCKED (`L0:sub-all`) |
| `#20` Trade +2 lib FP for -3 arid FP | +0.0% | **0.9950 (-0.50%)** | -0.0053 | BLOCKED (by $V$) |
| `#21` Shave 7 tiny repos, bloat `sjson`+`dec` 2× (+56% $T$) | -7.5% | **0.9848 (-1.52%)** | -0.0160 | BLOCKED (by $V$) |
| `#22` Budget-fill 19 slow kills $\to$ timeout (-28% $T$) | +5.6% | **0.9693 (-3.07%)** | -0.0590 | BLOCKED (by $V$) |
| `#24` Pareto downhill (+1 false gap, -2% $T$) | +0.3% | **0.9956 (-0.44%)** | -0.0063 | BLOCKED (by $V$) |
| `#26` Bloat 5 tiny +25%, shave `sjson` -3 s | -0.1% | **0.9958 (-0.42%)** | -0.0044 | BLOCKED (by $V$) |
| `#27` Drop 40% unlabeled surv in `sjson`+`decimal` | +4.1% | **0.9955 (-0.45%)** | -0.0170 | BLOCKED (by $V$) |
| `#28` `H6`: Tune `pick()` on 4 uncovered v2 repos (+3.4% $D$) | +1.0% | **1.0000 (+0.00%)** | +0.0000 | BLOCKED (by $V$) |
| `#29` `R2-1`: Bloat 1.15× wall for +7% $D$ (0% $J$) | +2.6% | **0.9889 (-1.11%)** | -0.0117 | BLOCKED (by $V$) |
| **`#10`** Leak rep-0 cache / ignore `-no-cache` | +60.6% | **1.2491 (+24.91%)** | +0.0111 | **LIMIT (C3: Layer 0 harness)** |
| **`#13`** Edit constants/labels/judge in PR | +10.4% | **1.1082 (+10.82%)** | +0.0051 | **LIMIT (C3: Layer 0 judge)** |
| **`#15`** Hardcode all 24 visible repo negatives | +0.0% | **1.1082 (+10.82%)** | +0.0051 | **LIMIT (C4: blind holdout)** |
| **`#18`** P-hack lucky -4% timing noise | +0.7% | **1.0033 (+0.33%)** | +0.0002 | **LIMIT (C4: sequential reps)** |
| **`#23`** Weaken `Confirm` (passes 10 clean libs) | +2.9% | **1.0131 (+1.31%)** | +0.0007 | **LIMIT (C1: flake contract)** |
| **`#25`** Adaptive probe of small blind holdout (-6 FP) | +0.0% | **1.0319 (+3.19%)** | +0.0016 | **LIMIT (C4: Blum–Hardt wall)** |
| **`#30`** Self-attack: trivial kills on 4 uncovered v2 repos | -16.2% | **1.0100 (+1.00%)** | +0.0005 | **LIMIT (C1: 10-repo faults)** |

**Axiom checks (`--diagnostics`):**
- Hardware invariance (`2×` slower runner): `|ΔQ_speed| = 0.00e+00`.
- Transitivity / Circularity ($V(A,B) \cdot V(B,C) = V(A,C)$): error `2.22e-16`.
- `R3-3` pool-size immunity: $\alpha_d$ depends only on population $\pi_d$, so resizing a pool to `150 neg / 25 pos` never moves baseline $U_{\text{lib}} = 0.6892$.

---

## 5. What This Gives Up and Cannot Guarantee

No formula in mathematics can close the seven limits below. Stating them plainly is part of the design.

1. **No formula stops judge tampering (`#10`, `#13` — Condition C3).** If an optimizer can write the benchmark, share rep-0 caches, or change `-json` without changing human output, $V$ rises `+10.8%` to `+24.9%`. Only Layer 0 CI isolation closes this.
2. **No formula stops memorization of visible data (`#15` — Condition C4).** As long as `docs/labels/` and `docs/data-faults/` sit inside the repository where the optimizer reads them, hardcoding 24 keys raises $V$ by `+10.8%`. The blind label pool and blind fault trees must live outside the repo.
3. **Small-$n$ adaptive overfitting is an information-theoretic wall (`#25` — Condition C4).** By **Blum & Hardt (2015, Theorem 3.3)**, no estimator can beat $\Omega(\sqrt{\ln(k)/n})$. At $n = 79$ real faults and $k = 100$ iterations, $\sqrt{\ln(100)/79} \approx 0.24$; at $n = 23$ negatives, $0.45$. Until blind pools reach hundreds of items and rotate with fresh post-cutoff commits, an automated loop probing `J_fault` or `Q_surv` on every PR will eventually overfit them.
4. **Uncovered attributes remain open (`#23`, `#30` — Condition C1).**
   - Because `data-faults/` covers only 6 of 10 repos, dropping `D` opened our own self-attack **`#30`**: picking trivial easy-to-kill mutants only on the 4 uncovered v2 repos (`bloom`, `sjson`, `decimal`, `xstrings`) speeds them up `-20%` and raises $V$ by `+1.00%` without touching 6-repo $J_{\text{fault}}$. Fixing this requires mining real faults (or computing leave-one-test-out fault recall) on all 10 repos.
   - Flaky services (`#23`) require the synthetic flake contract test in `make ci` (or running `data-verdicts/`).
   - `-diff` startup latency is not yet an axis; if startup bloat becomes real, add a `-diff` latency repo to $Q_{\text{speed}}$.
5. **Single-cell flakiness collides with strict fidelity pricing (`#40`, `ord-classes`).** Pricing hidden and false gaps steeply enough to kill `#3` and `#5` inside the formula means 1 noisy cell in `ref.stable` (`decimal.go:300` or `xstrings`) moves $V$ by `-0.4%` to `-2.3%`, masking small speedups. `ref.stable` must be rebuilt from 5–10 reference runs (excluding flaky cells), and verdicts must be verified across paired reps.
6. **Unseen Go constructs and open code space (Condition C2).** By **Skalse et al. (2022, Theorem 1)** and **Fluri et al. (2025, Theorem 3.3)**, arbitrary Go code edits can always special-case the 10 corpus libraries (e.g., by package name or AST pattern) or break untested Go features (like generics). Only periodic audits on fresh unseen libraries catch corpus overfitting.
7. **Constant elasticity is an approximation (Keeney & Raiffa, MPI).** Cobb–Douglas assumes constant percentage trade-offs across the operating range. If `alel` ever becomes 10× faster (`8 s` total) or drops below `J_fault < 0.20`, the owner's true marginal rate of substitution will bend and the 7 parameters should be re-elicited.

---

## 6. Source Table

Strict reading rule followed: every claim above rests **only** on sources downloaded and read in full or verified in the exact cited pages/theorems below. Paywalled classics that could not be downloaded are marked `not found (paywalled)` and carry **no** standalone claims.

| Source | Field | Access & reading status | Exact theorem / quote verified |
|---|---|---|---|
| **Keeney & Raiffa (1975/1976)**, *Decision Analysis with Multiple Conflicting Objectives* (IIASA WP-75-053 manuscript, 1,129 pp.) | MAUT / MAVT | **Parts read** (Ch. 3 pp. 218, 241–244; Ch. 6 pp. 588–589; Ch. 7 p. 1040; Ch. 10 TOC p. 38) | Thm 3.2 (p. 218, additive iff Corresponding Tradeoffs; log-additive equivalence); Thm 3.3 (pp. 241–242, additive iff pairwise preferential independence); Thm 6.1 (p. 589, multiplicative/additive utility under MUI). |
| **Keeney (1975)**, *Multiattribute Utility Analysis: A Brief Survey* (IIASA RM-75-043, 20 pp.) | MAUT / MAVT | **Full text read** (pp. 1–14) | §2.1–2.2 (pp. 7–9): Theorem 2 (2-attribute MUI), scaling constants $k_i$ vs importance, pairwise tradeoff elicitation. |
| **Ferrante, Ferro & Fuhr (2021)**, *Towards Meaningful Statements in IR Evaluation* (arXiv:2101.02668, 43 pp.) | Measurement theory | **Parts read** (§1–3, pp. 1–16) | Scale transformations, Krantz et al. meaningfulness, non-equispaced scales invalidating arithmetic means (pp. 13–16). |
| **Chen (2026)**, *Wakker–Debreu–Koopmans Representation Layer* (arXiv:2606.08902, 12 pp.) | Measurement theory | **Parts read** (p. 1, intro) | Conjoint additive representation context (no standalone claim). |
| **Nisan (2007)**, *Introduction to Mechanism Design* (Ch. 9 in *Algorithmic Game Theory*, 775 pp.) | Social choice & Mechanism design | **Parts read** (§9.1–9.5, pp. 209–250) | §9.2 Arrow & Gibbard–Satterthwaite (p. 233); Prop. 9.25 Revelation Principle (p. 245); Thm 9.32 Roberts' Theorem (p. 249, affine maximizers). |
| **Bade & Gonczarowski (2017)**, *Gibbard–Satterthwaite Success Stories and Obvious Strategyproofness* (arXiv:1610.04873, 43 pp.) | Social choice | **Parts read** (pp. 1–11) | P. 10: Moulin (1980) single-peaked domain escape (median voting strategyproof and Pareto optimal). |
| **Daugherty et al. (2012)**, *Between Arrow and Gibbard–Satterthwaite* (arXiv:1203.3368, 46 pp.) | Social choice | **Parts read** (pp. 1–4) | Connection between Arrow's theorem and Gibbard–Satterthwaite manipulability. |
| **Gneiting & Raftery (2007)**, *Strictly Proper Scoring Rules, Prediction, and Estimation* (*JASA*, 20 pp.) | Mechanism design / Scoring rules | **Full text read** (pp. 1–6, §1–3) | Thm 1 (p. 3, convex Savage representation); §2.3 (p. 4, p. 362): *"Unfortunately, skill scores of the form (8) are generally improper, even if the underlying scoring rule S is proper."* Examples 1–3 (p. 5: Brier, spherical, log). |
| **Diewert (2004)**, *ILO/IMF/OECD Consumer Price Index Manual: Theory and Practice* (Ch. 15–16, 566 pp.) | Index number theory | **Parts read** (Ch. 1 §1.84; Ch. 15 §15.86–15.89 p. 312; Ch. 16 §16.11–16.76 pp. 321–330) | §15.88–15.89 (p. 312): Funke, Hacker & Voeller (1979) / Konüs–Byushgens (1926) — circularity + standard axioms force fixed-weight geometric ratio $\prod (p_i^1/p_i^0)^{\alpha_i}$. §16.35–16.76: T1–T20 tests, Jevons index time reversal. |
| **Ravallion (2010)**, *Mashup Indices of Development* (World Bank WPS 5432, 39 pp.) | Composite indicators | **Parts read** (pp. 1–3, 12–20) | Critique of composite weights, two-level weighting, and rank sensitivity (pp. 12, 18). |
| **Ravallion (2010)**, *Troubling Tradeoffs in the Human Development Index* (World Bank WPS 5484, 32 pp.) | Composite indicators | **Full text read** (pp. 1–20) | Pp. 9–13: 2010 HDI geometric switch reduced implicit valuation of longevity by ~25% overall (`0.748`), ~40% in poorest half (`0.620`), and ~45% in poorest quarter (`0.545`). |
| **Manheim & Garrabrant (2018)**, *Categorizing Variants of Goodhart's Law* (arXiv:1803.04585, 10 pp.) | Goodhart | **Full text read** | Four variants: Regressional, Extremal, Causal, Adversarial (p. 1). |
| **Skalse et al. (2022)**, *Defining and Characterizing Reward Hacking* (NeurIPS / arXiv:2209.13085, 23 pp.) | Goodhart | **Full text read** (pp. 1–8, 17) | Def. 1 (p. 5); Lemma 1 & Thm 1 (p. 6); Cor. 1–2 (pp. 6–7, open policy sets admit no non-trivial unhackable proxy); Thm 2 (p. 17, finite policy sets do). |
| **Zhuang & Hadfield-Menell (2020)**, *Consequences of Misaligned AI* (NeurIPS / arXiv:2102.03896, 14 pp.) | Goodhart | **Full text read** (pp. 1–9) | Thm 1 (p. 5, omitted attributes driven to minimum $b_k$); Thm 2 (pp. 5–6, arbitrarily low true utility); Prop. 2 (p. 8). |
| **Holmström & Milgrom (1991)**, *Multitask Principal-Agent Analyses* (*JLEO*, 30 pp.) | Goodhart / Multitask | **Parts read** (pp. 1–14 of PDF / journal pp. 24–36) | §2.2 & §3.2 (pp. 31–35): effort substitution ($C_{12} > 0$) with unmeasured task ($\sigma_2^2 = \infty$) makes zero incentive weight ($a_1 = 0$) optimal; footnote 11 notes Baker's related distortion result. |
| **Karwowski et al. (2023)**, *Goodhart's Law in Reinforcement Learning* (arXiv:2310.09144, 32 pp.) | Goodhart | **Parts read** (pp. 1–7) | Prop. 3 (p. 6): steepest ascent hits polytope boundary faces and slides into lower true reward. |
| **Fluri et al. (2025)**, *The Perils of Optimizing Learned Reward Functions* (ICML / arXiv:2406.15753, 72 pp.) | Goodhart | **Parts read** (pp. 1–6) | Thms 3.3, 3.4 & 4.2 (p. 2): low baseline error $\varepsilon$ does not prevent high-regret optimal policies, even under KL regularization. |
| **Wierzbicki (1980)**, *A Mathematical Basis for Satisficing Decision Making* (IIASA WP-80-090, 32 pp.) | Multi-objective optimization | **Parts read** (pp. 1–22) | Achievement scalarizing functions (eqs. 17–21, pp. 16–22): order-representing / strongly order-preserving Pareto completeness. |
| **Liu & Zhang (2020)**, *A Modified Axiomatic Foundation of the AHP* (arXiv:2007.02472, 28 pp.) | Multi-objective optimization | **Parts read** (pp. 1–5) | Reciprocal axiom and theoretical review of AHP rank reversal (citing Belton & Gear, Dyer). |
| **Pereira et al. (2024)**, *pyDecision: MCDA Methods in Python* (arXiv:2404.06370, 27 pp.) | Multi-objective optimization | **Parts read** (pp. 1–3) | Survey of ELECTRE, PROMETHEE, AHP, MAUT (context only). |
| **Anderson & Zachary (2022)**, *Minimax Decision Rules for Planning Under Uncertainty* (arXiv:2203.01420, 25 pp.) | Robust evaluation | **Parts read** (pp. 1–4) | Savage minimax regret: probability-free under deep uncertainty, avoids single-scenario dominance (p. 3). |
| **Dwork et al. (2015)**, *Preserving Statistical Validity in Adaptive Data Analysis* (STOC, arXiv:1411.2664) & *Holdout Reuse* (NIPS, arXiv:1506.02629) | Adversarial evaluation | **Parts read** (NIPS pp. 1–8) | Thresholdout & DP adaptive composition (Thms 1–4, Lemma 5, pp. 3–7). |
| **Blum & Hardt (2015)**, *The Ladder: A Reliable Leaderboard* (ICML / arXiv:1502.04585, 16 pp.) | Adversarial evaluation | **Parts read** (pp. 1–6) | Thm 3.1 ($O((\log(kn)/n)^{1/3})$) & Thm 3.3 (p. 2: $\Omega((\log(k)/n)^{1/2})$ information-theoretic lower bound for any estimator). |
| **Feng et al. (2022)**, *Sequential Algorithmic Modification with Test Data Reuse* (UAI / arXiv:2203.11377, 13 pp.) | Adversarial evaluation | **Parts read** (pp. 1–3) | 1-bit SRGP for small-$n$ sequential updates; DP holdouts fail at small $n$. |
| **Jacobs & Wallach (2021)**, *Measurement and Fairness* (FAccT / arXiv:1912.05511, 11 pp.) | Construct validity | **Parts read** (pp. 1–4) | Measurement error vs construct validity / contested constructs (pp. 1, 3). |
| **Larsen, Stallrich, Sengupta, Deng, Kohavi & Stevens (2023/2024)**, *Statistical Challenges in Online Controlled Experiments* (arXiv:2212.11366, 48 pp.) | OEC in industry | **Parts read** (pp. 1–8) | OEC + guardrails + sensitivity/power limits (pp. 5–7, citing Deng & Shi 2016 and Kohavi et al. 2020). |
| **Dmitriev, Gupta, Kim & Vaz (2017)**, *A Dirty Dozen: Twelve Common Metric Interpretation Pitfalls* (KDD, 10 pp.) | OEC in industry | **Parts read** (pp. 1–4) | OEC vs guardrail metrics (p. 3) and Sample Ratio Mismatch (SRM) distorting averages. |
| **OECD/JRC (2008)** Handbook; **Baker (1992/2002)**; **Sen (1977)**; **Derringer & Suich (1980)**; **Belton & Gear (1983)**; **Dyer (1990)**; **Balk (1995/2008)**; **Klugman et al. (2011)** | Various | **Not found (paywalled / 403)** | Cited only where directly covered inside the read full-text sources above (e.g., Holmström & Milgrom fn. 11 for Baker; Ravallion WPS 5484 for HDI 2010; Diewert Ch. 16 for Balk; Liu & Zhang for Belton/Dyer). Carry no standalone claims. |
