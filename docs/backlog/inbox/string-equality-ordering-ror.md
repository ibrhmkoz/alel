# alel: `==` on a string becomes `<` or `>=`

- **From:** Claude, 2026-12-30, cleaning up survivors in `duckgen`.
- **Evidence:** `-all` on 7 packages, 1588 mutants. 138 of them turn `==` or
  `!=` against a string literal into an ordering: 120 killed, 18 survived.
  Default mode kept 12, all killed. Many of the 18 ask for a value that cannot
  occur:

  ```text
  - return column.Type == "JSON" || column.Type == "VARIANT"
  + return column.Type == "JSON" || column.Type >= "VARIANT"
  ```

  No DuckDB type sorts after VARIANT. To kill it, a test has to invent one.
- **Against it:** some of the 18 did lead to a useful test. `mark != ":one"` to
  `mark < ":one"` showed that only `:many` was tested. A test with `:single`
  killed it.
- **Concern:** names, tags and type names have no order that matters.
  `enum-ordering-ror` asks the same for named integers. Measure both together:
  does `==` to `!=` alone find the same gaps? Not the same as
  `always-constant-ror` in `docs/dropped.md`. That one is about `s < ""`.
