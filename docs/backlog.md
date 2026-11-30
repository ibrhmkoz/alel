# allele — Dogfooding Backlog

Collected from real-world usage on `go-kit` (`aip193`, `aip193validate`, `protoc-gen-aip193`, `connectretry`) across two full Claude Code sessions (both full transcripts audited). Each item is scoped to be picked up independently (including in parallel agent sessions).

## Already Completed

- **Untracked `.go` files in `-diff` mode** (`cmd/allele/main.go`): `git ls-files -z --others --exclude-standard` included so new files never fail open.
- **Equivalent ROR reductions** (`internal/mutant/mutant.go`): `for i := range` indices and `x & mask >= 0`. (String equality `==`/`!=` → `<`/`<=`/`>`/`>=` removal was measured on `cmd/bench` and **rejected**: dropped `D` on `glob` `0.793 → 0.756` and `semver` `0.941 → 0.900`, dropping `M` `1.3937 → 1.3708`.)
- **Readable `COR` closure diffs** (`internal/mutant/mutant.go`, `cmd/allele/report.go`): print `false`/`true` instead of `func() bool { _ = x; return false }()`.
- **Operator legend & generated-file note in `allele -h`** (`cmd/allele/main.go`).
- **Passing-test count on `survived` reports** (`cmd/allele/report.go`, `internal/killmatrix/cache.go`), persisted across verdict cache hits.
- **`Runner.logf` data race fix** (`internal/killmatrix/killmatrix.go`).
- **Skipped generated files & per-file counts** (#19): `skipped: N generated files` in the summary, `file killed/total` lines with `-v`; under `-diff`, only skipped files the diff touches.
- **Reaching test names on survivors & `-explain file:line`** (#17): up to 3 passing test names per `survived` line, replayed from the verdict cache; `-explain` lists the tests reaching a line and each one's verdict per mutant, leaving the tree alone.
- **`-apply file:line[:n]`** (#18, #21): writes the nth mutant into the tree and prints the undo command; refuses dirty or ignored files without `-force`, and backs up to a unique temp file with it.
- **Timeout presentation** (#16): timeout lines (and `-github` annotations) say `(no test failed in time; -strict passes it)`; `-h` states the limit. The budget flag is item 13.
- **Default vs `-all` scope** (#20): `-h` explains one mutant per line; the summary says `N mutants (of M candidates; use -all for all)`, cache hits included.
- **`//allele:ignore` docs** (#15): syntax and placement in `-h`; `SKILL.md` says to document fast paths, not delete them. Reporting ignored lines is item 14.

---

## Open Work Items

### 4. Named integer enum ordering ROR (`==`/`!=` → `<`/`<=`/`>`/`>=`)
- **Files:** `internal/mutant/mutant.go`, `internal/mutant/ror_test.go`, `ROADMAP.md`
- **Problem:** Named integer enum types (`reflect.Kind`, `token.Token`, `connect.StreamType`, `connect.Code`) rarely have meaningful ordering semantics, and `==`/`!=` → `<`/`<=`/`>`/`>=` repeatedly produced equivalent mutants (e.g., `structType.Kind() != reflect.Struct` → `<`, `n.Tok == token.DEFINE` → `>=`, `spec.StreamType == connect.StreamTypeUnary` → `<=`), even forcing workarounds like empty-case `switch` statements.
- **Goal:** Measure on the 10-repo corpus (`cmd/bench`) and `data-faults-heldout/` whether restricting `==`/`!=` on named integer types (or skipping mutants that cross the min/max constant of an enum) improves `M` without hurting `R_5`. Implement only if measurements support it.
- **Done when:** Corpus measurement recorded in `ROADMAP.md` / `docs/measurements.py`, and rule implemented with tests if `M` improves.

### 8. Flaky kill / survivor confirmation (`-confirm=N`)
- **Files:** `cmd/allele/main.go`, `internal/killmatrix/`, `ROADMAP.md`
- **Problem:** Nondeterministic tests (e.g., Go `select` with two ready channels) can produce lucky kills (`killed 1/3`) or flaky survivors without surfacing the flakiness.
- **Goal:** Evaluate exposing a `-confirm=N` flag (or surfacing `killed 1/N` when confirmation is enabled) to catch nondeterministic kills and flaky survivors.
- **Done when:** Measured/evaluated against `data-verdicts/` and implemented with tests if clean.

### 9. Arid heuristic for blank-line / formatting-only generator calls (`g.P()`)
- **Files:** `internal/mutant/arid.go` (or `internal/mutant/mutant.go`), `ROADMAP.md`
- **Problem:** In `protogen` plugins, deleting empty `g.P()` calls is equivalent because `protogen` runs `gofmt` over output, which normalizes blank lines between declarations.
- **Goal:** Evaluate whether zero-arg formatting calls belong in the arid filter or are too niche (if too niche, document `//allele:ignore` guidance instead of over-fitting).
- **Done when:** Decision documented in `ROADMAP.md` and either implemented or explicitly rejected.

### 10. Regex / string literal blind spot (exploratory)
- **Files:** `internal/mutant/`, `ROADMAP.md`
- **Problem:** Refactoring hand-written string/loop logic (like `snake_case`) into regex literals makes mutants vanish without improving tests because `allele` does not mutate regex literals.
- **Goal:** Explore whether lightweight regex-literal mutations (or reporting literal-only skipped lines) improve real fault detection `R_5` on the corpus without adding excessive noise.
- **Done when:** Evaluated in `ROADMAP.md`.

### 11. M v3 — Two-Layer OEC incorporating equivalent/arid FPR & speed saturation
- **Files:** `cmd/bench/`, `ROADMAP.md`, `docs/measurements.py`, `docs/labels/`
- **Problem:** `M v2 = D · F · ((T0 + 2)/(T + 2))^0.18` has a one-sided blind spot: `D` rewards killing dominators (TPR) with no penalty for reporting equivalent/arid survivors (FPR). Equivalent-pruning wins (like range-index and bitmask `&`) are invisible to `M v2`, and unbounded speed exponents allow trading quality for speed even when already fast.
- **Goal:** Design and calibrate `M v3` using a two-layer architecture so every change is again judged by a single abuse-resistant number:
  - **Inner layer (Skill Score `S`):** Combine `D` (TPR) with `FPR` measured on the adjudicated equivalent/arid label sets (`docs/labels/adjudicated.ndjson`, `arid-adjudicated.ndjson`) via a calibrated exchange rate `λ` and shifted baseline `max(0, 1 - λ)` so naive strategies (report everything / report nothing / random) all lock at `0`.
  - **Outer layer (Product + Desirability):** `M_v3 = max(0, S) · F · d_T(T)` with a speed desirability curve `d_T` (floor veto + saturation ceiling) so speed gains beyond "fast enough" cannot buy quality regressions.
  - **OEC stress tests before adoption:** Verify against all 3 naive strategies, deliberate bad-change inverse check, heldout faults (`data-faults-heldout/`), and rep-to-rep noise resolution.
- **Done when:** `M v3` is calibrated, stress-tested, documented in `ROADMAP.md` + `docs/measurements.py`, and wired into `cmd/bench`.

### 12. Expand adjudicated equivalent/arid label pool for M v3 FPR resolution
- **Files:** `docs/labels/sample.py`, `docs/labels/adjudicated.ndjson`, `docs/labels/adjudicated-holdout.ndjson` (new)
- **Problem:** The current adjudicated pool (`docs/labels/adjudicated.ndjson`) has only 50 mutants (23 equivalent/unproductive, of which R2b picks only 3), giving ~4.3% step resolution — too coarse to detect individual equivalent-pruning wins like `for i := range` or `x & mask`.
- **Goal:**
  - Sample 250–300 survivors across the 10 corpus repositories (stratified across ROR, COR, SDL, AOR, ERR) using `docs/labels/sample.py`.
  - Label with dual independent LLM raters (Claude + Gemini) using `docs/labels/prompt.md`; auto-accept agreements and adjudicate disagreements, targeting 150–200 equivalent/unproductive negatives (~0.5% FPR resolution).
  - Split into `dev` and `holdout` sets so new rules are tuned on `dev` and verified on unseen `holdout`.
- **Done when:** Both `dev` and `holdout` adjudicated NDJSON files are committed and wired into `M v3` evaluation.

### 13. Timeout budget flag
- **Files:** `cmd/allele/main.go`, `internal/killmatrix/`
- **Problem:** Mutants that disable `WithSleep` turn mocked 10s waits into real sleeps, each burning a full timeout. Split from item 5, whose presentation part shipped in #16.
- **Goal:** Evaluate a flag that caps total wall time spent on timeouts.
- **Done when:** Decision recorded in `ROADMAP.md`, and the flag implemented with tests if it is worth it.

### 14. Reviewable `//allele:ignore` reporting
- **Files:** `cmd/allele/report.go`, `cmd/allele/report_test.go`
- **Problem:** `"this is equivalent"` claims behind `//allele:ignore` are invisible in a run's output, so PR reviewers can't check them. Split from item 7, whose docs part shipped in #15.
- **Goal:** List ignored lines and their reasons under `-v`, or add a summary count (`2 ignored`).
- **Done when:** Report tests cover it; `make ci` passes.
