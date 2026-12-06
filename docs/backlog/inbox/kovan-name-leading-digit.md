# kovan accepts VM names boxd rejects

- **From:** orchestrator, 2026-12-06.
- **Evidence:** `kovan up 13-timeout-budget-flag` passed kovan's name check, then failed in boxd: `error: name must start with a lowercase letter`. kovan's rule says "lowercase letters, digits and inner dashes".
- **Concern:** the skill tells callers to name a VM after the backlog item's slug, and legacy items start with a number. kovan's check should match boxd's, so the error comes early with a hint (e.g. `item-13-...`).
