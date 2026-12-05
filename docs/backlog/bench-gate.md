---
title: Bench gate for PRs that change mutants
status: in-progress
assignee: bench-gate
labels: [ci, metric]
---

- **Files:** `Makefile`, `.github/workflows/bench.yml`, `cmd/bench/`, `docs/adr/0011-backlog-flow.md`, `ROADMAP.md`
- **Problem:** `make ci` checks the lines a PR changes, not that alel stays as good. A change to how mutants are made or run can lower M (ROADMAP, "The metric") and still merge. Today `cmd/bench` runs by hand and has no make target.
- **Goal:** ADR-0011's bench gate.
  - `make bench`: builds the base (`BASE`, default the merge-base with origin/main) and HEAD, clones the corpus if missing (`docs/corpus.sh`, `CORPUS_CACHE`), runs `cmd/bench base=... new=...` in turns, writes the ndjson, and prints M for both, the delta and the noise band.
  - `.github/workflows/bench.yml`: on pull_request, only for paths that make or run mutants (`internal/mutant`, `pkg/gotest`, `cmd/alel` and the repo packages they import; list them with `go list -deps`, do not guess). It runs `make bench`, posts the result as one PR comment (updated, not repeated) and fails by ROADMAP's rule: a lower M beyond the noise fails. Cache the corpus and the Go build cache.
  - Noise: GitHub runners are noisier than a quiet laptop. Measure it with an A/A run (base against base) on the runner and set the band from that, written next to the rule with the numbers.
- **Done when:** `make bench` works on the VM; the workflow ran on this PR (it touches no mutant path, so prove it with a throwaway commit that does, then drop it) and on an A/A run, with both runs linked in the PR; the band and how it was set are in ROADMAP; `make ci` still under ten seconds.
