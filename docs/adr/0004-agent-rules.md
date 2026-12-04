# ADR-0004: Copy agent rules over boxd's guide

- **Status:** Accepted
- **Date:** 2026-12-04
- **Deciders:** Ibrahim Koz

## Context

Agents on a kovan VM should follow the user's rules, as they do on the
laptop. The user keeps shared rules in `~/.agents/AGENTS.md`. Each
agent also reads its own file:

- Claude: `~/.claude/CLAUDE.md`
- Gemini (agy): `~/.gemini/GEMINI.md`
- Codex: `~/.codex/AGENTS.md`

kovan copied only Claude's file, to `~/.claude/rules/laptop-CLAUDE.md`.
So agy ran without the user's rules.

On a boxd VM, `~/.claude/CLAUDE.md` and `~/.codex/AGENTS.md` link to
boxd's own guide, `~/.config/boxd/AGENTS.md`. It tells the agent it is
on a boxd VM: root access, a lasting disk, and port 8000 open to the
internet.

## Decision

kovan copies `~/.agents/AGENTS.md` and each agent's file from the laptop
to the same path on the VM. A file missing on the laptop is skipped.

This writes over boxd's guide. We accept that. Agents on a kovan VM
write and test code in a repo. They don't need boxd's guide.

## Consequences

- Every agent gets the user's rules. Adding an agent means adding one
  path.
- Agents no longer see boxd's guide.
- If an agent ever needs it, we can add it back to the user's rules.

## Alternatives considered

- **Keep boxd's guide and add the user's rules next to it.** Claude
  has a rules folder for this, and Codex has `AGENTS.override.md`. But
  each agent needs its own place and its own rule. That is more code for
  a guide we don't need.
