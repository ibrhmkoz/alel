# ADR-0011: Backlog items run one flow, and M gates mutant changes

- **Status:** Accepted
- **Date:** 2026-12-05
- **Deciders:** Ibrahim Koz

## Context

kovan runs one agent per backlog item, each on its own VM. On
2026-12-05 two items went from pick to merge with no one at the laptop:
Claude wrote the PR, agy reviewed it as a PR comment, and Claude fixed
the real points and merged. The prompts were written by hand each time.
So each run went a bit differently.

We dogfood alel while we build it. Work on an item turns up new
problems: a survivor that is noise, a command that confused the agent.
These can feed the backlog. Unchecked, they grow it with made-up work.

`make ci` checks the lines a PR changes. It does not check that a change
to how mutants are made or run keeps alel as good as before. That is
what M measures (ROADMAP, "The metric"). M comes from `cmd/bench`, which
takes about ten minutes. `make ci` must stay under ten seconds.

## Decision

Each item runs the same steps, from prompts kept in the repo:

1. **Pick.** Any open item. No fixed number at once: each item has its
   own VM, and VMs are cheap.
2. **Do.** An agent writes tests first and opens a PR. `make ci` passes.
3. **Gate.** A PR that touches what makes or runs mutants also runs the
   bench gate (below).
4. **Review.** agy reviews the PR and posts it as a PR comment ending
   in `VERDICT: merge` or `VERDICT: fix first`.
5. **Fix.** The author agent fixes the real points, tests first, and
   answers the rest with a reason. It rebases if needed.
6. **Merge.** When CI and the gate are green.
7. **Retro.** The agent writes what slowed it down, each with evidence:
   a command and its output, a `file:line`, a survivor. Notes go to
   `docs/backlog/inbox/`, not to the backlog.
8. **Triage.** agy and the orchestrator turn each note into an item or
   drop it. A dropped idea goes to ROADMAP's "Measured and dropped", so
   it does not come back.

The bench gate is a CI job of its own, not part of `make ci`. It runs
only when a PR changes what makes or runs mutants: `internal/mutant`,
`pkg/gotest`, `cmd/alel`, or what they import from this repo. It runs
`make bench` on the branch and on its base, in turns, and posts M for
both. The rule is ROADMAP's:

- A change made to be faster or better must raise M beyond the noise.
- Any other change must not lower M beyond the noise.
- A change to operators or filters is also checked on
  `data-faults-heldout/`.

M is the one number for alel. When the last few merged changes to
mutants do not move M, that side has plateaued. The flow then turns to
the CLI's UX.

## Consequences

- Runs go the same way each time. A prompt change is a commit.
- A PR that changes mutants cannot merge with a worse M.
- `make ci` stays fast. The ten minutes are paid only by PRs that touch
  mutants.
- The backlog grows only through triage, with evidence for each item.
- M v2 does not charge for reporting equivalent or arid survivors (item
  11). Until M v3, a change that only adds such reports does not lower M.
- The flow is not specific to alel. Only the backlog folder and the
  gates are. It starts here and moves out with kovan to its own repo,
  as its own command above kovan.

## Alternatives considered

- **M inside `make ci`.** Ten minutes per run breaks the ten-second
  feedback loop.
- **Agents add items straight to the backlog.** The backlog fills with
  work that justifies itself.
- **Separate metrics for speed, noise and UX.** M already joins them in
  one number. More numbers invite trading one off against another.
