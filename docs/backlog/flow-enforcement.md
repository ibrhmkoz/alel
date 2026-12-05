---
title: Enforce the backlog flow in code, not in prompts
status: open
labels: [flow, research]
---

- **Files:** `docs/adr/0011-backlog-flow.md`, `cmd/kovan/`, a new command above kovan (working name `bal`)
- **Problem:** ADR-0011's steps live in prompts. An agent can skip one (merge before the review, skip the retro) and nothing stops it. On 2026-12-05 the orchestrator wrote each step's prompt by hand.
- **What others do (2026, to read in full):**
  - A phase-gated state machine that orders steps, blocks on violation and keeps an append-only audit log; a rejected gate re-enters the prior phase: [A Deterministic Control Plane for LLM Coding Agents](https://arxiv.org/html/2606.26924v1).
  - Hooks as the guarantee, rules files as guidance: [hooks explained](https://www.mindstudio.ai/blog/ai-coding-agent-hooks-explained), [Endor Labs on hooks](https://www.endorlabs.com/learn/introducing-agent-governance-using-hooks-to-bring-visibility-to-ai-coding-agents) (deny wins when hooks chain).
  - State-bound tool allow-lists with no LLM in the control loop: [Statewright review](https://andrew.ooo/posts/statewright-state-machine-guardrails-ai-agents-review/) (vendor claims).
  - Git hooks cover only the shell path. Policy checks have to sit where every path passes: [ai-coding-workflow](https://github.com/philippe-ths/ai-coding-workflow). For us that is GitHub: required checks and branch protection.
  - Gates that run code beat an LLM judging a PR: [deterministic verification gates](https://dev.to/agdex_ai/ai-agents-broke-code-review-why-llm-as-a-judge-fails-and-how-deterministic-verification-gates-3lof) (blog).
- **Goal:** Decide where each step is enforced. A starting split: the orchestrator command holds the state machine (item state on the VM or in the PR, like petek's sent file) and moves an item only when the step's evidence exists (PR open, review comment with VERDICT, checks green); GitHub enforces what must never be skipped (required `ci` and bench checks, merge only through them); agents get one step's prompt at a time. Record it in an ADR.
- **Done when:** an ADR names, for each ADR-0011 step, what proves it happened and what blocks skipping it; the sources above are read and cited; the first version of the command runs one item end to end with no hand-written prompt.
