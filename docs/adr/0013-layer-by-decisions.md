# ADR-0013: Layer mutation testing by decisions

- **Status:** Accepted
- **Date:** 2026-12-06
- **Deciders:** Ibrahim Koz

## Context

ADR-0012 (#59 to #70) split `internal/killmatrix` and `internal/mutant` into
small packages. That cut the big files into clear low-level pieces, but the
upper half of the stack still has three structural problems:

1. `internal/mutate` mirrors `internal/kill`'s knobs and leaves all of alel's
   real choices (`choose`, R2b `pick`, fast-mode flags, `-explain` narrowing)
   inside `cmd/alel` (`package main`).
2. `internal/kill` leaks an unsettled half-state (`kill.Unsettled = "recheck"`)
   into `killmatrix.Status` and leaks the caller's `[][]killmatrix.Result`
   layout into `Runner.Settle`.
3. `internal/mutate/mutate.go` (719 lines) mixes multi-package orchestration
   (loading packages and fingerprints, shared worker gate, shared timeout
   budget, quiet settling across packages, `Matrix.Append`) with the pipeline
   of one package (find, choose, cache, schema build, baseline, pick, kill).

The rules here are the same as ADR-0009 (`pkg/petek` under `pkg/kovan`) and
ADR-0012:

- Each package does one thing well and still makes sense if its current client
  disappears.
- The packages form a DAG. Each rung up adds only the decisions it must, so a
  caller stops at the rung that fits and composes from there.
- APIs are idempotent and self-healing: repeating a call is safe, and a package
  that sees a fixable inconsistency reconciles it.
- Names are out of scope. Keep today's package names; new packages take plain
  working names (`internal/pkgmutate`, `internal/alel`). Renames come later
  (ADR-0012 step 11).

## Today's graph

`internal/nextversion` (`package main`, 148 lines) computes release tags from
git history and sits outside the mutation-testing DAG. Everything else forms
this DAG (repo imports only):

```
pkg/gotest   pkg/fingerprint   pkg/ndjson   pkg/adequacy   pkg/unidiff
                                  |
internal/arid   internal/unused   |   internal/overlay
      \               /           |         |
       internal/mutant            |         |
         |         \              |         |
         |     internal/schemata  |         |
         |        /    |     \    |         |
         |       /     |   internal/killmatrix
         |      /      |    /     |      \
         |  internal/schemabuild  |       \
         |             |   |      |        \
         |     internal/baseline  |    internal/verdictcache
         |             |   |      |         |
         |         internal/kill  |         |
          \____________|___|______|________/
                       |
                internal/mutate  (719 lines: multi-pkg + single-pkg)
               /       |        \
        cmd/alel  cmd/killmatrix  cmd/faults (also mutant, schemata, adequacy, gotest, unidiff)
        cmd/simulate -> killmatrix, mutant, adequacy, ndjson
        cmd/bench    -> killmatrix, adequacy, ndjson
```

### What each package does today

| Package | Lines | The one thing | Decisions it takes | Decisions it leaves above |
| --- | --- | --- | --- | --- |
| `internal/arid` | 228 | Find source spans no one writes tests for | Logging/metrics/tracing package and type patterns, `make` capacity args, arid-only blocks/ifs/switches, `func main` in `package main`, smallest-span nesting | `//alel:ignore` syntax; what to do with arid mutants |
| `internal/unused` | 152 | Find locals and imports removing a node leaves unused | Compiler-use rules (`=` / `:=` are not uses; `+=` / `++` are; params/fields/globals exempt), first-use order, `(*pkg.T)(nil)` for types, refusing generic-only imports | How to rewrite code to keep orphans used (`_ = x`, closure repair) |
| `internal/mutant` | 726 | Find and apply all mutants of one Go file | The 5 operators (`ROR`, `COR`, `AOR`, `SDL`, `ERR`), precedence-safe parenthesizing, `_ = x` and closure repairs, `Readable`, equivalence rules, `Always`, `ErrorPath`, `//alel:ignore` parsing, calling `arid` and `unused` | Which mutants to drop or keep; building and running |
| `internal/schemata` | 1022 | Embed many mutants into one file (`ALEL`) and decode reach (`ALEL_REACH`) | Function cloning (`_mutOff`), helper codegen, embeddability rules, Go 1.21 build-tag shim, generated runtime (`zz_mutant_runtime.go`), `+id`/`-id` reach format, `ParseReach`, `Tally` | Mutant ID assignment, writing overlays, compiling, running tests |
| `internal/overlay` | 54 | Write `go build -overlay` replacement files and `overlay.json` | Placing files by base name under `work`, rejecting name collisions and `overlay.json`, overwriting prior/torn attempts | Replacement contents, invoking `go`, temp-dir lifecycle |
| `internal/schemabuild` | 160 | Compile one package's schema test binary despite compiler errors | Retrying up to 5 attempts by parsing `file.go:line:col:` and dropping mutants on blamed lines, adding `zz_mutant_runtime.go`, skipping untouched files, applying `WithGo121` on `OldGo` | Which mutants to skip, `OldGo` detection, build throttling (inside `Input.Build`), logging, `BuildMS` sharing |
| `internal/killmatrix` | 382 | Kill-matrix data, summaries, merging and NDJSON I/O | 3-table schema, `Verdicts` precedence (`Killed > Timeout > Survived > NotCovered`; `NoBuild`), `Passed`/`PassedBy`, ID-offset `Append` and ignored-line dedupe, ASCII `String`, plain/gzip `Write`/`Read` | How matrices are produced, filtered or scored |
| `internal/verdictcache` | 244 | Persist per-package verdicts and decide what replays or reuses | `sha256(pkg)[:16].json` layout, format version (`v3`), atomic writes, best-effort save, self-healing read (torn/foreign = miss), exact replay vs unchanged-killer reuse (`KillerTop` preserved across reuses) | Which runner settings invalidate the cache (`settings` string), when caching is on, computing fingerprints |
| `internal/baseline` | 88 | Measure one top-level test `runs` times on an unmutated binary | Leaf classification (`ok`/`flaky`/`failing`; crash before report = top-level failing), median `BaselineMS`, clamping `runs >= 1`, reading reach file | Parallelism across tests, solo recheck of non-OK tests under parallel load, reach file paths, throttling |
| `internal/kill` | 492 | Run one binary's tests against one mutant | Exhaustive vs fail-fast, fastest-first order, fast-test batching (`<50ms`, max 32), batch crash/timeout attribution, `Infect` skip, `Confirm` rerun + original check, 3× timeout recheck under `Budget`, quiet `Settle` | Binary/dir/env/gate (`Run`/`RunBatch`), when to settle, timeout factor/pad/budget values, policy flags |
| `internal/mutate` | 719 | Compute kill matrices for Go packages (currently two levels in one file) | Package loading/sorting, fingerprint loading, shared `sem` gate and `Budget`, package worker pool, single-package pipeline (`runPackage`: generated/cgo skip, `Choose`, cache, `functions`, schema build + fallback, baseline pool + solo recheck, `Pick`, mutant pool + single-mutant build), deferred settle, `Matrix.Append`; defaults (`Workers=1`, `BaselineRuns=3`, `TimeoutFactor=3`, `TimeoutPad=1s`, `Log=io.Discard`) | Every alel product choice (`choose`, R2b `pick`, fast-mode switches, cache path, diff filtering, `-explain`) |
| `cmd/alel` | 1064 | CLI, git glue, output formatting, **and** all of alel's product policy | CLI flags, exit codes, `git` for `-diff` and `-apply`, human/`-json`/`-github`/`-explain` rendering — **plus** `choose`, R2b `pick` + `untakenBranch`, `runner()` fast-mode defaults, `diffSkipped`, `explainRunner`, `strictOK` | Nothing (top of stack; not importable) |

## Review of the three findings

Checking each finding against the real code:

### Finding 1 — Mostly real, one factual correction, and deeper than stated

- **Correction:** `mutate.Runner` does have 14 exported fields (`mutate.go:52-116`),
  but **five** get non-zero defaults in `withDefaults()` (`BaselineRuns=3`,
  `TimeoutFactor=3`, `TimeoutPad=1s`, `Workers=1`, `Log=io.Discard`), not two.
  The other nine default to zero (`false`/`0`/`""`/`nil`), which is the
  intentional reference full-matrix mode that `cmd/killmatrix` uses.
- **What is real:**
  1. Five fields on `mutate.Runner` (`FailFast`, `Infect`, `Confirm`,
     `TimeoutFactor`, `TimeoutPad`) mirror `kill.Runner` (`kill.go:43-54`) and
     are copied straight through in `mutate.go:669-685` (`killer()`).
  2. Several of the 14 knobs silently do nothing unless other knobs are set:
     `Select` does nothing without `Schemata` (`mutate.go:395`); `Infect` does
     nothing without `Schemata && Select && FailFast` (`kill.go:153`);
     `CacheDir` does nothing without `FailFast` (`mutate.go:329`);
     `TimeoutBudget` does nothing without `FailFast && Confirm` (`kill.go:257, 359`).
  3. **A rung is missing.** All of alel's actual mutation-testing decisions live
     in `package main` of `cmd/alel`: `runner()` (`cmd/alel/main.go:172-202`),
     `strictOK` (`main.go:163-170`), `choose` (`report.go:34-53`), `pick` +
     `untakenBranch` (`report.go:69-100`), `diffSkipped` (`report.go:201-213`),
     and `explainRunner` (`explain.go:39-57`). No Go caller can import "run
     alel" without duplicating those 100 lines. Even `cmd/alel/contract_test.go`
     had to live in `package main` to test alel's invariants.

**Fix:**
1. Extract `kill.Policy` (`FailFast`, `Infect`, `Confirm`, `TimeoutFactor`,
   `TimeoutPad`) so `pkgmutate.Options` and `mutate.Runner` hold one field
   `Kill kill.Policy` instead of duplicating five fields.
2. Add `internal/alel` directly above `internal/mutate` (same shape as
   `pkg/kovan` above `pkg/petek` in ADR-0009). `alel.Run(ctx, dir, alel.Options{}, "./...")`
   encodes all of alel's choices with zero low-level knobs exposed.

### Finding 2 — Real (plus a leaky `Tests` signature)

- `internal/kill/kill.go:31` exports `const Unsettled killmatrix.Status = "recheck"`.
  `Runner.Tests` writes it into `[]killmatrix.Result` (`kill.go:111, 392`).
- `internal/killmatrix/matrix.go:110-120` defines only four `Status` values
  (`Killed`, `Survived`, `Timeout`, `FlakyKill`). If a caller forgets `Settle`:
  - `Matrix.Verdicts()` (`matrix.go:149`) silently turns `"recheck"` into
    `VerdictSurvived`.
  - `Matrix.String()` (`matrix.go:281`) draws a blank cell.
  - `checkMatrix` (`internal/mutate/invariants_test.go:100`) rejects the matrix.
- `Runner.Settle(ctx, tests, results [][]killmatrix.Result)` (`kill.go:409`)
  also leaks `mutate`'s slice-of-slices layout, mutates caller slices in place,
  and forces `mutate.go:515` to reconstruct `r.killer(dir, schema)` later.
- `Runner.Tests` takes 6 positional arguments including package-wide
  `fn map[int]int` and `reached map[string]map[int]bool`, even though it only
  ever asks whether a top-level test reached *this* mutant's function
  (`kill.go:79, 148`).

**Fix:**
- Delete `kill.Unsettled` and `Runner.Settle`.
- `Runner.Tests(ctx, target kill.Target) (*kill.Outcome, error)`.
- `kill.Outcome` is opaque (unexported fields; `"recheck"` becomes unexported
  inside `kill` and never leaves the package). The only way to extract
  `[]killmatrix.Result` is `outcome.Settle(ctx) ([]killmatrix.Result, error)`:
  - When nothing is unsettled (99.9% of mutants, or `Confirm` off), `Settle`
    does zero runs and returns the slice immediately.
  - When unsettled kills exist, `Settle` runs original then mutant once per
    unsettled top-level test (exact same per-mutant caching as today), updates
    the outcome in place, and marks itself settled.
  - **Idempotent & self-healing:** calling `Settle` again returns the same
    results with zero runs; if `ctx` cancels mid-settle, already-settled items
    stay settled and a retry finishes only the rest; `(*Outcome)(nil).Settle`
    returns `(nil, nil)`.
  - `outcome.Settled() bool` lets callers and tests inspect whether quiet
    settling is still needed.
- `kill.Target` carries `Mutant`, `Tests`, `Reached map[string]bool` (tests
  that reached this mutant's function; `nil` = no filter, empty non-nil = no
  test reached it), and `Site map[string]schemata.Reach`. `kill` stops knowing
  about function numbering.

### Finding 3 — Real

- `internal/mutate/mutate.go` (719 lines) mixes two distinct levels:
  - **Multi-package orchestration** (`Runner.Run`, lines 128-203): `packages.Load`,
    `fingerprint.Load`, shared `sem` throttle, shared `kill.Budget`, package
    worker pool, cross-package quiet settling, `Matrix.Append`.
  - **Single-package pipeline** (`runPackage` + helpers, lines 245-719):
    walking `pkg.Syntax`, `mutant.Find`, `Choose`, `verdictcache`, `functions`,
    `schemabuild.Build` + fallback, `baseline.Measure` pool + solo recheck,
    `Pick`, mutant pool + `runMutant`.
- The `*deferRecheck *func() error` out-parameter (`mutate.go:168, 176, 514`)
  is the seam where the two levels leak into each other.

**Fix:**
- Extract the single-package pipeline into `internal/pkgmutate`:
  `pkgmutate.Run(ctx, pkg, opts) (*pkgmutate.Pending, error)`, with idempotent
  `Pending.Settle(ctx) (*killmatrix.Matrix, error)` that settles every
  `*kill.Outcome`, appends results, saves to `verdictcache`, and cleans up any
  self-managed work directory.
- `internal/mutate` becomes ~130 lines of pure multi-package orchestration. It
  drops `internal/baseline`, `internal/overlay`, `internal/schemabuild`,
  `internal/schemata`, `pkg/gotest`, `go/ast`, `go/token`, and `go/version`
  from its imports.

## Target graph (low to high)

Every edge points strictly downward. No cycles. `cmd/bench`'s dependency closure
(`killmatrix`, `adequacy`, `ndjson`) does not change.

```
Rung 0  pkg/gotest  pkg/fingerprint  pkg/ndjson  pkg/adequacy  pkg/unidiff
        internal/arid  internal/unused  internal/overlay  internal/killmatrix

Rung 1  internal/mutant (arid, unused)
        internal/schemata (mutant)

Rung 2  internal/schemabuild (overlay, schemata)
        internal/verdictcache (killmatrix, fingerprint, gotest)
        internal/baseline (gotest, killmatrix, schemata)
        internal/kill (gotest, killmatrix, schemata)               [fixed]

Rung 3  internal/pkgmutate (baseline, kill, killmatrix, mutant,    [new]
                            overlay, schemabuild, schemata,
                            verdictcache, fingerprint, gotest, packages)

Rung 4  internal/mutate (pkgmutate, kill, killmatrix, mutant,      [thinned]
                         verdictcache, fingerprint, packages)

Rung 5  internal/alel (mutate, kill, killmatrix, mutant, unidiff)  [new]

Rung 6  cmd/alel (alel, killmatrix, mutant, ndjson, unidiff, packages)
        cmd/killmatrix (mutate)
        cmd/faults (mutate, killmatrix, mutant, schemata, adequacy, gotest, ndjson, unidiff, packages)
        cmd/simulate (killmatrix, mutant, adequacy, ndjson)
        cmd/bench (killmatrix, adequacy, ndjson)
```

### The ladder of decisions

| Rung | Package(s) | The one thing | Small API | Decisions added over rung below | Who stops here |
| --- | --- | --- | --- | --- | --- |
| 0 | `arid`, `unused`, `overlay`, `killmatrix`, `pkg/*` | Pure analysis, overlays, matrix data, process/hash/diff/set utilities | Unchanged (see Today's graph) | Base primitives; zero mutation-run orchestration | `cmd/bench` stops at `killmatrix` + `adequacy` + `ndjson` |
| 1 | `mutant`, `schemata` | Find/apply all mutants of a file; embed mutants into one source + runtime + reach codec | Unchanged (`mutant.Find`, `Apply`, `Readable`; `schemata.Embed`, `Runtime`, `WithGo121`, `ParseReach`, `Tally`) | Operators, equivalence/arid/error-path tagging, repair syntax; schemata wire format & codegen | `cmd/simulate` (operator list), `cmd/alel -apply` (`Find`+`Apply`), `cmd/faults/infect.go` (`Find`+`Embed`+`Runtime`) |
| 2 | `schemabuild`, `verdictcache`, `baseline`, `kill` | Single-operation build, cache, baseline, and per-mutant kill execution | `schemabuild.Build`; `verdictcache.Store`; `baseline.Measure`; `kill.Policy`, `kill.Target`, `kill.Runner.Tests(ctx, Target) (*Outcome, error)`, `Outcome.Settled()`, `Outcome.Settle(ctx) ([]killmatrix.Result, error)`, `kill.Budget` | Build retry loop; on-disk verdict reuse; flaky/failing classification & median time; batching, `Infect`, `Confirm`, timeout budget, opaque settling | Unit tests of each mechanism; custom runners experimenting with one stage (e.g. a new scheduler or cache store) |
| 3 | `internal/pkgmutate` *(new)* | Run the full mutation pipeline for **one** loaded Go package | `Candidate`, `Options` (`BaselineRuns`, `Schemata`, `Select`, `Kill kill.Policy`, `Choose`, `Pick`, `Cache`, `Print`, `Workers`, `Gate`, `Budget`, `Work`, `Log`), `Run(ctx, *packages.Package, Options) (*Pending, error)`, `Pending.Settled() bool`, `Pending.Settle(ctx) (*killmatrix.Matrix, error)` | Pipeline order for one package: skip generated/cgo -> `Choose` -> cache plan/replay/reuse -> `functions` -> schema build + fallback -> parallel baseline + solo recheck -> `Pick` -> non-schema-first mutant pool -> settle & cache save; per-package defaults (`BaselineRuns=3`, `TimeoutFactor=3`, `TimeoutPad=1s`, `Workers=1`); own semaphore/temp dir when `Gate`/`Work` omitted | A distributed worker (one package per boxd VM), a `go/analysis`/LSP tool holding a loaded `*packages.Package`, single-package tests |
| 4 | `internal/mutate` *(thinned)* | Run `pkgmutate` across many packages from module patterns and merge into one matrix | `type Candidate = pkgmutate.Candidate`, `Runner` (`BaselineRuns`, `Kill kill.Policy`, `TimeoutBudget`, `Workers`, `Schemata`, `Select`, `Choose`, `Pick`, `CacheDir`, `Log`), `Runner.Run(ctx, dir, patterns...) (*killmatrix.Matrix, error)` | One `packages.Load` + `fingerprint.Load` across all patterns; deterministic `PkgPath` sort; one shared subprocess `Gate`, one `kill.Budget`, one work dir, one locked `Log`; package worker pool; quiet cross-package settling after `wg.Wait()`; `Matrix.Append` | `cmd/killmatrix` (full or parameterized reference matrices for DuckDB/research), `cmd/faults` (full per-commit kill matrix for fault coupling) |
| 5 | `internal/alel` *(new)* | Run mutation testing with **alel's** choices | `Options` (`All`, `Arid`, `Diff`, `DiffRoot`, `NoCache`, `CacheDir`, `Workers`, `TimeoutBudget`, `Log`), `Run(ctx, dir, Options, patterns...) (*killmatrix.Matrix, error)`, `Explain(ctx, dir, file, line, Options, patterns...) (*killmatrix.Matrix, error)`, `Passed(*killmatrix.Matrix) bool` | Drop `Equivalent` and `Arid` (unless `Arid`), collect `alel:ignore`, intersect with `Diff` (including `Matrix.Skipped`), R2b one-per-line `pick` (unless `All`), fast mode (`Schemata`, `Select`, `Kill: {FailFast, Infect, Confirm, TimeoutFactor: 3, TimeoutPad: 100ms}`, `BaselineRuns: 1`), default `<UserCacheDir>/alel` cache and `NumCPU` workers, single-line full-matrix `Explain`, pass/fail verdict rule | Go library callers, CI tools, editor integrations, metric contract tests, `cmd/alel` |
| 6 | `cmd/alel` *(thin CLI)* | Command-line interface for alel | `main` binary (`-all`, `-arid`, `-diff`, `-j`, `-strict`, `-timeout-budget`, `-no-cache`, `-v`, `-json`, `-github`, `-explain`, `-apply`, `-force`, `-version`) | Flag parsing, `git` invocation (`-diff` untracked+diff, `-apply` dirty check/backup/undo), human/JSON/GitHub/explain output formatting, exit codes 0/1/2 | End users and CI workflows |

### Concrete target signatures for the changed/new packages

#### `internal/kill`

```go
type Policy struct {
	FailFast      bool
	Infect        bool
	Confirm       bool
	TimeoutFactor float64
	TimeoutPad    time.Duration
}

type Runner struct {
	Run      func(ctx context.Context, top string, limit time.Duration, id int) gotest.Report
	RunBatch func(ctx context.Context, tops []string, limit time.Duration, id int) gotest.Report
	Policy
	Budget *Budget
	Log    io.Writer
}

type Target struct {
	Mutant  killmatrix.Mutant
	Tests   []killmatrix.Test
	Reached map[string]bool           // nil: no filter; empty non-nil: reached by no test
	Site    map[string]schemata.Reach // nil: no infection filter
}

// Outcome is opaque: "recheck" never leaves package kill.
type Outcome struct { /* unexported */ }

func (r Runner) Tests(ctx context.Context, target Target) (*Outcome, error)
func (o *Outcome) Settled() bool
func (o *Outcome) Settle(ctx context.Context) ([]killmatrix.Result, error)
```

Embedding `Policy` on `kill.Runner` lets callers pass `Policy: opts.Kill` in one
field while keeping `r.FailFast` / `r.Confirm` / `r.limit` inside `kill.go`
unchanged. On `pkgmutate.Options` and `mutate.Runner`, `Kill kill.Policy` is a
named field (not embedded), so those structs stop mirroring five fields.

#### `internal/pkgmutate`

```go
type Candidate struct {
	killmatrix.Mutant
	Reached, Infected int
}

type Options struct {
	BaselineRuns int
	Schemata     bool
	Select       bool
	Kill         kill.Policy
	Choose       func(path string, ms []mutant.Mutant) (keep, ignored []int)
	Pick         func(cs []Candidate) int
	Cache        verdictcache.Store
	Print        fingerprint.Print
	Workers      int
	Gate         func() (release func()) // nil: own semaphore of size Workers
	Budget       *kill.Budget            // nil: no cap
	Work         string                  // empty: own temp dir, cleaned on error or Settle
	Log          io.Writer
}

type Pending struct { /* unexported */ }

func Run(ctx context.Context, pkg *packages.Package, opts Options) (*Pending, error)
func (p *Pending) Settled() bool
func (p *Pending) Settle(ctx context.Context) (*killmatrix.Matrix, error)
```

When `opts.Work == ""` and all outcomes are already settled (no clouded kills,
or exact/all-reused cache hit, or zero mutants, or no tests), `Run` deletes its
temp dir before returning so an abandoned `Pending` leaks nothing. Only when a
clouded kill exists does the schema binary stay on disk until `Settle` finishes
and removes it. Calling `Settle` a second time returns the same `*killmatrix.Matrix`
without re-running tests or double-appending results.

#### `internal/mutate`

```go
type Candidate = pkgmutate.Candidate

type Runner struct {
	BaselineRuns  int
	Kill          kill.Policy
	TimeoutBudget time.Duration
	Workers       int
	Schemata      bool
	Select        bool
	Choose        func(path string, ms []mutant.Mutant) (keep, ignored []int)
	Pick          func(cs []Candidate) int
	CacheDir      string
	Log           io.Writer
}

func (r Runner) Run(ctx context.Context, dir string, patterns ...string) (*killmatrix.Matrix, error)
```

#### `internal/alel`

```go
type Options struct {
	All           bool
	Arid          bool
	Diff          *unidiff.Diff
	DiffRoot      string
	NoCache       bool
	CacheDir      string // overrides <UserCacheDir>/alel when !NoCache
	Workers       int    // <= 0 defaults to runtime.NumCPU()
	TimeoutBudget time.Duration
	Log           io.Writer
}

func Run(ctx context.Context, dir string, opts Options, patterns ...string) (*killmatrix.Matrix, error)
func Explain(ctx context.Context, dir, file string, line int, opts Options, patterns ...string) (*killmatrix.Matrix, error)
func Passed(m *killmatrix.Matrix) bool
```

Errors returned by `alel.Explain` name no CLI flags (per ADR-0009); `cmd/alel`
adds the `"-explain: "` prefix when reporting them.

## Steps, in order

Each step is one PR, at one level of abstraction, with behavior unchanged.
Every step writes tests for the new or changed API first, before cutting
callers over.

| # | Branch | Level | Moves / changes | Bench / judge impact |
| --- | --- | --- | --- | --- |
| 1 | `refactor/kill-outcome` | `internal/kill` boundary | Delete `kill.Unsettled` and `Runner.Settle`. Add `kill.Target` and opaque `*kill.Outcome` (`Settled`, idempotent `Settle`). Update `internal/mutate` to build `reachedByFn` and call `outcome.Settle` | None (`bench` and `judge-guard` stay green) |
| 2 | `refactor/kill-policy` | `kill.Policy` shared value | Extract `kill.Policy` and embed on `kill.Runner`. Replace the 5 mirrored fields on `mutate.Runner` with `Kill kill.Policy`. Update `cmd/alel`, `cmd/killmatrix`, `internal/mutate` tests. Keep `cacheSettings()` format byte-for-byte identical | None (`bench` and `judge-guard` stay green) |
| 3 | `refactor/pkgmutate` | Single-pkg vs multi-pkg split | `git mv internal/mutate/mutate.go internal/pkgmutate/pkgmutate.go`; trim multi-package `Runner.Run` out into a new ~130-line `internal/mutate/mutate.go`. Expose `pkgmutate.Candidate`, `Options`, `Pending`, `Run`. Alias `mutate.Candidate = pkgmutate.Candidate`. Add `internal/pkgmutate/**` to `.github/workflows/bench.yml` | Edits `.github/workflows/bench.yml` (`judge-guard` flags it; human merges when `ci` passes) |
| 4 | `refactor/alel-package` | Alel policy vs CLI shell | Create `internal/alel` with `Options`, `Run`, `Explain`, `Passed`; move `choose`, `pick`, `untakenBranch`, `diffSkipped`, `packageOf`, `runner` and their unit + contract tests out of `cmd/alel`. Thin `cmd/alel` to flags, git, formatting, `-apply`. Add `internal/alel/**` to `.github/workflows/bench.yml` | Edits `.github/workflows/bench.yml` (`judge-guard` flags it; human merges when `ci` passes) |

### Step details and tests-first order

#### Step 1 (`refactor/kill-outcome`)

1. **Tests first** in `internal/kill/kill_test.go` and `internal/kill/process_test.go`:
   - Switch calls to `r.Tests(ctx, kill.Target{...})` and `out.Settle(ctx)`.
   - Add tests for:
     - `out.Settled() == false` when original fails alongside mutant under `Confirm`, and `true` after `Settle`.
     - `out.Settle` idempotency (second call makes zero `Run` calls and returns the same results).
     - `out.Settle` on an already-settled outcome makes zero `Run` calls.
     - `(*kill.Outcome)(nil).Settle(ctx)` returns `(nil, nil)`.
     - Cancellation mid-`Settle` leaves already-settled entries settled and a retry finishes only the rest.
     - `Target.Reached == nil` (all tests run) vs `Target.Reached == map[string]bool{}` (all tests skipped in plain mode, none run in FailFast).
   - Rewrite `TestSettleRunsATopLevelTestOnceForAllItsLeaves` and `process_test.go`'s `"recheck"` subtest to obtain `*Outcome` from `r.Tests` instead of fabricating `kill.Unsettled`.
2. **Implementation** in `internal/kill/kill.go`:
   - Make `recheck` unexported; add `Target` and `Outcome`; delete `Unsettled` and `Runner.Settle`.
3. **Cutover** in `internal/mutate/mutate.go`:
   - Invert baseline reach once into `reachedByFn map[int]map[string]bool` (using a shared empty non-nil map when a function has no reaching tests; `nil` when `fn[id] < 0` or `!Select`).
   - Store `outcomes := make([]*kill.Outcome, len(mutants))` and settle each in `*deferRecheck`.

#### Step 2 (`refactor/kill-policy`)

1. **Tests first**:
   - Add a test in `internal/kill` verifying `kill.Runner{Policy: p}` honors all five fields of `Policy`.
   - Update `internal/mutate/*_test.go`, `cmd/alel/main_test.go`, `cmd/alel/contract_test.go` to set/read `r.Kill.*`.
2. **Implementation**:
   - Define `kill.Policy` and embed it in `kill.Runner`.
   - Replace `FailFast`, `Infect`, `Confirm`, `TimeoutFactor`, `TimeoutPad` on `mutate.Runner` with `Kill kill.Policy`.
   - Pass `Policy: r.Kill` in `r.killer(dir, bin)`; keep `cacheSettings()` format string unchanged (`%v:%v:%v:%v:%v:%d:%g:%d:%v`).
   - Update `cmd/alel/main.go`, `cmd/alel/explain.go`, `cmd/killmatrix/main.go` (4 flag bindings become `&r.Kill.*`; `cmd/killmatrix` still needs no import of `internal/kill`).

#### Step 3 (`refactor/pkgmutate`)

1. **Tests first** in `internal/pkgmutate/pkgmutate_test.go` (against real `go test` on temp modules / `../mutate/testdata`):
   - Single package with/without `Schemata`, `Select`, `Choose`, `Pick`.
   - Standalone call (`Work == ""`, `Gate == nil`): verifies own semaphore, temp dir removed immediately when already settled, and removed after `Settle` when unsettled.
   - `Pending.Settle` idempotency: second call returns the same `*killmatrix.Matrix` with identical result count and zero extra test runs.
   - Shared `Gate` respected (max in-flight calls <= gate limit).
   - `verdictcache.Store`: exact replay, partial kill reuse, all-reused fast path, save after `Settle` (not before).
   - Edge cases: generated file in `Skipped`, cgo build files ignored, no-test package returns empty matrix, non-OK baseline recheck when `Workers > 1`.
2. **Implementation** (preserve git rename so `make mutate` stays fast — see ADR-0012 step 2):
   - `git mv internal/mutate/mutate.go internal/pkgmutate/pkgmutate.go`.
   - Turn `runPackage` into `pkgmutate.Run(ctx, pkg, opts) (*Pending, error)` + `Pending.Settle(ctx)`.
   - Write the thin `internal/mutate/mutate.go` (~130 lines): `packages.Load`, `fingerprint.Load`, shared `sem` `Gate`, `kill.NewBudget`, package worker pool calling `pkgmutate.Run`, sequential `pending[i].Settle(ctx)`, `Matrix.Append`.
   - Export `type Candidate = pkgmutate.Candidate` in `internal/mutate`.
   - Add `internal/pkgmutate/**` to `BENCH_PATHS` in `.github/workflows/bench.yml`.

#### Step 4 (`refactor/alel-package`)

1. **Tests first** in `internal/alel/alel_test.go` and `internal/alel/contract_test.go`:
   - Test `alel.Run` defaults (`Confirm`, `Pick` one-per-line R2b, equivalent/arid dropped, `alel:ignore` reported, `All`, `Arid`, `Diff` + `m.Skipped`, `NoCache`/`CacheDir`, `TimeoutBudget`).
   - Test `alel.Explain` (every mutant on `file:line`, every reaching test, default package pattern, error on missing file with no CLI flag name).
   - Test `alel.Passed` (formerly `TestStrictOK`).
   - Move `TestChoose`, `TestChooseReturnsIgnoredLines`, `TestPick`, `TestPickHash`, `TestDiffSkipped`, `TestPackageOf`, and the three metric contract tests (`TestRunnerConfirmsKillsSoAFlakyTestKillsNothing`, `TestDefaultModeReportsOneMutantPerLineAndIsInsideAll`, `TestScoringSetIsChooseNotPick`) into `internal/alel`.
2. **Implementation**:
   - Create `internal/alel/alel.go` with `Options`, `Run`, `Explain`, `Passed` and moved helpers (`choose`, `pick`, `untakenBranch`, `diffSkipped`, `packageOf`).
   - Simplify `cmd/alel/main.go`, `cmd/alel/report.go`, `cmd/alel/explain.go` to call `alel.Run`, `alel.Explain`, `alel.Passed` and keep only flags, `changed` (git), `apply` (git), and rendering (`report`, `reportJSON`, `reportGitHub`, `explain`).
   - Keep CLI wiring & rendering tests in `cmd/alel` (`report_test.go`, `explain_test.go`, `apply_test.go`, `diff_test.go`, `usage_test.go`, `version_test.go`, `main_test.go`).
   - Add `internal/alel/**` to `BENCH_PATHS` in `.github/workflows/bench.yml`.

## Proof of same behavior

Record baselines on `origin/main` before Step 1:

```sh
SCRATCH=$(mktemp -d)
export XDG_CACHE_HOME=$SCRATCH/cache
go build -o $SCRATCH/alel.before ./cmd/alel
go build -o $SCRATCH/killmatrix.before ./cmd/killmatrix

# Fixed copy of deterministic testdata packages (skip flaky, load, slowbatch, stall, unstable).
cp -r internal/mutate/testdata $SCRATCH/testdata
for d in batch discount label loop readfile sideeffect table; do
  (cd $SCRATCH/testdata/$d &&
    $SCRATCH/alel.before -json -no-cache ./...      > $SCRATCH/before-$d.ndjson &&
    $SCRATCH/alel.before -json -no-cache -all ./... > $SCRATCH/before-$d-all.ndjson)
done

# One pinned corpus repo (docs/corpus.sh).
CLONE_ONLY=1 docs/corpus.sh go-version
CORPUS_CACHE=${CORPUS_CACHE:-$HOME/.cache/alel-corpus}
(cd $CORPUS_CACHE/go-version &&
  $SCRATCH/alel.before -json -no-cache ./...      > $SCRATCH/before-go-version.ndjson &&
  $SCRATCH/alel.before -json -no-cache -all ./... > $SCRATCH/before-go-version-all.ndjson)

# Existing test names (go test -json) and full killmatrix tables on discount.
go test -json ./... | duckdb -c "select distinct Package, Test from read_json_auto('/dev/stdin') where Test is not null order by 1, 2" > $SCRATCH/tests.before
(cd $SCRATCH/testdata/discount && $SCRATCH/killmatrix.before -j 1 -o $SCRATCH/km-before .)
```

After **every** step, verify:

1. `make ci` passes (vet, golangci-lint, `go test ./...`, and `alel -strict -diff $(BASE)`).
2. Build `$SCRATCH/alel.after` and re-run the same `testdata` and `go-version` `-json` commands; compare both directions with DuckDB `EXCEPT ALL` (both queries must return 0 rows):
   ```sql
   select * from read_ndjson('after.ndjson')  except all select * from read_ndjson('before.ndjson');
   select * from read_ndjson('before.ndjson') except all select * from read_ndjson('after.ndjson');
   ```
3. Every test name in `$SCRATCH/tests.before` still exists after the step (possibly under a new package path when moved in Steps 3 and 4).
4. **Steps 1 and 2:** `killmatrix.after -j 1` on `$SCRATCH/testdata/discount` matches `$SCRATCH/km-before` field for field (excluding `build_ms`, `baseline_ms`, `ms`).
5. **Steps 2 and 3 (cache compatibility):** populate a fresh `XDG_CACHE_HOME` with `alel.before` on `$SCRATCH/testdata/discount`, then run `alel.after -v` against that *same* cache directory: `-json` matches and `-v` shows zero builds (proving the cache key did not drift).
6. **Step 4 (CLI surfaces):** compare `alel -explain discount.go:5`, `alel -github`, and `alel -v` on `$SCRATCH/testdata/discount` between `alel.before` and `alel.after` (identical except the final `in X.Xs` line of `-v`).

If a diff is non-empty, run twice before blaming the step (guards against transient timing noise).

## Risks

- **`make mutate` runtime on Step 3.** Without `git mv`, `git diff -U0` treats
  all ~500 moved lines of `runPackage` as brand new and `make mutate` will take
  tens of minutes (ADR-0012 step 2 lesson). Move `mutate.go` to
  `internal/pkgmutate/pkgmutate.go` with `git mv` and write the smaller new
  `internal/mutate/mutate.go`.
- **`judge-guard` on Steps 3 and 4.** `TestWorkflowPathsAreTheMutantDeps`
  (`cmd/bench/workflow_test.go:17`) requires adding each new dependency of
  `cmd/alel` to `.github/workflows/bench.yml`. Because `.github/` is in `judge`
  (`cmd/bench/guard.go:30`), `bench` and `judge-guard` fail on those two PRs
  and require human merge once `make ci` is green. Steps 1 and 2 do not hit
  this.
- **Cache key drift.** `pkgmutate` must emit the exact `cacheSettings()` string
  `mutate.go:208` emits today (`%v:%v:%v:%v:%v:%d:%g:%d:%v`). Step 3's cross-build
  cache test verifies this directly.
- **`Target.Reached` nil vs empty map in Step 1.** `Reached == nil` means "no
  function filter (run every test, e.g. package-var mutant or `Select=false`)",
  whereas `Reached == map[string]bool{}` means "function reached by zero tests
  (skip every test)". `pkgmutate` must initialize every function ID `0..n-1` to
  a non-nil map (or a shared empty map) so uncovered functions never fall into
  the `nil` branch.
- **Temp dir lifetime in standalone `pkgmutate.Run`.** When `opts.Work == ""`,
  the schema binary must stay on disk until `Pending.Settle` runs if any
  `kill.Outcome` is unsettled, then be removed on `Settle` (and removed right
  away in `Run` when already settled or on error).
- **Contract tests and invariants.** `TestStoredMatrices` (`invariants_test.go`)
  stays in `internal/mutate`; the three metric contract tests move from
  `cmd/alel/contract_test.go` into `internal/alel/contract_test.go` without
  weakening any assertion.
- **Pre-existing inbox bugs.** `docs/backlog/inbox/cached-verdict-test-id-shifts.md`
  and `docs/backlog/inbox/original-times-out-in-recheck.md` are real bugs, not
  refactor scope. Leave their behavior untouched here and fix them in separate
  PRs afterward.

## What we would not change

- **`internal/killmatrix`.** Pure data, already clean, and part of `judge`
  (`cmd/bench/guard.go:23`). Touching it brings judge-guard churn for zero
  gain.
- **`internal/arid`, `internal/unused`, `internal/mutant`, `internal/schemata`,
  `internal/overlay`, `internal/schemabuild`, `internal/verdictcache`,
  `internal/baseline`.** Each already does one job cleanly at one level of
  abstraction.
- **Splitting `internal/kill` into plain vs fail-fast packages.** Both paths
  share `Confirm`, `Outcome`, `Budget`, and `limit`; splitting would duplicate
  them or add a thin wrapper with no independent caller.
- **`cmd/alel/apply.go`, `cmd/alel/report.go` (rendering), and `changed()`
  (`cmd/alel/main.go`).** `-apply` is an interactive git working-tree command
  that already stops cleanly at `internal/mutant`. Report/JSON/GitHub/explain
  formatting is UI presentation (kept separate from core packages). Keeping
  `git` calls in `cmd/alel` keeps `internal/alel` usable on plain directories
  and in-memory diffs with no `git` dependency.
- **`cmd/faults/infect.go`.** Small research helper; porting its manual overlay
  and reach scanner to `overlay`/`schemabuild` is unrelated cleanup.
- **Package renames.** Deferred by design until the package graph settles
  (ADR-0012 step 11).

## Implementer's notes

Checked against `origin/main` (81a7d8c). The line numbers and the three
findings hold. These points change how the steps are done:

1. **`git mv` alone does not give a rename in Step 3.** The plan writes a new
   `internal/mutate/mutate.go` after `git mv internal/mutate/mutate.go ...`.
   Git finds a rename only when the old path is gone from the diff. With a new
   file at the old path, `git diff -U0 BASE` shows `mutate.go` changed and
   `pkgmutate.go` as all-new lines, so `make mutate` runs on about 500 new
   lines. Fix: name the thin file `internal/mutate/run.go`, and leave no
   `mutate.go`. Step 3 checks `git diff -U0 --stat BASE` shows a rename.
2. **No DuckDB here.** `duckdb` is not installed. `-json` rows carry no timing
   fields, so the proof compares sorted rows: `sort before | diff - <(sort after)`
   is an `EXCEPT ALL` in both directions. Test names come from
   `go test -json | jq`.
3. **Only schema mutants can be unsettled.** `Tests` sets `Unsettled` only when
   the original was run, and that happens only for `mu.Schema`. A mutant built
   on its own (`runMutant`) deletes its binary on return. So `Outcome` keeps the
   `Runner` bound to the schema binary, and an outcome of a standalone build is
   always settled. The schema binary must live until `Settle`: `Work` outlives
   `Run`.
4. **Defaults and the cache key move together.** `useCache` today is
   `CacheDir != "" && FailFast`; in `pkgmutate` it is
   `Cache.Dir != "" && Kill.FailFast`. `cacheSettings()` reads the defaulted
   values (`BaselineRuns=3`, `TimeoutFactor=3`, `TimeoutPad=1s`), so the
   defaults are applied inside `pkgmutate` before the snapshot, once. `alel`
   passing `TimeoutFactor: 3` explicitly gives the same key as the default.
5. **Error path in `mutate.Run`.** Today the rechecks of the other packages
   still run when one package fails, and the result is thrown away. In Step 3,
   `mutate` skips settling when any `pkgmutate.Run` failed. `mutate` passes
   `Work`, so no `Pending` owns a directory then, and nothing leaks.
6. **`Target.Reached` per mutant.** `fn` absent or `< 0` gives `nil`;
   `!Select` gives `nil`; otherwise the set of tops that reached the function,
   a shared empty non-nil map when none did. This is what the tests in Step 1
   pin.
7. **`alel.Explain` takes `file` and `line` already parsed.** `parseExplainTarget`
   and the `-explain wants file:line` messages stay in `cmd/alel` (they name a
   flag). `packageOf` and the missing-file check (`os.Stat`) move to
   `alel.Explain`; the `-explain: ` prefix is added by `cmd/alel`.

agy (the reviewer) agreed with all seven notes. Where a step above says
`internal/mutate/mutate.go` for the thin file, read `internal/mutate/run.go`.

## Names

Following Go's standard library (`go.dev/blog/package-names`), every package under `internal/` takes a short, lowercase, one-word name for what it gives, with related packages grouped in a parent directory (`mutant/`, `schemata/`, `mutate/`):

| Old | New | Gives | Sample call | Why |
| --- | --- | --- | --- | --- |
| `internal/alel` | `internal/alel` | Alel's opinionated run, explain, and pass/fail rule | `alel.Run(ctx, dir, opts, "./...")` | Short, one word, names the product policy; no stutter. |
| `internal/arid` | `internal/mutant/arid` | Source spans no one writes tests for | `arid.Find(fset, file, info)` | Keeps short domain word; grouped under `mutant`, its only importer. |
| `internal/baseline` | `internal/mutate/baseline` | Test stability, median duration, and reach | `baseline.Measure(ctx, run, pkg, top, runs, reach)` | Keeps clear one-word name; grouped under `mutate`, the runner stack. |
| `internal/kill` | `internal/mutate/kill` | Per-mutant test execution, confirmation, and settling | `kill.Runner{...}.Tests(ctx, target)` | Keeps short, clear name (`kill.Policy`, `kill.Runner`); grouped under `mutate`. |
| `internal/killmatrix` | `internal/matrix` | Kill-matrix tables, verdicts, merging, and NDJSON I/O | `matrix.Read(dir)` | Drops two-word `killmatrix` for one-word `matrix` (`matrix.Mutant`, `matrix.Test`, `matrix.Matrix` like `list.List`). |
| `internal/mutant` | `internal/mutant` | Mutant discovery, equivalence/arid tagging, and source edits | `mutant.Find(fset, file, src, info)` | Already short, one word, domain noun (`mutant.Find`, `mutant.Operator`, `mutant.Readable`). |
| `internal/mutate` | `internal/mutate` | Multi-package loading, shared worker gate, settling, and merge | `mutate.Runner{...}.Run(ctx, dir, "./...")` | Already short, one word; parent directory for the runner stack. |
| `internal/nextversion` | `internal/release` | Next semantic release tag from git history (CLI) | `go run ./internal/release` | Replaces two-word `nextversion` with one word matching `.github/workflows/release.yml`. |
| `internal/overlay` | `internal/overlay` | `go build -overlay` replacement files and `overlay.json` | `overlay.Write(work, replace)` | Matches Go's `-overlay` term; stays top-level because both `schemata/build` and `mutate/pipeline` use it. |
| `internal/pkgmutate` | `internal/mutate/pipeline` | Single-package mutation pipeline from loaded package to matrix | `pipeline.Run(ctx, pkg, opts)` | Replaces two-word working name `pkgmutate`; avoids `pkg` local-var clash; grouped under `mutate`. |
| `internal/schemabuild` | `internal/schemata/build` | Schema test binary compilation with compiler-error retry | `build.Schema(ctx, in)` | Replaces two-word `schemabuild`; grouped under `schemata`; renames `Build` to `Schema` to drop `build.Build` stutter. |
| `internal/schemata` | `internal/schemata` | Multi-mutant source embedding, generated runtime, and reach codec | `schemata.Embed(fset, file, src, info, ids)` | Keeps domain word `schemata` (callers use `schema` as a local var); parent of `schemata/build`. |
| `internal/unused` | `internal/mutant/orphan` | Locals and imports left unused when removing an AST node | `orphan.Of(file, info).Orphans(node)` | The owner picked `orphan` over `unused`: it names what the package finds, matches `Uses.Orphans`, and avoids staticcheck's `unused`. |
| `internal/verdictcache` | `internal/mutate/cache` | On-disk per-package verdict persistence and replay planning | `cache.Store{Dir: dir}.Plan(pkg, snap)` | Replaces two-word `verdictcache` with one-word `cache`; no local-var clash; grouped under `mutate`. |
