---
title: "Reviewable `//alel:ignore` reporting"
status: in-progress
assignee: ignore-reporting
labels: []
---

- **Files:** `cmd/alel/report.go`, `cmd/alel/report_test.go`
- **Problem:** `"this is equivalent"` claims behind `//alel:ignore` are invisible in a run's output, so PR reviewers can't check them. Split from item 7, whose docs part shipped in #15.
- **Goal:** List ignored lines and their reasons under `-v`, or add a summary count (`2 ignored`).
- **Done when:** Report tests cover it; `make ci` passes.
