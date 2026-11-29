---
name: allele
description: Run Go mutation testing with `allele` and close real test gaps in an iterative loop. Use when strengthening Go tests, auditing a branch or PR for weak assertions (`allele -diff main`), investigating surviving or not-covered mutants, or verifying test quality before merge.
---

# allele — Agentic Mutation Testing Loop for Go

Use `allele` as a deterministic feedback engine to find weak assertions and untested branches in Go packages, then close only real gaps with behavioral tests.

## Prerequisites

Verify `allele` is installed:

```sh
allele -version
```

If missing:

```sh
brew install ibrhmkoz/tap/allele
# or
go install github.com/ibrhmkoz/allele/cmd/allele@latest
```

## The Loop

### 1. Run `allele` on the target scope

- For current branch changes (preferred for PRs):
  ```sh
  # Stage intent for any new untracked Go files so git diff sees them:
  git add -N path/to/new_file.go
  allele -diff main ./...
  ```
- For a specific package:
  ```sh
  allele ./pkg/foo
  ```
- For structured output (NDJSON, one JSON object per mutant, all verdicts):
  ```sh
  allele -diff main -json ./pkg/foo
  ```
- For exhaustive per-line coverage on critical code:
  ```sh
  allele -all ./pkg/foo
  ```

### 2. Classify every `survived` and `not covered` mutant before editing

Read the mutated line and its surrounding function. Place each mutant into one of three buckets:

1. **Real test gap** — an input or edge case exists where the mutated code behaves differently, and callers care about that behavior.
   - Examples: missing boundary check (`>` → `>=`), untested error path (`return err` → `return nil`), untested branch (`a && b` → `a || b`), or an unreached function (`not covered`).
   - **Action:** Write a focused behavioral test (or property test) through the package's public API that fails on the mutant and passes on the original.

2. **Equivalent mutant** — no valid input can produce a different observable result.
   - Examples: redundant guard already implied by an earlier check, loop bound that is invariant, dead fallback.
   - **Action:** Simplify the redundant code if it makes the code clearer. Otherwise, add `//allele:ignore <why it is equivalent>` on that line or the line above.

3. **Unproductive / arid** — observable behavior changes, but testing it adds noise rather than safety (e.g., debug formatting, CLI flag wiring, capacity hints).
   - **Action:** Add `//allele:ignore <why it is not worth testing>`.

### 3. Re-run to verify

```sh
allele -diff main -strict ./...
```

`allele` caches verdicts per package and reuses previously killed mutants whenever their killing test is unchanged, so re-runs after adding tests are fast.

Repeat steps 2–3 until `allele -strict` exits `0` (zero `survived` and zero `not covered` mutants).

## Verdicts

| Verdict | Meaning | Action |
|---|---|---|
| `killed` | A test failed (confirmed twice on mutant, passes on original) | None |
| `survived` | Tests reached the function, all passed | Classify and close |
| `not covered` | No test reached the function | Write a test or justify ignoring |
| `timeout` | Test exceeded `3× baseline + 100 ms` | Usually an infinite loop; passes `-strict` |
| `build error` | Mutated code did not compile | Ignored automatically |

## Rules & Anti-Patterns

- **Never rubber-stamp `//allele:ignore`.** Every ignore comment must state a concrete reason (e.g. `//allele:ignore equivalent: n is always >= 0 here`). Never ignore a real gap just to make `-strict` pass.
- **Test behavior, not implementation.** Do not add fragile white-box assertions solely to kill a mutant. Ask: *"What real caller-visible bug would this mutant cause?"* and test that scenario.
- **Mind `git diff` on new files.** `-diff` reads `git diff`, so untracked files are skipped unless marked with `git add -N`.
- **Bypass cache when external state matters.** The verdict cache tracks Go files, `//go:embed`, `testdata/`, tests, and non-stdlib deps—not env vars, databases, or files outside `testdata/`. Pass `-no-cache` when those affect test outcomes.
- **CI annotations:** Use `allele -diff origin/main -strict -github ./...` in GitHub Actions to emit inline PR warnings alongside the standard report.
