# allele — Dogfooding Backlog

Collected from real-world usage on `go-kit` (`aip193`, `aip193validate`, `protoc-gen-aip193`, `connectretry`) across two full Claude Code sessions (both full transcripts audited). Each item is scoped to be picked up independently (including in parallel agent sessions).

## Already Completed (in current branch)

- **Untracked `.go` files in `-diff` mode** (`cmd/allele/main.go`): `git ls-files -z --others --exclude-standard` included so new files never fail open.
- **Equivalent ROR reductions** (`internal/mutant/mutant.go`): `for i := range` indices and `x & mask >= 0`. (String equality `==`/`!=` → `<`/`<=`/`>`/`>=` removal was measured on `cmd/bench` and **rejected**: dropped `D` on `glob` `0.793 → 0.756` and `semver` `0.941 → 0.900`, dropping `M` `1.3937 → 1.3708`.)
- **Readable `COR` closure diffs** (`internal/mutant/mutant.go`, `cmd/allele/report.go`): print `false`/`true` instead of `func() bool { _ = x; return false }()`.
- **Operator legend & generated-file note in `allele -h`** (`cmd/allele/main.go`).
- **Passing-test count on `survived` reports** (`cmd/allele/report.go`, `internal/killmatrix/cache.go`), persisted across verdict cache hits.
- **`Runner.logf` data race fix** (`internal/killmatrix/killmatrix.go`).

---

## Open Work Items

### 1. Per-file summary & skipped-files line in human report
- **Files:** `cmd/allele/report.go`, `cmd/allele/report_test.go`, `cmd/allele/main.go`
- **Problem:** Generated files (`// Code generated ... DO NOT EDIT.`) are skipped silently, and the final summary only prints totals. Users had to pipe `-json` into DuckDB to verify which files were mutated and that generated files were skipped.
- **Goal:**
  - Print a concise skipped count when > 0 (e.g., `skipped: 2 generated files`).
  - Add a per-file breakdown when `-v` is passed (e.g., `interceptor.go 32/32`).
- **Done when:** Unit tests in `cmd/allele/report_test.go` verify skipped-file counts and per-file output; `make ci` passes.

### 2. Show reaching test names on survivors + `-explain file:line`
- **Files:** `cmd/allele/report.go`, `cmd/allele/explain.go` (new), `cmd/allele/explain_test.go` (new), `internal/killmatrix/`
- **Problem:** Knowing *how many* tests passed with a survivor helps, but knowing *which* 2–3 tests reached it turns "write a stronger test" into "strengthen `TestStreamLifecycleWithoutClient`". When a survivor is surprising, users had to edit the file by hand to see which tests reached it.
- **Goal:**
  - Show up to 2–3 reaching test names on `survived` lines in the human report (or via `-v`).
  - Add `-explain file:line` to list all tests reaching that line in the baseline and their verdicts against every candidate mutant on that line, without modifying the working tree.
- **Done when:** Covered by tests in `cmd/allele/explain_test.go` and `report_test.go`; `make ci` passes.

### 3. `-apply file:line[:n]` — apply a mutant to the working tree for debugging
- **Files:** `cmd/allele/main.go`, `cmd/allele/apply.go` (new), `cmd/allele/apply_test.go` (new)
- **Problem:** Reproducing a surviving mutant by hand to run `go test -v -run ...` against it requires manual editing and reverting.
- **Goal:** Add `-apply file:line[:n]` to write the chosen mutant into the working tree (refusing if the file has uncommitted changes unless forced, and printing the exact undo command).
- **Done when:** Applies exact byte-range edit, compiles cleanly, and has tests in `cmd/allele/apply_test.go`.

### 4. Named integer enum ordering ROR (`==`/`!=` → `<`/`<=`/`>`/`>=`)
- **Files:** `internal/mutant/mutant.go`, `internal/mutant/ror_test.go`, `ROADMAP.md`
- **Problem:** Named integer enum types (`reflect.Kind`, `token.Token`, `connect.StreamType`, `connect.Code`) rarely have meaningful ordering semantics, and `==`/`!=` → `<`/`<=`/`>`/`>=` repeatedly produced equivalent mutants (e.g., `structType.Kind() != reflect.Struct` → `<`, `n.Tok == token.DEFINE` → `>=`, `spec.StreamType == connect.StreamTypeUnary` → `<=`), even forcing workarounds like empty-case `switch` statements.
- **Goal:** Measure on the 10-repo corpus (`cmd/bench`) and `data-faults-heldout/` whether restricting `==`/`!=` on named integer types (or skipping mutants that cross the min/max constant of an enum) improves `M` without hurting `R_5`. Implement only if measurements support it.
- **Done when:** Corpus measurement recorded in `ROADMAP.md` / `docs/measurements.py`, and rule implemented with tests if `M` improves.

### 5. Timeout report presentation & timeout budget UX
- **Files:** `cmd/allele/report.go`, `cmd/allele/report_test.go`, `cmd/allele/main.go`
- **Problem:** Timeouts currently print in the exact same format as `survived`, so users had to check `make ci`'s exit code to realize timeouts pass `-strict`. Also, mutants that disable `WithSleep` turn mocked 10s waits into real sleeps, each burning a full timeout.
- **Goal:**
  - Visually distinguish timeouts from survivors (e.g. label as `killed (timeout)` or group in a separate section with the timeout duration shown).
  - Evaluate a flag to cap total wall time spent on timeouts (or document timeout behavior clearly in `-h`).
- **Done when:** Report tests updated; `make ci` passes.

### 6. Default vs `-all` visibility & candidate selection documentation
- **Files:** `cmd/allele/main.go`, `cmd/allele/report.go`, `README.md`, `skills/allele/SKILL.md`
- **Problem:** Default mode picks 1 mutant per line (via R2b), so `make ci` can pass while `-all` still finds survivors on the same lines (e.g., ROR `>=` vs COR `true`). Users had to discover this by hand.
- **Goal:**
  - Document in `-h` how default mode selects 1 mutant per line vs `-all`.
  - Consider noting candidate count in the summary (e.g. `46 mutants (of 94 candidates; use -all for all)`) so default vs `-all` scope is transparent.
- **Done when:** `-h` and report summary clearly communicate default vs `-all`; tests updated.

### 7. `//allele:ignore` discoverability & reviewable ignore reporting
- **Files:** `cmd/allele/main.go`, `cmd/allele/report.go`, `skills/allele/SKILL.md`
- **Problem:** `//allele:ignore <reason>` was only mentioned inside `-arid`'s help text, without explaining placement or whether the reason is parsed/shown. Also, pure optimization fast-paths (e.g. `if d <= 0 { return nil }` before `time.NewTimer(d)`) were sometimes deleted instead of documented with `//allele:ignore`.
- **Goal:**
  - Document `//allele:ignore <reason>` syntax and placement directly in `-h`.
  - Optionally list ignored lines and their reasons under `-v` (or summary count: `2 ignored`) so `"this is equivalent"` claims are reviewable in PRs.
  - Add an explicit fast-path optimization example to `skills/allele/SKILL.md`.
- **Done when:** `-h`, report tests, and `SKILL.md` updated.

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
