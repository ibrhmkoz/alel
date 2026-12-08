---
title: kovan pairs agy's replies too, through agent adapters
status: open
labels: [kovan, design]
---

- **Files:** `pkg/kovan` (agents.go, tab.go), `pkg/claudehook`, a new
  package for agy, `cmd/kovan`, ADR-0018.
- **Problem:**
  - `kovan wait` pairs a message with its reply only for Claude
    (ADR-0018). On agy it can still end at the turn that ran when the
    message came, with the wrong answer (ADR-0010).
  - kovan knows agents by name. `Start` and `CheckAgent` switch on
    "claude" and "agy". `Send` and `Wait` know Claude's log. A third
    agent means editing kovan's core again.
- **What we know about agy** (agy 1.5.26, from `agy --help` and
  `agy changelog` on 2026-12-08, not tried yet):
  - `--settings` takes inline JSON, as claude's does.
  - `hooks.json` has `UserPromptSubmit`, `PreToolUse`, `PostToolUse`,
    `PreInvocation`, `PostInvocation`, `Stop` and `SessionStart`. Hook
    input has `rootConversationId`.
  - Its queue has two modes. By default a queued message waits until the
    agent is done, background work included. With "Send Immediately" it
    joins the running turn after the current step. So Claude's rule
    (ADR-0018) does not carry over.
  - Saved conversations (`agy conversations`) and an ACP server
    (`agy acp`) are other sources of turns.
- **Goal:** invert the dependency. kovan states, at its call site, the
  small role it needs from an agent. Each agent's adapter implements it.
  What kovan needs from an agent, and where the agent's own rules start,
  is the design question. Design first: agy and Claude talk it through,
  then build.
- **Constraints:**
  - rex and petek do not change. They are the narrow waist (ADR-0005).
  - An agent's package knows nothing of kovan, as `pkg/claudehook` does.
  - Learn each agent's queue rule from its hooks on a real VM before
    coding, as ADR-0018 did.
  - Tests go through the public API. Agent packages are in the strict
    mutation gate.
- **Done when:**
  - `kovan wait` on an agy tab returns the reply to the last send, also
    when it was queued. An e2e test shows it on a real VM, behind an env
    var.
  - Adding an agent touches its own package and one line in kovan.
  - An ADR records the design and agy's rule.
