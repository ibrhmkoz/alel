# alel roadmap

alel was called `mutant`, and lived in a private monorepo, until
2026-11-24; the history below keeps the old name, as do the commit
messages ("mutant: ...").

What is open, with enough context to pick it up cold. Findings live in
[`docs/measurements.py`](docs/measurements.py); section numbers (§) refer to
it. The working rule so far: measure an idea on the corpus before it goes
into `cmd/alel`, and keep the measurement in the notebook.

## The metric

Changes to `cmd/mutant` and what it runs are judged by one number,
`M = D · F · ((T0 + 2) / (T + 2))^0.18`, from `cmd/bench`:

- **D**, detection: the dominator score (Kurtz, Ammann et al., FSE 2016)
  of tests written until every mutant the build reports is dead,
  simulated on the exhaustive matrices of `docs/data`; geometric mean
  over the ten libraries, so giving up on one gives up everything.
- **F**, verdict fidelity: one minus weighted errors per mutant the two
  exhaustive runs (`data`, `data-rerun`) agree on. A hidden gap costs 5,
  a false gap or a mutant that no longer builds 2, a kill reported as a
  timeout 0.5.
- **T**, cost: summed wall seconds on the ten libraries, `-j 8`, cold
  verdict cache, the median of 3 reps, builds run in turns.
- **0.18** prices speed: twice as fast makes up for 11.7% less `D · F`
  and no more. T0 = 876 s, the naive exhaustive runner, scores M = 1.

**The gate** (`make bench`, `.github/workflows/bench.yml`, ADR-0011) runs
for a PR that changes what makes or runs mutants. It builds the base and
HEAD, runs them in turns, and fails when:

- M of HEAD is below the base's by more than the **noise band, 0.5%**
  of M; or
- HEAD reports more mutants the reference lacks ("unknown") than the
  base: they leave D and F, so renaming a mutant would hide it; or
- the PR changes the judge (`cmd/bench`, `docs/data*`, `docs/labels`,
  `docs/corpus.sh`, `scripts/bench`, the workflow): the gate reads the
  judge from the base commit, so a human must merge such a PR.

A change within twice the band is run again with 5 reps, and that run
decides, so a lucky neutral change does not pass. Each run of the build
gets its own HOME, XDG_CACHE_HOME, TMPDIR and a copy of a warm GOCACHE.
A rise is not checked: a change made to be faster or better must show
M above the band in the comment, and a reviewer reads it.

