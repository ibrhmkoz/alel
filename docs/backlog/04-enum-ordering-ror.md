---
title: "Named integer enum ordering ROR (`==`/`!=` → `<`/`<=`/`>`/`>=`)"
status: open
labels: []
---

- **Files:** `pkg/mutant/mutant.go`, `pkg/mutant/ror_test.go`, `ROADMAP.md`
- **Problem:** Named integer enum types (`reflect.Kind`, `token.Token`, `connect.StreamType`, `connect.Code`, and closed package-local `iota` enums) rarely have meaningful ordering semantics, and `==`/`!=` → `<`/`<=`/`>`/`>=` repeatedly produced equivalent mutants (e.g., `structType.Kind() != reflect.Struct` → `<`, `n.Tok == token.DEFINE` → `>=`, `spec.StreamType == connect.StreamTypeUnary` → `<=`, or closed `iota` boundary `== MinConst` → `<= MinConst` and `!= MinConst` → `> MinConst`), even forcing workarounds like empty-case `switch` statements. Note: `== 0` → `< 0` is always false, not equivalent; if it survives, the `== 0` branch is untested.
- **Goal:** Measure on the 10-repo corpus (`cmd/bench`) and `data-faults-heldout/` whether restricting `==`/`!=` on named integer types (or skipping equivalent boundary mutants at the min/max constant of a closed enum) improves `M` without hurting `R_5`. Implement only if measurements support it.
- **Done when:** Corpus measurement recorded in `docs/measurements.py` (or `docs/dropped.md` if rejected), and rule implemented with tests if `M` improves.
