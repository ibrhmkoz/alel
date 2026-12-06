# ADR-0012: Split killmatrix and mutant into small packages

- **Status:** Accepted
- **Date:** 2026-12-06
- **Deciders:** Ibrahim Koz

## Context

Two packages hold most of alel:

| Package | Prod lines | Test lines | Does |
| --- | --- | --- | --- |
| `internal/killmatrix` | 1744 | 2610 | `Runner` (1560 lines in one file), the matrix tables, the verdict cache |
| `internal/mutant` | 1917 | 2523 | find mutants, tag them arid or equivalent, build them into a schema |

Each does many things. A change to one thing (a new timeout rule, a new
arid call) is a change to a 1500-line file that everything else lives in.
Two costs show up:

- **The judge.** `cmd/bench` imports `internal/killmatrix` only to read
  tables (`Read`, `Matrix`, `Mutant`, `Verdict`). Because the tables and
  the `Runner` share a package, the guard counts the `Runner` as the
  judge, and most PRs read as "judge changes" (backlog `judge-own-code`).
- **Reading.** `runPackage` (290 lines) does the cache, schema build,
  baseline, pick and mutant dispatch in one body. `runTestsFailFast`
  (175 lines) mixes batching, timeouts and confirm.

### What `internal/killmatrix` does today

- **Data** (`killmatrix.go` 37-231 and 1463-1529, `tables.go`): `Matrix`,
  `Mutant`, `Test`, `TestState`, `Result`, `Status`, `Verdict`, `Ignored`;
  `Verdicts`, `Passed`, `PassedBy`; `String`; `Write` and `Read` as
  ndjson. `Mutant` has a private field `m mutant.Mutant`. `Candidate`
  (233-240) is not data: it is what `Pick` is given.
- **`Runner.Run`** (319-416): load packages, one worker pool over
  packages, merge the per-package matrices with id offsets.
- **`runPackage`** (458-744): find and choose mutants (`mutant.Find`,
  `Choose`), reuse cached verdicts, build the schema binary, run the
  baseline, `Pick` one mutant per line, run mutants on a worker pool,
  defer the recheck.
- **Verdict cache** (`cache.go`): one json file per package; exact hit,
  or reuse of kills whose test did not change; atomic write; the key
  folds in the `Runner`'s settings.
- **Baseline** (`baseline`, `states`): run each top-level test
  `BaselineRuns` times; a leaf that fails some runs is flaky, none is
  failing; median time; read the reach file a schema binary wrote.
- **Schema build** (`buildSchema`, `compileErrors`): `mutant.Embed` every
  file, build with a go overlay; on compile errors drop the mutants on
  the lines named and retry, five times.
- **Kill** (`runTests`, `runTestsFailFast`, `recordSingle`, `recheck`,
  `makeBatches`, `topFailed`, `timeoutBudget`): run tests against one
  mutant, skip by reach and infection, batch fast tests, confirm a kill
  by a second run and a run on the original, a timeout budget.

### What `internal/mutant` does today

- **Find** (`mutant.go`): ROR, COR, AOR, SDL, ERR mutants of a file;
  `Apply`; the equivalent rules (`equivalent`, `always`, `nonnegative`).
- **Arid** (`markArid`, `aridStmt`, `aridCall`, `capacityArg`, the
  `alel:ignore` comments): tags a mutant by the smallest span that holds
  it. It needs the source, the type info and spans, not the mutants.
- **Repair** (`indexUses`, `orphans`, `repair`): where each local and
  import is used, so a mutant that removes the last use keeps it with
  `_ = x`. `indexUses` also fills `parents` (used by `swap` to add
  parentheses) and `indices` (used by `nonnegative`, which both
  `equivalent` and `always` call).
- **Embed** (`embed.go`): `Embed`, `Runtime` (440 lines of Go in a
  string), `WithGo121`, `EnvVar`, `ReachEnvVar`. It calls `Find` and
  reads the private `node` and `alt` of each mutant, and the private
  `fit`, `relational`, `arithmetic` and `negate` of `mutant.go`. `Embed`
  and `Runtime` agree on the names `_mutOrd`, `_mutCond` and so on, and
  on the reach file: `+id` when a test reached a site, `-id` when the
  mutant changed a value there. Four places decode that file today:
  `baseline`, `runPackage`, `picks`, `runTestsFailFast` (and
  `cmd/faults`).

