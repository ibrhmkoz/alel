# ADR-0016: Rework cache, pipeline and mutate

- **Status:** Accepted
- **Date:** 2026-12-07
- **Deciders:** Ibrahim Koz

## Context

ADR-0014 left three packages in `internal/` besides `alel` and `release`:

- `internal/mutate/cache`. A cached verdict comes back as a `Result` with
  `TestID: 0`. `Matrix.Passed` knows this value. `Matrix.Append` does not: it
  adds the test offset, so package 2's cached `0` becomes the last test of
  package 1 (`docs/backlog/inbox/cached-verdict-test-id-shifts.md`). Its name
  is too generic, and `Replay` on a mutant the entry never held invents a
  survivor.
- `internal/mutate/pipeline`. One package's whole run in one 700-line file,
  with a 15-field `Options`. Four fields (`Gate`, `Budget`, `Work`, `Print`)
  exist only so `mutate` can share resources with it. The baseline pool and
  its solo recheck sit inline.
- `internal/mutate`. 95 lines of load, pool, settle and append. It copies ten
  of `pipeline`'s fields and a second `lockedWriter`.

## Decision

### 1. A cached verdict is a fact about a mutant, not a result of a test

`matrix.Mutant` gains `Verdict Verdict` beside `Passed` and `PassedBy`. All
three are in memory only (`json:"-"`) and say what the mutant's known
outcome is when no test ran for it.

- `Verdicts` starts a mutant at `Verdict` if set, else from `Compiled`, then
  folds `Results` as before.
- `Results` holds only real rows: `TestID >= 1`, a test of the same package.
  `Append` and `Passed` lose the `TestID == 0` cases. The bug cannot be
  written down any more.
- Rejected: a `matrix.NoTest` constant. It names the fake row but keeps it.
  Every reader of `Results` would still have to skip it, and `pipeline` would
  still carry parallel `reused` slices to move those rows around.
- A written matrix does not carry these three fields. Only `cmd/killmatrix`
  writes, and it has no cache.

### 2. `pkg/verdictcache`

Keeps the `v3` disk format, so warm caches stay warm. The API:

```go
func NewSnapshot(settings string, print fingerprint.Print, mutants []matrix.Mutant) Snapshot
func (s Store) Plan(pkg string, snap Snapshot) *Plan   // the Plan remembers pkg
func (p *Plan) Exact() bool
func (p *Plan) Replay(mu matrix.Mutant) (matrix.Mutant, bool)
func (p *Plan) Reuse(mu matrix.Mutant) (matrix.Mutant, bool)
func (p *Plan) Save(m *matrix.Matrix)
func (p *Plan) String() string
```

- `Replay` and `Reuse` return the mutant with `Verdict`, `Compiled`,
  `Passed`, `PassedBy` set, and no `Result`. A mutant the entry does not hold
  gives `false`, never a made-up survivor. This also replaces `Holds`.
- `Plan` is read-only after it is made. `Reuse` no longer writes a `killers`
  map. `Save` finds the killer of a reused kill by mutant key in the loaded
  entry.
- `Plan` knows its package, so `Save` cannot write one package under another's
  file name.
- A `Snapshot` made from an empty fingerprint (`Shared == ""`) is unkeyed:
  `Plan` misses and `Save` writes nothing. Else any caller that forgot the
  fingerprint would store an entry that hits whatever the code becomes.
- A nil `Plan` and the zero `Store` miss and save nothing.
- The name is flat, not `pkg/mutate/cache`: it does not import `mutate`, and
  it can move on its own. `pkg/cache`, `pkg/store`, `pkg/memo` say too little.

### 3. `baseline.MeasureAll`

`pkg/baseline` already measures one test. It now also measures a binary: the
worker pool, the reach file per test, and the solo recheck of tests that were
not OK under parallel load.

```go
type Options struct{ Runs, Workers int; ReachDir string }
type Result struct { Tests []matrix.Test; Reach map[string]schemata.Reach }
func (r Result) PassingReach() []schemata.Reach
func MeasureAll(ctx context.Context, run Run, pkg string, tops []string, opts Options) (Result, error)
```

`Runs` and `Workers` below 1 become 1. No tests give an empty `Result`.

### 4. One `mutate`, with two rungs

`pipeline` folds into `mutate`. A package-level rung stays, as a method:

```go
func (r Runner) Package(ctx context.Context, pkg *packages.Package) (*Pending, error)
func (r Runner) Run(ctx context.Context, dir string, patterns ...string) (*matrix.Matrix, error)
```

- `Run` makes one `session` (gate, budget, work directory, locked log,
  fingerprints) and gives it to every package. `Package` makes its own. The
  four wiring fields are gone.
- `Pending.Settle` of a lone `Package` writes `TimeoutBudget` and
  `Unrechecked` into its matrix. In `Run`, the merged matrix gets them, as now.
- `Runner` then takes narrower pieces. Two switches did nothing without a
  third (`Select` and `Env` without `Schemata`), so they move into one value:

```go
type Schema struct { Select bool; Env schemata.Env }   // Runner.Schema nil: each mutant builds alone
type Filter struct { Ignore string; Choose func(...); Pick func([]Candidate) int }
```

  `Runner` keeps `BaselineRuns`, `Kill`, `TimeoutBudget`, `Workers`,
  `CacheDir`, `Log`. `*Schema`, not a value with `Enabled`: a value would
  allow `Schema{Select: true}` with `Enabled: false`, the same silent no-op.
- Finding and choosing mutants stays inside `mutate`. As a package it would
  return `Find` indices for `schemata/build`, the mutant map for the overlay
  and the function numbers for `kill`. That is mutate's wiring, not an API.
- No rung between `pkg/schemata/build`, `baseline`, `kill`, `verdictcache` and
  `mutate`. Someone with their own mutant list wires those in 40 lines. No
  caller needs more.

### Naming

`pkg/mutate` keeps its name, `pkg/verdictcache` and `pkg/baseline` are plain.
`pipeline` was a layer name and goes away.

## Left out on purpose

alel's behavior must not change, so these stay as they are. Each is a file in
`docs/backlog/inbox/`:

- The solo baseline recheck reuses its reach file without clearing it.
- `runMutant` reads the source again instead of using the bytes `Find` saw.
- `Pick` panics on an out-of-range index.
- A single `Package` run lists one ignored line once per mutant on it. `Run`
  hides that with `Append`.

## Plan

1. `pkg/matrix`: `Mutant.Verdict`. Judge.
2. `pkg/baseline`: `MeasureAll`, and `pipeline` uses it.
3. `pkg/verdictcache`: rework and move. `pipeline` stops making `TestID: 0`.
   Fixes the shift bug. Judge (`bench.yml` names the path).
4. Fold `pipeline` into `internal/mutate`, with `Runner.Package`. Judge.
5. `Runner` takes `Schema` and `Filter`.
6. Move `internal/mutate` to `pkg/mutate`. Delete the dead `TestID != 0` in
   `matrix`. Update ADR-0014. Judge.

After 6, `internal/` holds `alel` (product policy) and `release` (a repo
script).

## Consequences

- The multi-package cache-hit count in the report is right.
- `pkg/` gains `verdictcache` and `mutate`. `internal/mutate/cache` and
  `internal/mutate/pipeline` go away.
- `Runner` fields change names in `internal/alel`, `cmd/killmatrix` and
  `cmd/faults`.
