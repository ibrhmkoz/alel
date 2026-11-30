---
name: allele
description: Run Go mutation testing with `allele` and close real test gaps in an iterative loop. Use when strengthening Go tests, auditing a branch or PR for weak assertions (`allele -diff main`), investigating surviving or not-covered mutants, or verifying test quality before merge.
---

# allele — Agentic Mutation Testing Loop for Go

Use `allele` as a deterministic feedback engine to find weak assertions and untested branches in Go packages, then close only real gaps with behavioral tests.

## Prerequisites

Requires Go 1.27+ on the machine (`allele` invokes `go test`). Verify `allele` is installed:

```sh
allele -version
```

If missing: `brew install ibrhmkoz/tap/allele` or `go install github.com/ibrhmkoz/allele/cmd/allele@latest`.

## The Loop

### 1. Make sure tests pass first

```sh
go test ./...
```

Any test that fails or flakes on the unmutated code is silently dropped from the baseline, turning the mutants it covered into fake `survived` / `not covered` reports. Always start from a green suite.

### 2. Run `allele` on the target scope

- For current branch changes (preferred for PRs; use `merge-base` so newer commits on `main` are excluded):
  ```sh
  # Untracked (not ignored) .go files count as changed on every line; no git add needed.
  allele -diff "$(git merge-base main HEAD)" ./...
  ```
- For a specific package:
  ```sh
  allele ./pkg/foo
  ```
- For exhaustive per-line coverage on critical code:
  ```sh
  allele -all ./pkg/foo
  ```
- Use `-json` only when piping to tools (`jq`, DuckDB); note that verdict values include spaces (`"not covered"`, `"build error"`).

### 3. Classify every `survived` and `not covered` mutant before editing

Read the mutated line and its surrounding function. Place each mutant into one of three buckets:

1. **Real test gap** — an input or edge case exists where the mutated code behaves differently, and callers care about that behavior.
   - Examples: missing boundary check (`>` → `>=`), untested error path (`return err` → `return nil`), untested branch (`a && b` → `a || b`), or an unreached function (`not covered`).
   - **Action:** Write a focused behavioral test (or property test) through the package's public API that fails on the mutant and passes on the original.

2. **Equivalent mutant** — no valid input can produce a different observable result.
   - Examples: redundant guard already implied by an earlier check, invariant loop bound, dead fallback.
   - **Action:** Simplify the redundant code if it makes the code clearer. Otherwise add `//allele:ignore <why it is equivalent>`.
   - **Optimization fast paths:** a guard that only skips work and returns the same result the slow path would is equivalent. Keep it and document it; do not delete it to silence the mutant:
     ```go
     if d <= 0 { //allele:ignore fast path: time.NewTimer(0) fires at once, same result
         return nil
     }
     ```

3. **Unproductive / arid** — observable behavior changes, but testing it adds noise rather than safety.
   - `allele` already skips logging, metrics, tracing, and slice/map capacity hints by default. Use `//allele:ignore <reason>` for remaining noise such as CLI flag wiring in `main()`.

### 4. Re-run to verify

```sh
allele -diff "$(git merge-base main HEAD)" -strict ./...
```

Re-runs after adding tests only are fast (`allele` reuses previously killed mutants when production code and their killing test are unchanged). Changing production code re-runs the package.

**Expect new survivors on lines you just fixed:** by default `allele` runs one mutant per line, picked from baseline reach/infection counts. New tests shift those counts, so the next run may pick a different mutant on the same line. This is normal, not a regression. A clean default run can still hide survivors on other mutants of the same line; the summary's `(of N candidates; use -all for all)` shows how many were left out, and `-all` runs them.

Repeat steps 3–4 until `-strict` exits `0`.

## Verdicts & Exit Codes

| Verdict | Action |
|---|---|
| `killed` | None |
| `survived` | Classify and close; `(N tests pass with it)` says how many tests ran the mutated code and missed it (N > 0: their assertions are too weak; 0: the only tests that ran it are flaky) |
| `not covered` | Write a test or justify ignoring |
| `timeout` | Usually an infinite loop; passes `-strict` |
| `build error` | Counted in summary, not listed; no action |

Exit codes: `0` = OK, `1` = `-strict` found `survived` or `not covered` mutants, `2` = tool error (bad git ref, package failed to build, or combining `-json` with `-github`).

## Rules & Gotchas

- **Never rubber-stamp `//allele:ignore`.** Every ignore comment must state a concrete reason (e.g. `//allele:ignore equivalent: n is always >= 0 here`). Never ignore a real gap just to make `-strict` pass.
- **Ignore covers one line only.** Put `//allele:ignore <reason>` on the mutant's line or alone on the line immediately above it. Passing `-arid` re-enables ignored lines.
- **Test behavior, not implementation.** Do not add fragile white-box assertions solely to kill a mutant. Ask: *"What real caller-visible bug would this mutant cause?"* and test that scenario.
- **Bypass cache when external state matters.** The verdict cache tracks Go files, `//go:embed`, `testdata/`, tests, and non-stdlib deps—not env vars, databases, or files outside `testdata/`. Pass `-no-cache` when those affect outcomes.
- **Reports show repaired mutants plainly.** When a change would leave a variable unused, allele compiles `if func() bool { _ = err; return false }() {`, but the report and `-github` show `if false {`. `-json` keeps the compiled text.
- **CI notes:** In GitHub Actions, ensure `fetch-depth: 0` (or fetch `origin/main`) when using `-diff origin/main`, and pass `-github` to emit inline PR warnings alongside the report.