## Decision

The design rules: each package does one thing; it still makes sense if
its client goes away; it is named for what it gives; one level of
abstraction; no cycles; repeating a call is safe and an inconsistency it
can fix, it fixes; each layer up takes only the decisions it must
(ADR-0009 is the model).

### Target packages, low to high

Existing, unchanged: `pkg/gotest` (build, list, run, parse `go test`),
`pkg/fingerprint`, `pkg/ndjson`.

All new packages go under `internal/`. They know alel's names (`ALEL`,
`alel:ignore`) and take alel's types (`killmatrix.Test`). Moving one to
`pkg/` later is a rename, made when it stops knowing alel.

| Package | The one thing | API (small) | Decides | Leaves to the layer above |
| --- | --- | --- | --- | --- |
| `arid` | which spans of a Go file no one writes a test for | `Find(fset, file, info) Spans`; `Spans.Why(from, to int) string` | what is arid: logging, metrics, tracing calls, capacity hints, `func main` of a main package | `alel:ignore` comments (alel's own) and what to do with an arid mutant |
| `unused` | which locals and imports removing a node would leave unused | `Of(file, info) Uses`; `Uses.Orphans(n ast.Node) (keep []string, ok bool)` | what counts as a use (`x = v` is not, `x += v` is) | what to write instead of the node |
| `mutant` | the mutants of a Go file | `Find`, `Apply`, `Mutant`, `Operator`, `Readable`; `Change`, `Relational`, `Arithmetic`, `Negate`, `Fit` for `schemata` | the operators; which mutants are equivalent or always true or false; `alel:ignore` | which to run |
| `schemata` | one source file with many mutants built in, switched on by an env var (mutant schemata, ISSTA 1993), and the reach file it writes | `Embed`, `Runtime`, `WithGo121`, `EnvVar`, `ReachEnvVar`, `ParseReach(data) Reach`; `Reach.Reached(id)`, `Reach.Infected(id)` | the generated code, its runtime, and the file format; the one decoder of it | which mutants to embed, where to write the files |
| `overlay` | the files `go build -overlay` reads, to build with some files replaced | `Write(work string, replace map[string][]byte) (file string, err error)` | the overlay json, the temp files, the names under `work` | which files, what is in them, the build and its gate |
| `schemabuild` | a test binary with mutants built in, whatever the compiler thinks of them (a mutant is an id, file and line: it takes them from the caller's rows) | `Build(ctx, Input) (Result, error)`; `Result{Bin, Embedded []bool, Attempts int, Output []byte}`, `Result.Count` | the retry that drops mutants on the lines the compiler names; the cap of five tries; no binary when it cannot | which mutants to try; the `gate` is taken around the whole `Build`, as `mutate` takes it around `gotest.Build` for a single mutant |
| `killmatrix` | the kill matrix as data | `Matrix`, `Mutant`, `Test`, `Result`, `Status`, `Verdict`, `Ignored`; `Verdicts`, `Passed`, `PassedBy`; `Append`; `String`; `Write`, `Read` | the table format, what a verdict is, how matrices add up (id offsets) | how a matrix is computed |
| `verdictcache` | verdicts of a package kept between runs, and which of them still hold | `Store{Dir}`; `NewSnapshot(settings, print, mutants)`; `Store.Plan(pkg, Snapshot) *Plan`; `Plan.Exact`, `Holds`, `Replay`, `Reuse`; `Store.Save(pkg, *Plan, matrix)` (the plan carries the killers it reused, so a reused kill is saved with its killer and can be reused again) | the file layout, the atomic write, the format version (it goes into the key), the reuse rules (exact hit; kills whose test did not change). A torn or foreign file is a miss, and the next Save replaces it | `settings`: which of the run's settings change a verdict |
| `baseline` | which tests of a binary are stable, how long they take, what they reach | `Measure(ctx, run, pkg, top, runs, reach) ([]killmatrix.Test, schemata.Reach)`; `States(top, reports)`; `Run` is the one role func | flaky is some runs fail, failing is none pass; the median time; a binary that crashes before it reports is one failing test | what one run costs and how many go at once (inside the `Run` the caller passes), where the reach file goes |
| `kill` | which tests kill one mutant in one binary | `Tests(ctx, Input) (results []killmatrix.Result, pending Pending, err error)`; `Pending.Settle(ctx) error` | batches of fast tests, fastest first, stop at first kill, confirm a kill, skip by reach and infection; a kill it could not tell from load is marked with a status that only `kill` defines, until `Settle` rewrites it in place to killed or flaky once the run is quiet; the matrix never sees it. Until step 8, `mutate` has its own `recheck` constant of type `killmatrix.Status` | when to settle, the timeout budget (`*Budget` passed in), how many processes at once (a `gate`) |
| `mutate` | the kill matrix of Go packages, by mutation testing | `Runner`, `Runner.Run`, `Candidate` | the pipeline of one package: choose, cache, build, baseline, pick, kill; the worker pools; the gate; `functions`, `picks`, the single-mutant build (`runMutant`, on `overlay`) | flags and files, in `cmd/alel` |

`gate` is one role: `type gate func() (release func())`, declared at each
call site that takes it, so `mutate` passes the same throttle to
`baseline`, `kill` and `schemabuild`. `Options` of `kill` is today's
`FailFast`, `Confirm`, `Infect`, `TimeoutFactor`, `TimeoutPad`. The
`Input` structs also carry what the code takes today: `dir`, `pkg`, the
reach maps, whether the binary is a schema (it gates the run on the
original in Confirm). Names are fixed in the step's tests.

Why `killmatrix` keeps its name and the `Runner` moves out: the name
says what the data is, and the data is what `cmd/bench`, `cmd/faults`,
`cmd/simulate` and the guard know. The runner is the part that changes.

### Dependency graph, low to high

```
gotest   fingerprint   ndjson    arid   unused
  |          |            |        \     /
  |          |            |        mutant ------+
  |          |            |        /    \       |
  |          |            |    schemata  \      |
  |          |            |      |        \     |
  |          |       killmatrix   |         |    |
  |          |       /   |   \    |         |    |
  +-- overlay (no imports)        |          |    |
  +-- schemabuild (overlay, schemata)             |
  +-- baseline (gotest, killmatrix, schemata)     |
  +-- kill (gotest, killmatrix, schemata)         |
  +-- verdictcache (killmatrix, gotest)           |
            \___________ mutate ___________/ (also fingerprint, mutant,
                                               gotest, overlay)
                           |
        cmd/alel   cmd/killmatrix   cmd/faults (mutant, schemata too)
        cmd/simulate -> killmatrix, mutant (operators)
        cmd/bench    -> killmatrix, adequacy, ndjson
```

- `killmatrix` imports only `ndjson`. It does not import `mutant`:
  `Mutant.Operator` becomes a `string` (the json is the same), the private
  field `m` goes, and `Matrix.String` formats the row itself. A test in
  `mutate` checks that the line is the same as `mutant.Mutant.String`.
  Callers that compare an operator (`cmd/alel/report.go`,
  `cmd/simulate/main.go`) convert: `mutant.Operator(mu.Operator)`.
- `mutate` keeps the `mutant.Mutant` of each row in a map by id, not in a
  slice beside the rows: `keep` deletes rows in place and a parallel
  slice would drift.
- `baseline`, `kill`, `verdictcache` and `schemabuild` import none of
  each other.
- No cycle: every edge goes from a higher row to a lower one in the
  table above.

### Steps, in order

Each step is one PR, at one level, with the same behavior. Steps that
touch `internal/mutant` come late: the PR for `likely-equivalent-hints`
(#58) adds checks there now, and each such step rebases onto it.

| # | Branch | Moves | About |
| --- | --- | --- | --- |
| 1 | `refactor/killmatrix-data` | `killmatrix` data stops using `mutant`: `Operator` is a `string`, no private `m` (a map by id in the `Runner`), own `String` line. `Matrix.Append` and `dedupeIgnored` from `Run`'s loop. `cmd/alel`, `cmd/simulate` convert operators | 200 lines changed |
| 2 | `refactor/mutate` | `Runner`, `Candidate` and all that serves it go to `internal/mutate`; data and its tests stay (`Matrix.String` test, `tables_test`, the `Passed` half of `passed_test`; its cache half goes with `cache.go`). `testdata` goes with the runner's tests; `cmd/alel` tests that name it change. `cmd/*` imports change. `bench.yml` paths | 1150 lines moved |
| 3 | `refactor/verdictcache` | `cache.go`, `cachedResult`, `buildCacheEntry`, the reuse rules of `runPackage` to `internal/verdictcache`; the format version moves into the key | 250 lines |
| 4 | `refactor/schemata` | `embed.go` to `internal/schemata`; `mutant` exports what it needs; `ParseReach` replaces the four decoders; `cmd/faults` changes | 950 lines moved |
| 5 | `refactor/baseline` | `baseline`, `states` to `internal/baseline`; `states_test.go` splits (`TestStates` goes, `TestTopFailed` waits for step 8) | 100 lines |
| 6 | `refactor/overlay` | the overlay json and temp files of `runMutant` and `buildSchema` to `internal/overlay` | 60 lines |
| 7 | `refactor/schemabuild` | `buildSchema`, `compileErrors` to `internal/schemabuild`, on `overlay` | 110 lines |
| 8 | `refactor/kill` | `runTests`, `runTestsFailFast`, `recordSingle`, `recheck`, batches, `timeoutBudget` to `internal/kill` | 450 lines |
| 9 | `refactor/arid` | `markArid` and its helpers (without the `alel:ignore` comments) to `internal/arid` | 200 lines |
| 10 | `refactor/unused` | the uses half of `indexUses`, and `orphans`, to `internal/unused`; `parents` and `indices` stay in `mutant` | 200 lines |

Step 8 splits in two if it is too big to review: the plain run with
confirm and `Pending`; then the fail-fast scheduler and batches. Step 2
is not a pure `git mv`: `killmatrix.go` holds data and runner in one file,
`recheck` is unexported, and some tests are white-box. It is a cut in
one file plus a move of the rest. Later steps then read as small moves
out of `mutate`.

Each moved piece needs tests of its own package. `make mutate` checks
the lines a PR changes (`git diff -U0`, which sees a whole-file rename
as unchanged lines but not a cut), so most moved lines are changed lines
and must be killed by tests of the package they now sit in. A mutant in
`kill` that only a `mutate` test kills survives there. So the rule for a
step is:

1. Write the new package's tests first, from its API, against real
   `go test` of a `testdata` module where it runs tests (no fakes of
   `gotest`).
2. Move the tests that already target the moved code, unchanged where
   possible.
3. Cut the code over, then delete what the move made dead.

If `make mutate` on a step takes over the 10 second budget or leaves
survivors that are only in moved code, the step is split smaller. Find
out on step 2, the largest.

Every step with a new package also edits `.github/workflows/bench.yml`:
`TestWorkflowPathsAreTheMutantDeps` (in `make ci`) needs one path per
package in `go list -deps` of `cmd/alel`, `internal/mutant` and
`cmd/bench`. `.github/` is in the judge list, so `bench` and
`judge-guard` fail on each of these PRs. The owner approved merging
these when `ci` passes and only those two fail.

### Proof of the same behavior

`alel -json` prints `file`, `line`, `col`, `operator`, `original`,
`mutated`, `verdict` per mutant, nothing that changes per run. Record on
`origin/main` before step 1:

```sh
export XDG_CACHE_HOME=$SCRATCH/cache   # alel keeps its cache in os.UserCacheDir
go build -o $SCRATCH/alel.before ./cmd/alel
cp -r internal/killmatrix/testdata $SCRATCH/testdata   # a fixed copy: step 2 moves the original
cd $SCRATCH/testdata   # without flaky, stall, load: unstable by design
for d in batch discount label loop sideeffect; do
  (cd $d && $SCRATCH/alel.before -json -no-cache ./...     > $SCRATCH/before-$d.ndjson
        $SCRATCH/alel.before -json -no-cache -all ./...    > $SCRATCH/before-$d-all.ndjson)
done
for r in go-version semver shlex; do   # corpus, docs/corpus.sh, pinned commits
  (cd $CORPUS_CACHE/$r && $SCRATCH/alel.before -json -no-cache ./... > $SCRATCH/before-$r.ndjson)
done
```

After each step, build `alel.after` and do the same. Compare with
DuckDB, both directions, `EXCEPT ALL` so a duplicated row shows:

```sql
select * from read_ndjson('after.ndjson') except all select * from read_ndjson('before.ndjson');
select * from read_ndjson('before.ndjson') except all select * from read_ndjson('after.ndjson');
```

Both are empty. Also:

- `make ci` passes.
- Every test name in `go test -json ./...` before is still there after,
  by name and a new package path (new tests add names).
- `cmd/killmatrix -j 1` on the same dirs writes the same three tables as
  before, field for field except `build_ms`, `baseline_ms` and `ms`. Steps 1 and 2 run
  this; the rest only if they touch `Matrix` or ids.
- Cache (steps 1, 2 and 3): run twice without `-no-cache` with a fresh
  `XDG_CACHE_HOME`; the second run's `-json` equals the first's, and it
  builds nothing (`-v` shows no builds).
- `alel -explain FILE:LINE`, `-github` and `-v` on one testdata package:
  same output, minus the elapsed time on the last line of `-v` (steps 1
  and 2, which touch `Matrix` and the report).

A step whose diff is not empty is wrong, or shows a flaky verdict. Run it
twice before blaming the step.

### Relation to `judge-own-code`

The split helps that item, and this ADR does not do it.

After step 2, `go list -deps ./cmd/bench` holds `killmatrix` (data, about
400 lines, imports `ndjson`), `adequacy` and `ndjson`, and no `mutant`,
`mutate`, `kill`, `gotest`. Work on how mutants run, which is most alel
work, stops touching the judge's deps. The guard entry
`internal/killmatrix/` then covers only the tables, which change rarely.
The test fixtures that sat there move to `mutate`, out of the guarded
path.

Not done here: the test that `go list -deps ./cmd/bench` holds no package
`cmd/alel` changes, the guard list edit, and a decision on whether the
judge keeps its own copy of the data types. After this split that copy
is small, and the item gets cheaper.

### Risks

- **Parallel work.** Steps 4, 9 and 10 move code that other PRs edit.
  Each rebases onto `origin/main` and keeps both behaviors. If a conflict
  is not mechanical, the step waits for the other PR.
- **Mutation testing of moved code.** See above: tests move with code,
  and new tests are written first. `//alel:ignore` comments move with
  their lines.
- **`schemata` and `mutant` are coupled by the operator tables.** Step 4
  exports five small things from `mutant`. If that is too wide, `Embed`
  stays in `mutant` and the step becomes only `ParseReach` and a
  `schemata` for the runtime, which has no such need.
- **Cache keys.** Cache entries stay valid: the file layout and the key
  bytes do not change in a move. Step 3 must show a cache hit on a second
  run.
- **Plan is wrong.** A step that finds a better cut changes this ADR in
  its own PR and says so in the description.

### Notes from the steps

- **Step 2.** `make mutate` took 3 to 4 minutes, not 10 seconds, on the
  first run: the cut file counts as a rewrite of every line that names a
  data type (`killmatrix.Test`), and each changed line brings its mutants
  against the whole `mutate` suite. The verdict cache makes a second run
  fast, but each edit to `mutate.go` drops it. Git must see the runner file
  as a rename (`git diff -U0` finds renames only when the old path is
  gone), or `make mutate` treats all 1275 lines as new and takes 40
  minutes. So the data went to a new file, `matrix.go`, and `killmatrix.go`
  became `mutate.go`. Later steps do the same: a cut leaves the old name
  with the larger part. Later steps move lines
  without renaming types, so they change fewer. Lines whose survivors
  are ordering mutants of string enums (`!= OK` to `< OK`) carry an
  `alel:ignore` with the reason. `invariants_test.go`
  (`TestStoredMatrices`, `checkMatrix`) moved with the runner tests, as
  they share a helper. The data got its own tests (`matrix_test.go`)
  because its old coverage came through the `Runner`.

- **Step 3.** `verdictcache` took the key hashing too: the caller passes
  `settings` as a string, and the bytes of the key did not change. The
  runner-level cache tests stay in `mutate`. The package tests torn
  entries and an empty `Dir`.
- **Step 4.** The package is `internal/schemata` (not `pkg/`: it names
  `ALEL`). `mutant` exports `Change`, `Relational`, `Arithmetic`, `Negate`,
  `Fit`. `Reach` (opaque: reached and infected ids, 0 skipped), `ParseReach`, `Tally` replace the decoders in `baseline`,
  `runPackage`, `picks` and the fail-fast check (`cmd/faults` keeps its own,
  which counts the lines of the file, not the ids in it). A branch of `embeddable` that handled a deleted `return`
  was dead, since `Find` never deletes one, and is gone.
- **Step 5.** `baseline.Measure` takes a `Run` func (one run of a top-level
  test of the unmutated binary) from the caller, which brings its own gate;
  there is no `gate` type yet, and no error return, as the old code had
  none. `Run` is a real boundary, not a mirror: the caller's gate, binary
  and environment live behind it, and `baseline` does not know them. `States` stays exported for its tests. `TestTopFailed` stays in
  `mutate` until step 8.
- **Step 6.** `overlay.Write(work, replace) (file, error)` only writes: the
  caller builds, inside its own gate, and tells a write error from a
  compile error. (A `Build` that did both would hide that difference, and
  `schemabuild` retries on compile errors only.) `bytes` replace paths on
  disk in the map: the schema build no longer writes files itself.
- **Step 7.** `schemabuild.Build(ctx, Input) (Result, error)`. `Input`
  carries the files, the mutants (id, file, line, skip), the work
  directory, `OldGo`, and a `Build` func that holds the caller's gate.
  `Result` has the binary, which mutants are in it, the attempts and the
  compiler's output. The package imports `overlay` and `schemata` only
  (not `mutant`: it takes ids, files and lines). `mutate` keeps the log
  lines and the `BuildMS` share.
- **Step 8.** `kill.Runner` holds the settings and two role funcs, `Run` and
  `RunBatch`, which carry the binary, the directory, the environment and
  the caller's gate. `Tests` and `Settle` are plain methods: `Settle` takes
  the results in place and the mutant ids, as the old code did, and the
  `recheck` status stays unexported (no `Pending` type: nothing needed it).
  `Budget` is a type with `NewBudget` and `Unrechecked`. The runner-level
  tests of the old code stay in `mutate` for behavior; `kill` has tests of
  its own against one fixture binary driven by a plan file (what each test
  does for each mutant id), because alel runs only a package's own tests.
  The cancellation tests moved from `mutate`. Lesson: a test helper that
  builds in `os.MkdirTemp` must clean up. 9600 fixture dirs filled `/tmp`
  during the mutation run and made the verdicts wrong.
- **Step 9.** `arid.Find(fset, file, info) Spans` and `Spans.Why(from, to)`.
  No `src` parameter: the `alel:ignore` comments, the only reader of the
  source, stay in `mutant`. The tests use fake packages (a metrics package,
  a tracing type) because the rules read import paths and type names.
- **Step 10.** `unused.Of(file, info) Uses` and `Uses.Orphans(n)`: no `fset`
  (it was never read). `mutant` keeps what the equivalence rules need from
  the same walk, now `indexFacts`: the parent of each operand and the
  index variables of range loops. The two walks over one file are the cost
  of two packages that each do one thing. The tests of the rule in `mutant`
  (repair of an `if`, an `ERR`, a statement) stay as the wiring tests.
- **Step 11, last: names.** The owner wants short, warm, one-word names in
  the style of BurntSushi's libraries (`walkdir`, `memchr`, `globset`,
  `bstr`, `jiff`, `fst`, `ignore`, `termcolor`), not `killmatrix`,
  `schemabuild`, `verdictcache`. After step 10, one PR adds a table to this
  ADR: per package, what it does, and 2 or 3 candidate names with a line
  on why each fits. agy gives a view. The PR is not merged and nothing is
  renamed: the owner picks.

### Names (step 11, for the owner to pick)

The owner wants short, warm, one-word names in the style of BurntSushi's
libraries (`walkdir`, `memchr`, `globset`, `bstr`, `jiff`, `fst`, `ignore`,
`termcolor`), not `killmatrix`, `schemabuild`, `verdictcache`. Nothing is
renamed by this PR, and it is not merged: the owner picks, and a rename is
one PR per package (a `git mv` and imports), after this one.

A name is good when someone who knows the beehive of `petek` and `kovan`
smiles at it, says in one word what the package is for, and does not clash
with a Go standard package or a well-known module. The first candidate is
the one I would pick.

| Today | Does | Candidates | Why |
| --- | --- | --- | --- |
| `killmatrix` | the kill matrix as data: three tables, read and written as ndjson | `ledger` | a record of who got whom, kept in rows |
| | | `tally` | it counts kills and survivors, short |
| | | `grid` | what a matrix is, plain |
| `mutate` | runs the tests of Go packages against their mutants and builds the matrix | `gauntlet` | each mutant runs a line of tests, as in the old punishment |
| | | `anvil` | mutants are hammered on it until they break or hold |
| | | `trial` | a trial of the tests, short and plain |
| `mutant` | finds the mutants of a Go file, and tags the equivalent ones | `sprout` | small variants grow out of the source |
| | | `quirk` | a small deliberate oddity in the code |
| | | `mimic` | a copy that is almost the original |
| `schemata` | many mutants built into one source file, switched on by id; the reach file | `loom` | many threads woven into one cloth |
| | | `braid` | strands twisted into one |
| | | `weave` | the verb of the same idea |
| `overlay` | the files `go build -overlay` reads | `shim` | a thin piece slipped under the original |
| | | `veil` | laid over the files, which stay as they are |
| | | `cloak` | the same, with more drama |
| `schemabuild` | a test binary with mutants built in, whatever the compiler says | `coax` | it talks the compiler into building, a try at a time |
| | | `mend` | it repairs the build by dropping what breaks it |
| | | `bend` | it gives where the compiler pushes |
| `verdictcache` | verdicts of a package kept between runs, and which still hold | `almanac` | a book of past results to look things up in |
| | | `keep` | the part of a castle that holds what matters; also "to keep" |
| | | `memo` | a note to self, short |
| `baseline` | which tests are stable, how long they take, what they reach | `pulse` | it takes the pulse of the tests before the mutants come |
| | | `steady` | what it finds: which tests hold still |
| | | `gauge` | it measures the tests |
| `kill` | which tests kill one mutant in one test binary | `sting` | the bees' answer to a stranger |
| | | `reaper` | it ends mutants |
| | | `slay` | the verb, blunt |
| `arid` | spans of a file no one writes a test for | `fallow` | land left unplanted, by choice |
| | | `dune` | dry ground, the picture of arid |
| | | `dust` | what is left of code nobody visits |
| `unused` | what removing code would leave unused | `orphan` | the thing left behind when its parent goes; that is the word the code already uses |
| | | `stray` | a variable or an import that wandered off |
| | | `waif` | the same, shorter and sadder |

Two of them touch names already in the repo: `petek` and `kovan` are the
hive and its honeycomb, so `sting` and `loom` sit well beside them; `keep`
and `trial` are also common English and may clash in a reader's head with
other uses, as `ignore` did not.

agy's view of the table (Gemini, asked for one pick per package and what to
drop; it read the packages):

| Package | agy picks | agy would drop, and why |
| --- | --- | --- |
| `killmatrix` | `ledger` | `tally` (uber-go/tally, and `schemata.Tally`; counts only), `grid` |
| `mutate` | keep `mutate` | `anvil` (Foundry's tool), `trial` (a Go test library); `gauntlet` is clear but theatrical |
| `mutant` | keep `mutant` | `sprout` (a template library), `mimic` (a mock library), `quirk` |
| `schemata` | `splice` (new; it also sounds like alel, the allele) | `loom` (tokio-rs/loom, concurrency), `weave`; `braid` is safe but opaque |
| `overlay` | keep `overlay` (it is the flag's name) | `shim`, `veil`, `cloak` |
| `schemabuild` | `coax` | `bend`, `mend` (blurs with the repair of an unused variable in `mutant`) |
| `verdictcache` | `memo` | `keep` (shadows the `keep` func in `mutate`); `almanac` reads as a calendar |
| `baseline` | keep `baseline` (the code already says `BaselineMS`) | `gauge` (a Go test tool), `steady`; `pulse` leans to health checks |
| `kill` | `sting` | `reaper` (a process reaper in Linux), `slay` |
| `arid` | `fallow` | `dune` (OCaml's build tool), `dust` |
| `unused` | `orphan` | `waif`, `stray` |

My read: the picks agree on `sting`, `fallow`, `orphan` and `coax`. Two
packages are plain domain words that already are what a BurntSushi library
would call them (`mutant`, `overlay`, and `baseline` close behind), so
renaming them buys nothing. `ledger` against `killmatrix` and `splice`
against `schemata` are the real choices; `memo` is the one to watch, as it
suggests an in-memory cache and this one keeps files.

## Consequences

- Ten small PRs, each one level, replace two large files.
- `cmd/bench` no longer depends on code `cmd/alel` changes in normal work
  (after step 2), which makes `judge-own-code` mostly a test and a list.
- More packages: ten. Each has a test suite and its own mutation run in
  `make ci`. The suite stays in the 10 second budget only if tests that
  run real `go test` on a `testdata` module stay few.
