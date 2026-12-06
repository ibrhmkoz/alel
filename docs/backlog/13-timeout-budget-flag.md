---
title: "Timeout budget flag"
status: in-progress
assignee: timeout-budget-flag
labels: []
---

- **Files:** `cmd/alel/main.go`, `internal/killmatrix/`
- **Problem:** Mutants that disable `WithSleep` turn mocked 10s waits into real sleeps, each burning a full timeout. Split from item 5, whose presentation part shipped in #16.
- **Goal:** Evaluate a flag that caps total wall time spent on timeouts.
- **Done when:** Decision recorded in `ROADMAP.md`, and the flag implemented with tests if it is worth it.
