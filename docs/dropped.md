# Dropped Ideas and Known Traps

Single source of truth for measured-and-dropped ideas, non-goals, and recurring
false-equivalent traps. Kept so humans and agents do not retry dead ends without
new evidence.

Every entry uses three fields (`**Trap / Idea:**`, `**Evidence:**`,
`**Revisit only if:**`). `make ci` (`repolint`) enforces this shape and rejects
duplicate `"Measured and dropped"` sections in `ROADMAP.md` or files under
`docs/backlog/done/`.

## False-Equivalent Traps

### `always-constant-ror` — Filtering `len(x) < 0`, `x < 0` on `uint`/enum min, `s < ""`, `s >= ""`
- **Trap / Idea:** Treating constant-false or constant-true ROR mutants (`Mutant.Always`) as equivalent mutants, or labeling them "redundant?" so readers delete code instead of writing tests.
- **Evidence:** `len(x) > 0` → `len(x) < 0` and `State == 0` → `State < 0` evaluate to `false` (`if false`), not to the original expression. True minimum-bound equivalence (`== 0` → `<= 0`, `!= 0` → `> 0`) is already filtered in `pkg/mutant`. On the 10-repo corpus (`docs/data-always/`, `docs/constant_condition.py`), 9 of 16 inspected surviving `if` lines were real missing tests, only 2 were redundant code, and 5 were unclear. Among 21 labeled COR `if true` survivors, 15 were useful missing tests, 3 equivalent, 3 unproductive.
- **Revisit only if:** Never as an equivalence rule. Revisit `Pick` ordering only if a paired `cmd/bench` run raises `M` beyond the noise band with zero `Hidden` gaps.

## Measured and Dropped

### `error-message-args-arid` — Arid rule for arguments of `fmt.Errorf`
- **Trap / Idea:** Skipping mutants inside arguments after the format string of `fmt.Errorf` (§13 found one unproductive survivor, `spec[eq+1:i]`, in cron).
- **Evidence:** Across 110 `fmt.Errorf` calls in 13 corpus repositories, arguments after the format string held only 4 mutants, all on that single line, none killed. Error arguments are almost always plain variables.
- **Revisit only if:** Harvested ignores (`tool/ignores`) show recurring false-positive noise inside error-formatting arguments across multiple repositories.

### `share-cores-gomaxprocs` — Dividing `GOMAXPROCS` across worker processes
- **Trap / Idea:** Setting `GOMAXPROCS = cores / Workers` (branch `share-cores`) so parallel mutant test processes contend less for CPU.
- **Evidence:** One `sjson` random-data test sped up 14% in isolation, but overall corpus M v2 moved 1.3731 → 1.3840 (+0.8%, inside noise), and tests expecting parallel speedup could fail their baseline and drop out.
- **Revisit only if:** Benchmark variance drops enough to confirm a >2% paired M gain without baseline drops on concurrent tests.

### `second-narrow-schema` — Building a second schema for only kept mutants
- **Trap / Idea:** Compiling a narrower second schema after baseline reach selects the kept mutants (R2b).
- **Evidence:** Scored M 1.3598 vs 1.3618 without it; the extra package build costs more than it saves.
- **Revisit only if:** Schema compilation overhead per unused mutant grows large enough to outweigh a second `go test -c` build.

