# alel: a kill that was not confirmed reads as a plain survivor

- **From:** Claude, 2026-12-30, cleaning up survivors in `duckgen`.
- **Evidence:** `alel -all -no-cache ./rows` alone, three times: 216 killed,
  8 survived each time. Five copies at once: two of the five said 215 killed,
  9 survived. The extra survivor differed (`rows/rows.go:28 ERR`,
  `rows/rows.go:98 SDL`). Its tests kill it every time in a quiet run.
  A real case looked the same: a test that cancels a context killed its mutant
  in 16 of 20 runs. The report said `survived` with `8 tests pass with it`.
  Only the count was one lower than the number of tests.
- **Concern:** alel already knows the difference (`matrix.FlakyKill`), but the
  report and `-json` say only `survived`. The two need different work. A missing
  assertion needs a test. An unstable test needs a repair, and a busy machine
  needs a second run. A note would do, for example
  `(1 test failed once and then passed: TestLoopThatIsCancelled)`.
  Related: `confirm-flag`. That one is about running more often. This one is
  about printing what alel saw.
