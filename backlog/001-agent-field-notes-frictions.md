# 001 — Field Notes & Frictions from Real Repo Run (`bake`, 925 mutants)

Collected while running `alel 0.5.106` across `bake/pkg/...` (925 mutants, 15.9s) and closing 206+ surviving/uncovered mutants across `pkg/policy`, `pkg/metric`, `pkg/sev0`, `pkg/calibrate`, and `pkg/collector`.

## What felt great

- **Speed:** 925 mutants across 8 packages in 15.9s, and single-package re-runs in 1–2s. Fast enough to run in an interactive loop without breaking flow.
- **High signal-to-noise on real bugs:** Immediately caught real gaps (`sort.Float64s` deleted on already-sorted fixtures, `VerdictInsufficientData` never tested, `PowerMean(p=-1)` hiding `1/p` vs `1*p`, `WeightedArithmetic` dead/untested).
- **Clean diff format + killing test list:** Showing `(N tests pass with it: ...)` makes diagnosing weak assertions effortless.

---

## Frictions to improve

### 1. Silent baseline test drops hide broken tests (High impact)

When a newly written test failed on unmutated code, `alel` silently excluded it from the baseline and printed a normal summary with false `survived` mutants. There was no visible warning that tests failed.

**Suggestion:**
- Print an explicit warning banner whenever baseline drops failing tests (e.g., `WARNING: 2 baseline tests failed and were excluded: TestX/sub1, TestY`).
- Consider failing fast with exit code 2 by default when baseline has failing tests, with an opt-in `-allow-failing-baseline` flag for corpus/benchmark runs.

### 2. No built-in per-package summary (`-summary`) (High impact)

Running `alel ./pkg/...` on a multi-package repo emitted ~144 KB of individual mutant diffs. Seeing which packages were weakest required piping stdout through a custom script.

**Suggestion:**
- Add a `-summary` flag (or print a compact per-package table at the end whenever >1 package is tested):
  `package | killed | survived | not covered | timeout | kill%` sorted by worst first.
- Huge token/context saver for agents and faster triage for humans.

### 3. Always-false / always-true ROR mutants waste the 1-per-line slot

`alel` already detects and labels `(comparison always false)` / `(comparison always true)` on mutations like:
- `len(e.Guardrails) > 0` → `len(e.Guardrails) < 0`
- `strings.TrimSpace(path) == ""` → `strings.TrimSpace(path) < ""`
- `strings.TrimSpace(token) != ""` → `strings.TrimSpace(token) >= ""`

Because `alel` picks 1 mutant per line by default, emitting an always-false/always-true ROR either produces noise or wastes the line's slot instead of picking a real mutation.

**Suggestion:**
- Filter out statically tautological/contradictory ROR mutations (`len(...) < 0`, `str < ""`, `str >= ""`, `uint < 0`) during candidate generation so the line gets a meaningful candidate instead.

### 4. `iota` enum boundary mutations produce equivalent survivors

For closed package-local `iota` enums (`StateUnconfigured = 0, StateObserved = 1, StateAbsent = 2`):
- `s.State == StateUnconfigured` → `s.State < StateUnconfigured` (always false)
- `s.State == StateAbsent` → `s.State > StateAbsent` (always false)

**Suggestion:**
- When comparing against a package-local `iota` min/max constant, suppress `< MinConst` and `> MaxConst` ROR variants.

### 5. Nonsensical `AOR` on `N * time.<Unit>` durations

Mutating `2 * time.Second` to `2 + time.Second` (`1.000000002s`) or `2 / time.Second` (`0ns`) mixes an untyped integer (`2ns`) with `time.Second`, which rarely mirrors a real bug. Also, mutating default `http.Client{Timeout: 5 * time.Second}` forces either a slow >5s unit test or `//alel:ignore`.

**Suggestion:**
- On `N * time.<Unit>` expressions, avoid unit-mixing `+`, `-`, `/` AOR mutations (or treat `http.Client{Timeout: ...}` defaults as arid like capacity hints).
