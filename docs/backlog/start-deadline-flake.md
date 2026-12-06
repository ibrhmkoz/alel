---
title: "petek e2e: Start of a silent program flakes on a slow ssh"
status: in-progress
assignee: start-deadline-flake
labels: [petek, e2e]
---

- **Files:** `pkg/rex/rex.go` (`Session.Start`), `pkg/petek/e2e_test.go`
- **Problem:** The e2e test starts `sleep 600` with a 15s deadline. It wants the deadline error and a tab. On 2026-12-05 `rex run` itself took over 15s over ssh. The deadline killed rex before the tab existed. So Start returned `signal: killed` and no tab. The same test passed 20 minutes earlier. Also, `Start` reports a deadline that ends inside the `rex run` call as `signal: killed`, not as the deadline. `Block.poll` already wraps that case.
- **Goal:** Start wraps `ctx.Err()` when the deadline ends inside `rex run`, as `poll` does. The test leaves room for a slow ssh, or checks the deadline error without needing the tab when `rex run` itself was cut.
- **Done when:** A test covers the wrapped error. `make e2e` passes a few times in a row.
