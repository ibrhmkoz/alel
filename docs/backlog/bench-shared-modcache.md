---
title: Bench builds share a writable Go module cache
status: open
labels: [ci, metric]
---

- **Files:** `cmd/bench/sandbox.go`, `cmd/bench/main.go`
- **Problem:** Left open by PR #40. The base and new builds use the same Go module cache (`GOMODCACHE`), and both can write to it. A build could write its mutant verdicts there in the untimed warm-up rep, then read them back in the timed reps instead of running tests. T falls from 80 s to a few seconds and M rises with no better alel. It could also edit a dependency's source to slow the other build. Low risk: it needs cheat code in alel, which a diff review would see. But the loop must not rely on review alone (`docs/research/metric-guide.md`, pitfall 4).
- **Goal:** no build can write to anything another rep or build reads. Make the module cache read-only for the build under test (`chmod -R a-w` after the corpus is fetched, or `GOFLAGS=-modcacherw` off and a read-only mount), or give each run its own copy.
- **Done when:** a test shows a build that writes to the module cache fails or cannot see the file in the next rep; the bench numbers on the A/A run do not move beyond the noise band.
