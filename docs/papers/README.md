# Papers behind the metric

The sources `docs/research/the-metric.md` rests on, with the part each claim uses. Read the named part, not the whole paper.

Get them from the Source links. Three are committed (CC licenses). The rest are downloaded, and git ignores them: their licenses do not let a public repo redistribute them.

Order follows the learning roadmap, `docs/research/metric-roadmap.md`.

| # | File | Source | Read this part | What it gives us | License |
|---|---|---|---|---|---|
| 1 | `manheim-2018-goodhart.pdf` | Manheim & Garrabrant 2018, *Categorizing Variants of Goodhart's Law*, [arXiv 1803.04585](https://arxiv.org/abs/1803.04585) | The four variants | Names for how a proxy fails: regressional, extremal, causal, adversarial | CC BY-NC-SA 4.0, committed |
| 2 | `keeney-raiffa-1975-iiasa-wp-75-053.pdf` | Keeney & Raiffa 1975, IIASA WP-75-053 (draft of *Decisions with Multiple Objectives*), [IIASA](https://pure.iiasa.ac.at/id/eprint/375/) | Thm 3.2, 3.3, 3.6, 3.7; Thm 6.18 | When parts add up to one value: preferential independence gives a sum; checks compose (n−1 suffice); hierarchies | fetched |
| 3 | `gneiting-raftery-2007-proper-scoring.pdf` | Gneiting & Raftery 2007, *Strictly Proper Scoring Rules, Prediction, and Estimation*, JASA, [PDF](https://sites.stat.washington.edu/raftery/Research/PDF/Gneiting2007jasa.pdf) | §2.3; Thm 2, Thm 3 | Honest-is-best scores; non-negative sums of proper scores stay proper; skill ratios are generally improper | fetched |
| 4 | `skalse-2022-reward-hacking.pdf` | Skalse et al. 2022, *Defining and Characterizing Reward Hacking*, [arXiv 2209.13085](https://arxiv.org/abs/2209.13085) | Def 1, 2; Thm 1, 2; footnotes 4, 5 | When a proxy cannot be gamed: on an open set only if it orders like the truth; on a finite set other unhackable proxies exist; unhackability is not transitive | fetched |
| 5 | `zhuang-2020-misaligned-ai.pdf` | Zhuang & Hadfield-Menell 2020, *Consequences of Misaligned AI*, [arXiv 2102.03896](https://arxiv.org/abs/2102.03896) | Thm 1; Prop 2 | An attribute left out is pushed to its minimum; a guard that holds it fixed makes proxy gain equal true gain | CC BY 4.0, committed |
| 6 | `holmstrom-milgrom-1991-multitask.pdf` | Holmström & Milgrom 1991, *Multitask Principal-Agent Analyses*, JLEO, [PDF](https://people.duke.edu/~qc2/BA532/1991%20JLEO%20Holmstrom%20Milgrom.pdf) | pp. 33–34; Prop 1 | Rewarding a measured task drains an unmeasured substitute task | fetched |
| 7 | `blum-hardt-2015-ladder.pdf` | Blum & Hardt 2015, *The Ladder*, [arXiv 1502.04585](https://arxiv.org/abs/1502.04585) | Thm 3.1, 3.3; Fig 1 | Reusing a test set: error at least about √(log k / n); Ladder shows a new score only on a real gain | fetched |
| 8 | `dwork-2015-adaptive-data-analysis.pdf` | Dwork et al. 2015, *Preserving Statistical Validity in Adaptive Data Analysis*, [arXiv 1411.2664](https://arxiv.org/abs/1411.2664) | Intro; Thm 25, 26 | Differential privacy composes: ε adds; the one tool whose guarantee survives composition | fetched |
| 9 | `hardt-ullman-2014-adaptive-hardness.pdf` | Hardt & Ullman 2014, *Preventing False Discovery in Interactive Data Analysis is Hard*, [arXiv 1408.1655](https://arxiv.org/abs/1408.1655) | Thm 1.1, 1.2 | Efficient methods lose accuracy beyond about n³ adaptive queries | fetched |
| 10 | `sikdar-2021-sequential-mechanisms.pdf` | Sikdar et al. 2021, [arXiv 2101.12522](https://arxiv.org/abs/2101.12522) | Thm 1, 2; Prop 1, 2 | When strategyproof parts compose into a strategyproof whole, and a counterexample when they do not | CC BY 4.0, committed |
| 11 | `just-2014-mutants-real-faults.pdf` | Just et al. 2014, *Are Mutants a Valid Substitute for Real Faults in Software Testing?*, FSE, [PDF](https://homes.cs.washington.edu/~rjust/publ/mutants_real_faults_fse_2014.pdf) | Abstract; results; conclusion | 73% of real faults couple to mutants; why J on real faults is our closest truth | fetched |
| 12 | `petrovic-2021-mutation-at-google.pdf` | Petrović et al. 2021, *Practical Mutation Testing at Scale: A View from Google*, [arXiv 2102.11378](https://arxiv.org/abs/2102.11378) | Productivity sections | No composite score; one mutant per line, arid lines, developer feedback (15% → 89% useful) | fetched |

## Not downloadable by script

Get these by hand if needed. The research read the parts named.

| Source | Read this part | What it gives us | Where |
|---|---|---|---|
| ILO/IMF et al. 2004, *Consumer Price Index Manual*, ch. 15–16 | §15.75–15.90; tests T3, T5, T10, T11, T17–T20 | A weighted geometric ratio to a fixed base is circular: no cycles in "A better than B" | IMF or ILO publication pages (the ILO server refuses scripts) |
| OECD/JRC 2008, *Handbook on Constructing Composite Indicators* | §6, pp. 32–33, note 4 | Weights are trade-offs, not importance; geometric aggregation compensates less | OECD publication page (refuses scripts) |
| Luce 1996, J. Math. Psych., "The ongoing dialog between empirical science and measurement theory" | §4.8; Eq. 28–32; Cor 3.5 | For ratio scales, the geometric mean is the only meaningful symmetric merge | library |
| Reny 2001, *Economics Letters*, "Arrow's theorem and the Gibbard-Satterthwaite theorem: a unified approach" | Thm A, B | Why rank-only parts cannot be merged without a dictator | library |
| Bell, Keeney, Raiffa (eds.) 1977, *Conflicting Objectives in Decisions* | Fishburn Thm 6, eq. 7.13; Keeney eq. 14.2–14.3 | When the merge is a product instead of a sum; how to check independence with questions | library |
| Luce & Suppes, *Representational Measurement Theory*, ch. 1 | Additive conjoint measurement | The conditions (Thomsen, Archimedean) under which a sum represents preferences | library |

Not found by the research, so no claim rests on them: Krantz, Luce, Suppes & Tversky, *Foundations of Measurement*; Keeney & Raiffa's 1976 book; Debreu 1954; Derringer & Suich; Kohavi et al.'s book.

## Books

No one book covers this whole topic the way *Designing Data-Intensive Applications* covers data systems. The topic spans decision analysis, measurement theory, experimentation, incentives and reward hacking. Each field has its own book. Reading order:

| Book | What it covers | Level | Checked |
|---|---|---|---|
| Kohavi, Tang & Xu, *Trustworthy Online Controlled Experiments* (2020) | Choosing metrics in industry: OEC, guardrail metrics, A/A tests. The closest to DDIA in style: practical, for engineers. | easy | from memory |
| Hand, *Measurement Theory and Practice* (2004) | What measurement is: scale types, representational vs pragmatic measurement. Light, many historical examples. [Nature review](https://doi.org/10.1038/434022b), [Plus review](https://plus.maths.org/content/measurement-theory-and-practice) | medium | searched |
| Keeney & Raiffa, *Decisions with Multiple Objectives* (1976) | The standard work on putting trade-offs in a formula: independence conditions, sum or product. `keeney-raiffa-1975-iiasa-wp-75-053.pdf` above is its draft. | hard | from memory; the research read only the 1975 draft |
| Belton & Stewart, *Multiple Criteria Decision Analysis: An Integrated Approach* (2002) | Textbook of multi-criteria decisions, several schools side by side. [Springer](https://rd.springer.com/book/10.1007/b100605) | medium | searched |
| Nisan et al. (eds.), *Algorithmic Game Theory* (2007) | Mechanism design and incentive compatibility: rules where gaming does not pay. The research used parts of ch. 9–10. | hard | from memory; parts read by the research |
| Muller, *The Tyranny of Metrics* (2018) | Goodhart's law in real organizations. No theory, good motivation. | easy | from memory |

Start with Kohavi. Then Hand and Keeney & Raiffa beside stops 2–4 of the roadmap. No book answers the composition question alone; for that, the roadmap and the papers above.
