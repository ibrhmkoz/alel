# ADR-0018: Wait pairs a message with its reply from Claude's hooks

- **Status:** Accepted
- **Date:** 2026-12-08
- **Deciders:** Ibrahim Koz

## Context

ADR-0010 left a known limit. A message sent to a busy agent can wait for
a turn of its own. Then `kovan wait` ends at the end of the turn that ran
when the message came, with the wrong answer. Rex's status has no turn
id. The agent reports its status itself (OSC 7501), so Rex cannot add one.

Rex and petek are the narrow waist (ADR-0005). They move bytes and take
no policy. The fix belongs at the end that knows the agent: kovan.

## What Claude Code does

A test on Claude Code 2.1.339 logged the hooks `UserPromptSubmit`,
`PostToolBatch` and `Stop`. The hooks reference defines `prompt_id` as
the prompt "currently being processed".

- `UserPromptSubmit` fires at Enter, even when Claude is busy. It carries
  the id of the turn that runs then.
- A busy Claude takes the message into that turn at its next tool batch.
  `PostToolBatch` fires there.
- With no tool batch left, the message waits. It starts a new turn with a
  new id. That turn has no `UserPromptSubmit`.
- `Stop` carries the reply, `last_assistant_message`.

```
taken at a tool batch              waited for its own turn
UserPromptSubmit "BRAVO"  id=P     UserPromptSubmit "ECHO"  id=P
PostToolBatch             id=P     Stop "...DELTA"          id=P
Stop "ALPHA BRAVO"        id=P     Stop "ECHO"              id=Q
```

## Decision

`kovan run` starts Claude with `--settings`. It adds four hooks, the
three above and `StopFailure`. Each appends its event as one JSON line to
`~/.kovan/turns/ID.ndjson` on the VM. The tab's label is known only after
it starts. So `~/.kovan/tabs/LABEL` holds the random ID.

`kovan send` notes how many lines the log has, the message, and the
agent's last report time. It keeps the note in the user's cache
directory, then sends as petek does.

`kovan wait` reads the log. It finds the first `UserPromptSubmit` after
the noted lines that holds the message. Then:

- The turn is new: its first `Stop` holds the reply.
- The turn ran before the message came: a `PostToolBatch` of that turn
  means it took the message. Its `Stop` holds the reply. A `Stop` with no
  tool batch first means the message waits. The next `Stop` holds the reply.

`wait` prints the status line, then the reply. A question that blocks
the agent also ends `wait`, as before. A subagent's events are ignored.

Rex and petek do not change, except two plain accessors on `petek.Tab`:
`Label` and `Status`.

## Limits

- A user who interrupts a turn with Esc leaves no `Stop`. `wait` then
  waits for the next turn.
- agy has no such hooks that we know of. Its `wait` stays as in
  ADR-0010. So does a tab started before this change.
- `send` and `wait` must run on the same machine, which holds the note.
  Elsewhere `wait` falls back to ADR-0010.
- The log grows for the VM's life. `wait` reads it whole on each poll.
- The pairing matches the message's text. Claude wraps a long paste in
  tags, so `wait` looks for the text inside the prompt.

## Rejected

- **Wait until idle, then send.** It puts a policy in the waist. It races
  with anyone else who types, and it hangs on an agent stuck working.
- **A turn id in Rex.** Rex cannot see which turn takes a pasted message.
- **Ask the model to echo a tag.** A model forgets it.
- **Read Claude's transcript.** It shows exactly what the queue did. But
  its format is internal and changes between versions.