How the band was set: four A/A runs (the branch against itself, 3 reps,
GitHub's ubuntu-latest, 19 min each) gave deltas of +0.16%, -0.02%,
-0.05% and -0.10% (the first on the older build without per-run
directories); on this VM one run gave -0.07% (26 min, 2 cores). The band
is three times the largest, 0.16%, rounded up. M itself moves more
between runs (1.218 to 1.247 on the runner, a quiet-hour effect), which
is why builds run in turns and only the delta counts. Four runs is few:
when a PR is blocked or passed by a delta near 0.5%, add A/A runs here.

The time part was measured again with 25 paired reps per repository (five
dispatches of `bench.yml` on ubuntu-latest, 5 reps each: runs
[47640361547](https://github.com/ibrhmkoz/alel/actions/runs/47640361547),
[47640363652](https://github.com/ibrhmkoz/alel/actions/runs/47640363652),
[47640366137](https://github.com/ibrhmkoz/alel/actions/runs/47640366137),
[47640368471](https://github.com/ibrhmkoz/alel/actions/runs/47640368471),
[47640370800](https://github.com/ibrhmkoz/alel/actions/runs/47640370800);
rows in `docs/data-bench/aa/`, table from
`uv run python -I docs/aa_noise.py 'docs/data-bench/aa/*.ndjson'`).
The sd of ln(new/base) for one rep:

- **T** (summed time): **1.31%**. The 1.7% from 12 local files was high.
- **G** (geometric mean over the repositories, the metric's speed term):
  **1.11%**.
- **One repository**: 0.95% (sjson) to 5.9% (glob); 2.2% to 4.0% for
  bloom, decimal, uuid and go-version.
- **Heavy tails** on single repositories: decimal (kurtosis 10.1; its
  largest |d| is 16.9%, a rep where `new` ran faster) and sjson (13.2).
  T has kurtosis 3.1 and a largest |d| of 4.4%, 3.4 sd. A rule on one
  repository's one rep fires on noise. The median of 3 reps, which T
  uses per repository, damps it.

The gate's band stays at 0.5%. The gate sums per-repository medians of 3
reps. On the 15 three-rep windows of these runs that estimator has an sd
of 0.57% in ln T (largest 1.27%); the normal-theory sd of a median of 3
is 0.67 of one rep's, 0.88% for T. M moves as T^-0.18: 0.10% to 0.16% of
M, so the band is 3 to 5 sd of the time noise. The old band was not too
tight for time.

D and F add noise the time query does not see. The five files also hold
M: F differed between the two identical builds in 4 of 5 runs (up to
0.14%), and the change in M was -0.125%, +0.034%, +0.069%, -0.083% and
+0.121% (sd 0.10%, against the band's 0.5%). Verdict noise itself is the
work of `bench-reference-stable`.

Merge a change when M rises beyond the noise of interleaved reps on a
quiet machine; keep the constants, the corpus commits and the reference
matrices frozen, or the numbers stop being comparable. Held out, never
tuned on: `data-faults-heldout/` (checked when operators or filters
change) and `data-verdicts/` (flaky services: dropping Confirm would look
free on the ten libraries).

**M v2** (from 2026-11-24) adds bloom, sjson, decimal and xstrings to the
six of v1, so that no one library's slow test sets the time: in v1 a
single 1 s test in uuid was a third of T. T0 stays 876 s, so v2 values
are comparable with each other, not with v1's; v1's log is in §18-19.

## Where M stands

**M v2** (ten libraries) is 1.374 since a comparison site skips the
operand classes it has met in the baseline (`data-bench/v2-ord-classes.ndjson`,
1.358 → 1.374, T 87 → 80 s; sjson's baseline 8.2 → 4.7 s with the same
marks). Baselines are now 3-5 s; the rest of T is the mutant runs, mostly
the tests' own time (sjson 24 s, decimal 21 s).

It was about 1.35-1.36 after R2b (2026-11-24): each
line's mutant is picked after the baseline, by what the old tests reach
and infect (§21), D 0.876 → 0.906. Checking reach marks inline (#40,
+0.75%) paid for recording every candidate. Against main with #40, R2b
measured +1.1% and +1.2% in two runs (`data-bench/v2-r2b.ndjson`,
`v2-r2b-final.ndjson`): T rises 79 → 85-88 s, since the baseline records
3.3× the mutants and the picks are harder to kill. Merged below the
+1.5% speed gate because it is a selection change: D +3.4% on the corpus
and J +0.086 on real faults, with F unchanged.

Before that it went from 1.258 to 1.333: reach
marks in an atomic table (#31, +1.3%), cloning each mutated function so
the rest run as written (#32, §20, +4.4%), and an ERR fidelity fix (#33).
T is now 80 s: sjson 26 s (a 2-million-iteration fuzz test reaches most
survivors) and decimal 26 s. What is left:

- **Overhead inside the active function**: the clone only spares the
  functions without the active mutant; the one with it still runs its
  helpers. Closure-free conditions did nothing (+0.08%,
  `data-bench/v2-closure-free.ndjson`), so it is not the closures; the
  next suspects are the generic helpers and `_mutPick`'s loop.
- **Timeouts**: decimal has ~20 mutants that one test kills fast and
  another hangs on; FailFast stops at the hang (0.5 each in F, ~0.26% of
  M). One mutant (decimal.go:300, + 9 → / 9) times out in some runs and
  survives in the reference: it slows a test past 9x its baseline.
  TimeoutFactor 2: +0.6%, inside the noise (`v2-factor2.ndjson`).

- **What T is now**: with functions cloned, the schema binary runs
  sjson's fuzz test 1.2x as long as the plain one, and 1.1-1.2x with a
  mutant of its hottest function active: the overhead is gone, and T is
  the tests' own time. sjson's 1 s fuzz test and decimal's 3 s
  TestDecimal_ExtremeValues run for every mutant they reach that faster
  tests do not kill. The baseline, which no mutant can start before, is
  the one serial step: 6-7 s in sjson, where reach recording makes the
  fuzz test 5x slower.
- Checked again under M v2: Infect still pays (off: -1.4%,
  `v2-infect-off.ndjson`); marking a site with one load instead of six
  saves sjson 1.2 s but moves M by +0.1%, inside the noise
  (`v2-mark-fast.ndjson`). decimal.go:300's timeout moves F by about
  0.002 from run to run.

### M v1 (six libraries)

M went from 1.567 to 1.733 on 2026-11-23 (timeout pad §18, weak mutation
§19, online ordering dropped). The last ideas each measure at or under 2%,
so the cheap levers are spent. What is left, by measured upper bound:

- **Skip Confirm where no test can be timing-dependent** (+2.2% at most,
  `data-bench/confirm-pure.ndjson`): packages whose code, tests and
  non-standard dependencies import none of time, net, context, math/rand,
  crypto/rand, os/exec and start no goroutine. Confirm off everywhere
  saves 32% of T but hides 3 gaps in uuid (`confirm-off.ndjson`), so it
  must stay where timing can matter. Risk: map-order flakes.
- **A deadline per test inside a batch** (+0.9% at most,
  `batch-limit.ndjson`): batches are limited by the sum of their tests'
  baselines, so a hang is found late; reading test2json as it streams
  could apply each test's own limit. A hanging mutant is the tail of
  its package.
- **Not worth it:** a fork server. After its first run, a test binary
  starts in under 10 ms; the first run of each new binary costs 0.1-0.3 s
  on macOS (code-signature check), once per package, paid in parallel.
- **Survivors** take three quarters of mutant run time: declaring one
  means running every selected test. What remains is the tests' own time
  (uuid: one 1 s test reaches 72 survivors).
- **Detection (D)** is at its plateau for one mutant per line: no per-line
  choice beats a hash held out by repository (§2; learned kind order 0.877
  vs 0.897), and more mutants per line cost more than they find under the
  metric's price of time. New operators need many more held-out faults.

## Open

### Compare with other Go tools
An overview on 2026-11-24 (`docs/compare.py`), cut short: the machine
froze once and crashed twice, each time while gomu ran, so gomu is not
measured. The raw rows of the first, larger run were lost with the
scratch directory; the numbers below are as read then.

On 61 real faults (trees whose old tests pass; found = a survivor
reported on a line the fix changed), `-j 8`:

| tool | found | survivors on fix lines per fault | seconds |
|---|---|---|---|
| mutant -all | 48 | 6.2 | 384 |
| mutant | 43 | 2.2 | 181 |
| Gremlins 0.6.0 | 26 | 1.2 | 1349 |
| Gremlins, every operator | 21 | 1.2 | 1445 |

On eight corpus libraries mutant ran 1.6–14× faster than Gremlins
(49 s against 186 s in all). Kept run, `-j 4`
(`data-compare/overview.ndjson`): go-version, mutant 2.4 s, -all 3.9 s,
Gremlins 23.9 s.

Seen along the way:
- Gremlins times each mutant out at a multiple of its coverage run; a
  cached test result makes that milliseconds, and every mutant times out
  (shlex: 10 of 10). `compare.py` clears the test cache before it runs.
  With every operator on it found fewer faults than with its defaults.
- go-mutesting (avito-tech) runs one mutant at a time (shlex: 86 s
  against 1 s) and counts every mutant killed when the tests fail.
  Dropped.
- gomu 0.3.0 builds each mutant twice (go build, then go test with an
  overlay), runs the whole package's tests, with a fixed 30 s timeout
  and no baseline: shlex took 156 s, 29 of 211 mutants timing out.
- 14 of 75 fault trees have old tests that fail on the fixed code:
  Gremlins stops, go-mutesting calls every mutant killed, mutant leaves
  the failing tests out.

### Publish the corpus as a benchmark
There is no public mutation-testing benchmark for Go. Everything is in
`docs/`: kill matrices of six libraries (`data/`, plus a rerun, schemata,
selection, `-j 1` and extreme runs), verdicts of three services
(`data-verdicts/`), 47 real faults (`data-faults/`) and 92 hand labels
(`labels/`). Missing:

- a `docs/data/README.md` describing each table's columns (they are the
  `json` tags of `killmatrix.Mutant`, `Test` and `Result`);
- the licenses and commits of the corpus repositories, with attribution:
  the data quotes their code in `original`/`mutated` and in the label
  contexts;
- a place to publish (Zenodo gives a DOI) and a citation.

## Known limits

- **Test granularity:** columns are leaf subtests. Table tests that loop
  without `t.Run` (go-version: 33 top-level tests, 36 leaves) give coarse
  kill sets and few dominators, which makes their scores coarse (§1–2).
- **Timing tests:** confirmed kills cost up to three extra runs per kill;
  yamux's verdicts take over an hour at `-j 8`, and a `killmatrix` diff of
  25 killed mutants in `make ci` takes 24 s instead of 14.
- **Schema runtime:** it imports `os` and `strconv`, so a package they depend
  on cannot embed mutants; they build one by one.
- **Reproducibility:** two identical full runs differ on about 150 of
  608 000 cells, from timeouts and mutants that make code nondeterministic
  (§7). Any differential test against a stored matrix has to allow for it.
- **ci budget:** `make ci` runs `mutant -strict -diff main` on the lines
  changed since `main`: 7.0–7.9 s uncached when no package has a mutant,
  and 11.9–13.1 s for a 1-mutant edit in `killmatrix` (down from 23.7–25.1 s
  after parallelizing packages in `Runner.Run`, `BaselineRuns: 1` in
  `cmd/mutant`, and speeding up `mutant`/`killmatrix` tests).
- **Corpus clones** live outside the repository (`CORPUS_CACHE`); rerun
  `docs/corpus.sh` to get them back, and `git fetch --unshallow` before
  `cmd/faults`, which needs history.

## Done

### Hint on survivors in an error path

`alel` prints `(error path: needs a test where the call fails)` on a
survivor in the body of `if err != nil { ...; return }`, or one that
turns its condition to false (`mutant.Mutant.ErrorPath`). It says what
test is missing. It does not say the mutant is equivalent. The other
changes to the condition (`true`, `err == nil`) get no note: a test that
passes the check kills them.

The 124 `//alel:ignore` lines outside tests, by shape
(`docs/ignore_shapes.py`):

| shape | lines | decision |
|---|---|---|
| error path (OS call fails, file just read) | 47 | hint; no skip |
| other (no common shape) | 35 | none |
| "changes cost, not verdicts" (caching, batching) | 22 | drop: only a reader knows |
| driver wiring | 15 | drop: `func main` is arid already |
| invariant bound (`id > 0`, `r <= 0`, sort order) | 5 | drop: needs data flow |

On the 50 adjudicated labels, 4 survivors sit in an error path: 3 useful
(a missing test), 1 unproductive, 0 equivalent. So a skip would hide 3
real gaps in 4, and "likely equivalent" would be wrong 3 times in 4. The
hint stays neutral for that reason. Four is a small sample. Sorted
neighbors (inbox `sorted-neighbor-equivalent`): 0 ignores, 1 inbox note,
0 labels. Dropped until a corpus count shows it twice.

### Timeout budget (`-timeout-budget`)

Done (backlog item 13), opt-in, off by default. `-timeout-budget 30s`
caps the wall time spent on timed-out test runs. Once they add up to it,
a timeout is not run again at 3x the limit, and the report ends with
`timeout budget 30s spent: N timeouts were not run again`. Verdicts of
mutants that did not time out are untouched; M is unchanged with the flag
off.

Measured first:

- Time the corpus spends in timed-out runs, first run only
  (`docs/data-verdicts`, which ran with Confirm): cron 262 s of 8986 s of
  test time (3%), retryablehttp 279 s of 2530 s (11%), yamux 14289 s of
  34064 s (42%). yamux is the case the item meant: 351 of its mutants time
  out. The recheck runs, 3x the limit each, are not in these numbers.
- The CLI on retryablehttp (10 timeouts in 179 mutants, 2 CPUs, cold
  cache): 633 s with no cap, 656 s with `-timeout-budget 10s`. The budget
  was never spent: timeouts cost under 10 s of 633. The two reports
  differ in 6 lines, 4 of them survivors, with no budget involved: that is
  the run-to-run noise.
- yamux through the CLI did not finish: 20 mutants in 20 minutes on this
  VM, before the run was stopped.

Why not on by default: the cap saves only on repositories like yamux,
and it costs a check. A mutant that stalled once under load reads as
timeout, which `-strict` passes, instead of survived or killed. Turn it
on for a CI run on a service repository, and read the report line.

### Arid: the body of `func main`

Done (backlog `main-wiring-not-covered`): in package main, the mutants of
`func main`'s body are arid ("process wiring"), skipped without `-arid`.
A test cannot call `main`, so every statement there came up `not covered`
and needed an `//alel:ignore`.

- **No fault sits in a `main` body.** None of the 10 libraries of M has a
  `main` package (`docs/data/*/mutants.ndjson.gz`: no mutant in a
  `main.go`, `cmd/` or `examples` package, none with `os.Exit`). The 3
  service libraries are not in `data/`; their fault rows have no `main`
  package either. In the 5 held-out repositories
  (`docs/data-faults-heldout/`, 68 rows) no row is for a `main` package;
  `func main` exists only in cast's `generator` and blang/semver's
  `examples`, and no fix row covers them. So R_5, D and F cannot move:
  the rule changes no mutant the corpus runs. `cmd/bench` was not rerun.
- **Blanket against narrow**, on this repository's 6 commands (130
  mutants in `main` bodies): a narrow rule (no branch, at most 6
  statements) takes in 2 mains (`bench`, `kovan`: 3 mutants) and leaves
  the 4 whose `main` parses flags (`alel`, `faults`, `killmatrix`,
  `simulate`: 127 mutants), where authors had written 31 `//alel:ignore`
  lines, mostly "flag wiring". The blanket rule takes them all.
- Picked blanket. The narrow rule keeps the nudge to move logic out of a
  big `main`, but that is a style check, not a test gap: `main` cannot be
  tested where it stands. A `main` that hides logic loses its mutants;
  `-arid` brings them back. 35 ignores removed.


## Measured and dropped

Kept so they are not retried without new evidence.

- **An arid rule for the arguments of an error message** (§13 found one
  unproductive survivor there, `spec[eq+1:i]` in cron's `fmt.Errorf`).
  Over the 13 corpus repositories' 110 `fmt.Errorf` calls, the arguments
  after the format string hold 4 mutants, all on that one line, none
  killed: the rule would be safe and would change nothing. Error
  arguments are almost always plain variables. Not added. The metrics
  and tracing rules remain untested by data: no corpus service uses
  Prometheus or OpenTelemetry.
- **A "redundant?" hint on survivors that make a condition constant**
  (backlog item `constant-condition-hint`). Two kinds exist. A COR
  `if c` to `if true` already prints the constant. Of the 21 such
  survivors among the 92 labelled ones, 15 were useful (a missing test),
  3 equivalent, 3 unproductive. A ROR on the smallest value, such as
  `x != ""` to `x >= ""` or `len(s) > 0` to `len(s) >= 0`, is constant
  only by type, so the line hides it. `mutant.Mutant.Always` marks
  them. The 10 repositories with a kill matrix hold 372 of them. 134 are
  not killed: 105 survive and 29 time out. By statement: 92 on an `if`
  (90 survive, 2 time out), 35 on a `for` (9 survive, 26 time out), 7 on
  other statements. We read 16 of the 66 surviving `if` lines in context
  (`docs/data-always/`, `docs/constant_condition.py`). 2 were redundant
  code (`len(thousandStr) > 0` before a loop that does nothing on empty;
  `m.SepStr == ""` before `IndexAny(s, "")`, which gives the same
  result). 9 were missing tests, such as an empty string or an unset
  segment. 5 we could not tell. A "redundant?" hint would be right on 2
  of 16 and wrong on at least 9. It would send the reader away from the
  test they need. One reader labelled them.
  Not added. The report states the fact instead, on ROR survivors with
  `Always` set only: `comparison always true` or `always false`. It
  makes no claim about the code. COR `if true` and `if false` get no
  hint: the line already says it.
- **Sharing the cores among test processes** (`GOMAXPROCS` =
  cores / Workers, branch `share-cores`): one sjson mutant's random-data
  test ran 2.5 s instead of 1.1 s, its schedulers and collector fighting
  the seven other processes, and sjson alone ran 14% faster. Over the
  corpus M v2 1.3731 → 1.3840 (+0.8%, noise). Not merged: a test that
  expects parallel speedup would fail its baseline and drop out.
- **A second, narrow schema for R2b's mutant runs** (only the kept
  mutants, after the baseline needed them all): M 1.3598 against 1.3618
  without it; it costs a build per package. Not merged.
- **M v3, D^0.7·R5^0.3·F·S(T)** (§21), with R5 the chance that reading 5
  random reported survivors of a real fault's tree finds one coupled to the
  fault. R5 rewards reporting fewer survivors whatever they are: the
  control rule "most infected" scored 0.432 against hash's 0.412. A
  single number must fix an exchange rate between faults found and noise
  read; Youden's J states it (1) and passed the control, but at 79 faults
  it resolves only 8–10 points, too coarse to gate PRs. M stays v2;
  `cmd/bench -faults` reports R5 on `docs/faulttrees.sh`'s trees beside M
  as a diagnostic.
- **Per-line selection by "fewest infected", "uninfected first" or
  "tiered"** (§21): each wins one one-sided measure (D, per-line hit) and
  loses J against hash on the held-out faults (−0.068, −0.118, −0.186).

- **Ordering FailFast's tests by online kill rates, and tests that reach
  the mutant's site first** (§15): by `cmd/bench`, with the 100 ms pad and
  batches in place, switching either off moved M by -0.45% and -0.33%,
  inside the noise (`data-bench/ablate.ndjson`; batching off: -1.3%, so it
  stays). Tests now run fastest first. Restore from the commit before the
  one that removed `killStats`.
- **Closure-free conditions in the schema** (`(_mutIs(t) || !_mutIs(f) &&
  _mutCond(cond, ...))`, De Morgan for && and ||): +0.08% in M v2, noise.
  Not merged; the closures cost nothing measurable once functions are
  cloned.
- **Selecting tests by the site, not the function, with the 100 ms pad**:
  +0.7% in M, inside the noise; uuid's slow test reaches the sites of the
  survivors it costs. Not merged.

- **Extreme mutation as a prefilter** (§12): a quarter of the mutants in
  pseudo-tested functions are killed by some test; skipping them hides
  kills to save 3% of mutants. Its code (`mutant.Extreme`, `killmatrix
  -extreme`, `EXTREME=1 corpus.sh`) was removed; §12 reads the stored
  `data-extreme/`. To rerun it, restore the code as of commit `ff8bb8e`:
  `git checkout ff8bb8e -- mutant/mutant.go mutant/killmatrix/killmatrix.go
  mutant/cmd/killmatrix/main.go docs/corpus.sh`.
- **Selecting tests by the line they reach** (§9): a clock-dependent branch
  ran in no baseline yet ran against the mutants. Selection is by function.
- **Confirming a kill by rerunning the mutant only**, or **by checking the
  original right away** (§13): the first keeps kills a loaded machine
  invents, the second throws away real ones. Kills the original also fails
  are rechecked alone at the end.
- **Wild-caught operators** (§14): LIT, CPY and PNC, inverted from the
  fixes of the 12 faults no old mutant stood for. They coupled 5 more of
  the corpus' faults, the ones they came from, and none of 45 held-out
  faults from five other repositories, for 15% more mutants. The code is
  at tag `experiment/wild-caught` (`git checkout experiment/wild-caught --
  mutant/mutant.go mutant/embed.go`). Worth retrying only with many more
  held-out faults, such as govalidator's 60 candidates, which were left
  unfinished.
- **Confirming only tests seen flaky** (§17): trusting a test after N clean
  confirmations in a row hides gaps long before it saves runs, since
  flakiness follows the load, not the test. At N = 10 it still confirms 77%
  of kills and calls 4 of 345 flaky-only mutants killed; at N = 5, 296.
- **Single operators** (§2): ROR or AOR alone loses to as many random
  mutants; dropping any one operator is no better than dropping random
  ones. COR alone and one mutant per line beat random.
- **"Mutants on one line share their fate"** (§4): true on more than 90% of
  lines at Google; 22–56% here, near chance in some repositories. One
  mutant per line still beats random.

## Not planned

- **Trivial Compiler Equivalence** (compare each mutant's machine code
  with the original's, Papadakis et al. 2015). The noise left is mostly
  semantic invariants (`i != -1` → `i > -1` where i is never below -1),
  whose machine code differs; gc folds less than `gcc -O3`, where TCE's
  numbers come from; and it needs a build per mutant, which the schema
  removed. What it could catch, duplicates among a line's mutants, only
  `-all` shows.

- Higher-order mutants, operators learned by a model (Facebook's Mutation
  Monkey, Google's context-based selection): they need far more data than
  one corpus. Operators inverted from real fixes are a different matter and
  are open above.
- A mutation score as the main output: scores correlate weakly with fault
  detection once test-suite size is controlled (Papadakis et al., ICSE
  2018); the survivors' diffs are the product.
