# kovan: an agent stuck on a quota retry looks working

- **From:** orchestrator, 2026-12-06. Split out of kovan-wait-after-queued-send when ADR-0018 fixed the rest.
- **Evidence:** `kovan ls` showed `agy [working]` on constant-condition-hint while agy was stuck on "Individual quota reached", retrying every 5 minutes. Its cron task reports working on each try.
- **Concern:** a status line can look alive while the agent makes no progress. `kovan wait` on such an agent waits for days.
