# ADR-0003: kovan is a reconciler and fixes its own state

- **Status:** Accepted
- **Date:** 2026-12-03
- **Deciders:** Ibrahim Koz

## Context

kovan sits above boxd and Rex. The user thinks in VMs and agents. They
should not have to fix Rex hosts or sessions.

But `kovan ls` asked them to:

```
feat-b  running
  not ready; kovan up feat-b
feat-d  gone; kovan rm feat-d
```

- `not ready`: the VM has no Rex host or no session. Maybe `Up` was cut
  short. Maybe the host was deleted by hand.
- `gone`: boxd deleted the VM after its TTL. Its Rex host stayed on the
  laptop. No command can use it. Deleting it loses nothing.

Good tools clean up after themselves. `git` runs `git gc --auto` after
commands like `commit`. Homebrew runs `brew cleanup` every 30 days.

## Decision

kovan is a reconciler. Each command compares what should be with what
is, and fixes the gap. The user never repairs anything.

What should be:

- Every kovan VM has a Rex host. Every kovan Rex host has a VM.
- A VM that `run` uses is running and has a session.

Who fixes what:

| Gap | Fixed by |
| --- | --- |
| VM has no Rex host | `ls` and `Up` add it |
| Rex host has no VM | `ls` deletes it |
| VM is stopped | `Up` starts it. ssh alone wakes only standby and hibernation |
| VM has no session | `Up` makes one. `ls` shows the VM with no tabs |

The user sees only what kovan can't fix: `unreachable`, and errors from
boxd or Rex themselves, such as no network.

Two kovans may run at once. To delete safely, `List` reads Rex hosts
first, then boxd machines. `Up` adds a host only after its machine
exists. So a new VM never looks deleted. Adding a host twice is fine.

## Consequences

- Fewer commands to learn. The user never needs `kovan up`.
- `not ready` is gone from `ls`.
- `kovan ls` now deletes things. It is no longer read-only.
- If a delete fails, the next `ls` tries again.
- If a VM loses kovan's label, `ls` deletes its host. The VM and its
  agents keep running. The next `Up` adds the label and the host back.

## Alternatives considered

- **Only `Up` and `Remove` delete dead hosts.** Then `ls` stays
  read-only. But dead hosts could stay in Rex for days.
- **Keep the hints.** They ask the user to do kovan's job.
- **A `kovan repair` command.** The user would still have to know when
  to run it.
