---
title: "Regex / string literal blind spot (exploratory)"
status: open
labels: []
---

- **Files:** `internal/mutant/`, `ROADMAP.md`
- **Problem:** Refactoring hand-written string/loop logic (like `snake_case`) into regex literals makes mutants vanish without improving tests because `allele` does not mutate regex literals.
- **Goal:** Explore whether lightweight regex-literal mutations (or reporting literal-only skipped lines) improve real fault detection `R_5` on the corpus without adding excessive noise.
- **Done when:** Evaluated in `ROADMAP.md`.
