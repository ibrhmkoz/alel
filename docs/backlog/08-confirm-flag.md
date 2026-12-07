---
title: "Flaky kill / survivor confirmation (`-confirm=N`)"
status: open
labels: []
---

- **Files:** `cmd/alel/main.go`, `internal/mutate/kill/`, `internal/matrix/`, `ROADMAP.md`
- **Problem:** Nondeterministic tests (e.g., Go `select` with two ready channels) can produce lucky kills (`killed 1/3`) or flaky survivors without surfacing the flakiness.
- **Goal:** Evaluate exposing a `-confirm=N` flag (or surfacing `killed 1/N` when confirmation is enabled) to catch nondeterministic kills and flaky survivors.
- **Done when:** Measured/evaluated against `data-verdicts/` and implemented with tests if clean.
