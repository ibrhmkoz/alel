# ADR-0020: kovan pairs agy's replies too, through agent adapters

- **Status:** Accepted
- **Date:** 2026-12-20
- **Deciders:** Ibrahim Koz

## Context

ADR-0018 made `kovan wait` pair a message with its reply, for Claude only.
On agy, `wait` could still end at the turn that ran when the message came,
with the wrong answer (ADR-0010).

kovan also knew its agents by name. `Start` and `CheckAgent` switched on
"claude" and "agy". `Send` and `Wait` read Claude's log. A third agent
meant editing kovan's core again.

Rex and petek are the narrow waist (ADR-0005). They do not change here.

## What agy does

Tests on agy 1.6.1 on 2026-12-20 logged every hook on a VM. The traces
below are cut to the fields that matter.

- `--settings` rejects `hooks`. Hooks load from a `hooks.json`, for
  example in a plugin under `~/.gemini/config/plugins/NAME/`. A hook
  inherits agy's environment. Its `sh` is agy's child.
- An `agy -p` that the agent runs from its shell inherits the environment
  too. Its hooks fire with its own conversation, and its own pid as
  their parent.
- No hook fires when a message is submitted. The plugin hooks are
  `SessionStart` (at the first prompt), `PreInvocation` and
  `PostInvocation` around each model call, `PreToolUse`, `PostToolUse` and
  `Stop`. Every payload has `lastUserInput`, `conversationId`,
  `rootConversationId` and `transcriptPath`.
- `Stop` has `terminationReason` and `error`, but no reply. The reply is
  in the transcript, a JSONL file: the last `PLANNER_RESPONSE` after the
  last `USER_INPUT`. It is there when `Stop` fires. On a failed turn the
  last answer is an older turn's.
- By default ("Queue") a message sent to a busy agy waits for the turn to
  end, even past tool calls. Messages that wait start one turn together.
  Its `lastUserInput` is their text joined by newlines. They run right
  after the turn, even while a background task still runs. The queued
  turn's first hook came 40 ms after the busy turn's `Stop`.
- With "Send Immediately" (alt+m) the message joins the running turn after
  its current step. `lastUserInput` turns to it. The `Stop` carries it.
- A background task that ends starts a wakeup turn. Its `lastUserInput` is
  the last user message's, stale. The step before the turn is a
  `PLANNER_RESPONSE`, not a `USER_INPUT`.
- Esc leaves no `Stop`. A queued message goes back into the editor,
  unsent. Esc before any answer leaves a `USER_INPUT` last in the
  transcript.
- A subagent's hooks have a `conversationId` other than the root's, and an
  empty `lastUserInput`.
- Pastes up to 66 KB reach `lastUserInput` as typed. agy does not wrap
  them.
- `-i=TASK` starts on a task that begins with a dash.

```
queued while busy                   sent immediately
start "story ... DELTA"             start "two commands ... INDIA"
stop  "story ... DELTA"  ...DELTA   stop  "... JULIET"  "INDIA\nJULIET"
start "ECHO\nFOXTROT"
stop  "ECHO\nFOXTROT"    "ECHO\nFOXTROT"

wakeup after a background task      Esc, then a wakeup
start "go on"  USER_INPUT     1     start "Refactor"  USER_INPUT  26
stop  "go on"  "Started..."         start "Refactor"  USER_INPUT  26
start "go on"  PLANNER_RESPONSE 4   stop  "Refactor"  "The build finished."
stop  "go on"  "The build finished."
```

## Decision

### The role kovan needs

kovan states, where it uses it, what it needs from an agent:

```go
type Agent interface {
	Command(task, log string) []string
	Files() map[string]string
	Reply(log string, skip int, message string) (turn.Reply, turn.Progress)
}

var agents = map[string]Agent{
	"claude": claude.Agent{},
	"agy":    agy.Agent{},
}
```

- `Command` starts the agent on a task, with no permission prompts. The
  agent appends its turns to `log`, one per line. kovan names the file.
- `Files` are what `Command` needs in the home directory. kovan writes
  them before each start. Claude needs none.
- `Reply` reads the log's text. It does no IO. `skip` counts the complete
  lines that were there before the send.

An agent joins if it can append its turns, one per line, to a file kovan
names. Adding one is its own package and one line in `agents`. `Agents`,
`AgentNamed` and the usage text read the map. A test in kovan runs every
agent in the map through the role: the task and the log reach the
command line, an empty log has no reply, and files stay under home. Each
agent's package tests its own log format.

Package `turn` holds the words the role speaks: `Reply`, `Progress` and
`Lines`, the complete lines of a log. An agent's package and kovan import
it. Neither imports the other. `claude` moved its `Reply` and
`Progress` there.

The agent packages are named for the tool they drive, as `boxd`, `rex`
and `gotest` are. Each holds the command line, the files, the hooks and
the pairing of replies, not just the hooks. So `pkg/claudehook`, from
ADR-0018, is now `pkg/claude`. The agy package is `pkg/agy`. The agy
plugin and its variables keep the name `agyhook`. That plugin is the
hook. And `AGY_` is agy's own prefix, as in `AGY_CLI_HIDE_LOGO`.

