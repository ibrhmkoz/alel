# A cached verdict's TestID 0 is shifted into an earlier package's test

- **From:** agy review of #60 (ADR-0012 step 1), 2026-12-06.
- **Evidence:** `Matrix.Passed` reads `TestID == 0` as "the one result a cached verdict comes back as". `Runner.Run` merges per-package matrices with `res.TestID += testOffset`. When package 1 ran tests (offset K > 0) and package 2 hit the cache, package 2's `TestID 0` becomes K, the last test of package 1. Then `Passed()` counts one test too many for that survivor, and `PassedBy()` names package 1's test. `checkMatrix` (invariants_test.go) would also see a result whose test is in another package. The old merge loop did the same; #60 moved it to `Matrix.Append` unchanged.
- **Concern:** after a cache hit in a multi-package run, "N tests pass with it" in the report can be one too high. Fix: skip the shift when `TestID == 0`, with a test of two packages, the second cached. Not done in the refactor: each ADR-0012 step keeps behavior.

- **Fixed:** ADR-0016 step 3. A replayed verdict is `Mutant.Verdict`, with no result, so nothing is shifted. `TestACachedPackageAfterOneThatRanKeepsItsPassCounts` in `internal/mutate` fails before and passes after.
