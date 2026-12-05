---
title: "Group subtests in survivors' reaching-test list"
status: in-progress
assignee: group-subtests
labels: [report]
---

- **Files:** `cmd/alel/report.go`, `cmd/alel/report_test.go`
- **Problem:** A survivor names up to 3 passing tests (#17). With table tests, all 3 slots go to subtests of one table, so the reader learns only that one table reached the line. From #27:
  ```
  survived  cmd/kovan/main.go:126  ROR  (10 tests pass with it: TestCommands/up_feat-a, TestCommands/run_feat-a_claude_fix_item_4, TestCommands/run_feat-a_agy, +7 more)
  ```
  The useful fact was that `TestBadUsageShowsHelp` reached the line too and lacked a case (`up a b`). It was hidden in "+7 more".
- **Goal:** Group by top-level test: `(10 tests pass with it: TestCommands (5 cases), TestBadUsageShowsHelp (5 cases))`. `-explain` keeps listing every subtest.
- **Done when:** Report and `-github` annotation show grouped names, with tests for a mix of plain tests and subtests.
