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
three above and `StopFailure`. Each pipes its event through `jq` to keep
the five fields kovan reads. A tool batch carries every tool's output,
which would bloat the log. It appends one line to
`~/.kovan/turns/ID.ndjson` on the VM under `flock`, since two hooks may
run at once. The tab's label is known only after it starts. So
`~/.kovan/tabs/LABEL` holds the random ID.

`kovan send` notes in `~/.kovan/sent/LABEL` on the VM: how many lines
the log has, the message, and the agent's last report time. Then it
sends as petek does. Any process on any machine can then `wait`.

`kovan wait` reads the log. It finds the first `UserPromptSubmit` after
the noted lines whose prompt is the message. Claude wraps a long paste
in a `<pasted_content>` tag, so a wrapped prompt need only contain it.
Then:

- The turn is new: its first `Stop` holds the reply.
- The turn ran before the message came: a `PostToolBatch` of that turn
  means it took the message. Its `Stop` holds the reply. A `Stop` with no
  tool batch first means the message waits. The next `Stop` holds the reply.

`wait` prints the status line, then the reply. A question that blocks
the agent also ends `wait`, as before. A subagent's events are ignored.

Some sends never end in a `Stop` for the message:

- an answer to the agent's question, a slash command, or `!cmd`: no
  `UserPromptSubmit` holds them;
- a turn cut by Esc: no `Stop`;
- two hooks that wrote out of order, so a taken message looks queued.

So `wait` also ends when the agent reports something other than
`working` since the send, and the log has no end for the message. It
must see that on two polls in a row, 2 s apart. Between a turn and the
queued turn after it, the agent looks idle for a moment. In the last
case `wait` prints the reply of the turn it guessed. Else it prints the
status alone.

Rex does not change. petek gains `WriteFile` and two plain accessors on
`Tab`, `Label` and `Status`. None of them takes a decision.

## Limits

- The VM needs `jq` and `flock`. Without them the log stays empty, and
  `wait` ends on the status alone, as in ADR-0010.
- agy has no such hooks that we know of. Its `wait` stays as in
  ADR-0010. So does a tab started before this change.
- The log grows for the VM's life, by one prompt and one reply a turn.
  `wait` reads it whole on each poll.

## Rejected

- **Wait until idle, then send.** It puts a policy in the waist. It races
  with anyone else who types, and it hangs on an agent stuck working.
- **A turn id in Rex.** Rex cannot see which turn takes a pasted message.
- **Ask the model to echo a tag.** A model forgets it.
- **Read Claude's transcript.** It shows exactly what the queue did. But
  its format is internal and changes between versions.
