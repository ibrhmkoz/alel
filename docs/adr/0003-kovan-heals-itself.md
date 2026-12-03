# ADR-0003: kovan fixes what it can instead of asking the user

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
  short. Maybe the VM was stopped and started. `kovan run` already fixes
  this. It calls `Up`, and `Up` makes what is missing.
- `gone`: boxd deleted the VM after its TTL. Its Rex host stayed on the
  laptop. No command can use it. Deleting it loses nothing.

Good tools clean up after themselves. `git` runs `git gc --auto` after
commands like `commit`. Homebrew runs `brew cleanup` every 30 days.

## Decision

kovan fixes its own state when it can. It shows the user only what they
can use or must know.

- `kovan ls` says `not ready`, with no command. The next `kovan run`
  fixes it.
- `kovan ls` deletes Rex hosts whose VM is gone. It never shows them.
- `kovan ls` still shows `unreachable`. kovan can't fix the network.

Two kovans may run at once. To delete safely, `List` reads Rex hosts
first, then boxd machines. `Up` adds a host only after its machine
exists. So a new VM never looks deleted.

`List` checks all boxd machines, not only kovan's. So a live machine
without kovan's label keeps its host.

## Consequences

- Fewer commands to learn. The user never needs `kovan up`.
- `kovan ls` now deletes things. It is no longer read-only.
- If a delete fails, the next `ls` tries again.
- If boxd misses a live VM for a moment, `ls` may delete its host. The
  VM and its agents keep running. The next `Up` adds the host back.

## Alternatives considered

- **Only `Up` and `Remove` delete dead hosts.** Then `ls` stays
  read-only. But dead hosts could stay in Rex for days.
- **Keep the hints.** They ask the user to do kovan's job.
