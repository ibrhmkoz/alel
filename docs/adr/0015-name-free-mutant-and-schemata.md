# ADR-0015: Free `mutant` and `schemata` of alel's name

- **Status:** Accepted
- **Date:** 2026-12-07
- **Deciders:** Ibrahim Koz

## Context

ADR-0014 left `internal/mutant` and `internal/schemata` in `internal/`
because each hard-codes an alel name:

- `mutant` tags mutants on lines marked `alel:ignore` (`Mutant.Arid` is that
  string), so the runner can skip them.
- `schemata.Runtime` writes `ALEL` and `ALEL_REACH` into the mutated binary.
  Callers set the same names through `schemata.EnvVar` and `ReachEnvVar`.

Another tool that used these packages would make its users write
`//alel:ignore`, and its runner would set `ALEL=`. Three more packages wait behind them:
`schemata/build`, `mutate/baseline`, `mutate/kill`.

alel's own contract stays: the `//alel:ignore` comment and the `ALEL` and
`ALEL_REACH` variables do not change.

## Decision

Both names become inputs. alel (`internal/alel`) owns the values.

### `mutant`

`Find` keeps its signature. It no longer knows any comment directive. A new
function tags the lines a directive marks:

```go
func MarkIgnored(fset *token.FileSet, file *ast.File, src []byte, mutants []Mutant, directive string)
```

- It tags in place and returns nothing, like `slices.Sort`. `Find` returns
  a fresh slice that the caller owns.
- A mutant on a marked line gets `Arid = directive` and `IgnoreReason` = the
  text after the directive. It replaces the tag `Find` gave. This is the
  order today.
- Empty `directive`: nothing is marked. Calling it twice changes nothing.
- Only `pipeline` and `cmd/alel` (`-apply`) call it. Other `Find` callers
  (`schemata`, `cmd/faults`) do not care about ignore comments.

### `schemata`

```go
type Env struct{ Active, Reach string }

func (e Env) Vars(id int, reach string) []string
func (e Env) String() string // the resolved names, for tests and logs
func Runtime(pkg string, env Env) []byte
```

- `Active` names the variable that picks the mutant. `Reach` names the one
  that holds the reach file. An empty field means `SCHEMATA_ACTIVE` or
  `SCHEMATA_REACH`. The zero `Env` works.
- `Vars` returns the `NAME=value` entries for a test run: the id, plus the
  reach file when `reach != ""`. Build and run get names from one value, so
  they cannot disagree.
- `Runtime` quotes the names with `strconv.Quote`.
- `EnvVar` and `ReachEnvVar` go away.

### Threading

`build.Input`, `pipeline.Options` and `mutate.Runner` gain `Env
schemata.Env`. `pipeline.Options` and `mutate.Runner` also gain `Ignore
string`. `alel` sets `Ignore: "alel:ignore"` and `Env{Active: "ALEL",
Reach: "ALEL_REACH"}`. `cmd/alel` `-apply` reads the ignore constant that `alel` exports.
`cmd/faults` and `cmd/killmatrix` leave both empty.

## Settled points

- **Fixed names in `schemata` (`SCHEMATA_ACTIVE`).** This is one tiny PR
  and no threading. Rejected: the owner said `ALEL` and `ALEL_REACH` stay.
- **A fifth `Find` parameter.** Rejected: most `Find` callers (a dozen,
  mostly tests) have no use for it. The ignore scan reads no `finder` state,
  so it can sit beside `Find`.
- **Trim and collision rules in `Env`.** Rejected: a caller who names both
  variables the same gets what they asked for. Only empty means default.
- **`Vars` clears an inherited reach variable.** Rejected here. Under
  self-mutation an inner run can inherit the outer `ALEL_REACH`. That bug
  exists today. A separate change should fix it. This ADR keeps behavior.
- **Fixtures.** Test fixtures that read `ALEL` stay. Tests that need them
  pass `Env{Active: "ALEL"}`. The tests of the zero `Runner` and `Options`
  use fixtures that read `SCHEMATA_ACTIVE`, to prove the default.

## Plan

1. `mutant.MarkIgnored`, with `markArid` calling it for now.
2. Thread `Ignore`. `Find` stops scanning for the directive.
3. `schemata.Env`, `Runtime(pkg, env)`, `build.Input.Env`. `pipeline` passes
   alel's names for now.
4. Thread `Env` from `alel` down.
5. Move to `pkg/` what now qualifies (ADR-0014's rule) and update ADR-0014's
   tables. Moves are pure renames, to keep `make mutate` fast.

## Consequences

- `mutant` and `schemata` can move to `pkg/` if their remaining seams
  (ADR-0014) are accepted as API.
- The `Env` and `Ignore` knobs add fields to three structs. Zero values
  keep working.
- `internal/mutate` and `internal/alel` import `schemata` again for the
  `Env` type. ADR-0013 had dropped that import.
- Step 5 renames `internal/mutant`, which `cmd/bench/workflow_test.go` and
  `.github/workflows/bench.yml` name. Both are part of the judge, so
  `bench` and `judge-guard` fail on that PR and the owner merges it.