kovan keeps the policy over Rex's status. `Watch.Look` takes `Reply`'s
result and the status. It ends the wait as ADR-0018 says, for any agent,
with one change. ADR-0018 gave up on a `Running` message after two idle
looks, as on an `Unseen` one. Now `Running` needs five, as `Queued` does.
The log says a turn took the message. Its stop may come late. After Esc,
`wait` takes 10 s instead of 4 s to give up. `Watch` keeps only the time
of the last report before the send.

`~/.kovan/tabs/LABEL` now holds `ID AGENT`. A tab started before this
change holds the ID alone, and only Claude's tabs had one. So kovan reads
it as Claude's. A name kovan does not know means no log. `wait` then works
as ADR-0010 says.

### agy's adapter

Package `agy` knows nothing of kovan.

- `Files` is a plugin, `~/.gemini/config/plugins/agyhook/`. Its hooks run
  for every agy on the VM. `Command` starts
  `env AGYHOOK_LOG=LOG sh -c 'export AGYHOOK_PID=$$; exec agy …'`. exec
  keeps the pid. A hook logs only when its parent is that pid. So an agy
  that the agent runs logs nothing, though it inherits both variables.
  `--no-server` keeps the hooks in agy's process. A shared agy server
  would run them with its own environment.
- The hook logs nothing if `jq`, `tac` or `flock` is missing. A line
  without the transcript would lack what `Reply` needs. It turns each
  field `Reply` reads into text. A field whose type changes would
  otherwise lose the whole line.
- The hook logs a start line at a turn's first model call
  (`PreInvocation`, `invocationNum` 0). It holds `lastUserInput`,
  `initialNumSteps` and the type of the transcript step before the turn.
  It logs a stop line at `Stop`. It holds `lastUserInput`, `error` and
  the reply. The hook scans the last 8 MB of the transcript backward for
  the reply and stops at the last `USER_INPUT`. So a failed user's turn
  takes no stale answer. A wakeup turn has no such bound. But it pairs
  with no message unless a message joined it. Then that message is the
  bound. The append takes a lock, as in ADR-0018.
- A turn is a user's if its start follows a `USER_INPUT`. When the turn
  before has no stop, its step count must also differ from that turn's. A
  wakeup after Esc follows a `USER_INPUT` too, but at the same step
  count. "Differs", not "is greater": compaction lowers the count. After
  a stop no check is needed. So compaction cannot hide a user's turn.
- A stop ends the turn its conversation's last start opened. A stop whose
  start is lost pairs with nothing.
- A turn took the message if its start is after the send, it is a user's,
  and its input holds the message. It took it too if its stop's input
  differs from its start's and holds the message. That is Send
  Immediately. A turn that ran when the message came, and kept its input,
  did not take it, even if its input has the same words.
- An input holds a message if the message is whole lines of it, spaces
  around each line aside. Queued messages share one input.
- `Reply` is the first stop, after the send, of a turn that took the
  message. A stop with an `error`, or with `terminationReason` `ERROR`, is
  a failed reply. A stop with no reply in the transcript says so in the
  reply's place. The turn may have ended on a tool call. Or the format
  changed, and the note shows it. A user's turn that took the message,
  with no stop yet, is `Running`. agy's `Reply` is never `Queued`. Each
  stop names its own input. Lines of subagents are skipped.
- Each conversation keeps its own turn, as a second guard against lines
  of another agy.
- Between a busy turn's stop and the queued turn's start, `Reply` says
  `Unseen`. `wait` then needs two idle looks, 2 s apart, to give up. The
  gap was 40 ms.

## Limits

- The hook reads agy's transcript, whose format is internal. ADR-0018
  rejected that for Claude. agy's hooks carry no reply, and the payload
  names the transcript. The e2e test catches a change on a real VM.
- The VM needs `jq`, `flock` and `tac`. Without them the log stays empty.
  `wait` then ends on the status alone.
- With Send Immediately, a second message that joins the turn hides the
  first. The stop names only the last. A wait for the first ends on the
  status alone. So does a message sent with the same words as the running
  turn's.
- Esc before the turn's first answer, then a wakeup, leaves the message
  `Running`. `wait` ends on the status alone.
- An agy started by hand, not by `Command`, logs nothing.
- A queued message whose turn failed waits for the next message, as agy
  does. `wait` ends on the status alone.
- An agy tab started before this change has no log. Its `wait` stays as
  in ADR-0010.
- `Start` writes the plugin each time, two more calls to the VM for agy.
  Two starts at once write the same bytes, each by a rename.

## Rejected

- **The opaque cursor of each agent instead of `skip`.** No agent needs
  it yet. An agent that keeps its own session files could still log a
  line per turn through a hook.
- **`Watch` in package `turn`.** It reads Rex's status. Agent packages
  must not depend on Rex.
- **Pair on the stop's `lastUserInput` alone.** A wakeup turn carries a
  stale one. It would answer a message sent with the same words.
- **The user step of each stop instead of start lines.** An Esc'd turn
  has no stop. The wakeup after it would look new.
- **`agy acp` or saved conversations.** kovan drives agy in a tab that a
  person can watch. ACP is a second way to talk to it.
- **A global `~/.gemini/config/hooks.json`.** It would overwrite the
  user's hooks. kovan's own plugin directory has nothing to merge.
