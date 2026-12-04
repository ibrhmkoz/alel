# ADR-0008: Up and Start take a lock on the VM

- **Status:** Accepted
- **Date:** 2026-12-04
- **Deciders:** Ibrahim Koz

## Context

The load test (ADR-0007) ran two `kovan run load-b claude` at once.
Both read the tabs, both saw `claude` free, and both took it. `ls` then
showed two tabs labeled `claude`. `Session.Block("claude")` fails then.

Two `Up`s at once race too. Both run `git fetch` in one repo, and one
can fail on git's `index.lock`. Both may make a session.

A check then act, from two places, needs a lock. kovan may run on two
laptops. So the lock must live on the VM.

## Decision

`boxd.Machine.Lock(file)` holds `flock` on a file on the VM. An ssh
session holds it, and `unlock` ends the session.

- `Up` holds `~/.kovan/lock` from after the VM is up to the end: files,
  repo sync, Rex host, session.
- `Start` holds it from reading the tabs until the program first
  reports. Agents report within a second.

## Consequences

- Labels are unique. One run picks a label and starts its tab before
  the next run reads the tabs.
- Two runs on one VM take turns. The second waits a few seconds.
- No lock is left behind. If kovan dies or ctx ends, ssh ends, and so
  does the lock.
- A program that never reports holds the lock until ctx ends. Real
  agents always report.

## Alternatives considered

- **Rename the newer tab after a clash.** `ls` would still see two
  `claude` tabs for a moment.
- **A lock file made with `mkdir`.** A crash leaves it behind. Then we
  need timeouts to break it.
- **A lock on the laptop.** Two laptops would not see each other's.
