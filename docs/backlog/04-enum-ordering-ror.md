---
title: "Named integer enum ordering ROR (`==`/`!=` → `<`/`<=`/`>`/`>=`)"
status: open
labels: []
---

- **Files:** `internal/mutant/mutant.go`, `internal/mutant/ror_test.go`, `ROADMAP.md`
- **Problem:** Named integer enum types (`reflect.Kind`, `token.Token`, `connect.StreamType`, `connect.Code`) rarely have meaningful ordering semantics, and `==`/`!=` → `<`/`<=`/`>`/`>=` repeatedly produced equivalent mutants (e.g., `structType.Kind() != reflect.Struct` → `<`, `n.Tok == token.DEFINE` → `>=`, `spec.StreamType == connect.StreamTypeUnary` → `<=`), even forcing workarounds like empty-case `switch` statements.
- **Goal:** Measure on the 10-repo corpus (`cmd/bench`) and `data-faults-heldout/` whether restricting `==`/`!=` on named integer types (or skipping mutants that cross the min/max constant of an enum) improves `M` without hurting `R_5`. Implement only if measurements support it.
- **Done when:** Corpus measurement recorded in `ROADMAP.md` / `docs/measurements.py`, and rule implemented with tests if `M` improves.
