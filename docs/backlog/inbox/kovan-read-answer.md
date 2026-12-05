# kovan: no way to read an agent's answer

- **From:** orchestrator, 2026-12-05, M v3 review run.
- **Evidence:** `kovan wait m-v3-review` printed only `agy [done]: Written to [m-v3-review.md](file:///tmp/m-v3-review.md) (no repository files modified):`. To read the report: `ssh m-v3-review.boxd cat /tmp/m-v3-review.md`, around kovan. `kovan screen` shows only the last screenful.
- **Concern:** an agent that answers in a file or a long reply cannot be read through kovan. The orchestrator learns the VM's ssh name and paths.
