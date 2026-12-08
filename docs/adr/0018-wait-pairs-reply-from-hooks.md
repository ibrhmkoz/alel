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

Tests on Claude Code 2.1.339 on 2026-12-08 logged the hooks
`UserPromptSubmit`, `PostToolBatch` and `Stop` on a VM.

- `UserPromptSubmit` fires at Enter, even when Claude is busy.
- A busy Claude takes the message into the running turn at its next tool
  batch. `PostToolBatch` fires there.
- With no tool batch left, the message waits. When the turn ends, all
  waiting messages start the next turn together. That turn has no
  `UserPromptSubmit`.
- A background task that ends starts a turn too. That turn has a
  `UserPromptSubmit`, with a `<task-notification>` prompt.
- `Stop` carries the reply, `last_assistant_message`. `StopFailure`
  carries the API error there.

```
taken at a tool batch         waited out a turn
UserPromptSubmit "BRAVO"      UserPromptSubmit "story ... GOLF"
PostToolBatch                 UserPromptSubmit "ECHO"
Stop "ALPHA BRAVO"            Stop "... DELTA"
                              UserPromptSubmit "HOTEL"
                              Stop "... GOLF ECHO"
                              Stop "HOTEL"
```

On the right, GOLF and ECHO waited out the DELTA story and shared the
next turn. HOTEL came while that turn ran, before it had any event.

## Decision

Package `claudehook` holds what Claude Code does. It knows nothing of
kovan.

- `Settings` is the `--settings` value. It adds four hooks, the three
  above and `StopFailure`. Each pipes its event through `jq` to keep
  five fields. A tool batch carries every tool's output, which would
  bloat the log. The hook appends one line under `flock`, since two
  hooks may run at once.
- `Log.Reply` replays the queue from the first line. A prompt starts a
  turn if none runs. Else it waits. A tool batch takes every waiting
  message into its turn. A `Stop` ends the turn, and the waiting
  messages start the next one. The reply to a message is the `Stop` of
  the turn that took it. Replaying from the start shows that HOTEL came
  during a turn, though that turn had no event yet.
- The prompt must be the message. Claude wraps a long paste in a
  `<pasted_content>` tag. A wrapped prompt need only contain it.
  Subagents' events are ignored.

kovan wires it.

- `kovan run` starts Claude with the hooks writing
  `~/.kovan/turns/ID.ndjson` on the VM. The tab's label is known only
  after it starts. So `~/.kovan/tabs/LABEL` holds the random ID.
- `kovan send` notes in `~/.kovan/sent/LABEL` on the VM: how many lines
  the log has, the message, and the agent's last report time. Then it
  sends as petek does. Any process on any machine can then `wait`.
- `kovan wait` reads the status, then the log, every 2 s. So the log
  holds every event before that status. `Watch` decides when it is over.
  It prints the status line, then the reply. A question that blocks the
  agent since the send also ends it, as before.

Some sends never end in a `Stop` for the message:

- an answer to the agent's question, a slash command, or `!cmd`: no
  `UserPromptSubmit` holds them;
- a turn cut by Esc has no `Stop`, so the replay thinks it still runs;
- two hooks that wrote out of order, so a taken message looks queued.

So `wait` also ends when the agent reports something other than
`working` since the send, and the log has no end for the message. It
must see that on two looks in a row. Between a turn and the queued turn
after it, the agent looks idle for a moment. In the last two cases the
message looks queued. `wait` then prints the reply of the turn it waited
out, which is the right one there. It marks it `guessed reply`, and needs
five looks, since a queued turn may start late. Else it prints the status
alone. After Esc the replay heals at the next turn with a tool batch.

Rex does not change. petek gains `WriteFile`, and `Label` and `Status`
on `Tab`. None of them takes a decision.

## Limits

- The VM needs `jq` and `flock`. Without them the log stays empty, and
  `wait` ends on the status alone, as in ADR-0010.
- agy has no such hooks that we know of. Its `wait` stays as in
  ADR-0010. So does a tab started before this change.
- The log grows for the VM's life, by one prompt and one reply a turn.
  `wait` reads it whole on each look.
- The hook writes the prompt's line before Claude queues the message. A
  tool batch that ends in that gap writes its line after the prompt's,
  though it did not take the message. `wait` then returns the reply of
  the turn before. The gap is a few milliseconds. We have not seen it.
- Two sends of the same words, before the first reaches the log, both
  pair with the first prompt. As in ADR-0010, only the last send counts.
- `send` makes four more calls to the VM than petek's does. On
  2026-12-08 that was 20 s instead of 15 s. Most of the 15 s is finding
  the tab (backlog item kovan-slow-commands).

## Rejected

- **Wait until idle, then send.** It puts a policy in the waist. It races
  with anyone else who types, and it hangs on an agent stuck working.
- **A turn id in Rex.** Rex cannot see which turn takes a pasted message.
- **Ask the model to echo a tag.** A model forgets it.
- **Read Claude's transcript.** It shows exactly what the queue did. But
  its format is internal and changes between versions.
