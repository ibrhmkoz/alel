# ADR-0007: Load kovan and check the history

- **Status:** Accepted
- **Date:** 2026-12-04
- **Deciders:** Ibrahim Koz

## Context

kovan's API is small: `up`, `run`, `ls`, `rm`. But much runs under it:
boxd, Rex hosts, sessions and tabs, ssh. Two kovans may run at once.
Faults happen: a VM stops, a host is deleted, a session dies.

The e2e test runs one story, one step at a time. It can't find races.
We found two by reading code: two runs got the same label, and two
runs made two sessions.

## Decision

`make load` runs kovan's commands from 3 workers at once, on 2 real VMs.
A 4th worker injects faults: stop the VM, delete its Rex host, kill its
sessions, pause or hibernate it. Some `up` and `run` calls are cut short
after 1 to 20 seconds, as when the user presses Ctrl-C. The agent is a
fake that reports like Claude Code. So a run costs no model tokens.

Checks see kovan only through `ls`, as the user does. If `ls` shows a
VM running with its tabs, the user can reach the agents. That is the
promise.

Each call goes to an NDJSON history: command, args, start, end, output,
error. Checks read only the history:

| Check | Kind |
| --- | --- |
| A VM's tabs have distinct labels | property |
| After `rm` returns, `ls` doesn't list the VM | property |
| After `run` returns label L, `ls` shows L | property |
| Tabs only grow, unless a fault or `rm` ran | property |
| A quiet stretch follows from its first `ls` | metamorphic |
| A call fails only beside a fault or `rm` | property |
| At rest: hosts match VMs, one session per VM | property |
| Each VM's history fits a model of kovan | linearizability |

Linearizability uses porcupine. A command is split into its steps:
`run` is create, session, start. All share the command's time. So `ls`
may see a VM halfway through `up`. A failed step may or may not have
happened.

After each round, a quiet phase runs calls one at a time, with `ls`
between. So the history has quiet stretches: `ls`, some calls, `ls`,
with nothing beside them. The second `ls` must be the first with each
call's effect applied: `up` keeps the tabs, `run` adds the next free
label, `drop-host` changes nothing seen, `kill-session` leaves no tabs,
`stop` stops, `rm` removes. `pause` and `hibernate` put a running VM on
standby: `ls` shows no tabs, and the next `up` or `run` wakes it with
its tabs. Other VMs stay as they were. With no call
between, the two `ls` agree. A stretch like `drop-host`, `up` checks
that `up` heals the host on its own, with no `ls` to do it.

Workers run closed loop: a worker waits for its call, then makes the
next. Making a VM takes a minute. Calls sent at a fixed rate would pile
up.

The checks live in `pkg/kovan/history`, so `make ci` mutation-tests
them. Their tests are small hand-written histories. A saved history can
be checked again with `KOVAN_HISTORY=path`.

A load can pass every check and still test nothing. The VM lock makes
calls take turns, or faults land when nothing runs. "Load Fiction"
(Das et al., SoCC '26) shows the same for load generators: totals look
right while the load that arrived was not the one planned. So the test
also counts what the history tested: calls on one VM that overlapped,
faults beside a call, calls in quiet stretches, and calls cut short.
If any count is zero, the test fails.

The latencies it prints come from a closed loop. They hide waits under
load, so they are not a measure of how slow kovan gets.

## Consequences

- Races show up as a failed check, with the calls that caused it.
- A VM that is not linearizable is drawn as HTML next to the history.
- A run takes about ten minutes and both machine slots. It can't run
  beside `make e2e`.
- A seed draws the same calls again. It can't replay ssh and boxd
  timing.

## What it found

- Two runs at once on one VM both took label `claude`. Fixed by a lock
  on the VM (ADR-0008).
- Right after a stopped VM starts, ssh answers before Rex does. `run`
  failed then. `Up` now tries the session for a minute.

## Alternatives considered

- **Open loop, as in docvault's load.** Good for latency under a rate.
  Here it piles up slow calls and floods ssh.
- **Fakes of boxd and Rex.** Fast, but they test the fakes. The races
  live in the real tools.