### `m-v3-r5-metric` — Replacing M v2 with `D^0.7·R5^0.3·F·S(T)`
- **Trap / Idea:** Using R5 (chance that reading 5 random reported survivors of a real fault's tree finds a coupled mutant, §21) inside the gating metric.
- **Evidence:** R5 rewards reporting fewer survivors regardless of quality ("most infected" beat hash 0.432 vs 0.412). Youden's J fixes the exchange rate but resolves only 8–10 points across 79 faults, too coarse to gate PRs.
- **Revisit only if:** The adjudicated fault/label pool (`docs/backlog/12-adjudicated-label-pool.md`) grows large enough to resolve small deltas cleanly.

### `per-line-selection-heuristics` — Selecting per-line mutant by fewest-infected, uninfected-first, or tiered
- **Trap / Idea:** Replacing default per-line selection with infection-count heuristics (§21).
- **Evidence:** Each won a one-sided measure (D or per-line hit) but lost Youden's J against hash on held-out faults (−0.068, −0.118, −0.186).
- **Revisit only if:** A new selection policy beats hash on both `M` and held-out Youden's J.

### `online-kill-rate-test-ordering` — Ordering FailFast tests by online kill rate or site reach
- **Trap / Idea:** Reordering test runs dynamically by kill rate or mutant-site reach (§15).
- **Evidence:** With the 100 ms pad and batching in place (`data-bench/ablate.ndjson`), removing either moved M by −0.45% and −0.33% (inside noise; batching itself was −1.3% so it stayed). Running fastest tests first is simpler and just as fast.
- **Revisit only if:** Test suites with heavy bimodal kill distributions show >1% paired M gain.

### `closure-free-schema-conditions` — De Morgan rewrite to avoid closures in schema
- **Trap / Idea:** Rewriting `&&`/`||` with De Morgan expressions to avoid closure allocations in schemata.
- **Evidence:** +0.08% in M v2 (pure noise); closures cost nothing measurable once functions are cloned.
- **Revisit only if:** Profiling shows schema closure allocation dominating wall time.

### `site-level-test-selection` — Selecting tests by reached site or line instead of function
- **Trap / Idea:** Narrowing test selection from function reach to line (§9) or site reach with the 100 ms pad.
- **Evidence:** Line reach missed a clock-dependent branch that ran on mutants but not baseline; site reach gave +0.7% in M (noise) while `uuid`'s slow test still reached the sites.
- **Revisit only if:** Deterministic instrumentation eliminates clock-dependent reach misses and yields a statistically significant speedup.

### `extreme-mutation-prefilter` — Skipping pseudo-tested functions via extreme mutation
- **Trap / Idea:** Using extreme mutation (`mutant.Extreme`, commit `ff8bb8e`, §12) as a prefilter.
- **Evidence:** A quarter of mutants in pseudo-tested functions are actually killed by some test; skipping them hides real kills to save only 3% of mutants.
- **Revisit only if:** Never as a silent prefilter; only as an opt-in diagnostic mode if needed.

### `single-sided-kill-confirmation` — Confirming kills by rerunning mutant only or checking original immediately
- **Trap / Idea:** Confirming flaky kills without rechecking the original alone at the end (§13), or trusting tests after N clean confirmations (§17).
- **Evidence:** Mutant-only confirmation keeps kills invented by machine load; immediate original checks discard real kills. Trusting tests after N = 10 clean runs still confirmed 77% of kills and misclassified 4 of 345 flaky-only mutants (296 at N = 5).
- **Revisit only if:** Go's test runner provides isolated deterministic replay for flaky tests.

### `wild-caught-operators` — LIT, CPY, and PNC operators inverted from 12 faults
- **Trap / Idea:** Adding LIT, CPY, and PNC operators (tag `experiment/wild-caught`, §14).
- **Evidence:** Coupled 5 more corpus faults (the ones they were derived from) and 0 of 45 held-out faults across 5 other repositories, while adding 15% more mutants.
- **Revisit only if:** A much larger held-out fault set (e.g., 60+ new real faults) demonstrates positive out-of-sample coupling.

### `single-operator-subsets` — Running ROR or AOR alone, or dropping one operator
- **Trap / Idea:** Dropping an operator or running only ROR/AOR (§2) to save time.
- **Evidence:** ROR or AOR alone loses to equal-sized random mutant subsets; dropping any one operator is no better than random. COR alone and one-mutant-per-line beat random.
- **Revisit only if:** New operator classes change the operator redundancy profile on the corpus.

### `line-fate-assumption` — Assuming mutants on one line share their fate
- **Trap / Idea:** Treating one killed mutant on a line as proof that sibling mutants on that line are also killed (§4).
- **Evidence:** True on >90% of lines at Google, but only 22–56% on this Go corpus (near chance in some repos). One-mutant-per-line still beats random, so default mode prints `(of N candidates; use -all for all)`.
- **Revisit only if:** Never; kept as an empirical warning.

## Not Planned

### `trivial-compiler-equivalence` — Comparing compiled machine code (TCE)
- **Trap / Idea:** Detecting equivalent mutants by comparing compiled object code (Papadakis et al. 2015).
- **Evidence:** Remaining noise is mostly semantic invariants (`i != -1` → `i > -1` where `i >= 0`) whose machine code differs; Go's `gc` folds less than `gcc -O3`; and TCE requires a build per mutant, which schemata eliminated.
- **Revisit only if:** Go compiler equivalence checking can run without per-mutant builds.

### `model-learned-operators` — Higher-order mutants or ML-learned operators
- **Trap / Idea:** Training model-based mutant generators or context-based selection (Facebook Mutation Monkey, Google).
- **Evidence:** Requires far more labeled fault data than one corpus can sustain.
- **Revisit only if:** A large multi-organization Go fault dataset becomes available.

### `mutation-score-primary-output` — Making a percentage mutation score the main output
- **Trap / Idea:** Leading the CLI report with a headline mutation score percentage.
- **Evidence:** Mutation scores correlate weakly with real fault detection once test-suite size is controlled (Papadakis et al., ICSE 2018); surviving mutant diffs are the actionable product.
- **Revisit only if:** Never as the primary output (`-summary` already provides per-directory counts for triage).

### `protogen-blank-line-calls` — Arid heuristic for zero-arg formatting calls (`g.P()`)
- **Trap / Idea:** Treating zero-arg generator formatting calls like `protogen`'s `g.P()` as arid because `gofmt` normalizes blank lines between declarations.
- **Evidence:** Too niche for a general Go arid rule; matching arbitrary zero-arg `P()` methods risks hiding real state-mutating calls outside `protogen` plugins.
- **Revisit only if:** Harvested ignores (`tool/ignores`) show recurring `protogen` `g.P()` noise across multiple repositories, in which case scope strictly by `google.golang.org/protobuf/compiler/protogen` type identity.
