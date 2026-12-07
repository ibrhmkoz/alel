# ADR-0014: Move standalone packages from internal/ to pkg/

- **Status:** Accepted
- **Date:** 2026-12-07
- **Deciders:** Ibrahim Koz

## Context

ADR-0012 put every split-out package under `internal/`, noting that moving one to `pkg/` later is a rename made when it stops knowing alel. ADR-0013 layered the runner stack (`pipeline`, `mutate`, `alel`) and gave each package a short Go-style name.

This repo leans toward `pkg/` over `internal/`: a package that stands on its own should be usable on its own (`pkg/gotest`, `pkg/fingerprint`, `pkg/ndjson`, `pkg/adequacy`, `pkg/unidiff`). Auditing all 14 packages under `internal/` from their code, tests, and importers separates the standalone Go building blocks from alel's engine and product policy.

## Decision

### Rule

A package belongs in `pkg/` when all three hold:

1. **No alel-only concept.** No hard-coded alel names (`alel:ignore`, `ALEL`, `ALEL_REACH`, `<UserCacheDir>/alel`), product defaults, or repo-specific release rules. A `//alel:ignore` comment in a package's own source does not count: this repo runs alel on itself.
2. **Small, stable API.** Clean enough to offer to other Go modules without exposing cross-package wiring seams or wide, still-settling option structs.
3. **No `internal/` dependency.** Every package it imports is in the standard library, an external module, or `pkg/`.

Moved packages keep their names unless leaving a parent directory makes the name wrong.

### Audit of `internal/` packages

| Package | Target | Why |
| --- | --- | --- |
| `internal/overlay` | `pkg/overlay` | Single-function (`Write`) `go build -overlay` helper; stdlib only, no alel concept. |
| `internal/mutant/arid` | `pkg/arid` | Pure Go AST arid-node detector (`Find`, `Spans.Why`); stdlib only, `alel:ignore` already excluded. |
| `internal/mutant/orphan` | `pkg/orphan` | Pure Go AST unused-local/import finder (`Of`, `Uses.Orphans`); stdlib only, no alel concept. |
| `internal/matrix` | `pkg/matrix` | Pure kill-matrix data types and NDJSON I/O (`Read`, `Write`, `Verdicts`, `Append`, `String`); imports only `pkg/ndjson`, no alel concept in code. |
| `internal/mutant` | `internal/mutant` | Hard-codes `"alel:ignore"` in `markArid`, exports 5 `schemata`-only seams (`Change`, `Fit`, `Relational`, `Arithmetic`, `Negate`), and heuristic tags (`Always`, `ErrorPath`, `IgnoreReason`) still evolve. |
| `internal/schemata` | `internal/schemata` | Hard-codes `ALEL` / `ALEL_REACH` in `Runtime`, imports `internal/mutant`, and couples `Embed`'s `ids` slice to `mutant.Find`'s order. |
| `internal/schemata/build` | `internal/schemata/build` | Imports `internal/schemata` and mirrors `Embed`'s `mutant.Find` index map (`File.Find`). |
| `internal/mutate/cache` | `internal/mutate/cache` | No alel concept or `internal/` deps, but its `Replay`/`Reuse` API is tied to `pipeline`'s `TestID: 0` synthetic-result protocol (open shift bug) and `Pick` subsetting, and `pkg/cache` is too generic alone. |
| `internal/mutate/baseline` | `internal/mutate/baseline` | No alel concept, but imports `internal/schemata` (`Reach`, `ParseReach`). |
| `internal/mutate/kill` | `internal/mutate/kill` | No alel concept, but imports `internal/schemata` (`Reach`). |
| `internal/mutate/pipeline` | `internal/mutate/pipeline` | Imports `internal/mutant`, `internal/schemata`, `internal/schemata/build`, and `internal/mutate/*`; wide 13-field `Options` orchestration surface. |
| `internal/mutate` | `internal/mutate` | Imports `internal/mutant` and `internal/mutate/*`; 10-knob multi-package runner. |
| `internal/alel` | `internal/alel` | Alel's own product policy (R2b `pick`, fast-mode defaults, `<UserCacheDir>/alel`, `"alel:ignore"`). |
| `internal/release` | `internal/release` | `package main` script encoding this repo's `"Release:"` commit convention; not an importable library. |

### Naming of moved packages

- `internal/overlay` -> `pkg/overlay` (unchanged).
- `internal/matrix` -> `pkg/matrix` (unchanged; pairs with `pkg/adequacy` and `pkg/ndjson`).
- `internal/mutant/arid` -> `pkg/arid` (drops the `mutant/` parent since `mutant` stays `internal/`; stands on its own).
- `internal/mutant/orphan` -> `pkg/orphan` (drops the `mutant/` parent since `mutant` stays `internal/`; stands on its own).

### What stays `internal/` and what would let it move later

- **`internal/mutant`:** Could move once `"alel:ignore"` is lifted out of `Find` (for example via an optional directive parameter or a separate `MarkIgnored` helper) and its heuristic fields and `schemata` seams settle. We did not parameterize `"alel:ignore"` now: threading an ignore-directive knob through `pipeline.Options`, `mutate.Runner`, and `alel` adds plumbing across four packages right after ADR-0013 trimmed runner knobs, and the `schemata` seam remains.
- **`internal/schemata`:** Could move once `mutant` moves to `pkg/` and `Runtime` either takes the active/reach env-var names as parameters or switches to package-owned names (which would change the runtime contract). Threading two env-var knobs through `schemata/build`, `pipeline`, `mutate`, `alel`, `cmd/faults`, and test fixtures is not a small change.
- **`internal/schemata/build`:** Moves once `schemata` moves to `pkg/`.
- **`internal/mutate/baseline` and `internal/mutate/kill`:** Both already have clean APIs and zero alel names; they move once `schemata` (or its `Reach` type) moves to `pkg/`.
- **`internal/mutate/cache`:** Already has zero alel names and depends only on `pkg/matrix`, `pkg/fingerprint`, and `pkg/gotest`. Could move once the `TestID: 0` cached-result contract is fixed/settled and either `mutate` moves as a group (`pkg/mutate/cache`) or a clear standalone name is chosen (e.g. `pkg/verdictcache`, avoiding `pkg/cache`). Note that `pkg/matrix/cache` is avoided because `cmd/bench/guard.go` matches `"pkg/matrix/"` by prefix as part of the judge.
- **`internal/mutate/pipeline` and `internal/mutate`:** Move once their dependencies move to `pkg/` and their `Options` / `Runner` surfaces stabilize.
- **`internal/alel`:** Stays `internal/` by design; moves to `pkg/` only if alel decides to maintain a public Go library API for its CLI policy.
- **`internal/release`:** Stays `internal/` permanently (`package main` repo helper).

## Consequences

- `pkg/` gains four self-contained packages (`pkg/arid`, `pkg/matrix`, `pkg/orphan`, `pkg/overlay`) with zero `internal/` dependencies.
- `cmd/bench/guard.go` updates `"internal/matrix/"` to `"pkg/matrix/"`, and `.github/workflows/bench.yml` updates the four moved paths. Because both files are part of the judge, `bench` and `judge-guard` fail on this PR and a human (or pre-approved merge) merges it once `ci` is green.
- Pure `git mv` of production files keeps behavior unchanged and keeps `make mutate` fast.
