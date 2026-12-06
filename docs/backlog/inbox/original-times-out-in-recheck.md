# No test has the original time out in a confirm or recheck

- **From:** agy review of #61 (ADR-0012 step 2), 2026-12-06.
- **Evidence:** `internal/mutate/mutate.go` `recheck`, `runTests` and `recordSingle` decide a kill by comparing `statusOf(original, leaf)` with `Survived`. `!= Survived` to `< Survived` survives: no test makes the original run time out there. Before ADR-0012 step 2 these lines were unchanged, so `make mutate` did not look at them. The move made them changed lines, and the lines now carry `alel:ignore` ("not checked before the move either") to pass `-strict`.
- **Concern:** an original that times out should make the kill a flaky one, not a kill. The code does that, but no test says so. Write a test with a binary whose unmutated run stalls, then remove the two ignores.
