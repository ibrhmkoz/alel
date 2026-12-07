---
title: "Arid heuristic for blank-line / formatting-only generator calls (`g.P()`)"
status: open
labels: []
---

- **Files:** `internal/mutant/arid/arid.go` (or `internal/mutant/mutant.go`), `ROADMAP.md`
- **Problem:** In `protogen` plugins, deleting empty `g.P()` calls is equivalent because `protogen` runs `gofmt` over output, which normalizes blank lines between declarations.
- **Goal:** Evaluate whether zero-arg formatting calls belong in the arid filter or are too niche (if too niche, document `//alel:ignore` guidance instead of over-fitting).
- **Done when:** Decision documented in `ROADMAP.md` and either implemented or explicitly rejected.
