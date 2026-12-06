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

- **Data** (`killmatrix.go` 37-240, `tables.go`): `Matrix`, `Mutant`,
  `Test`, `Result`, `Status`, `Verdict`, `Ignored`; `Verdicts`,
  `Passed`, `PassedBy`; `String`; `Write` and `Read` as ndjson.
  `Mutant` has a private field `m mutant.Mutant`.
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
  `_ = x`. `indexUses` also fills `parents` and `indices`, which the
  equivalent rules use.
- **Embed** (`embed.go`): `Embed`, `Runtime` (430 lines of Go in a
  string), `WithGo121`, `EnvVar`, `ReachEnvVar`. It calls `Find` and
  reads the private `node` and `alt` of each mutant. `Embed` and
  `Runtime` agree on the names `_mutOrd`, `_mutCond` and so on.

## Decision

The design rules: each package does one thing; it still makes sense if
its client goes away; it is named for what it gives; one level of
abstraction; no cycles; repeating a call is safe and an inconsistency it
can fix, it fixes; each layer up takes only the decisions it must
(ADR-0009 is the model).

### Target packages, low to high

Existing, unchanged: `pkg/gotest` (build, list, run, parse `go test`),
`pkg/fingerprint`, `pkg/ndjson`.

New packages go under `pkg/` when nothing in them is about alel, and stay
under `internal/` when they are (`killmatrix`, `mutate`, `mutant`).

| Package | The one thing | API (small) | Decides | Leaves to the layer above |
| --- | --- | --- | --- | --- |
| `pkg/arid` | which spans of a Go file no one writes a test for | `Spans(fset, file, src, info) Index`; `Index.Why(from, to int) string`; `Index.Ignored(line int) (reason string, ok bool)` | what is arid: logging, metrics, tracing calls, capacity hints, `func main` of a main package, `alel:ignore` comments | what to do with an arid mutant: run it, skip it, print it |
| `pkg/unused` | which locals and imports removing a node would leave unused | `Of(fset, file, info) Uses`; `Uses.Orphans(n ast.Node) (keep []string, ok bool)` | what counts as a use (`x = v` is not, `x += v` is) | what to write instead of the node |
| `internal/mutant` | the mutants of a Go file | `Find`, `Apply`, `Mutant`, `Operator`, `Readable`, `Mutant.Change() (ast.Node, string)` | the operators; which mutants are equivalent or always true or false | which to run |
| `pkg/schemata` | one source file with many mutants built in, switched on by an env var (mutant schemata, ISSTA 1993) | `Embed`, `Runtime`, `WithGo121`, `EnvVar`, `ReachEnvVar` | the generated code and its runtime, which agree on names | which mutants to embed, where to write the files |
| `internal/killmatrix` | the kill matrix as data | `Matrix`, `Mutant`, `Test`, `Result`, `Status`, `Verdict`, `Ignored`; `Verdicts`, `Passed`, `PassedBy`; `Merge`; `String`; `Write`, `Read` | the table format, what a verdict is, how matrices add up (id offsets) | how a matrix is computed |
| `pkg/verdictcache` | verdicts of a package kept between runs | `Open(dir) Store`; `Store.Load(pkg) (Entry, bool)`; `Store.Save(pkg, Entry)`; `Reuse(entry, ...)` | the file layout, the atomic write, the format version; a missing, torn or old entry is a miss and is removed | what goes into the key, which kills are safe to reuse |
| `pkg/baseline` | which tests of a binary are stable, and how long they take | `Measure(ctx, run, top, runs) []killmatrix.Test`; `States(top, reports)` | flaky is some runs fail, failing is none pass; the median time; a binary that crashes before it reports is one failing test | how often to run, how many at once |
| `pkg/schemabuild` | a test binary with mutants built in, whatever the compiler thinks of them | `Build(ctx, dir, work, files, mutants) (bin string, built []bool, err error)` | the overlay, the retry that drops mutants on the lines the compiler names, the cap of five tries; `""` when it cannot | which mutants to try |
| `pkg/kill` | which tests kill one mutant in one binary | `Tests(ctx, bin, id, tests, Options) []killmatrix.Result`; `Recheck` | batches of fast tests, fastest first, stop at first kill, confirm a kill, skip by reach and infection | when to stop the whole run, the timeout budget (a `*Budget` passed in), how many processes at once (a `func` passed in) |
| `internal/mutate` | the kill matrix of Go packages, by mutation testing | `Runner`, `Runner.Run` | the pipeline of one package: choose, cache, build, baseline, pick, kill; the worker pools; the semaphore | flags and files, in `cmd/alel` |

