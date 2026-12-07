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

### 2. `pkg/filecache` and `pkg/replay`

The cache did two jobs. One knows nothing of mutants: keep a JSON value per
key on disk. The other decides which old verdicts still hold. Each becomes a
package, and the second sits on the first. The name `verdictcache` was long
and named both.

**`pkg/filecache`** stores JSON values on disk, one file per key. It imports
the standard library only.

```go
type Store[T any] struct{ Dir string }
func (s Store[T]) Load(key string) (T, bool)
func (s Store[T]) Save(key string, value T)
```

- A key hashes to `sha256(key)[:16].json` under `Dir`, so any string is a safe
  file name.
- `Save` writes a temp file and renames it, so a reader never sees half a
  file. It makes `Dir` (0700). It drops errors: a cache that cannot write
  costs time, not answers.
- A missing, unreadable or torn file is a miss. The next `Save` replaces it.
- The zero `Store` (no `Dir`) misses every `Load` and writes nothing. It never
  reads the working directory.
- Rejected: one package for both jobs. The storage half has other clients
  (any tool that caches by import path, file or URL). Splitting it out also
  keeps `os` and `json` out of `replay`.

**`pkg/replay`** keeps the verdicts of a package's mutants between runs and
says which still hold. It imports `filecache`, `fingerprint`, `gotest` and
`matrix`. The disk entry is an unexported type, `filecache.Store[entry]`, so
the file format is not API. The API:

```go
func NewSnapshot(settings string, print fingerprint.Print, mutants []matrix.Mutant) Snapshot
func (s Store) Plan(pkg string, snap Snapshot) *Plan   // the Plan remembers pkg
func (p *Plan) Exact() bool
func (p *Plan) Replay(mu matrix.Mutant) (matrix.Mutant, bool)
func (p *Plan) Reuse(mu matrix.Mutant) (matrix.Mutant, bool)
func (p *Plan) Save(m *matrix.Matrix)
func (p *Plan) String() string
```

- The format stays `v3`, with the same file names and temp pattern, so warm
  caches stay warm.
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
- Names: `replay` is short and does not stutter (`replay.Store`,
  `plan.Replay`). Rejected: `verdictcache` (long), `pkg/mutate/cache` (it
  does not import `mutate`), `pkg/cache`, `pkg/store`, `pkg/memo` (say too
  little), `verdict` (clashes with `matrix.Verdict`).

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
- No rung between `pkg/schemata/build`, `baseline`, `kill`, `replay` and
  `mutate`. Someone with their own mutant list wires those in 40 lines. No
  caller needs more.

### Naming

`pkg/mutate` keeps its name, `pkg/filecache`, `pkg/replay` and `pkg/baseline` are plain.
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
3a. `pkg/filecache`: new, nothing uses it yet.
3b. `pkg/replay`: rework and move the cache onto `filecache`. `pipeline`
   stops making `TestID: 0`. Fixes the shift bug. Judge (`bench.yml` names
   the paths).
4. Fold `pipeline` into `internal/mutate`, with `Runner.Package`. Judge.
5. `Runner` takes `Schema` and `Filter`.
6. Move `internal/mutate` to `pkg/mutate`. Delete the dead `TestID != 0` in
   `matrix`. Update ADR-0014. Judge.

After 6, `internal/` holds `alel` (product policy) and `release` (a repo
script).

## Consequences

- The multi-package cache-hit count in the report is right.
- `pkg/` gains `filecache`, `replay` and `mutate`. `internal/mutate/cache` and
  `internal/mutate/pipeline` go away.
- `Runner` fields change names in `internal/alel`, `cmd/killmatrix` and
  `cmd/faults`.
