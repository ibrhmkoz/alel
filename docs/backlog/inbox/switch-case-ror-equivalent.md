# alel: ROR on a switch tag that a case already narrowed

- **From:** orchestrator, 2026-12-08, PR #113.
- **Evidence:** `pkg/claude/claude.go` (was `pkg/claudehook/claudehook.go`), inside
  `case "Stop", "StopFailure":`, sets `Failed: e.Name == "StopFailure"`.
  The ROR mutant `e.Name >= "StopFailure"` gives the same result for both
  case values. No test can kill it. It needed an `//alel:ignore`.
- **Concern:** this one can be proved without data flow. Inside a case
  arm, the switch tag is one of the arm's constants, as long as the arm
  does not assign to it. A mutant that agrees with the original on every
  one of them is equivalent. alel could skip it, or print a hint. The
  "invariant bound" shape in ROADMAP needs data flow (`pkg/kill/kill.go`
  "timeout sorts last", `pkg/matrix/matrix.go`). This one does not.
  Measure on the corpus first: how often it fires.
