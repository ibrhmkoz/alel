# ADR-0009: petek holds VMs and tabs, kovan the agents

- **Status:** Accepted
- **Date:** 2026-12-05
- **Deciders:** Ibrahim Koz

## Context

Almost nothing in `pkg/kovan` is about agents. A boxd VM with the repo
synced, a Rex session, and tabs running programs that report status over
OSC 7501 could hold any program, even a shell. Only the argv of Claude
and agy, and "an empty label means the VM's only agent", are about agents.

## Decision

`pkg/petek` (Turkish: honeycomb; a kovan, a beehive, is built of petek)
holds `Config`, `Up`, `List`, `Remove`, `VM`, `FindTab`, `ReadFile`, `Tab` and the
checks of the history (`pkg/petek/history`). It has fixed names: Rex
host `NAME.petek`, boxd label `managed-by=petek`, lock `~/.petek/lock`,
env vars `PETEK_E2E`, `PETEK_LOAD`, `PETEK_HISTORY`.

`pkg/kovan` imports petek and keeps `Claude`, `Agy`, and `FindTab` with
an empty label. `cmd/kovan` keeps the agent rule files.

petek's errors name no command. kovan adds the hints: `petek.ErrStopped`
(also `ErrNoTab`) gets `: kovan up NAME`, `petek.ErrNoRepo` gets `: run
kovan in a repo, or pass -snapshot and -dir`, and a VM with no agent gets
`kovan run NAME AGENT`.

## Consequences

- VMs made before this change have label `managed-by=kovan` and Rex host
  `NAME.kovan`. petek does not see them. Remove them by hand.
- Supersedes the names in ADR-0007 (`pkg/kovan/history`, `KOVAN_HISTORY`)
  and ADR-0008 (`~/.kovan/lock`).
