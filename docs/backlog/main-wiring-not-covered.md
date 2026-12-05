---
title: "Don't report main's process wiring as not covered"
status: in-progress
assignee: main-wiring
labels: [noise]
---

- **Files:** `internal/mutant/arid.go`, `cmd/alel/main.go`
- **Problem:** Every new command's `func main` comes up `not covered`, and `-strict` fails on it. `main` only wires the process (`os.Exit(run(ctx, os.Args[1:], ...))`), and the tested logic sits in `run`. A test can't call `main` without exiting, so each command needs an `//alel:ignore`: `cmd/alel/main.go` has 4, and `cmd/kovan` (#27) needed one on its first `make ci`.
- **Goal:** Treat statements in `func main` of package `main` as arid: skipped by default, run with `-arid`, like logging. Check on the corpus (`cmd/bench`) and `data-faults-heldout/` that no real fault sits in a `main` body there. Risk: a command that keeps its logic in `main` (no `run`) would lose all its mutants; compare a narrower rule (only a `main` that hands off to one call, or a short `main`) against the blanket one.
- **Done when:** Rule implemented with tests (an unreached `main` is skipped, other functions in package main are not), the `//alel:ignore` lines it makes redundant removed, and `R_5` unchanged.
