# ADR-0003: kovan fixes what it can instead of asking the user

- **Status:** Accepted
- **Date:** 2026-12-03
- **Deciders:** Ibrahim Koz

## Context

kovan sits above boxd and Rex. A user thinks in VMs and agents, not in
Rex hosts or sessions. But `kovan ls` asked the user to fix kovan's own
state:

```
feat-b  running
  not ready; kovan up feat-b
feat-d  gone; kovan rm feat-d
```

- `not ready`: a running VM has no Rex host or no session. `Up` was cut
  short, or the VM was stopped and started. `kovan run` calls `Up`,
  which makes whatever is missing. So the hint named a step the user
  never needs.
- `gone`: boxd deleted the VM when its TTL ran out. Its Rex host stayed
  on the laptop. No command can use that host. Removing it loses
  nothing.

Tools users trust clean up after themselves. `git` runs `git gc --auto`
after commands like `commit`. Homebrew runs `brew cleanup` on its own
every 30 days.

## Decision

kovan fixes its own state when it can, and shows the user only what
they can use or must know.

- `kovan ls` says `not ready`, with no command. The next `kovan run`
  fixes it.
- `kovan ls` removes Rex hosts whose VM is gone, and never shows them.
- `kovan ls` still shows `unreachable`. A network error can't fix
  itself.

To prune safely, `List` reads Rex hosts before boxd machines. `Up` adds
a host only after its machine exists. So a VM another kovan is making
never looks deleted. The prune reads all machines, not only labeled
ones, so a live machine without kovan's label keeps its host.

## Consequences

- Fewer commands to learn. `kovan up` is never required.
- `kovan ls` now writes: it removes dead hosts. A user who runs it gets
  a clean Rex host list as a side effect.
- Pruning is best effort. A host it fails to remove goes on the next
  `ls`.
- If boxd lists a live machine late, its host may go. The VM and its
  agents keep running. The next `Up` adds the host back.

## Alternatives considered

- **Only `Up` and `Remove` prune; `ls` stays read-only.** Dead hosts
  would stay in Rex until the user ran one of them, maybe for days.
- **Keep the hints.** They ask the user to do kovan's job.
