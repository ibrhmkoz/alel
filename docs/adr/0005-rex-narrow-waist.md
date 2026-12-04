# ADR-0005: rex reads and types, and never makes the caller wait

- **Status:** Accepted
- **Date:** 2026-12-04
- **Deciders:** Ibrahim Koz

## Context

`Block.Send` did three things. It waited until the program was idle.
It typed the message. Then it waited for the answer. `Session.Run`
started a program and waited for its first turn.

So rex decided when to type. But a user wants three different things:

- **Interrupt:** "also consider this", now, while the agent works.
- **Queue:** "when you finish, do this", before the result is ready.
- **Ask:** send, then wait for the answer.

Claude Code and agy accept input while they work. Send's waiting ruled
out the first two.

rex's callers will mostly be agents driving other agents. Claude drove
agy through rex for this decision. It needed five things: start a
program, read its status, read its screen, type text, and press keys.
It did all waiting in its own loop. A built-in wait would not have
helped. It had to notice `blocked` and answer agy's permission prompts.

The internet's IP layer is the model. It does one small job and leaves
the rest to the layers above.

## Decision

rex reads and types. `Send` and `Press` never wait for a program.

- `Session`: `Start` runs a program in a new tab. `Block(label)` finds
  one tab by its label.
- `Block`: `Status`, `Info` and `Screen` read. `Send` pastes text and
  presses Enter. `Press` sends keys like `esc` or `ctrl+c`. `Close`
  ends the tab.

`Session.Run` and the waits inside `Send` are gone. The caller reads
`Status` and decides when to type.

`Start` still waits until the program first reports. Text sent before
that is lost, and no caller wants that. Claude Code and agy report
within a second, even with no task.

`Block.Wait(ctx, after)` is a convenience for callers that want to
block. It waits for a report other than `working`, newer than the
status `after`. The zero `Status` means none seen yet:

```go
var status rex.Status
for _, prompt := range prompts {
	err = b.Send(ctx, prompt)
	status, err = b.Wait(ctx, status)
}
```

Nothing in rex calls it.

`Block(label)` fails if no tab or several tabs have the label, as Rex
does. So kovan gives each tab a free label: a second `claude` tab is
`claude-2`.

## Consequences

- The caller chooses: interrupt, queue or ask.
- The API is small and fits any caller.
- Callers that need the answer call `Wait` after `Send`.
- Whether a busy agent takes a message now or after its turn is the
  agent's choice. rex can't change that.
- Two `kovan run` calls at the same moment may pick the same free label.
  Then `Block` fails for that label.

## Alternatives considered

- **`Send`, `Wait` and `Ask`, like `os/exec`'s `Start`, `Wait` and
  `Run`.** `Ask` makes rex decide when to type again. We keep only
  `Wait`.
- **`Send` returns a `*Turn` to wait on.** Rex's status has no turn id.
  A message the agent runs after the current turn would make the wait
  end early.
- **A queue inside `Block`.** It needs a background goroutine and
  `Close`. kovan is a short-lived CLI, so the queue dies with it.
