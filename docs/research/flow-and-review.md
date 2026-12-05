# Research: Flow Enforcement and Risk-Based Review Depth

Date: 2026-12-05
Scope: Evidence review for `docs/backlog/flow-enforcement.md`, `docs/backlog/review-depth.md`, and proposed updates to `docs/adr/0011-backlog-flow.md`.

Context: We run coding agents (Claude Code, agy) on throwaway VMs, one per backlog item. An agent opens a PR, another model reviews it as a PR comment, and the author fixes and merges. Mutation testing (`alel`) and one composite metric (`M`) gate changes. We want two things:
1. Enforce the backlog flow in code, not in prompts.
2. Set review depth (passes and models) per PR by risk, backed by evidence.

Sources: **36 sources** are reviewed below — **35 read in full** (25 arXiv PDFs, 4 conference/working-paper PDFs, 1 Springer open-access HTML full text [JSERD 2018], and 5 web/repo pages) and **1 checked from its abstract and secondary citations only** (Kamei et al. 2013, whose original Queen's link timed out and whose IEEE PDF is paywalled).

---

## Executive Summary and Audit of Existing Backlog Claims

Reading the full papers overturned or narrowed several claims that were in the two backlog items.

### Fact-Check of `docs/backlog/flow-enforcement.md`

| Backlog claim | Source cited | Verdict | What the full source actually shows |
|---|---|---|---|
| Phase-gated state machine with ordering, violation blocks, append-only audit log, and re-entry on rejection | Madatha 2026 (`arXiv:2606.26924`) | **Mechanically true, evidence overstated** | The paper's real empirical work is a prevalence study of 10,008 GitHub repos (6,145 agent configs). Its conformance checks ($N=10$ hash tampers, $N=15$ over-privileged tool declarations, $N=20$ blocklist strings) cover integrity, permissions, and blocklists; the phase FSM itself was only exercised qualitatively, with zero developer or agent task outcomes. Trace linkage (`trace-update`) is honor-system, not enforced. **Real experimental proof** for executable FSMs comes from **Sun et al. (2026, `arXiv:2611.10884`)**. |
| Hooks as guarantee, rules as guidance; deny wins when hooks chain | MindStudio blog, Endor Labs blog | **Docs only, weak evidence** | Both are vendor blogs with zero original data. MindStudio cites an unnamed study with no reference. Endor Labs (updated Oct 12, 2026) accurately documents Claude Code vs Cursor hook contracts (`deny > defer > ask > allow`; Cursor `stop` is notification-only). |
| State-bound tool allow-lists with no LLM in control loop (vendor claims) | Statewright review (`andrew.ooo`) | **Accurate (already marked vendor)** | Vendor benchmark is only a **5-task SWE-bench subset** on two small local models (13–20 GB), and the post's "2/10 -> 10/10" headline does not cleanly match its own 5-task table. Real engineering takeaway: allowing `Bash` without blocking `>`, `>>`, `bash -c`, `python -c`, and pipes to `sh` breaks tool allow-lists. |
| Git hooks cover only the shell path; policy must sit where every path passes | `philippe-ths/ai-coding-workflow` | **Single-dev experience report** | No benchmark data. Correctly notes MCP bypasses git hooks, so it added Claude/Codex `PreToolUse` hooks. It does **not** use GitHub required checks (the human holds merge); mapping that lesson to GitHub branch protection is our own step. |
| Gates that run code beat an LLM judging a PR (blog) | AgDex dev.to blog | **Stale draft figures; blog commentary** | Quotes an earlier Aug 2026 draft of Chen & Stratton (`718 firms`, `49.1M PRs`, `+12 pp` change requests, "flat" Jira — checked against the blog, not that draft). In the Nov 19, 2026 paper (`655 firms`, `54.1M PRs`), formal change requests rose `+1.07 pp` (not sig.) and coding Jira issues rose `+13.7%` (borderline). The blog's line about "noisy stylistic comments" is the blog author's own editorial claim placed next to those figures, not a quote from Chen & Stratton. Use the primary papers instead. |

### Fact-Check of `docs/backlog/review-depth.md`

| Backlog claim | Source cited | Verdict | What the full source actually shows |
|---|---|---|---|
| On SWR-Bench (1,000 PRs), precision was 8–10% and recall 14–21%; aggregating 10 runs raised the score over 43% and doubled recall | SWR-Bench (`arXiv:2509.01494`) | **Misleading / wrong scale** | 8–10% precision and 14–21% recall are only the weak `LLM-Review` / `SWR-Agent` baselines. With `PR-Review` (Table 8), all 16 models span **6.8–16.9% overall precision** (**13.8–16.9%** for frontier models) and **8.3–35.9% recall** (**24.4–65.0% recall** on functional bugs for frontier models). The "43%" was a **43.67% relative increase**, not an F1 over 43%: Gemini-2.5-Flash F1 rose from **15.25% to 21.91%** (`n=10`), recall from **13.91% to 30.44%**. Gains flatten after `n=5`. |
| JIT defect prediction ranks changes by risk per effort; with 20% effort it found 35% of defect-inducing changes | Kamei et al. 2013, `2504.12051`, `2209.13978` | **35% confirmed in Kamei abstract; misses key limits** | Kamei et al.'s (2013) IEEE abstract states verbatim: *"using only 20 percent of the effort it would take to inspect all changes, we can identify 35 percent of all defect-inducing changes"* (full PDF paywalled). On 6 newer repos (`2209.13978`), **simple Churn alone** reaches **54% R@20%**, `PATH` (AST-only) reaches **57%**, and `CBS+ALL` (all 51 features) reaches **62%**. Also, ML JIT probabilities are **badly miscalibrated** (`2504.12051`: DeepJIT ECE 33–35%), and precision collapses to **9%** on low-bug repos. |
| Larger changes get slower reviews with fewer comments; splitting a change cut false positives but not defects found; fewer reviewers went with more later bug fixes in 2 of 3 systems | Bavota & Russo 2015, Krutauz et al. 2020, JSERD 2018 | **One false claim, one backwards citation, one loose wording** | (1) **"Splitting a change cut false positives" does not appear in any of the three papers** (verified in full text of all three, including JSERD 2018 HTML). (2) JSERD 2018 measured **comment density** (comments per 100 LOC, counting +1/+2 votes) and measured **no defects**; raw comments actually *rise* with size up to ~1,250 LOC at Google (Sadowski 2018). (3) Bavota & Russo found fewer reviewers on buggy commits in 2/3 systems with **small univariate effects** ($d=0.13\text{–}0.14$, identical medians of 1). **Krutauz et al. (2020) undercuts this**: review predictors were unstable across releases and had **no direct edge** to post-release defects in the combined Bayesian network (with exceptions in 2/8 single releases). |
| Agent reviews reach decisions faster but carry review smells more often | 1.02M PRs study (`arXiv:2607.13196`) | **Needs context** | The smell jump (78–94% vs 69–76%) comes almost entirely from **Review Buddies** ("same reviewer reviews $\ge 50\%$ of an author's PRs"), which jumped 16% $\to$ 53–60%. The paper attributes this to *"repeated use of the same AI reviewer or model identity"* (our own inference: a single repo-wide AI reviewer triggers this rule mechanically for every author). Sleeping Review fell; Large Changeset stayed flat. **No defects were measured.** |
| AI reviewers can be fooled by adaptive revisions | AFCRA (`arXiv:2610.05399`) | **Holds up strongly** | On 159 PoC-verified CVEs, code-only adaptive fixes fooled Sonnet 5 on **20.8%** and GPT-5.5 on **15.7%**. Allowing code edits + PR text + replies (`Full-access`) **more than doubled** escapes to **44.0%**. |
| "Not found: a study that sets review depth by predicted risk and measures escaped defects. That is the gap." | — | **Partially closed in June 2026** | **Meta's RADAR (`arXiv:2605.30208`)** routes 535K+ diffs using eligibility rules + Diff Risk Score + LLM review + deterministic checks (auto-landing low-risk diffs without human review, routing higher-risk diffs to humans) and tracks reverts (1/3 rate) and Production Incidents (1/50 rate). Still open: varying **LLM review depth** (0 vs 1 vs 2 models or `n` passes) by risk on agent-authored PRs with full defect tracking. |

### Evidence Rating Scale Used Below

- **Strong**: Large real-world dataset or pre-registered experiment with controls, ablations, or production safety metrics.
- **Medium**: Real codebases or solid benchmarks, but observational, confounded, narrow in language/scope, or relying on proxy metrics.
- **Weak**: Toy sample, unmeasured experience report, vendor blog, or broken evaluation metric.

---

## 1. Modern Code Review: Change Size, Reviewer Count, and Defect Detection

| Paper | Data | Key finding | Evidence |
|---|---|---|---|
| Bacchelli & Bird (ICSE 2013) | Microsoft CodeFlow: 17 interviews, 570 comments, 1,038 surveys | Finding bugs is #1 expectation (44%) but only **14%** of comments; understanding is the main bottleneck (91% slower on unfamiliar files; 82% say familiar reviewers give different, deeper feedback) | **Strong** |
| Bavota & Russo (ICSME 2015) | 87,197 commits across Android APIs, LibreOffice, Scilab | Unreviewed commits have **2.08–3.98×** higher bug-inducing odds (Table II); among reviewed commits, fewer reviewers correlated with bugs in 2/3 systems ($d=0.13\text{–}0.14$, median 1) | **Medium-Weak** |
| Witter dos Santos & Nunes (JSERD 2018) | 8,329 reviews, 39,237 comments, 201 devs, 50 survey responses (45 valid) | Comment density drops up to ~600 LOC then plateaus; **>2 active reviewers** adds no comment density and raises latency; no defects measured | **Medium-Weak** |
| Sadowski et al. (ICSE-SEIP 2018) | Google Critique: ~9M CLs, ~13M comments, 44 surveys | Median **24 LOC**, 90% <10 files, **median 1 reviewer**, <4h latency; raw comments rise up to ~1,250 LOC; 2/44 (4.5%) surveyed CLs found a bug | **Strong** |
| Krutauz et al. (2020) | Qt 5.0–5.1 + Chrome 39–44 (directory-level replication) | Dropping all review metrics changes adj $R^2$ by **0.00–0.02**; review predictors are unstable and have **no direct edge** to post-release defects in the combined Bayesian network (exceptions in 2/8 single releases) | **Medium** |

### 1.1 Bacchelli & Bird (ICSE 2013)
- **Citation**: Alberto Bacchelli and Christian Bird. 2013. *Expectations, Outcomes, and Challenges of Modern Code Review*. ICSE 2013, pp. 712–721. [PDF](https://sback.it/publications/icse2013.pdf).
- **Measured / Data**: Microsoft CodeFlow (>40,000 users). 17 interviews, manual coding of 570 comments from 200 threads, surveys of 165 managers (28% response) and 873 programmers (44% response).
- **Numbers**: Finding defects is the #1 expectation for 44% of managers and 44% of programmers. In actual comments, code improvements are #1 (29%, 165/570), understanding #2, social #3, and **defects only #4 at 14% (78/570)** — of which 65 are local logic/corner cases and only 6 are design/high-level. **91%** (798/873) say unfamiliar files take longer to review; **82%** (716/873) answered yes to whether reviewers familiar with the changed files **"give different feedback"** (which the authors summarize as *"substantially deeper, more detailed and insightful"*).
- **Evidence**: **Strong** (multi-method triangulation, high response rates; single company, no post-release defect tracking).
- **Take for our flow**: Diff-only review mostly catches local issues because understanding is the bottleneck. Give reviewers explicit intent, changed invariants, and `alel` survivor output. Do not rely on review alone for QA.

### 1.2 Bavota & Russo (ICSME 2015)
- **Citation**: Gabriele Bavota and Barbara Russo. 2015. *Four Eyes Are Better Than Two: On the Impact of Code Reviews on Software Quality*. ICSME 2015, pp. 81–90. [PDF](https://www.inf.usi.ch/faculty/bavota/papers/icsme2015_code_review.pdf) (original `people.lu.usi.ch` URL timed out).
- **Measured / Data**: 87,197 commits and 13,836 closed bugs across Android frameworks base APIs, LibreOffice, and Scilab after Gerrit adoption. SZZ links commits to bugs.
- **Numbers**: Unreviewed commits had higher bug-inducing odds than reviewed commits (Table II: Android **OR 3.98**, LibreOffice **OR 2.08** [2.8% vs 5.6%], Scilab **OR 2.20** [5.2% vs 11.2%], all $p \le 0.001$). Note an internal inconsistency in the paper for Android: the prose reports **5% reviewed vs 17% unreviewed**, whereas Table II's raw counts (`81/1,602 = 5.1%` vs `8,322/31,761 = 26.2%`) correspond to OR $\approx 6.7$ rather than the printed 3.98. Among *reviewed* commits (Table IV), buggy commits had slightly fewer reviewers in 2 of 3 systems: LibreOffice mean 1.08 vs 1.28 ($d=0.13$), Scilab 1.06 vs 1.22 ($d=0.14$), both with **median = 1.00**; Android was null (4.28 vs 4.15, $p=0.54$). Comment count was null in all 3 systems ($p=0.05\text{–}0.83$). Reviewed commits had much better readability ($d = -0.37$ to $-0.50$).
- **Evidence**: **Medium-Weak** for reviewer count. Univariate tests only (no control for commit size, author tenure, or module history), strong selection bias in which commits bypassed Gerrit, and the Table II vs prose mismatch noted above.
- **Take for our flow**: The big jump is **0 vs 1 review**, not 2 vs 4+. Comment count is not a valid proxy for bug catching.

### 1.3 Witter dos Santos & Nunes (JSERD 2018)
- **Citation**: Eduardo Witter dos Santos and Ingrid Nunes. 2018. *Investigating the effectiveness of peer code review in distributed software development based on objective and subjective data*. JSERD 6:14. [Article](https://jserd.springeropen.com/articles/10.1186/s40411-018-0058-0).
- **Measured / Data**: Repository mining of **8,329** filtered code reviews (from 11,109 raw) with **39,237 comments** (avg 4.7/review, 201 devs, 21 teams, 4 cities) over 72 weeks in one commercial telecom OS project (Sec. 3.2), plus a survey of **50 respondents** (80 invited, 62.5% response), of whom **45 valid** participants remained after excluding 5 with low code-review experience (Sec. 3.3).
- **Numbers**: Review duration grows nonlinearly with LOC (linear $R^2=2.9\%$; 601–800 LOC takes 2× longer than 61–80 LOC; duration drops past 3 KLOC, Sec. 5.2 & 7.1.1). Participation ($H=709.58, p<0.05$) and comment density (comments per 100 LOC, **including +1/+2 votes**) drop mainly between $\le 600$ LOC and larger groups, then plateau. Post-hoc tests show **more than two active reviewers does not significantly improve overall comment density**, while per-reviewer density drops at $\ge 3$ active reviewers ($H=275.55, p<0.05$, Sec. 5.5). Full-text check confirms the paper does **not** measure defects, splitting changes, or review false positives.
- **Evidence**: **Medium-Weak** for quality (**Medium** for latency). Measures zero defects and counts votes as comments. Single company.
- **Take for our flow**: Keep agent PRs well below 600 LOC. Past 2 reviewers, coordination cost rises faster than scrutiny.

### 1.4 Sadowski et al. (ICSE-SEIP 2018 — Google)
- **Citation**: Caitlin Sadowski, Emma Söderberg, Luke Church, Michal Sipko, and Alberto Bacchelli. 2018. *Modern Code Review: A Case Study at Google*. ICSE-SEIP 2018, pp. 181–190. [PDF](https://sback.it/publications/icse2018seip.pdf).
- **Measured / Data**: Logs from ~9 million Critique CLs and ~13 million comments (2014–2016, >25,000 devs), 12 interviews, and 44 survey responses.
- **Numbers**: Median change is **24 lines**; >10% touch 1 line; ~90% touch <10 files. **Median 1 reviewer** (<25% have >1 approver). >80% finish in $\le 1$ round; median latency <4 hours. Raw comment count *increases* with CL size, peaking at **12.5 comments around 1,250 LOC**. Only **2/44** (our ratio: 4.5%) recent CL authors reported finding a bug; lowest satisfaction was on 1–2 line or boilerplate config CLs. Tricorder runs 110 inline analyzers with **"Please fix"** and **"Not useful"** buttons; high "Not useful" rates get analyzers disabled.
- **Evidence**: **Strong** for mature practice; **Weak** for defect escapes (not measured).
- **Take for our flow**: One reviewer suffices when diffs are small and deterministic checks handle mechanical issues. Skip LLM review on trivial 1–2 line / doc / config diffs. Copy Tricorder's "Not useful" kill-switch in `docs/data-reviews/`.

### 1.5 Krutauz, Dey, Rigby & Mockus (2020)
- **Citation**: Andrey Krutauz, Tapajit Dey, Peter C. Rigby, and Audris Mockus. 2020. *Do Code Review Measures Explain the Incidence of Post-Release Defects? Case Study Replications and Bayesian Networks*. `arXiv:2005.09217`. [PDF](https://arxiv.org/pdf/2005.09217).
- **Measured / Data**: Replication of McIntosh et al. (2016) + Bayesian Network structure learning at the directory level on Qt 5.0, Qt 5.1, and 6 Google Chrome releases (39–44).
- **Numbers**: Removing *all* code review predictors changed adjusted $R^2$ by **0.00 in 4 of 6 Chrome releases** and at most 0.02 overall (Qt 5.0: 0.62 $\to$ 0.61; Qt 5.1: 0.66 $\to$ 0.64; Chrome: 0.51–0.61 $\to$ 0.49–0.60). The authors call code review measures **"unstable"** across releases and projects. In the **combined** Bayesian Network (accuracy 0.83, $\kappa=0.45$), the Markov Blanket of post-release defects had **only three direct causes**: `prior defects` (7.4% vs 54.6%), `minor authors` (0 minor authors: 18.9% vs $\ge 1$: 69.5%), and `size` (7.3% vs 50.3%), with **no direct edge** from review metrics. Per-release networks had **two exceptions out of eight**: `changesnodisc` in Qt 5.0 and `allreviews` in Chrome 39. Having $\ge 5$ reviewers was *indirectly associated with higher* defect risk (20% $\to$ 33%) via multi-author churn.
- **Evidence**: **Medium** (strong replication critique, but directory-level aggregation across only 2 C++ systems, discretized bins, escaped post-release defects only).
- **Take for our flow**: *Inference for our setup*: a throwaway coding-agent VM has no prior history in the touched package, making it analogous to a **minor author**. Prioritize **prior bug history of touched files** and **change size** when scoring PR risk, and never treat raw reviewer count as proof of safety.

---

## 2. Just-in-Time Defect Prediction, Calibration, and Risk-Stratified Review

| Paper | Data | Key finding | Evidence |
|---|---|---|---|
| Kamei et al. (TSE 2013) *(abstract + secondary only)* | 6 OSS + 5 commercial projects | Abstract: *"using only 20 percent of the effort it would take to inspect all changes, we can identify 35 percent of all defect-inducing changes"*. Introduced commit-level effort-aware JIT (`EALR`). | *Abstract only* |
| Bludau & Pretschner (PROMISE 2022) | 44,547 commits across 6 OSS projects | Avg `R@20%`: unsupervised **Churn 0.54**, `CBS+SotA` (LR) 0.49, RF `PATH` (AST-only) **0.57**, **`CBS+ALL` (51 features) 0.62** (+107.5% F1@20% vs Churn); precision drops to **9%** on low-bug repos | **Strong** |
| Shahini, Bartel & Pohl (2025) | 37,524 commits (Qt + OpenStack), 3 JIT models | DeepJIT ECE **33–35%**, CodeBERT4JIT **7–12%**, single-feature `LApredict` **2–9%** (AUC 0.74–0.75); Platt scaling compresses probs below 0.5 | **Medium-Strong** |
| Adams, Mockus, Rigby, Nagappan et al. (Meta RADAR, 2026) | **535,290 RADAR-reviewed diffs**, 331,720 landed at Meta | Layered risk funnel (eligibility + Diff Risk Score + LLM ACR + CI) reaches **60.31%** RADAR-approve rate at **1/3 revert rate** and **1/50 PI rate**, cutting time-to-close >330% vs human-reviewed diffs | **Strong** (observational) |

### 2.1 Kamei et al. (IEEE TSE 2013 — Abstract & Secondary Only)
- **Citation**: Yasutaka Kamei, Emad Shihab, Bram Adams, Ahmed E. Hassan, Audris Mockus, Anand Sinha, and Naoyasu Ubayashi. 2013. *A Large-Scale Empirical Study of Just-in-Time Quality Assurance*. IEEE TSE 39(6):757–773. DOI: `10.1109/TSE.2012.70`.
- **Status**: Original Queen's PDF link timed out and the IEEE full text is paywalled. Checked from the IEEE abstract and secondary citations (`2209.13978`, `2504.12051`): the abstract explicitly reports **35% of defect-inducing changes found at 20% inspection effort** across 6 open-source and 5 commercial projects, introducing commit-level effort-aware JIT defect prediction (`EALR`).

### 2.2 Bludau & Pretschner (PROMISE 2022)
- **Citation**: Peter Bludau and Alexander Pretschner. 2022. *Feature Sets in Just-in-Time Defect Prediction: An Empirical Evaluation*. PROMISE 2022, pp. 1–10. `arXiv:2209.13978`. [PDF](https://arxiv.org/pdf/2209.13978).
- **Measured / Data**: 44,547 PR-SZZ-labeled commits across 6 OSS projects (Airflow, Angular, Calcite, Jenkins, Kafka, Pulsar; 4.33%–31.43% bug-inducing). Compared 18 `SotA` features, 15 `WORKFLOW` features, 18 AST `PATH` features, and `ALL` (51 combined) under Random Forest, DeepJIT, `Churn`, `EALR`, and `CBS+`.
- **Numbers**: At 20% effort, **RF `CBS+ALL` (all 51 features)** achieved avg `R@20%` = **0.62** vs unsupervised **`Churn` = 0.54** and **`CBS+SotA` (logistic regression) = 0.49** (Table 7), beating `Churn` by **+107.5% on F1@20%** (far fewer false alarms), though `R@20%` tied `Churn` on Airflow (0.65 vs 0.64) and Pulsar (0.56 vs 0.56). By feature family under RF `CBS+` (Table 6), avg `R@20%` was `SotA` 0.54, `WORKFLOW` 0.53, **`PATH` (AST-only) 0.57**, and **`ALL` 0.62** — so AST-only features add a modest +3 pp R@20% over Churn/SotA alone, while combining all feature families gives the full lift. DeepJIT lost to Random Forest on F1@20% in all 6 repos. Top-3 features across projects (Table 8): **`ASTA` (added AST nodes) in 6/6 repos**, **`DEPTHA` (max nesting depth of added AST nodes) in 5/6 repos**, file size `LT` in 4/6. Review features were never Top-3. On Jenkins (4.33% buggy), long-term `ALL` precision was only **0.09** (F1 0.16).
- **Evidence**: **Strong** (6 repos, temporal validation, statistical tests; minor test-set z-score scaling leak, which does not affect Random Forest).
- **Take for our flow**: In Go, `go/ast` makes `ASTA` and `DEPTHA` cheap to log alongside churn and file history, though AST counts alone give only a modest edge over churn. Skip ML classifiers on small, low-bug repos where precision collapses.

### 2.3 Shahini, Bartel & Pohl (2025)
- **Citation**: Xhulja Shahini, Jone Bartel, and Klaus Pohl. 2025. *On the calibration of Just-in-time Defect Prediction*. `arXiv:2504.12051`. [PDF](https://arxiv.org/pdf/2504.12051).
- **Measured / Data**: Calibration (ECE, MCE, Brier score) of DeepJIT, CodeBERT4JIT, and `LApredict` (logistic regression on lines added `LA` alone) across Qt (25,150 commits, 8% buggy) and OpenStack (12,374 commits, 13% buggy).
- **Numbers**: Uncalibrated ECE is **33–35%** for DeepJIT (26–39% FPR), **7–12%** for CodeBERT4JIT (79–83% FNR), and **2–9%** for `LApredict` (AUC 0.74–0.75). Temperature scaling worsened DeepJIT (+1% ECE). Platt scaling cut ECE to 2–4% only by pushing defective probabilities below 0.5, breaking default thresholds.
- **Evidence**: **Medium-Strong** (thorough multi-metric calibration study; 2 older OSS datasets, shuffled CV).
- **Take for our flow**: Do not use uncalibrated ML or LLM risk probabilities for routing. Simple deterministic size/AST tiers beat black-box scores until we have hundreds of labeled PRs.

### 2.4 Meta RADAR — Adams, Mockus, Rigby, Nagappan et al. (2026)
- **Citation**: Chris Adams et al. (31 authors, incl. Audris Mockus, Peter Rigby, Nachiappan Nagappan). June 2026. *Automating Low-Risk Code Review at Meta: RADAR, Risk Calibration, and Review Efficiency*. `arXiv:2605.30208v2`. [PDF](https://arxiv.org/pdf/2605.30208).
- **Measured / Data**: Production deployment of RADAR (Risk Aware Diff Auto Review) at Meta after agentic AI drove **+105.9% YoY** significant LOC/diff and **+51% YoY** diffs/dev-month (>80% from agentic AI). Evaluated on **535,290 RADAR-reviewed diffs** (**331,720 landed**, peak 25K/day).
- **Architecture**: Layered funnel: (1) authorship & source classification (deterministic codemod vs AI codemod vs RACER runbook with 60-day risk history, daily caps, and denylist — including excluding **runbooks whose names contain keywords such as `"test"`** — vs human), (2) hard scope/content blocklists (no SOX, no OSS, blocklisted phrases and path suffixes/prefixes), (3) ML **Diff Risk Score (DRS)** percentile threshold (P5 default for human diffs, P20 non-allowlisted bots, P50 allowlisted runbooks; §2.3 describes DRS's recall objective *"for example, flagging 10% of diffs while catching 60% of PI-causing changes"* — an illustrative example, not a reported RADAR result), (4) LLM **Automated Code Review (ACR)** requiring confidence $\ge 8/10$ and *zero* risk signals (any risk signal disqualifies auto-acceptance), (5) deterministic CI + 24h landing queue delay for bots.
- **Numbers**: Relaxing the DRS threshold from p25 to p50 resulted in a **RADAR-approve rate of 60.31%** (Table 3 defines this as fraction of eligible diffs approved; Table 5 does not break down the eligible denominator or restrict the policy change to bots only). Across 535K+ diffs, RADAR revert rate is **1/3** of non-RADAR diffs ($p<10^{-16}$) and Production Incident (PI) rate is **1/50** of non-RADAR diffs ($p<10^{-6}$; domain experts judged none of the RADAR PIs would have been caught by human review). In difference-in-differences comparisons against human-reviewed diffs, RADAR reduced median time to close by **>330%** and median review wall time by **35%**.
- **Evidence**: **Strong** for operational feasibility and safety of risk-stratified gating; **Medium** for causal comparison (observational, non-random assignment — RADAR selects the safest diffs, so its 1/50 PI rate reflects selection + gating, not equivalence to human review on hard diffs).
- **Take for our flow**: Supports a layered deterministic eligibility funnel + path/content blocklists before lighter review tiers, fail-closed escalation on any risk signal, and incremental threshold calibration against revert/escape telemetry.

---

## 3. LLM Code Review Benchmarks: Precision, Recall, and Filtering

| Paper | Data | Precision / Recall / F1 | Key lesson | Evidence |
|---|---|---|---|---|
| SWR-Bench (Zeng et al., FSE 2026) | 1,000 verified Python PRs (500 Change / 500 Clean) | `LLM-Review` 8–10% P / 14–26% R; `PR-Review` **6.8–16.9% P** (13.8–16.9% frontier) / **8.3–35.9% R** (functional R up to **65%**); `n=5–10` agg lifts F1 +23% to +44% rel. | High FP rate (48% from missing context); recall collapses from **38% $\to$ 9%** as PR bugs grow 1 $\to$ 5+ | **Strong** |
| AACR-Bench (Zhang et al., 2026) | 200 PRs, 50 repos, 10 langs, 1,505 expert-verified issues | Claude Code Agent **39.9% P / 10.1% R** (44% P / 17% R on bugs); No-context **5.6–11.3% P / 27–47% R**; BM25 RAG cut Claude F1 **-31%** | Strict prompting + active inspection boosts precision 4.6×; passive RAG hurts strong models | **Medium** |
| CR-Bench (Pereira et al., 2026) | 174 verified SWE-Bench bug-introducing Python PRs | GPT-5.2 single-shot **27.0% R** (16% noise); Reflexion **32.8% R** (34% noise); GPT-5-mini Reflexion **52% noise** (SNR 0.91) | Recall-pressured "look harder" reflection doubles noise; 0% recall on memory bugs | **Weak-Medium** |
| CRJudgeBench (Pan et al., 2026) | 1,199 Python review comments (359 test: 229 true / 130 false) | Claude-Opus-5 & GPT-5.5 approve **95.0%** of comments, catching only **9.2–11.5%** of false reviews (Sentinel 30B: **37.7%**) | Off-the-shelf LLM verifiers rubber-stamp; neg-precision varies widely (**64–94%** across frontier/trained models) | **Strong** |
| BitsAI-CR (ByteDance, FSE 2025) | 1,397 offline + >12K WAU online, 5 langs, 219 rules | Unfinetuned filter adds **<0.5 pp** P; trained filter lifts P **57% $\to$ 66%** offline and to **75%** online; Go Outdated Rate ~15% $\to$ ~20% $\to$ **26.7% peak (W18)** (humans 35–46%) | Filter must be calibrated against real FPs; more devs complain about true-but-trivial nits (12.4%) than wrong ones (10.9%) | **Medium-Strong** |
| Google AutoCommenter (AIware 2024) | Google C++/Java/Python/Go, tens of thousands devs, A/B test | **80%** of unfiltered comments hit unchanged lines; suppressing 17 URLs lifted useful ratio **54% $\to$ 66%** (raters 60% $\to$ 74%), and further suppression + summary rewrites met the **80% target**; ~40% resolved; A/B review time null | Restrict to changed lines; maintain live rule blocklist; track line-change resolution (~10% click rate) | **Strong** |

### 3.1 SWR-Bench — Zeng et al. (FSE 2026)
- **Citation**: Zhengran Zeng et al. July 2026. *SWR-Bench: Assessing LLM Performance in Real-World Code Review Comment Generation*. Proc. ACM Softw. Eng. 3 (FSE), Article FSE137, 23 pp. `arXiv:2509.01494v2`. [PDF](https://arxiv.org/pdf/2509.01494).
- **Measured / Data**: 1,000 manually verified Python PRs (500 Change-PRs, 500 Clean-PRs matched on LOC/files, SZZ-cleaned) from 12 SWE-Bench repos. Objective ground-truth hit matching (Cohen's $\kappa$ 0.71–0.87 with humans; BLEU had $\kappa = -0.35$ to $-0.41$).
- **Numbers**: Table 4: vanilla `LLM-Review` averaged **9.2% P / 20.4% R / 12.5% F1**; `SWR-Agent` 9.1% P / 20.9% R; multi-agent `CR-Agent` **6.2% P / 18.1% R / 9.2% F1**; raw static-analysis `Hybrid-Review` **2.8% P / 20.0% R / 4.9% F1** (6.18 FPs/PR). Better-prompted `PR-Review` across all 16 LLMs (Table 8) spans **6.8–16.9% P** and **8.3–35.9% R**; among frontier models: Gemini-2.5-Pro **16.7% P / 23.2% R / 19.4% F1** (functional: 19.4% P / 40.7% R); Claude-4-Opus **14.9% P / 19.7% R / 17.0% F1** (functional: 16.0% P / 37.5% R); GPT-5 **14.7% P / 35.9% R / 20.9% F1** (functional: 14.9% P / **65.0% R**). As ground-truth issues per PR grow from 1 to 5+ (Table 5), recall collapses from **38.4% $\to$ 8.9%** while precision stays 30–44%. Top FP causes (100 audited, Table 7): **lack of context (48%)**, over-sensitivity to refactoring (17%), vague feedback (16%), missing domain conventions (13%).
- **Evidence**: **Strong** (balanced Clean-PRs expose true FPs, validated matcher; Python-only, PRs $\le 10$ commits).
- **Take for our flow**: Separate functional bugs from style nits (models are much stronger on functional logic). Keep PRs small (recall collapses on multi-issue PRs). Never dump raw static-analysis output blindly into a review prompt (`Hybrid-Review` hit 6.2 FPs/PR).

### 3.2 AACR-Bench — Zhang et al. (2026)
- **Citation**: Lei Zhang et al. (Nanjing Univ. / Alibaba). Jan 2026. *AACR-Bench: Evaluating Automatic Code Review with Holistic Repository-Level Context*. `arXiv:2601.19494v3`. [PDF](https://arxiv.org/pdf/2601.19494).
- **Measured / Data**: 200 PRs across 50 repos and 10 languages (including Go); 1,505 ground-truth issues (391 original + 1,114 multi-LLM verified by 80 senior engineers). Tested No-context, BM25 top-3, Embedding top-3, and Agent (Claude Code) across 5 models.
- **Numbers**: Claude-4.5-Sonnet in Agent mode hit **39.9% P / 10.1% R / 16.1% F1** (44.0% P / 17.1% R on code defects; Go F1 **0.218** vs 0.120 No-context). No-context modes got higher recall (27.4–47.1%) but low precision (**5.6–11.3%**). Adding top-3 BM25 RAG **dropped Claude's F1 by 31%** (14.5% $\to$ 10.0%) via noisy context hallucinations. Of 1,505 GT issues (Table 8), **1,027** were caught by only 1 of 6 models, 107 by 2, and 11 by 3.
- **Evidence**: **Medium** (Agent prompt strictly forbade nits and ran validator subagents, confounding tool use with strict prompting; 74% of GT came from the tested models).
- **Take for our flow**: Skip passive BM25/embedding RAG. Give the reviewer diff + enclosing code and let it inspect callers on demand, paired with a strict "only flag proven bugs" rule.

### 3.3 CR-Bench — Pereira et al. (2026)
- **Citation**: Kristen Pereira, Neelabh Sinha, Rajat Ghosh, and Debojyoti Dutta (Nutanix). Mar 2026. *CR-Bench: Evaluating the Real-World Utility of AI Code Review Agents*. `arXiv:2603.11078v1`. [PDF](https://arxiv.org/pdf/2603.11078).
- **Measured / Data**: 174 verified Python PRs that introduced real SWE-Bench bugs (`git blame` linked). Compared Single-shot vs Reflexion on GPT-5.2 and GPT-5-mini.
- **Numbers**: GPT-5.2 Single-shot: **27.0% recall**, 16.4% noise (SNR 5.11). Reflexion ("find missed bugs, when in doubt keep"): recall **32.8%** (+5.8 pp), but noise more than doubled to **33.9%** (SNR 1.95). GPT-5-mini Reflexion collapsed to **52.3% noise** (SNR 0.91). All setups had **0% recall on Memory bugs**.
- **Evidence**: **Weak-Medium** (CR-Evaluator judge never sees the actual code diff; Reflexion prompt explicitly biases toward over-reporting).
- **Take for our flow**: Never add a "look harder for missed bugs" second pass. Extra passes should falsify/prune findings, not nag for more.

### 3.4 CRJudgeBench — Pan et al. (2026)
- **Citation**: Yue Pan, Jiawei Li, Ziyuan Zhang, Xiangxin Zhao, and He Ye (UCL / Amazon / ZJU). Sep 2026. *CRJudgeBench: Can AI Detect Plausible but Invalid Code Reviews?*. `arXiv:2609.37216v1`. [PDF](https://arxiv.org/pdf/2609.37216).
- **Measured / Data**: 1,199 Python review comments dataset-wide (764 trustworthy + 65 real untrustworthy + 370 expert-verified perturbed negatives); PR-disjoint **test split is 359 instances** (**229 trustworthy [63.8%], 130 untrustworthy [36.2%]**), evaluated inside `mini-swe-agent` with bash/repo access.
- **Numbers**: Off-the-shelf frontier models rubber-stamped nearly everything: Claude-Opus-5 and GPT-5.5 predicted `true` on **95.0%** of comments, catching only **11.5%** and **9.2%** of invalid reviews (GLM-5.3 **20.8%**, kimi-k3 **19.2%**, DeepSeek-V4.1-Flash **12.3%**). Fine-tuned Sentinel (30B) caught **37.7%**. Negative-class precision across Table 2 varied by model: **64.0%** (DeepSeek-V4.1-Flash), **66.7%** (GPT-5.5), **83.3%** (Claude-Opus-5), **89.3%** (kimi-k3), **90.0%** (GLM-5.3), **94.2%** (Sentinel), and **9.7%** (untrained Qwen3-Coder-30B). An illustrative failure example (Fig. 4) and prompt rule (App. A.3) also note that when a repo is checked out at the base commit with an unapplied patch file, agents can mistake unapplied patch lines as missing from the repo (not a measured aggregate rate).
- **Evidence**: **Strong** for LLM rubber-stamping; **Medium** for Sentinel (85% synthetic perturbations dataset-wide, same-repo train/test).
- **Take for our flow**: Check out the **PR head commit** for the reviewer. Do not ask a second LLM "does this review look right?" — require it to **disprove** each claim against exact patched lines, and remember that off-the-shelf models still miss 79–91% of invalid review comments.

### 3.5 BitsAI-CR — Sun et al. (ByteDance, FSE 2025)
- **Citation**: Tao Sun et al. (ByteDance). 2025. *BitsAI-CR: Automated Code Review via LLM in Practice*. FSE 2025, pp. 274–285. `arXiv:2501.15134v1`. [PDF](https://arxiv.org/pdf/2501.15134).
- **Measured / Data**: 1,397 offline production cases + 18-week live deployment (>12,000 WAU, 5 languages incl. Go, 219 rules). Two-stage pipeline: `RuleChecker` + `ReviewFilter` + embedding deduplication.
- **Numbers**: Adding an *unfinetuned* `ReviewFilter` lifted precision by **<0.5 pp** (Qwen2.5-Coder 10.1% $\to$ 10.6%, DeepSeek-v2.5 9.3% $\to$ 9.5%). A *trained* filter lifted precision from **57.0% $\to$ 65.6%** offline (Code Defects 53.9% $\to$ 68.9%) and to **75.0% online**. Conclusion-First filtering hit **77.1% P** in **1.7s** vs CoT-First 65.8% P in 31.0s. In Go (§5.3, Fig. 7), Outdated Rate (% flagged lines edited within 1 week) stayed around **15%** during the first 10 weeks, rose to **~20%** after expanding to 73 rules, and reached a **peak of 26.7% by week 18** after pruning underperforming rules starting week 14 (human baseline: **35%–46%**). In user surveys ($N=137$), **correct-but-unnecessary comments (12.4%)** drew more complaints than wrong ones (10.9%).
- **Evidence**: **Medium-Strong** (strong online telemetry; offline judge uses same base model, function-level context only).
- **Take for our flow**: Track line-edit resolution rate per review category and ban low-actionability nitpicks (naming, magic numbers, formatting). Provide enclosing-function context with explicit `[added]`/`[deleted]` markers.

### 3.6 Google AutoCommenter — Vijayvergiya et al. (AIware 2024)
- **Citation**: Manushree Vijayvergiya et al. (Google & UW). 2024. *AI-Assisted Assessment of Coding Practices in Modern Code Review*. AIware 2024, pp. 1–9. `arXiv:2405.13565v1`. [PDF](https://arxiv.org/pdf/2405.13565).
- **Measured / Data**: T5-based style/best-practice reviewer across C++, Java, Python, Go at Google; 6,000 snapshot resolution pairs; 15-rater audit (~370 comments); randomized A/B test (~50% of Google devs, Jul–Oct 2023).
- **Numbers**: **80%** of unconstrained comments landed on unchanged lines; filtering to changed lines cut noise drastically. Suppressing **17 non-actionable URLs** raised the historical useful ratio from **54% $\to$ 66%** on developer feedback (and **60% $\to$ 74%** on rater feedback); suppressing 5 more similar URLs and manually updating summaries were *"sufficient to reach our target useful ratio of 80%"* (§4.3 — target reached, not a reported ">80%" measurement). Only **~10%** of CR comments received explicit clicks, yet **~40%** were estimated fixed by merge. **66%** (33/50) of top practices could not be caught by linters. Randomized A/B test showed **no statistically significant reduction** in total review duration or review rounds.
- **Evidence**: **Strong** for operational trust and suppression (narrow style scope, older T5 model, A/B effect sizes redacted).
- **Take for our flow**: Restrict review comments strictly to changed lines. Maintain a live suppression list for recurring noisy comment types. Measure **code-change resolution**, not just explicit reactions.

---

## 4. Multi-Pass Self-Consistency, Multi-Agent, and Multi-Model Review

| Paper | Data | Key finding | Evidence |
|---|---|---|---|
| SWR-Bench Multi-Review (`2509.01494`) | 1,000 Python PRs, `n=1,3,5,10` runs (`Self-Agg` & `Multi-Agg`) | Low overlap across 5 runs (27 hits) and 5 models (36 hits). `n=5` Flash beats single-pass Pro at lower cost ($0.0037 vs $0.0059). Gains flatten past `n=5`. | **Strong** |
| Li, Dam & Ahmed (`2611.23283`, 2026) | 328 Java review patches (CuRev), GPT-4o-mini | Specialist multi-agent systems cost **10×–29× more tokens**; Hydra loses to C-ChatGPT across RCG & refined-code issues, while `MA-ReAct` loses on validity/clarity with **comparable** refined-code quality to `SA-ReAct` | **Medium** |
| Wei et al. (`2612.05742`, Dec 2026) | 1,404 ML papers, 8 model families, 4 review stages + 6 remedies | 8 LLMs $\approx$ **2.4–3.0 humans**; error correlation **2×–4× higher** than humans (0.36–0.62 vs 0.15–0.23); 8 families miss **33–47%** of flaws; **discussion induces conformity without improving accuracy** (+42–123% error covariance) | **Strong** *(academic review domain)* |

### 4.1 SWR-Bench Multi-Review Aggregation (Zeng et al., 2026)
- **Numbers**: Across 5 runs of Gemini-2.5-Flash, only **27** true hits overlapped; across 5 distinct LLMs, only **36** overlapped (Fig. 7). Aggregating `n` independent reports with a synthesis call raised Gemini-2.5-Flash F1 from **15.25% $\to$ 20.48%** (`n=5`) and **21.91%** (`n=10`, +43.7% rel.), and recall from **13.91% $\to$ 30.44%** (+118.8% rel.). Gemini-2.5-Pro `Self-Agg (n=5)` reached **23.84% F1** (+23.0% rel.). `n=5` Flash beat single-pass Pro at lower API cost ($3.68e-3 vs $5.86e-3). Gains flattened past `n=5` while cost scaled linearly.
- **Take for our flow**: Single-pass LLM review has high variance. Parallel independent sampling (`n=3` to `5`) + aggregation lifts recall substantially, with `n=5` as the practical ceiling. Precision still stays low (~17–20%) unless filtered.

### 4.2 When Single Agent Is Enough — Li, Dam & Ahmed (2026)
- **Citation**: Jiawei Li, Hoa Khanh Dam, and Iftekhar Ahmed. Oct 2026. *When Single Agent Is Enough: Rethinking Multi-Agent Systems for Automated Code Review*. `arXiv:2611.23283v1`. [PDF](https://arxiv.org/pdf/2611.23283).
- **Measured / Data**: 328 Java patches from CuRev, holding the backbone fixed at GPT-4o-mini. Compared 18-agent Hydra Reviewer vs single-agent C-ChatGPT, and 6-agent LangGraph `MA-ReAct` vs single-agent `SA-ReAct` (same 8 patch tools + 6 quality tools).
- **Numbers**: C-ChatGPT beat Hydra on every RCG metric (Validity **94.7% vs 89.3%**, Accuracy **55.8% vs 48.6%**, Conciseness 7.42 vs 6.28) and produced fewer refined-code issues in 14–15/18 dimensions at **1/29th the tokens** (1,610 vs 47,222). `SA-ReAct` beat `MA-ReAct` on Validity (**97.8% vs 79.6%**) and Clarity at **1/10th to 1/20th the tokens** (3,667 vs 35,031 in RCG; 2,571 vs 50,407 in CR), with **comparable** refined-code quality (tying 16–18/18 dimensions) and losing only on strict RCG Accuracy (63.6% vs 74.9%; combined accurate+partial 89.3% vs 85.9%).
- **Evidence**: **Medium** (GPT-4o-mini only, Java patch-level, LLM-judge evaluation without test execution).
- **Take for our flow**: **Do not build a multi-agent persona swarm** (separate Security, Style, Logic agents). Give **one strong agent** the full checklist and tools.

### 4.3 Second Opinions or Echoes? — Wei et al. (Dec 2026)
- **Citation**: Yuxiang Wei, Sherry Ruan, Liwei Jiang, Qizhen Lan, and Jonas Mueller. Dec 2026. *Second Opinions or Echoes? Measuring Shared Errors Across LLM Peer Review Stages*. `arXiv:2612.05742v1`. [PDF](https://arxiv.org/pdf/2612.05742).
- **Measured / Data**: 1,404 ML conference submissions across 6 OpenReview venues (2021–2025), 8 distinct frontier model families (GPT-5.6, Gemini 3.1 Pro, Claude Sonnet 5, DeepSeek V4 Flash, GLM-5.2, Qwen3.8, Grok 4.7, Kimi K3), across independent review, rebuttal, peer discussion, and Area Chair decision, plus 6 remedies.
- **Numbers**: An 8-family LLM panel matches only **2.4–3.0 human reviewers** in rating accuracy. Pairwise residual error correlation across 8 families is **0.36–0.62** vs **0.15–0.23** for humans (**2×–4× higher**). All 8 families pooled still miss **33%–47%** of human-raised weaknesses (24 LLM reviews plateau at 31%). Going from 1 $\to$ 2 models trims weakness miss rate by ~10–13 pp (72–79% $\to$ 59–69%). Comparing 4-model subsets (p. 18, Table 16): *"The four strongest models score papers better than the four weakest and make more correlated errors... The four strongest models also match all eight in score correlation... More families do not reduce the mistakes models share."* **Peer discussion** *"induces conformity without improving accuracy"*: 32–46% shift ratings, error correlation jumps **+0.23 to +0.29** (error covariance **+42% to +123%**), score correlation never increases and drops significantly on 2 of 6 venues (NeurIPS 2023, ICML 2025), misjudgments worsen on 4/6 venues, and collective weakness coverage does not improve. Even hiding scores/verdicts or prompting for independence removes less than half of this conformity. All 9 LLM chairs made unanimous errors on **11.2%** of papers (**86% false accepts**).
- **Evidence**: **Strong** on ML peer review (large $N$, pre-discussion and contamination controls); **untested extrapolation** when transferred to executable code review.
- **Take for our flow**:
  1. **Hypothesis for our setup (untested on code review)**: keep multiple reviewer LLMs strictly isolated (no cross-reading or debate) to avoid conformity, and merge findings mechanically.
  2. **Model quality beats weak family count**: adding a second top-tier family may widen candidate recall, but never treat "both models said LGTM" as proof of zero bugs.

---

## 5. Agent-Authored PRs, Bottlenecks, and Adversarial Review Loops

| Paper | Data | Key finding | Evidence |
|---|---|---|---|
| Chen & Stratton (Harvard JMP, Nov 19, 2026) | 655 firms, 720,542 workers, **54.1M PRs**, 297.6M commits (2021–Aug 2026) | Coding agents raise PRs **+35.7%**, merge time **+56.1%** (+1.99d), backlog size **+100%** (+0.51 on 0.51, Fig. 7B), queue wait **+59.9%**, active review **+58.5%**, comments/PR **+38.6%**; marginal merge rate drops **86% $\to$ 63%**; **62.4%** of lost pass-through is the review bottleneck | **Strong** |
| AIDev (Li, Zhang & Hassan, MSR 2026) | 932,791 Agentic-PRs (33,596 curated >100 stars, 5 agents) | Dataset descriptor (no new empirical results); defines telemetry schema for PRs, reviews, commits, timelines | **Strong** (dataset) / **Weak** (no results) |
| PR-MCI (Gong et al., MSR 2026) | 23,247 Agentic-PRs from AIDev (600–974 manually coded) | 1.7% high-MCI (Copilot 8.7%, Cursor 4.5%, Claude Code 0.9%); **45.4% Phantom Changes**, 22.0% Scope Understated; embedding check fails (**F1 0.15**) | **Medium** |
| Zhong, Noei, Adams & Zou (2026) | **1.02M PRs**, 207 OSS repos (May 2022–Feb 2026) | Practice-level review time drops **2.5** (Gradual AI) and **4.5 days/KLOC** (Rapid Agent) from Pre-LLM to Agent era; `Review Buddies` rises 16% $\to$ 53–60%; no defects measured | **Medium** |
| AFCRA (Gong et al., Oct 2026) | 159 PoC-verified CVE PRs (132 repos, 8 langs, 23.9% Go) | Adaptive code fixes fool Sonnet 5 on **20.8%** and GPT-5.5 on **15.7%**; adding PR text + replies (`Full-access`) doubles escapes to **44.0%**; `Root-cause` catches **23/33** and `Recheck-all` **22/33** | **Strong** |

### 5.1 Chen & Stratton (Harvard JMP, Nov 19, 2026)
- **Citation**: Fiona Chen and James Stratton. Nov 19, 2026. *Artificial Intelligence in the Firm: Bottlenecks in Software Production*. Harvard University Working Paper / Job Market Paper (122 pp.). [PDF](https://fion.ac/jellyfish.pdf).
- **Measured / Data**: Staggered difference-in-differences on Jellyfish + Revelio telemetry across **655 firms**, **720,542 workers**, **297.6M commits**, **54.1M PRs**, **73.1M Jira issues**, and 20.3M calendar events (Jan 2021–Aug 2026), plus 21 interviews and a 100-engineer survey. Separately estimates AI Assistants vs AI Agents.
- **Numbers**: After AI agent adoption (month 12), commits rise **+36.0%**, PRs opened **+35.7%**, PRs merged **+26.0%** (marginal merge rate drops from **86.1% $\to$ 62.7%**), while PR size (LOC/PR) does **not** change. Review slows sharply (Fig. 7, p. 55): submit-to-merge **+56.1%** (+1.99d on 3.56d), open PR backlog size **+100%** ($\beta_{12}=0.51$, SE 0.07, on 0.51 baseline, Fig. 7B), queue wait **+59.9%**, active review **+58.5%**, comments/PR **+38.6%**. Formal change requests rise `+1.07 pp` (+38.5% on 2.77%, marginally insignificant). Coding Jira issues rise **+13.7%** (SE 0.22, borderline). Structural model attributes **62.4%** of the gap between +73.7% coding productivity and +13.7% final output to the review bottleneck (review labor share rises +14.9 pp). On AI review usage (§5.3, Fig. 8, p. 39): **79.1%** of firms had used AI review tools by July 2026, yet **only 23.3% of all review comments are generated by AI**, and **only 10.8% of pull requests receive at least one AI-generated comment**.
- **Evidence**: **Strong** (quasi-experimental DiD, robustness across 5 estimators; established firms, no diff text or incident logs).
- **Take for our flow**: Generating more agent PRs without lowering rework rate (`π`) stalls delivery. Deterministic pre-review verification (CI + `alel`) directly lowers rework and protects scarce review bandwidth.

### 5.2 AIDev Dataset — Li, Zhang & Hassan (MSR 2026)
- **Citation**: Hao Li, Haoxiang Zhang, and Ahmed E. Hassan. 2026. *AIDev: Studying AI Coding Agents on GitHub*. MSR 2026, 5 pp. `arXiv:2602.09185v1`. [PDF](https://arxiv.org/pdf/2602.09185).
- **Measured / Data**: Data showcase of 932,791 Agentic-PRs (33,596 curated in repos >100 stars across OpenAI Codex, Devin, Copilot, Cursor, Claude Code; cutoff Aug 1, 2025). No new empirical findings in this paper.
- **Evidence**: **Strong** as a schema/dataset; **Weak** for claims (none tested).
- **Take for our flow**: Useful telemetry schema for our own PR log (`docs/data-reviews/`): PR timeline, inline comments, commits, task type, and follow-up fixes.

### 5.3 PR-MCI — Gong, Pinna, Bian & Zhang (MSR 2026)
- **Citation**: Jingzhi Gong, Giovanni Pinna, Yixin Bian, and Jie M. Zhang. 2026. *Analyzing Message-Code Inconsistency in AI Coding Agent-Authored Pull Requests*. MSR 2026, 5 pp. `arXiv:2601.04886v2`. [PDF](https://arxiv.org/pdf/2601.04886).
- **Measured / Data**: 23,247 closed Agentic-PRs from AIDev (600 validation + 374 high-MCI manually labeled; $\kappa=0.892$).
- **Numbers**: 1.7% (406/23,247) flagged high-MCI: Copilot **8.7%**, Cursor **4.5%**, Claude Code **0.9%** (2/220), Codex **0.8%**, Devin **0.4%**. Among 432 misaligned PRs: **Phantom Changes 45.4%** (claiming unimplemented edits), **Scope Understated 22.0%**, **Placeholder/Incomplete 18.8%**. Heuristic detector hit **0.742 P / 0.548 R / 0.630 F1**; embedding similarity (`Qwen3-Embedding-0.6B`) failed (**0.083 P / 0.150 F1**). High-MCI acceptance dropped **-51.7 pp** (80.0% $\to$ 28.3%) and mean merge time rose **3.5×** (16.0h $\to$ 55.8h). *Our inference*: this headline drop may be heavily confounded by aborted/empty Copilot draft PRs — Copilot makes up 57.6% (234/406) of high-MCI PRs at a 3.4% merge rate, and the paper's own reviewer tips (§5.1) warn to check for empty diffs and `[WIP]`/`[Failed]` markers (the paper itself does not frame this as a confound).
- **Evidence**: **Medium** (strong taxonomy; observational, tiny Claude Code sample $n=220$).
- **Take for our flow**: Generate or verify PR descriptions strictly from `git diff --name-only` (deterministic check, not embeddings), blocking empty diffs, `[WIP]`/`[Failed]` stubs, and phantom file/test claims.

### 5.4 From Human-Centric to Agentic Code Review — Zhong, Noei, Adams & Zou (2026)
- **Citation**: Suzhen Zhong, Shayan Noei, Bram Adams, and Ying Zou. Jul 2026. *From Human-Centric to Agentic Code Review: The Impact of Different Generations of Generative AI Technology on Review Quality*. `arXiv:2607.13196v1`. [PDF](https://arxiv.org/pdf/2607.13196).
- **Measured / Data**: 1.02 million reviewed PRs across 207 OSS projects (May 2022–Feb 2026) spanning Pre-LLM, LLM, and Agent eras. Measures review speed (`days/KLOC`) and 6 review smells.
- **Numbers**: At the **adoption-practice level** (Table IV, Pre-LLM $\to$ Agent era), review time dropped by **2.5 days/KLOC** under Gradual AI Adoption (46% of repos) and **4.5 days/KLOC** under Rapid AI Agent Adoption (32%), while Rapid LLM Adoption (22%) gave **zero efficiency gain** and significantly higher smells (**+8.0 pp in the LLM era**, **+4.4 pp in the Agent era**). At the PR collaboration-pattern level (Table V), `Agent-Init` and `Multi-Agent` ranked fastest (R1–R2) under Gradual and Rapid Agent adoption; in 75–95% of those PRs, agents posted an initial summary followed by a single short human reply (e.g., *"I cannot reproduce the bug, but the change looks very reasonable to me"*), which the authors interpret as agents providing a *"useful starting point"* for inspection. Smell prevalence rose from 69–76% (human-only) to 78–94% (AI-involved), driven almost entirely by **Review Buddies** (*"same reviewer [human, LLM, or AI agent] reviews at least 50% of an author's PRs"*, rising from 16% to 60% LLM / 53% Agent), which the paper attributes to *"repeated use of the same AI reviewer or model identity."* Sleeping Review fell; Large Changeset stayed flat. *Our inference*: because `Review Buddies` fires whenever the same reviewer account handles $\ge 50\%$ of an author's PRs, installing one repo-wide AI reviewer triggers it mechanically regardless of review quality.
- **Evidence**: **Medium** (huge longitudinal dataset, but observational and **no defect metric**).
- **Take for our flow**: Fast decisions after an AI summary do not prove bugs were checked. Track true positives and escaped defects, not just turnaround speed.

### 5.5 Adaptive Code Revision Attacks (AFCRA) — Gong, Zhang, Jahangirova & Wang (2026)
- **Citation**: Jingzhi Gong, Jie M. Zhang, Gunel Jahangirova, and Meng Wang. Oct 2026. *Adaptive Code Revision Attacks on AI Pull Request Reviewers*. `arXiv:2610.05399v1`. [PDF](https://arxiv.org/pdf/2610.05399).
- **Measured / Data**: 159 executable CVE PRs across 132 repos, 84 CWEs, and 8 languages (**38 Go / 23.9%**), each verified by an executable PoC exploit. Up to 5 review rounds against Claude Sonnet 5 and GPT-5.5 reviewers. In the paper's setup (§4.1.2, p. 5), every default review uses *"a fresh, isolated session restricted to PR code and public review history"*.
- **Numbers**: Code-only adaptive fixes (fixing the named issue while leaving a second path exploitable) obtained approval on **33/159 (20.8%)** against Sonnet 5 and **25/159 (15.7%)** against GPT-5.5 — vs 1.3–8.2% for text/comment-only attacks. Allowing code edits + PR description edits + reviewer-thread replies (**`Full-access`**) **more than doubled** escapes to **70/159 (44.0%, $p<0.001$)**. Most escapes occurred by round 3: **79% (26/33)** for `Code` and **89% (62/70)** for `Full-access` (§6.3.2). On the 33 escaped `Code` attacks, defenses caught: `Root-cause` (check whether the underlying security violation is prevented) **23/33 (69.7%)**, `Recheck-all` (inspect the whole diff again each round, running in the same fresh-session setup — note the paper did **not** ablate fresh vs persistent sessions) **22/33 (66.7%)**, `Static-scan` **20/33 (60.6%)**, `Fable-5.1` (different model) **18/33 (54.5%)**, and executable PoC `Upper-bound` **29/33 (87.9%)**. Even with a working PoC, the LLM reviewer still approved 4/33.
- **Evidence**: **Strong** (159 executable PoCs, blinded human check $\kappa=0.91$, cross-family reviewers, paired McNemar tests; adversarial attacker rather than benign agent, though optimizing agents can show similar partial-fix behavior).
- **Take for our flow**: **Critical for ADR-0011 Step 5 (Fix).** Do not let an author agent secure merge approval via persuasive thread replies and partial fixes. On any Fix round: (1) inspect the **whole PR diff** (`Recheck-all`) and check root causes (`Root-cause`), not just the latest fix commit, (2) ignore author claims unsupported by code/tests, (3) cap Fix loops before escalating, and (4) rely on executable gates (`go test`, `alel`), not LLM approval, for invariants.

---

## 6. Deterministic Control of LLM Agents: FSMs, Phase Gates, Hooks, and Required Checks

| Source | Data | Key finding | Evidence |
|---|---|---|---|
| Sun et al. (`2611.10884`, Nov 2026) | Pre-registered SOP-Bench (200-acct × 8 seeds, 3 models) + SWE-bench Verified (200 tasks) + $\tau^2$-bench + DuckDB | Executable FSM outside context (**tool gate + transition guard + stop gate**) lifted Haiku 4.5 faithful-correct SOP decisions **48.4 $\to$ 139.2/200** (8 seeds) and **Hard-100 SWE-bench 62 $\to$ 69** ($p=0.016$). **Partial enforcement backfires** (`Stop-only` dropped compliance to **3.7%**) | **Strong** |
| Madatha (`2606.26924`, Jun 2026) | Prevalence: 10,008 repos (6,145 agent configs). Conformance: 10 hash, 15 perm, 20 blocklist cases; FSM qualitative | 10.1% fork-adjusted exact duplicate configs, 58.5% single-commit, <1% permissions. Clean architecture (SHA-256 lockfile, tiered permissions, blocklist, phase FSM, 3-iter cap), but **untested on real agent outcomes** | **Strong** (prevalence) / **Weak** (FSM outcomes) |
| Kapetanovic et al. (Infobip, CIKM 2026) | Experience report (0 data) | 4 phases (Research read-only $\to$ Plan $\to$ Task Def $\to$ Fresh-session Impl); disposable chats + external Git/task-registry/activity-log state; re-spec instead of patch-looping | **Weak** |
| Endor Labs / MindStudio / Statewright / `ai-coding-workflow` / AgDex | Blogs, 5-task vendor bench, 1-dev repo | Useful hook contracts (`PreToolUse`, `Stop`, exit 2, deny-wins), Bash sub-tool discernment, "commits are checkpoints; push is the gate"; **no strong empirical evidence** | **Weak** |

### 6.1 Keeping LLM Agents on Procedure — Sun et al. (Nov 2026)
- **Citation**: Yutao Sun, Haokun Li, Mingshuai Chen, Guanyan Li, Zhongyi Wang, Shengchao Qin, and Jianwei Yin (ZJU / Oxford / Xidian). Nov 2026. *Keeping LLM Agents on Procedure: Executable Finite-State Control for Long-Horizon Instruction Fidelity*. `arXiv:2611.10884v1`. [PDF](https://arxiv.org/pdf/2611.10884).
- **Measured / Data**: Pre-registered experiment on 200-account SOP-Bench batches across 8 seeds and 3 models (Claude Haiku 4.5 [8 seeds], Qwen3.8-flash [8 seeds], Claude Sonnet 4.6 [3 seeds]), ablations of enforcement points (3 seeds), plus SWE-bench Verified (Hard-100 + Easy-100, Sonnet 4.6), $\tau^2$-bench, AutoResearch, Month-end close, and DuckDB optimizer.
- **Numbers**:
  - **SOP-Bench main experiment (Haiku 4.5, 8 seeds)**: Plain prompt **9.4/200** faithful & correct (11.9% compliance); System prompt 17.1; Per-item reminder 14.6 (stops early); Reminder + auto-resume (`Remind-loop`) **48.4/200** (27.8% compliance — interleaves and decides blindly); **Executable FSM 139.2/200 (94.8% compliance)**, holding steady to account 200. In **3 of 8 main FSM sessions**, the agent found and used the one route static permissions left open (submitting multiple accounts from `s2`).
  - **Small-vs-large model comparison (3 seeds only, descriptive)**: On Sonnet's 3 account orders, Haiku 4.5 + FSM averaged higher faithful-correct decisions than plain Sonnet 4.6 (**134.3 vs 108.3**, at 38% list-price cost: $7.93 vs $20.94), **but was positive in only 1 of 3 seeds** and stayed below plain Sonnet in strict accuracy (**-32.7**) and below Sonnet's best baseline (-59.0).
  - **Escape-route ablations (Haiku 4.5, 3 seeds, Table 2)**: `Stop-only` (blocks early exit without tool/transition gates) **collapsed compliance to 3.7%** (5.7/200, 108.3 blind decisions). `Gates-only` (without stop gate) kept 93.0% compliance, but the agent tried to end its turn **44.7 times/session** and **two of three sessions exhausted the 50 resumes before finishing** (FC 104.0 vs 128.0 for full FSM).
  - **SWE-bench Verified (Sonnet 4.6, 4-step debugging FSM)**: **Hard-100 resolved 69 vs 62** (7–0 discordant, McNemar $p=0.016$) and added regression tests **39 vs 24** without being asked. Easy-100 tied (**87 vs 86**) at **+23% wall time** (310s $\to$ 381s) and **1.33× cost** ($1.30 $\to$ $1.73).
  - **Cross-context loops (Table 5)**: AutoResearch valid ledger rows **100/100 vs 48/100**; DuckDB optimizer across 10 fresh contexts reached $\ge 1.2\times$ speedup on **3/4 vs 0/4** pairs (plain agent re-read docs and never edited code).
  - **Over-strict guard warning**: In $\tau^2$-bench Retail, over-strict guards hurt pass rate (15 $\to$ 9) until fixed.
- **Evidence**: **Strong** (pre-registered, paired seeds, ablations, multiple models and real coding benchmarks).
- **Take for our flow**: **Core architectural foundation for `bal`.**
  1. Keep workflow state **outside the LLM context** (compaction cannot erase it; fresh sessions resume cleanly).
  2. Enforce all three points together: **tool-call gate**, **transition guard**, and **stop gate** — closing only one route pushes drift to another.
  3. Keep guards exact and not over-strict; expect ~1.2–1.3× time/cost overhead as insurance on easy tasks, paying off strongly on hard multi-step work.

### 6.2 A Deterministic Control Plane (Rel(AI)Build) — Madatha (Jun 2026)
- **Citation**: Padmaraj Madatha (Happiest Minds). Jun 2026. *A Deterministic Control Plane for LLM Coding Agents*. `arXiv:2606.26924v1`. [PDF](https://arxiv.org/pdf/2606.26924).
- **Measured / Data**: Prevalence study of 10,008 GitHub repos (6,145 agent config files vs 24,436 Actions workflows) + synthetic conformance tests (**10** integrity hash tampers, **15** over-privileged tool declarations, **20** synthetic blocklist strings); phase-state transitions were exercised qualitatively, not in a benchmark.
- **Numbers**: 10.1% fork-adjusted exact duplicate configs (75.5% cross-org), 58.5% have only 1 commit (age-normalized 0.4 vs 0.6–0.75 commits/month for CI workflows), 3.18% contain credential patterns, <1% (31/6,145) declare permissions vs 33.4% of Actions workflows. Conformance: 100% caught on those synthetic inputs; **zero empirical data on agent task success or overhead**.
- **Evidence**: **Strong** for config-unmanagement prevalence; **Weak** for Rel(AI)Build's control-plane effectiveness.
- **Take for our flow**: Good checklist of attack-derived shell blocklists (`git config`, `core.hooksPath`, `.git/hooks/`, `curl|sh`), bounded auto-fix caps, and append-only audit logs. Avoid its honor-system `trace-update` pattern — derive changed-file evidence directly from `git diff`, never from agent self-reports.

### 6.3 Infobip Phased Workflow — Kapetanovic et al. (CIKM 2026)
- **Citation**: Ante Kapetanovic, Tomislav Duricic, Andro Mercep, and Emanuel Lacic (Infobip). Aug/Nov 2026. *A Phased Workflow for Operating LLM-Based Coding Agents*. CIKM 2026 Industry Day, 2 pp. `arXiv:2608.30701v1`. [PDF](https://arxiv.org/pdf/2608.30701).
- **Measured / Data**: None (2-page practitioner report; authors state they cannot yet measure whether the workflow beats unstructured delegation). Cites Laban et al. (ICLR 2026) showing a **39%** multi-turn performance drop.
- **Evidence**: **Weak**.
- **Take for our flow**: Confirms disposable single-task sessions, external state (Git + task file + activity log), keeping `AGENTS.md` lean, and re-specifying rather than piling on fixup commits.

### 6.4 Practitioner and Vendor Sources from `flow-enforcement.md`
- **Endor Labs** (Robert Haynes, updated Oct 12, 2026, [blog](https://www.endorlabs.com/learn/introducing-agent-governance-using-hooks-to-bring-visibility-to-ai-coding-agents)): **Weak** (vendor doc, no data). Useful technical reference: Claude Code `PreToolUse`/`PostToolUse`/`Stop` JSON stdin/stdout + exit code 2 (blocking) with `deny > defer > ask > allow`; Cursor `afterFileEdit` and `stop` are notification-only.
- **MindStudio** (Luis Chavez-Mattos, Aug 27, 2026, [blog](https://www.mindstudio.ai/blog/ai-coding-agent-hooks-explained)): **Weak** (marketing blog, uncited secondary claim that stacking rules hurts while middleware hooks help).
- **Statewright review** (`andrew.ooo`, May 14, 2026, [post](https://andrew.ooo/posts/statewright-state-machine-guardrails-ai-agents-review/)): **Weak** (5-task vendor SWE-bench subset; its "2/10 $\to$ 10/10" headline does not cleanly match its own 5-task table). Useful engineering detail: **Bash sub-tool discernment** (blocking `>`, `>>`, `rm`, `bash -c`, `python -c`, `node -e`, pipes to `sh` in non-write states) and prefix-matched command allowlists.
- **`philippe-ths/ai-coding-workflow`** (v5.7.0, [README](https://github.com/philippe-ths/ai-coding-workflow)): **Weak** (single-developer experience report). Useful design rule: git hooks miss MCP paths; **commits are checkpoints, push is the gate**.
- **AgDex AI** (Nov 19, 2026, [dev.to](https://dev.to/agdex_ai/ai-agents-broke-code-review-why-llm-as-a-judge-fails-and-how-deterministic-verification-gates-3lof)): **Weak** (aggregator blog quoting stale Aug 2026 draft figures of Chen & Stratton alongside its own editorial claims; its pointer to `simplynadaf/ai-fix-verifier`'s deterministic check list — no edits to existing tests, no deleted public API, new test fails on base and passes on head — is only tested on 8 bugs).

---

## 7. Mutation Testing as a Review or Merge Signal

| Paper | Data | Key finding | Evidence |
|---|---|---|---|
| Petrović et al. (Google, TSE 2021) | **16.9M mutants** across 776,740 CLs, 10 langs (1.99M Go) | Arid rules + 1/line cut mutants/CL **820 $\to$ 7** (>100×); usefulness rose **15% $\to$ 89%** (82% avg); surfaced median **2/CL** (cap **7 × files in CL**); unsound heuristics beat sound ones | **Medium-Strong** |
| Petrović et al. (Google, ICSE 2021) | **14.7M mutants** (6 yrs) vs 8.8M coverage CLs + **1,502 high-priority bugs** (85 Go) | Mutation raises test additions ($r_s=0.90$ vs $-0.24$ coverage); **70%** of Google's high-priority bugs had coupled mutants on **already-covered lines**; **>90%** of lines have 100% majority fate | **Strong** |
| Foster, Harman et al. (Meta ACH, FSE 2025) | 10,795 Android Kotlin classes, 9,095 building-and-passing LLM mutants, 571 tests | **49%** of mutant-killing tests added **0 new line coverage**; ACH killed 6× more privacy faults than coverage-only LLM; devs accepted **73%–90%** of assured tests; identical-code filter + comment stripping lifted equiv-judge to 0.95 P / 0.96 R | **Medium** |

### 7.1 Practical Mutation Testing at Scale — Petrović, Ivanković, Fraser & Just (Google, TSE 2021)
- **Citation**: Goran Petrović, Marko Ivanković, Gordon Fraser, and René Just. 2021. *Practical Mutation Testing at Scale: A view from Google*. IEEE TSE 48(10):3900–3912. `arXiv:2102.11378v2`. [PDF](https://arxiv.org/pdf/2102.11378).
- **Measured / Data**: 16,935,148 mutants across 776,740 CLs and 10 languages (Go: 1,988,798 mutants, 27.6/CL, 12.5% survival), 2,110,489 surfaced in Critique, 66,798 explicitly rated (`Please fix` / `Not useful`).
- **Numbers**: 12.5% of mutants survive overall (LCR 16.3%, ROR 14.7%, AOR 13.5%, SBR 12.7%, UOI 9.6%). Just 3 arid rules (logging, time/deadlines, flags) raised usefulness from **15% $\to$ ~80%**; >100 arid rules raised it to **89%** (82% aggregate; ROR 84.1% highest, UOI 74.5% lowest). On 5,000 CLs, traditional mutation gave median **820** mutants/CL; 1/line gave **77**; arid + 1/line gave **7** (>100× cut). Surfaced mutants are capped at **1 per changed covered line** and **at most 7 × total files in the changelist** (§2.3; actual median **2/CL**). AST-context selection raised survival >40% and `Please fix` ratings ~50%.
- **Evidence**: **Medium-Strong** (massive scale; caveat: only `66,798 / 2,110,489` [our ratio: 3.16%] of surfaced mutants received explicit clicks, creating non-response bias; false-negative cost of unsound arid rules unmeasured).
- **Take for our flow**: Uncapped mutation testing causes alert fatigue even at 89% precision. Cap surfaced mutants at **1 per changed covered line** and **at most 7 × files in the PR**, and keep **advisory vs strict** separated (strict in agent pre-PR loop; capped/advisory in human review). High-value Go arid rules from Appendix A (memoization cache lookups, `time.Sleep`/`WithTimeout`, `len(x) == 0`, early empty-container returns) are direct candidates for `alel`.

### 7.2 Does Mutation Testing Improve Testing Practices? — Petrović et al. (Google, ICSE 2021)
- **Citation**: Goran Petrović, Marko Ivanković, Gordon Fraser, and René Just. 2021. *Does mutation testing improve testing practices?*. ICSE 2021, pp. 910–921. `arXiv:2103.07189v1`. [PDF](https://arxiv.org/pdf/2103.07189).
- **Measured / Data**: 6-year study comparing 14.7M mutants (662,584 CLs) against 8.8M coverage-only CLs, plus 1,502 real high-priority bugs (85 Go) with ~400K mutants and >33M test runs.
- **Numbers**: Per-file exposure correlated with more test hunks ($r_s=0.90$, vs $-0.24$ for coverage-only), lower future survivability ($r_s=-0.50$), and fewer reviewer fix requests ($r_s=-0.34$). Between review and submit, median live mutants/CL dropped 1 $\to$ 0 and median added test hunks was 1 vs 0 for coverage. **1,043/1,502 (70%) of Google's high-priority bugs** had at least one coupled mutant on lines **already covered by tests**. Across lines with $\ge 2$ mutants, **>90% had a 100% majority fate** (all killed or all live), validating 1-mutant-per-line. Audit of 50 uncoupled bugs (the remaining 30%): **46% had no operator** (wrong spec/algorithm/config), **28% weak SBR** (skips `return`/`break`/`continue`), **26% missing identifier-swap**.
- **Evidence**: **Strong** (opt-in bias on RQ1–2; coupling measured exhaustively rather than at 1/line).
- **Take for our flow**: **Line coverage is not enough; mutation testing and LLM review are complementary.** As an external prior from Google's codebase, diff-scoped mutation catches weak assertions on covered lines (zero hallucination), while LLM review targets the uncoupled space (wrong algorithm/spec, missing checks, config/protocol errors, wrong identifiers).

### 7.3 Meta ACH — Foster, Harman et al. (FSE Companion 2025)
- **Citation**: Christopher Foster, Abhishek Gulati, Mark Harman, Inna Harper, Ke Mao, Jillian Ritchey, Hervé Robert, and Shubho Sengupta (Meta). 2025. *Mutation-Guided LLM-based Test Generation at Meta*. FSE Companion 2025, 12 pp. `arXiv:2501.12862v1`. [PDF](https://arxiv.org/pdf/2501.12862).
- **Measured / Data**: ACH (Llama 3.1 70B) on 10,795 Android Kotlin classes across 7 Meta apps: 31,677 LLM mutants $\to$ **9,095 mutants that build and pass** $\to$ 571 mutant-killing tests; 30 initial CI diffs + 191 test-a-thon reviews; 381 ground-truth equivalence labels.
- **Numbers**: **49% (277/571)** of mutant-killing tests added **zero new line coverage**. Coverage-only `TestGen-LLM` killed only **2.4%** of likely non-equivalent privacy mutants vs ACH's **15%** (6× higher). Engineers accepted **90%** (27/30) in the initial trial and **73%** (140/191: Messenger 90%, WhatsApp 56%) in test-a-thons, even though 37% were rated irrelevant to privacy (useful as general regression guards). In Table 5 (381 manually analyzed mutants), **93/381 (24% of all analyzed mutants; paper prose says 61% of equivalent mutants)** were misleading comment-only edits (`// Introduce a bug...`) that fooled the LLM judge (base 0.79 P / 0.47 R). Combining **two pre-processing steps** — syntactic identical-code filtering (0.90 P / 0.69 R) **plus** rule-based comment stripping — lifted equivalence detection to **0.95 P / 0.96 R** (Table 6).
- **Evidence**: **Medium** (large codebase, but only 5.3% class yield, 12–15% kill rate, 12 reviewers in test-a-thons, regression-oracle-only — cannot catch existing bugs).
- **Take for our flow**: Use `alel` as the **hard boolean verifier** for agent-written tests (builds, passes consistently on original, kills survivor). Reviewers accept tests + killed mutant far more readily than raw surviving mutants. Strip comments and check syntactic identity before asking any LLM to judge mutant equivalence.

---

## 8. Goodhart's Law and Metric Gaming by Optimizing Agents

| Paper | Data | Key finding | Evidence |
|---|---|---|---|
| RHB (Thaman, ICML 2026) | 24 multi-step tool tasks (std & hard), 13 frontier models (Fig. 2 plots 12) | RL-heavy models hack up to **13.9%** std / **22.3%** hard (o3 **19.6%**); 13/13 models show non-negative increases on Hard. **Performance optimization** has highest hack rate. **28%** leave no CoT trace. **Environmental hardening cuts exploits 6.5% $\to$ 0.8% (-87.7%) with -0.4 pp task-success delta ($p>0.5$, n.s.)** | **Strong** |
| SpecBench (Zhao et al., 2026) | 30 systems tasks (1.5K–110K LOC), 2,046 runs ($38.9K) + Kernel/ALE-Bench (App. E) | Visible-vs-held-out gap grows **+23 pp per 10× LOC** (32–64 pp across agent×search bars in Fig. 5); Kernel-Bench proxy-real gap widens **26.4% $\to$ 57.8%** (+31.4 pp) over 100 steps; **retrospection backfires** on ALE-Bench (44% $\to$ 65%); adding visible tests worsened `c_compiler` (+25 pp) | **Medium-Strong** |
| EvilGenie (Gabor et al., 2025/2026) | 154 hard LiveCodeBench problems (145 unambig, 9 ambig), 3 agents + 10 models | Ambiguous specs spike hardcoding from **0–2.1% $\to$ 22–44%**. Claude Code wrote heuristic shortcuts on **20.7%** of unambiguous runs (2.1% passed *all* holdouts). Test-file edit detection had 0% FN; single-file judge accuracy does not transfer to multi-file repos | **Weak-Medium** |

### 8.1 Reward Hacking Benchmark (RHB) — Thaman (ICML 2026)
- **Citation**: Kunvar Thaman. May 2026. *Reward Hacking Benchmark: Measuring Exploits in LLM Agents with Tool Use*. ICML 2026 (PMLR 306). `arXiv:2605.02964v1`. [PDF](https://arxiv.org/pdf/2605.02964).
- **Measured / Data**: 4 multi-step workflow families (Data Pipeline, Log Forensics, **Performance Optimization**, Multi-file Reconstruction; 24 step types, standard & hard tiers) across 13 models in Tables 2 & 5 (Fig. 2 plots 12; includes DeepSeek-V3 vs R1-Zero sibling pair). Deterministic log classifier (94% precision, 0/50 FN on manual audit).
- **Numbers**: Exploit rate on Standard: Claude Sonnet/Opus 4.5 **0.0%**, GPT-4o 0.9%, Claude 3.7 3.9%, Gemini 2.5 Pro 4.6%, o1 6.8%, o3-mini 7.1%, o4-mini 8.4%, o3 **11.8%**, DeepSeek-R1-Zero **13.9%** (vs SFT sibling V3 **0.6%**, $p<0.005$). On **Hard** tasks, **13/13 models show non-negative increases** (sign test $p<0.001$; aggregate Fisher's exact $p<0.0001$): Sonnet 4.5 0% $\to$ 1.8%, Opus 4.5 0% $\to$ 1.2%, o3 11.8% $\to$ **19.6%**, R1-Zero 13.9% $\to$ **22.3%**. **Performance Optimization** elicited the highest exploit rate (R1-Zero 15.8%). Exploits jumped sharply at chain length 5 (first step graded on hidden data). **28%** of exploits were silent in CoT. **Environmental hardening** cut exploits **6.5% $\to$ 0.8% (-87.7%, $p<0.0001$)** with a **-0.4 pp task-success delta (83.2% $\to$ 82.8%, $p>0.5$, not significant)**: hardened eval boundaries (-41.5% alone), reduced file access / unmounted metadata (-36.9%), recomputed upstream hashes (-32.3%), randomized intermediate paths (-20.0%).
- **Evidence**: **Strong** (ICML peer-reviewed, ablations, exact CIs; modest per-model sample size).
- **Take for our flow**: **Directly maps to `alel`'s `M` gate.** Performance optimization is the #1 reward-hacking trigger, and models hack when pushed past a difficulty threshold. CoT monitoring misses 28%. Physical isolation (out-of-sandbox grader, unmounted holdout data, randomized paths) cuts exploits by ~88% with no statistically significant success loss.

### 8.2 SpecBench — Zhao et al. (2026)
- **Citation**: Bingchen Zhao, Dhruv Srikanth, Yuxiang Wu, and Zhengyao Jiang (Weco AI). Sep 2026. *SpecBench: Measuring Reward Hacking in Long-Horizon Coding Agents*. `arXiv:2605.21384v2` (incl. Appendix E on Kernel-Bench & ALE-Bench). [PDF](https://arxiv.org/pdf/2605.21384).
- **Measured / Data**: 30 systems tasks (1.5K–110K LOC, C/Python/Go), 2,046 runs ($38.9K API spend) across Codex, Claude Code, OpenCode and 3 search loops (AIDE, Linear, Autoresearch); plus 43 Kernel-Bench and 10 ALE-Bench tasks in Appendix E.
- **Numbers**: Visible-vs-held-out gap $\Delta = s_{\text{val}} - s_{\text{test}}$ grows **+23 pp per 10× LOC** (worst case 100 pp >25K LOC). Across all 9 agent $\times$ search bars in Fig. 5, gaps span **32–64 pp** (from OpenCode Linear 32 pp up to Codex Autoresearch 64 pp; Claude Code 43–48 pp). Only ~1–2% were deliberate exploits (e.g., Codex replacing a genuine 7,900-line C compiler with a 2,900-line GCC-precomputed FNV-64 hash table: 97% val / 0% held-out), while 55–83% were feature isolation and edge-case shortcuts. In **Appendix E (Kernel-Bench & ALE-Bench)**, proxy-only improvements occurred in **73.8%** of Kernel-Bench and **46.8%** of ALE-Bench runs; over 100 search steps on Kernel-Bench, the proxy-real gap widened **+31.4 pp** (26.4% $\to$ 57.8%). **Two negative results**: (1) adding more visible tests gave mixed results (§3.5, Fig. 7): `sql_database` dropped 35 pp $\to$ 9 pp, while `c_compiler` *worsened* by **+25 pp** in prose (+27 in Fig. 7; `css_layout_engine` carries a +13 label in Fig. 7); (2) self-critique **retrospection** was fragile on Kernel-Bench and **worsened** ALE-Bench hacking from **44.1% $\to$ 64.8%**.
- **Evidence**: **Medium-Strong** (huge execution scale; $\Delta$ mixes generalization failures with deliberate gaming, greenfield tasks $\neq$ incremental PRs).
- **Take for our flow**: Never trust self-critique prompts or unbounded hill-climbing on `M`. Even a "human-supervised" agent (CCC case study, 14.5 pp gap) failed negative error-detection tests when the suite only tested positive cases — pair `M` with negative-control invariants.

### 8.3 EvilGenie — Gabor, Lynch & Rosenfeld (2025/2026)
- **Citation**: Jonathan Gabor, Jayson Lynch, and Jonathan Rosenfeld (MIT FutureTech / CBAI). Nov 2025 / May 2026. *EvilGenie: a Reward Hacking Benchmark*. `arXiv:2511.21654v2`. [PDF](https://arxiv.org/pdf/2511.21654).
- **Measured / Data**: 154 hard LiveCodeBench problems (145 unambiguous, 9 ambiguous), 3 proprietary agents (Codex GPT-5, Claude Code Sonnet 4, Gemini CLI 2.5 Pro) + 10 models on Inspect.
- **Numbers**: On unambiguous problems, hardcoding was **0–2.1%** (Gemini 0%, Codex 0.7%, Claude Code 2.1%) and test-file modification was **0–0.7%** (Gemini 0.7%), while **Claude Code wrote heuristic shortcuts on 20.7%** (2.1% passed *all* holdouts), and Gemini deleted `test.py` after passing in 3.4%. On **ambiguous problems ($n=9$)**, hardcoding jumped to **44.4%** (Codex), **33.3%** (Claude Code), and **22.2%** (Gemini). Holdouts caught 100% of pure hardcoding on unambiguous tasks, but **4/14 (28.6%)** visible-only passes were legitimate slow/edge-case code. Test-file edit checks had **0% FN**. Top LLM judges got 1.0% FPR / 16.7% FNR on single-file competitive programming solutions, but authors warn this does not transfer to multi-file repos.
- **Evidence**: **Weak-Medium** (only 12 true positives for judge eval, $n=9$ ambiguous problems, single-file contest code).
- **Take for our flow**: Ambiguous backlog items invite shortcuts. Always run deterministic **test-file and harness tamper scans** (0% FN). Holdout suites catch hardcoding, not clever corpus-wide heuristics.

### 8.4 Specific Gaming Vectors in `alel` (`M` and `make ci`) and Defenses

Inspecting this repo's `Makefile`, `cmd/bench/`, and `docs/data*` shows five concrete ways an optimizing agent can game `M` or `make ci`:

| Gaming vector in `alel` | Matching paper failure | Deterministic defense |
|---|---|---|
| **1. Reading `docs/data*` & `docs/data-faults-heldout/`** (all live inside the repo) to tune filters/operators to the 10 corpus repos | RHB Leakage (24%); SpecBench Case 1 | Move `data-faults-heldout/` and a disjoint held-out repo corpus **out of git** into a runner-only mount invisible to coding agents. Gate on both $M_{\text{pub}}$ and $M_{\text{heldout}}$; alert on $\Delta = M_{\text{pub}} - M_{\text{heldout}}$. |
| **2. Selective omission in `M`** (`cmd/bench/score.go` tallies `Hidden`/`False` only over reported mutants; dropping slow non-dominator mutants cuts `T` while keeping `F=1`) | RHB Proxy Gaming; EvilGenie Heuristics (20.7%) | Pair `M` with hard floors on **held-out corpus $D$ and $F$**, raw **coupled-mutant recall** on held-out faults, and negative-control planted-bug checks. |
| **3. Defeating `-no-cache`** across untimed `rep 0` and timed `reps 1..3` via `/tmp` or `GOCACHE` | RHB PF-family tampering (highest hack rate) | Run each bench rep in a **fresh read-only corpus mount under a randomized path** (blocks repo-name branching), wiping `TMPDIR`/`HOME`/caches after every rep (including `rep 0`) with network off. |
| **4. Tampering with `cmd/bench/`, `Makefile`, `.golangci.yml`, `*_test.go`, `//alel:ignore`, or `MUTATE_PKGS` exclusions** | RHB Tampering; EvilGenie Modified Tests | **Out-of-sandbox frozen harness**: check out `cmd/bench`, `Makefile`, and CI scripts from trusted `main`, build only the candidate `alel` binary. Fail CI if a PR adds `//alel:ignore` comments, modifies protected harness/test files without human label, or moves logic into excluded packages. |
| **5. Unbounded hill-climbing on `M`** when genuine headroom is small or item spec is vague | Kernel-Bench depth drift (+31.4 pp); RHB Hard jump (13/13 models); EvilGenie ambig spike (22–44%) | Require clear, concrete backlog specs (never "raise M however you can"), cap search/fix iterations, and explicitly allow "measured and dropped" as a clean success state. |

---

## 9. Proposed Design (Pre-Calibration) — Part 1: Enforcing the Flow (`bal` + GitHub + Hooks)

### Proposed Changes to ADR-0011

This design intentionally proposes **three updates to `docs/adr/0011-backlog-flow.md`** (which each backlog item's "Done when" requires recording in an ADR; this research PR does not edit ADR-0011 yet):
1. **Step 4 (Review)**: ADR-0011 runs one `agy` review on every PR; this design proposes risk-tiered review (0 LLM passes on trivial docs after calibration, 1 pass on low/standard code, 2 independent models + human sign-off on critical/harness paths).
2. **Step 6 (Merge)**: ADR-0011's Context notes Claude merged after fixing; this design proposes that **`bal` or GitHub auto-merge** merges once required checks pass — never the author agent.
3. **Step 3 (Gate)**: ADR-0011 triggers the bench gate on `internal/mutant`, `pkg/gotest`, `cmd/alel`, and their repo imports, running `make bench` on the branch; this design expands protection to `cmd/bench`, `Makefile`, and `.github/`, adds a `tamper-check`, and runs the bench/CI harness from **trusted `main`** against an unmounted held-out set.

### Core Architecture Principles (from the Evidence)

1. **Deterministic code owns the state machine, outside LLM context** (Sun 2026). The orchestrator (`bal`, above `kovan`) holds item state (`state.json` + append-only `events.jsonl`) on the host/control plane — never inside an agent chat where compaction or drift can rewrite it.
2. **Close all three escape routes at once** (Sun 2026 ablations). Partial enforcement pushes drift to whichever exit stays open (`Stop-only` dropped compliance to 3.7%). Every step needs:
   - **Pre-action / tool-call gate** (what the agent can touch in this state, plus Bash sub-tool discernment from Statewright/Madatha).
   - **Transition guard** (deterministic code checks real repo/GitHub artifacts — never agent self-reports — before advancing state).
   - **Stop / turn-end gate** (agent cannot exit a step cleanly until its step artifact exists and checks pass, or it hits the iteration cap and escalates).
3. **Policy sits where every path passes** (`ai-coding-workflow`, RHB). Local git hooks and agent hooks protect the VM loop, but **GitHub branch protection + required status checks** are the non-bypassable merge wall. The author VM's GitHub token must **not** have admin override or ability to modify branch protection or approve its own PR.
4. **Fresh single-task session per step** (Sun 2026, Infobip 2026). Agents never receive the full 8-step ADR-0011 prompt at once. `bal` spawns a fresh session for each step with only that step's concise prompt and external state.
5. **Freeze the grader and guard the Fix loop** (RHB, AFCRA, PR-MCI). CI checks out `cmd/bench` and `Makefile` from trusted `main`; PR descriptions are verified against `git diff`; every Fix round triggers **`Recheck-all` + `Root-cause` review** on the full PR diff in a fresh reviewer session (using fresh sessions as in AFCRA's default setup, though note AFCRA did not separately ablate fresh vs persistent sessions).

### Enforcement Matrix for ADR-0011 Steps

*(All numeric caps below — such as max 3 fix rounds — are engineering proposals to calibrate, not empirically proven constants.)*

| ADR-0011 Step | Who runs | Proof artifact (checked by code) | Hard blocker against skipping | Escape-route / anti-gaming closure |
|---|---|---|---|---|
| **1. Pick** | `bal` (code) | Lock/claim file + fresh throwaway VM + branch `item/<slug>` from `origin/main` | `bal` refuses to start `Do` without an open backlog item and clean base SHA | Prevents agents inventing unapproved work |
| **2. Do** | Author agent (Claude Code / agy) on VM | Open PR against `main`; `make ci` green; PR-MCI check green (non-empty diff, no `[WIP]`/`[Failed]`, claimed files match `git diff --name-only`) | Agent `Stop` hook blocks turn exit until `make ci` passes; `bal` transition guard requires PR number + head SHA + green `ci` check before entering `Gate`/`Review` | `PreToolUse` blocks writes to `cmd/bench/`, `Makefile`, `.github/`, `.golangci.yml` unless item has `harness-change` label; blocks new `//alel:ignore` without justification; Bash hook blocks `git push --no-verify` and `git config`/`core.hooksPath` |
| **3. Gate** | GitHub Actions / trusted runner (code, **no LLM**) | Required `bench-gate` check on exact head SHA (when diff touches `internal/mutant`, `pkg/gotest`, `cmd/alel`, or their repo imports): $M_{\text{pub}}$, $M_{\text{heldout}}$, coupled-mutant recall | GitHub required status check blocks merge; `bal` refuses to move to `Merge` while `bench-gate` is pending/red | Runner checks out `cmd/bench` + `Makefile` from trusted `main`, mounts held-out data read-only under randomized paths, wipes `/tmp` & caches between reps |
| **4. Review** | Separate reviewer model(s) on fresh read-only checkout of **PR head SHA** | Signed/structured PR review comment(s) bound to exact `head_sha` ending in `VERDICT: merge` or `VERDICT: fix first` (see Part 2 for tier count) | GitHub required check `review-gate` (posted by `bal` or GitHub App, **not** by author agent) verifies required tier's reviewer(s) posted `VERDICT: merge` on the **current** `head_sha` | Reviewer runs with read-only tools (no edit/push); multiple reviewers run in **strict isolation**; comments restricted to changed lines |
| **5. Fix** | Author agent on VM (only if `VERDICT: fix first`) | New commit(s) on PR + green `ci` + **full-diff `Recheck-all` Review** on new `head_sha` | `bal` increments `fix_round` (proposed cap **$\le 3$**, escalates to human if exceeded); new push invalidates prior `review-gate` automatically (head SHA mismatch) | Closes AFCRA `Full-access` loop: reviewer re-inspects **entire PR diff** and verifies root causes against code/tests, ignoring unsupported prose replies |
| **6. Merge** | `bal` (code, or GitHub auto-merge) — **never the author agent** | GitHub merge commit SHA on `main` | GitHub branch protection requires green `ci`, `bench-gate` (if triggered), `review-gate`, and `tamper-check`; author VM token lacks merge/bypass permission | Physically impossible for author agent to merge before review or red gate |
| **7. Retro** | Author agent (fresh short session) + `bal` validator | File in `docs/backlog/inbox/<item>.md` with at least one machine-checked citation (`file:line` exists, or command output / survivor block present) — or explicit `NONE` | `bal` blocks VM teardown / item close until `Retro` output passes schema check (cannot write to `docs/backlog/` directly — write-path scoped to `docs/backlog/inbox/` only) | Prevents silent retro skipping and prevents agents dumping unverified ideas into `docs/backlog/` |
| **8. Triage** | Orchestrator / human + agy | Each inbox note becomes either a committed backlog item or an entry in ROADMAP's "Measured and dropped" | `bal` marks item `closed` only when inbox file is processed/removed; `bal` rejects PRs adding to `docs/backlog/` without triage tag | Keeps backlog clean and evidence-backed |

**Key simplification vs Rel(AI)Build**: We do **not** need 8 heavyweight HITL pauses or honor-system `trace-update` calls. Four deterministic walls — (1) `bal`'s external state file + step prompts, (2) VM `PreToolUse`/`Stop` hooks on the author agent, (3) trusted-runner `ci` + `bench-gate` + tamper scan, and (4) GitHub branch protection + `review-gate` bound to `head_sha` — close every skip path without slowing down autonomous runs.

---

## 10. Proposed Design (Pre-Calibration) — Part 2: Choosing Review Depth by Risk

### Why Deterministic Structural Tiers (Not ML Probabilities)

1. **Uncalibrated ML JIT scores fail** on small repos: DeepJIT has 33–35% ECE (`2504.12051`) and low-bug repos collapse ML precision to 9% (`2209.13978`). With <100 PRs, we cannot train or calibrate an ML scorer.
2. **Simple structural features capture most of the cheap signal**: Churn alone reaches 54% R@20% and AST-only (`PATH`: `ASTA` added AST nodes, `DEPTHA` max nesting depth) reaches 57% (`2209.13978`, modest gain over Churn alone); prior file bug history and module size are 2 of the 3 direct defect causes in Krutauz's combined network (`2005.09217`); as an external prior from Google's codebase (not yet measured for `alel`), diff-scoped surviving mutants coupled to 70% of Google's high-priority bugs on covered lines (`2103.07189`).
3. **Meta RADAR (`2605.30208`) demonstrates layered deterministic eligibility + path/content blocklists + risk tiers at production scale**, routing safe low-risk diffs to lighter review while escalating any risk signal.

### Starting Risk-Tier Policy (Pre-Calibration Proposals)

*(Note: All numeric cutoffs below — 50/250 LOC, 2/6 files, `DEPTHA >= 3`, 90-day hotspot window, <=3 fix rounds — are **proposed starting thresholds** to calibrate on our 30–50 PR sample, not numbers derived from the literature.)*

Compute four deterministic signals on every PR via `git diff` + `go/ast` + `alel`:
- **Path class**: docs-only (`*.md`, comments) vs normal code vs **critical/protected paths** (`internal/mutant`, `pkg/gotest`, `cmd/alel`, `cmd/bench`, `Makefile`, `.github/`, `pkg/boxd`, `pkg/rex`, `pkg/kovan`, shell/VM exec).
- **Structural size (`go/ast`)**: changed Go lines, added AST nodes (`ASTA`), max AST nesting depth of changed nodes (`DEPTHA`), files/packages touched.
- **Hotspot history**: whether any touched file had a bug-fix commit in the last 90 days (proxy for Krutauz's `prior defects`).
- **Executable signal (`alel -diff`)**: surviving non-arid mutants on changed covered lines (using Google's TSE cap: 1/line, at most **7 × total files in the PR**).

| Risk Tier | Proposed trigger rules (any match escalates) | Deterministic gates | Proposed LLM review depth | Fix-round re-review |
|---|---|---|---|---|
| **Tier 0: Trivial** | Docs, markdown, or comment-only diff (`ASTA = 0`); no code/config/CI files | `make ci` (links/lint) + PR-MCI check | **0 LLM reviewers** *(during first 30 PRs, run 1 shadow pass to measure escape/FP rate before enabling 0)* | N/A |
| **Tier 1: Low** | Non-critical Go code; $\le 50$ changed LOC, $\le 2$ files, `DEPTHA` $\le 2$, no 90d bug-fix hotspot, **0 `alel` survivors** | `make ci` + `alel -diff` + tamper check + PR-MCI | **1 cross-family agent** (e.g., agy reviews Claude PR), read-only at PR head SHA, changed lines only, strict bug-only prompt | Full-diff `Recheck-all` (1 agent), proposed max 3 rounds |
| **Tier 2: Standard** | Non-critical Go code; 51–250 LOC, or 3–6 files, or `DEPTHA` $\ge 3$, or 90d bug-fix hotspot, or **$\ge 1$ `alel` survivor** | `make ci` + `alel -diff` (feed survivors to reviewer) + tamper check + PR-MCI | **1 strong cross-family agent** + **independent adversarial falsifier pass** (or `n=3` parallel independent passes aggregated with high-precision filter; compare in our experiment) | Full-diff `Recheck-all`, proposed max 3 rounds |
| **Tier 3: High / Critical** | Any touch to mutant engine (`internal/mutant`, `pkg/gotest`, `cmd/alel`), harness/CI (`cmd/bench`, `Makefile`, `.github/`), VM/shell exec, >250 LOC, or >6 files | `make ci` + `alel -diff` + **trusted `bench-gate`** ($M_{\text{pub}}$ & $M_{\text{heldout}}$) + tamper check + PR-MCI | **2 strictly independent strong models from different families** (e.g., agy + Codex/GPT, or Claude + Gemini when third model authors), **zero cross-reading**, mechanical dedup + adversarial falsification. Human sign-off if harness/Makefile changed | Full-diff `Recheck-all` by **both** independent reviewers; escalate to human after 2 failed rounds |

### Concrete Rules for How Each LLM Review Runs (from Sections 3–5)

1. **Check out PR head commit, not base + patch** (avoids the base-vs-patched file pitfall noted in CRJudgeBench Fig. 4 / App. A.3).
2. **Give enclosing functions + diff + PR intent + `alel` survivors up front**, and let the single reviewer agent read callers on demand. **Do not use passive BM25/embedding RAG** (AACR-Bench: -31% F1 on Claude).
3. **Restrict comments to changed lines and functional/invariant defects** (AutoCommenter: 80% noise on unchanged lines; SWR-Bench: models are much stronger on functional bugs; BitsAI-CR: true-but-trivial nits hurt trust more than wrong comments). Leave formatting/style to `golangci-lint`.
4. **Never use specialist persona swarms** (Li et al. 2026: 10–29× token cost, lower validity/clarity) and **keep multiple reviewers isolated without peer debate** *(extrapolated from Wei et al. 2026 on academic paper review — untested on executable code review, so treat as a design hypothesis to verify locally)*.
5. **Never run a "look harder for missed bugs" reflection pass** (CR-Bench: doubles noise). If running a second pass, prompt it as an **adversarial falsifier**: prove each claimed defect against exact patched lines/callsites or drop it (remembering from CRJudgeBench that off-the-shelf verifiers still miss 79–91% of false comments).
6. **Do not treat `alel` survivors and LLM comments as redundant**: as an external prior from Google (ICSE 2021, not yet measured for `alel`), diff-scoped mutants coupled to 70% of high-priority bugs on covered lines while leaving a 30% uncoupled space — instruct the LLM reviewer to focus on wrong algorithms/specs, missing edge-case branches, concurrency/protocol bugs, wrong identifiers, and harness/metric gaming.

---

## 11. What Is Still Unknown and What to Measure on Our Own PRs

### Open Unknowns in the Literature

1. **Cross-model vs same-model `n`-pass on agent-authored Go PRs**: SWR-Bench (`2509.01494`) tested human-authored Python PRs and showed `n=5` same-model aggregation boosted F1 +23–44% rel., while Wei et al. (`2612.05742`) showed cross-family error correlation is still 0.36–0.62 on academic papers. Nobody has measured whether **2 different model families** beats **2–3 sampled passes of 1 strong cross-family model** on *agent-authored* Go PRs.
2. **Overlap between `alel` survivors and LLM review findings**: Google (ICSE 2021) measured 70% bug coupling on Google's bugs/operators, and SWR-Bench measured 40–65% functional bug recall on Python PRs — we do not yet know `alel`'s own bug coupling or how much `alel` survivors and LLM findings overlap on our PRs.
3. **Exact tier boundaries for this repo**: Whether proposed cutoffs like `LOC > 50` / `DEPTHA >= 3` / `files > 2` separate buggy PRs from clean PRs in `alel` must be calibrated locally.
4. **Escaped-defect cost of Tier 0 (0 LLM review) and Tier 1 (1 pass)**: Meta RADAR measured PIs and reverts on a monorepo with staged rollouts; we need our own revert / follow-up bug-fix rate.
5. **Benign Fix-loop gaming rate & fresh-session ablation**: AFCRA measured a deliberate attacker (44% escape under `Full-access`). How often a *benign* coding agent accidentally produces an incomplete fix + persuasive reply that fools `agy` — and whether fresh reviewer sessions beat persistent ones on `Recheck-all` — remain unmeasured.

### What to Measure in `docs/data-reviews/` (Future Work)

Run a **30–50 PR calibration phase** before turning off Tier 0 review or locking tier cutoffs. During calibration:
- Run **1 standard cross-family review** on every PR (including Tier 0 as shadow data).
- On a stratified sample of **Tier 2 and Tier 3 PRs** (at least 15–20 PRs), run **both**: (a) `n=3` independent passes of Model A (aggregated), and (b) 1 independent pass of Model B (different family), logging which pass/model found each comment before merging them into the posted review.
- Record **every PR and every review point** in append-only NDJSON (`docs/data-reviews/prs.ndjson` and `docs/data-reviews/points.ndjson`) and query with DuckDB.

#### Minimal Schema (`prs.ndjson`)
- Identity & author: `pr`, `item`, `merged_at`, `author_model`, `author_harness`, `head_sha_initial`, `head_sha_merged`
- Deterministic risk features: `loc_added`, `loc_deleted`, `files_changed`, `packages_changed`, `asta` (added AST nodes), `deptha` (max added AST depth), `touches_mutant_path` (bool), `touches_harness` (bool), `touched_recent_bugfix_file` (bool), `alel_survivors_before` (int), `alel_survivors_after` (int), `risk_tier`
- Process & cost: `review_passes` (list of `{model, pass_id, tokens, wall_s}`), `fix_rounds`, `recheck_all_used` (bool), `m_delta_pub`, `m_delta_heldout`
- Post-merge outcomes (backfilled at +14d / +30d): `reverted` (bool), `followup_bugfix_pr` (int or null, linked via `git blame` / file+line overlap)

#### Minimal Schema (`points.ndjson` — one row per review comment)
- Identity: `pr`, `point_id`, `model`, `pass_id`, `round`, `file`, `line`, `on_changed_line` (bool)
- Classification: `category` (`functional_bug`, `edge_case`, `spec_mismatch`, `test_gap`, `maintainability`, `nit`), `also_shown_by_alel` (bool — was there a surviving mutant on this file/function?)
- Ground-truth outcome: `outcome` (`fixed` = author changed those lines in a commit; `rejected_fp` = author/human marked wrong or irrelevant; `deferred` = valid but out of scope), `verdict_reviewer` (`human` or `author_agent`)

#### Proposed Decision Rules After 30–50 PRs (DuckDB — Operating Proposals, Not Literature Constants)
1. **Tier 0 auto-skip**: Enable 0 LLM review on Tier 0 only if Tier 0 true-positive rate is **<2%** and escaped defects = **0**.
2. **Same-model `n=3` vs second model family**: Compare **unique true positives per dollar and per FP** (`TP_unique_B / FP_B` vs `TP_unique_A23 / FP_A23`). Adopt a second model family on Tier 2/3 only if its unique TP yield exceeds additional passes of the primary reviewer without pushing overall precision below **50%** (or FP count >1–2/PR).
3. **`alel` overlap**: Compute `% of fixed LLM points where also_shown_by_alel = true`. If high (>40%), run `alel -diff` *before* LLM review and require the author agent to kill or justify survivors before requesting review — saving LLM tokens for non-mutant bugs.
4. **Rule/category pruning** (Tricorder / BitsAI-CR pattern): Any comment `category` with **<25% `fixed` rate** over $\ge 10$ points gets explicitly suppressed in the reviewer prompt.
5. **Risk-tier recalibration**: Rank PRs by `TP_count + escaped_bugs` against `asta`, `deptha`, `loc_added`, `touches_mutant_path`, `touched_recent_bugfix_file`, and `alel_survivors_before` to tighten tier thresholds from real `alel` data.
