# kovan: wait after a queued send can end at the wrong turn

- **From:** orchestrator, 2026-12-05.
- **Evidence:** sends to busy agents: four gate holes to `bench-gate` while it wrote `sandbox.go`; a second red-team round to `m-v3-review agy` while it designed M v3. A `kovan wait` started then can end at the end of the turn the agent was in, not at the answer to the message (ADR-0010, "Known limit").
- **Concern:** the caller must check whether the answer is to its message and wait again. A loop that runs unattended (ADR-0011) cannot tell. No fix is known yet: Rex's status has no turn id (ADR-0005). Open question to think about, not a plan.

- **Related, 2026-12-06:** `kovan ls` showed `agy [working]` on constant-condition-hint while agy was stuck on "Individual quota reached", retrying every 5 minutes. Its cron task reports working on each try. So a status line can look alive while the agent makes no progress.

- **Fixed:** ADR-0018 for Claude. kovan reads Claude's hook log: a tool batch after the message means the running turn took it, else the next turn does. `TestReplyToAMessageThatWaitedForATurnOfItsOwn` and the e2e test check it. agy keeps the old limit. The quota retry that looks like `working` moved to inbox/agy-quota-retry-looks-working.md.
