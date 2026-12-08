# Name a Claude tab's turn log by its Rex block

- **From:** third blind review of PR #113, 2026-12-08.
- **Evidence:** `kovan.Start` names the log by a random id and writes
  `~/.kovan/tabs/LABEL` after the tab starts. If that write fails, an old
  Claude tab's id for the same label stays. `send` and `wait` then read a
  dead log, and `wait` ends on the status alone. Each `send` also spends
  one ssh call reading the id.
- **Concern:** the hook could write `~/.kovan/turns/$REX_BLOCK.ndjson`.
  That drops the random id, the id file, the write after start and one
  call per send. It needs the block id from rex and petek, which is
  mechanism, not policy. First check that Rex sets `REX_BLOCK` in panes
  on the VM.
