# ADR-0010: Send never waits, Wait reads the last send from the VM

- **Status:** Accepted
- **Date:** 2026-12-05
- **Deciders:** Ibrahim Koz

## Context

ADR-0005 says `Send` never waits, so the caller can interrupt, queue or
ask. `petek.Tab.Send` broke that. It waited for the agent's turn to end
before it pasted. Then it waited for the next report. `kovan send` to a
busy agent blocked for the whole turn. The orchestrator could not
interrupt or queue.

Why `Send` waited: each `kovan send` and `kovan wait` is a new process.
A `wait` right after a `send` could read the old turn's `done` before
the agent reported `working`. It would return at once, with a stale
answer.

`Tab.Wait` had a second problem. It failed on the first error. After
hours of waiting, one ssh drop (the laptop sleeps, wifi blips) killed
`kovan wait` with "host petek.kovan could not be reached".

## Decision

`Tab.Send` pastes and presses Enter, and returns at once. It prints
nothing. Before it pastes, it reads the tab's status. It keeps that
status's `UpdatedAt` on the VM, in `~/.petek/sent/LABEL`. It writes
through the VM, as `VM.Write` does. Rex stamps `UpdatedAt` on the VM. So
only the VM's clock is involved, and the laptop's skew does not matter.

`Tab.Wait` reads that time. It waits for a report that is not `working`
and is newer than it. With nothing sent, the time is zero. This is
ADR-0005's `Wait(ctx, after)`, carried across processes.

`Tab.Wait` rides out network drops. A failed poll ends the wait only if
the tab or its VM is really gone: the tab closed, or the VM removed or
stopped. Any other failure is taken as "can't reach the VM now", and
Wait polls again after two seconds, until ctx ends. petek does this, not
rex. rex stays a thin reader. Only petek knows which VM and tab to
check. It checks them with `boxd list` and the tab's block id, not by
reading the error text. A tab closed and made again with the same label
is another block, so the old one is gone. The same check puts back the
Rex host if someone deleted it, as `FindTab` does.

`FindTab` and `FindTabFunc` use the same rule. boxd lists a VM before
its DNS is up, and ssh fails with "could not resolve hostname". The
lookup takes that as "can't reach the VM now" and retries until ctx
ends. It returns `ErrNoTab` at once if boxd says the VM is gone or
stopped. It also does when it reaches the VM and the tab is not there.
So a `wait` or `send` on a booting VM waits for it, then finds the tab
or says "no tab".

`rex.Block.Next` had one user, `Send`. It is gone.

## Consequences

- `kovan send` returns at once. The caller can send to a busy agent,
  and the agent queues the message.
- The caller gets the answer with `kovan wait` after `kovan send`, from
  any process.
- Known limit: Rex's status has no turn id (ADR-0005). A message queued
  while the agent works can make `Wait` end at the end of the current
  turn. The caller waits again if the answer is not to its message.
  ADR-0018 lifts this for Claude in kovan.
- Two sends to one tab keep only the last send's time. A wait after both
  may end at the answer to either.
- Send writes the time to a temp file and moves it into place. A Wait
  never reads an empty file.
- A wait of a tab with a permanent error that no check can tell from a
  drop, such as `rex` missing from PATH, polls until ctx ends.
- A tab with a label that is re-used by a new program keeps the old
  time. Then a wait returns the new program's first report. That is a
  fresh start, and the report is newer.

## Alternatives considered

- **Keep waiting inside `Send`.** It rules out interrupt and queue.
- **Keep the time in the `kovan` process or on the laptop.** Each call is
  a new process. A laptop clock may differ from the VM's.
- **Fix it in rex.** rex would need to know about VMs and boxd to tell a
  drop from a gone tab.
- **Read the error text to find a drop.** Wording changes with ssh, rex
  and boxd versions.