`Options` of `kill` is today's `FailFast`, `Confirm`, `Infect`,
`TimeoutFactor`, `TimeoutPad`. `Runner` keeps its fields and passes them
down, so `cmd/*` do not change.

Why `killmatrix` keeps its name and the `Runner` moves out: the name
says what the data is, and the data is what `cmd/bench`, `cmd/faults`,
`cmd/simulate` and the guard know. The runner is the part that changes.

### Dependency graph, low to high

```
gotest  fingerprint  ndjson      arid  unused
   |         |           |         \     /
   |         |           |         mutant
   |         |           |            |
   |         |           |         schemata
   |         |        killmatrix       |
   |         |        /   |   \        |
   |         |       /    |    \       |
   +--- baseline ---+  verdictcache  schemabuild (also gotest, mutant)
   +--- kill --------+       |            |
            \              |            /
             +---------- mutate ---------+     (also fingerprint, mutant)
                            |
          cmd/alel  cmd/simulate  cmd/faults  cmd/killmatrix
          cmd/bench  ->  killmatrix, adequacy, ndjson only
```

- `killmatrix` imports only `ndjson`. It does not import `mutant`:
  `Mutant.Operator` becomes a `string` (the json is the same), the private
  field `m` goes (the `Runner` keeps a `[]mutant.Mutant` beside the
  rows), and `Matrix.String` formats the row itself. A test in `mutate`
  checks that the line is the same as `mutant.Mutant.String`.
- `kill`, `baseline` and `verdictcache` import `killmatrix` and `gotest`
  and nothing of each other.
- `schemabuild` imports `schemata`, `mutant` and `gotest`.
- Only `mutate` knows all of them.

### Steps, in order

