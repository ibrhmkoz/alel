# alel: a survivor that is equivalent because the slice is sorted

- **From:** orchestrator, 2026-12-06, merging #56.
- **Evidence:** `internal/killmatrix/killmatrix.go` `dedupeIgnored` sorts by path, then calls `slices.CompactFunc` with `a.Path == b.Path`. ROR `==` → `>=` survived with 36 tests passing. After the sort, neighbors have `a.Path <= b.Path`. So `>=` is the same as `==` there: the mutant is equivalent. The "comparison always true/false" note does not fire: the comparison is constant only given the sort.
- **Tracked in:** backlog `likely-equivalent-hints`.
- **Concern:** the report reads like a missing test. The reader may write a test that cannot kill it. A hint (or a skip) for ROR on neighbors of a sorted slice (`CompactFunc`, a loop over `s[i]`, `s[i+1]` after `sort`/`slices.Sort*`) could save that time. Needs a measure on the corpus first: how often it fires, and how often it is wrong.
