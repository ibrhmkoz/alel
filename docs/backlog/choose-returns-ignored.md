---
title: "choose returns the ignored lines; no log in options"
status: in-progress
assignee: choose-returns-ignored
labels: [cleanup]
---

- **Files:** `cmd/alel/report.go`, `cmd/alel/main.go`, `internal/killmatrix/killmatrix.go`, their tests
- **Problem:** #33 put `ignored *ignoreLog` in `options`, a config struct copied by value. `choose` runs once per file, from several goroutines, through `Runner.Choose`. As a side effect it writes ignored lines into that shared log, so the log needs a mutex. After `Run`, `main.go` copies `o.ignored.lines()` into `m.Ignored`. That line can't be tested, so it carries an `//alel:ignore`. A reader of `choose(o, path, ms) []int` can't see that it writes anywhere.
- **Goal:** `Runner.Choose` becomes `func(path string, ms []mutant.Mutant) (keep, ignored []int)`. The Runner builds `Matrix.Ignored` from the indices with the file's absolute path, removes repeats by (Path, Line) and sorts them. This was Gemini's refinement of returning `[]killmatrix.Ignored`: indices avoid writing the `-diff`-relative path by mistake. `ignoreLog`, the pointer in `options`, the mutex and the wiring line in `main.go` go away.
- **Checked already (Gemini, 2026-12-05):** Choose runs before the cache lookup, so a cache hit still fills Ignored. Pick sees only what Choose kept, so it never sees ignored mutants. Letting the Runner work out ignored lines from `Mutant.Arid` alone would not do: it does not know `-diff`, so it can't tell "outside the diff" from "ignored".
- **Done when:** Same report output as today (the report tests pass unchanged). There is a Runner test for the dedupe and sort and one for a cache hit. `make ci` passes.