Each step is one PR, at one level, with the same behavior. Steps that
touch `internal/mutant` come late: the PR for `likely-equivalent-hints`
(#58) adds checks there now, and each such step rebases onto it.

| # | Branch | Moves | About |
| --- | --- | --- | --- |
| 1 | `refactor/killmatrix-data` | `killmatrix` stops importing `mutant` in its data files: `Operator` is a `string`, no private `m`, own `String` line. Add `Matrix.Merge` from `Run`'s loop and `dedupeIgnored` | 150 lines changed |
| 2 | `refactor/mutate` | `Runner` and all that serves it go to `internal/mutate`; data stays. `cmd/*` imports change | 1150 lines moved, tests with them |
| 3 | `refactor/verdictcache` | `cache.go`, `cachedResult`, `buildCacheEntry` to `pkg/verdictcache`; the key stays in `mutate` | 150 lines |
| 4 | `refactor/baseline` | `baseline`, `states`, the reach-file read to `pkg/baseline` | 80 lines |
| 5 | `refactor/schemata` | `embed.go` to `pkg/schemata`; `mutant.Mutant.Change` added | 950 lines moved |
| 6 | `refactor/schemabuild` | `buildSchema`, `compileErrors` to `pkg/schemabuild` | 100 lines |
| 7 | `refactor/kill` | `runTests`, `runTestsFailFast`, `recordSingle`, `recheck`, batches, `timeoutBudget` to `pkg/kill` | 450 lines |
| 8 | `refactor/arid` | `markArid` and its helpers to `pkg/arid` | 270 lines |
| 9 | `refactor/unused` | `indexUses` (the uses half), `orphans` to `pkg/unused`; `parents` and `indices` stay in `mutant` | 200 lines |

Step 7 may split in two (plain run and recheck; fail-fast and batches) if
it is too big to review. Step 2 may be a pure `git mv` plus import
changes, which is why it comes before the pieces: later steps then read
as small moves out of `mutate`, not out of a package that also holds the
data.

Each moved piece needs tests of its own package. `make mutate` checks
the lines a PR changes, and a moved line is a changed line. A mutant in
`pkg/kill` that only a `mutate` test kills would survive there. So the
rule for a step is:

1. Write the new package's tests first, from its API, against the real
   `go test` of `testdata` where it runs tests (no fakes of `gotest`).
2. Move the tests that already target the moved code, unchanged where
   possible.
3. Cut the code over, then delete what the move made dead.

### Proof of the same behavior

Before step 1, on `origin/main`, record:

```sh
go build -o /tmp/alel.before ./cmd/alel
cd internal/killmatrix/testdata && /tmp/alel.before -json ./... > before-testdata.ndjson
for r in go-version semver shlex; do   # corpus, docs/corpus.sh (pinned commits)
  (cd $CORPUS_CACHE/$r && /tmp/alel.before -json -no-cache ./... > before-$r.ndjson)
done
```

After each step, the same with the new binary, then compare. IDs,
`build_ms` and `ms` change from run to run, so compare the stable fields
with DuckDB:

```sql
select pkg, file, line, col, operator, original, mutated, verdict
from read_ndjson('after.ndjson') except
select pkg, file, line, col, operator, original, mutated, verdict
from read_ndjson('before.ndjson')
```

Both directions must be empty. Also:

- `make ci` passes.
- `go test ./...` has the same test names as before (moved, not lost):
  compare `go test -json` names in DuckDB.
- Public output of the other commands (`killmatrix`, `simulate`) on
  `testdata` has the same tables, id for id, with `-workers 1`.
- Step 1 and 2 also diff the `mutants.ndjson`, `tests.ndjson` and
  `results.ndjson` that `cmd/killmatrix` writes, field for field,
  except times.

A step whose diff is not empty is wrong, or shows a flaky verdict. Run it
twice before blaming the step.

### Relation to `judge-own-code`

The split helps that item, and this ADR does not do it.

After step 2, `go list -deps ./cmd/bench` holds `killmatrix` (data, 400
lines, imports `ndjson`), `adequacy` and `ndjson`, and no `mutant`,
`mutate`, `kill`, `gotest`. Work on how mutants run, which is most alel
work, stops touching the judge's deps. The guard entry `internal/killmatrix/`
then covers only the tables, which change rarely.

Not done here: the test that `go list -deps ./cmd/bench` holds no package
`cmd/alel` changes, the guard list edit, and a decision on whether the
judge keeps its own copy of the data types. After this split that copy
is small, and the item gets cheaper.

### Risks

- **Parallel work.** Steps 5, 8 and 9 move code that other PRs edit. Each
  rebases onto `origin/main` and keeps both behaviors. If a conflict is
  not mechanical, the step waits for the other PR.
- **Mutation testing of moved code.** See above: tests move with code,
  and new tests are written first. `//alel:ignore` comments move with
  their lines.
- **Cache keys.** `killmatrix` cache entries stay valid: the file layout
  and `cacheFormatVersion` do not change in a move. A step that changes
  the key bumps nothing and must show a cache hit on a second run.
- **Plan is wrong.** A step that finds a better cut changes this ADR in
  its own PR and says so in the description.

## Consequences

- Nine small PRs, each one level, replace two large files.
- `cmd/bench` no longer depends on code `cmd/alel` changes in normal work
  (after step 2), which makes `judge-own-code` mostly a test and a list.
- More packages: nine. Each has a test suite and its own mutation run in
  `make ci`; the whole suite stays under the 10 second budget only if
  tests that run `go test` on `testdata` stay few. Where one package must
  run real `go test` (`kill`, `schemabuild`, `baseline`), it shares the
  `testdata` module with `mutate`.
