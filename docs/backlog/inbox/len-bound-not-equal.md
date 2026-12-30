# alel: `i < len(x)` to `i != len(x)` in a loop

- **From:** Claude, 2026-12-30, cleaning up survivors in `duckgen`.
- **Evidence:** `-all` made 5 such mutants, and all 5 survived. Default mode
  picked none. Example, `queryfile/queryfile.go`:

  ```text
  - for i := 0; i < len(lines); {
  + for i := 0; i != len(lines); {
  ```

  `i` starts at 0 and never passes the length, or `lines[i]` would panic. So
  both conditions are the same. The fifth is not a loop header. It is
  `i+1 < len(letters)` inside a loop over `letters`.
- **Concern:** no test can kill these. A loop that starts at 0 and only does
  `i++` can be proved without data flow. The others need more. Measure on the
  corpus first: how often it fires, and whether any survivor of this shape was
  a real gap.
