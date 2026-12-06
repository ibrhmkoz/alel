---
title: "Report says \"1 mutants\""
status: open
labels: [cli]
---

- **Files:** `cmd/alel/report.go:164`, `cmd/alel/report_test.go`
- **Problem:** the summary line prints `%d mutants` for every count. With one mutant it reads `1 mutants: 1 killed, ...`. Tests from #56 (`TestReportTimeoutBudgetPlural`, `TestReportNoTimeoutBudgetLine`) expect that text.
- **Goal:** `1 mutant: ...`, `0 mutants: ...`, `2 mutants: ...`.
- **Done when:** a report test with one mutant expects `1 mutant:`; the tests that expected `1 mutants` are updated.
