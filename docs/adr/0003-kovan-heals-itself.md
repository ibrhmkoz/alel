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

kovan is a reconciler. `kovan ls` and `kovan run` compare what should
be with what is, and fix the gap. The user never repairs anything.
(`kovan run` and `kovan up` share this work. Below, `run` means both.)

What should be:

- Every kovan VM has a Rex host. Every kovan Rex host has a VM.
- A VM that `run` uses is running and has one session.

| Gap | What kovan does |
| --- | --- |
| VM has no Rex host | `ls` and `run` add it |
| Rex host has no VM | `ls` and `run` delete it |
| VM is stopped | `run` starts it. ssh alone wakes only standby and hibernation |
| VM has no session | `run` makes one. `ls` shows the VM with no tabs |

The user sees only what kovan can't fix: `unreachable`, and errors from
boxd or Rex themselves, such as no network.

Two kovans may run at once:

- `ls` and `run`: kovan reads Rex hosts first, then boxd machines. `run`
  adds a host only after its machine exists. So a new VM never looks
  deleted.
- `run` and `run`: both may add the same host, make the same VM, or
  start it. When one fails, kovan checks again. If the other did it,
  that is success. Both may make a session. Then each keeps the oldest
  and closes its own. If two sessions still stay, `ls` shows the tabs of
  both.
- `ls` or `run`, and `rm`: they may add back the host `rm` just
  deleted. The next `ls` or `run` deletes it again.

## Consequences

- Fewer commands to learn. The user never runs a command to fix things.
- `not ready` is gone from `ls`.
- `kovan ls` now adds and deletes hosts. It is no longer read-only. A
  script that runs `watch kovan ls` changes Rex too.
- If a fix fails, the next `ls` or `run` tries again.
- If a VM loses kovan's label, its host is deleted. The VM and its
  agents keep running. The next `run` adds the label and the host back.

## Alternatives considered

- **Only `run` and `rm` fix hosts.** Then `ls` stays read-only. But a
  user who only watches agents would keep dead hosts for days.
- **A read-only `ls`, and a separate fix step.** Cleaner for scripts.
  But no one needs it yet.
- **Keep the hints.** They ask the user to do kovan's job.
- **A `kovan repair` command.** The user would still have to know when
  to run it.
