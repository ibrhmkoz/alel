// Package agyhook runs agy with a log of its turns, kept by its hooks. It
// reads from the log the reply to a message, even one that waited behind
// a busy turn. ADR-0020 has agy's queue rule as observed.
package agyhook

import (
	"encoding/json"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/turn"
)

// Agent starts agy and reads its turn log. Its zero value is ready to use.
type Agent struct{}

// Command is the command line that starts agy on task. It skips
// permission prompts, because nobody may be watching to answer them. With
// a log, a path relative to the home directory, the hooks Files installs
// append agy's turns to that file.
func (Agent) Command(task, log string) []string {
	// A shared agy server would run the hooks with its own environment.
	// They would not see the log's path.
	argv := []string{"agy", "--dangerously-skip-permissions", "--no-server"}
	if task != "" {
		// Joined to the flag, a task that starts with a dash is no flag.
		argv = append(argv, "-i="+task)
	}
	if log == "" {
		return argv
	}
	// An agy that this one runs from its shell inherits the log's path. exec
	// keeps the shell's pid. So the hooks log only for a child of that pid.
	return append([]string{"env", logVar + "=" + log, "sh", "-c", `export ` + pidVar + `=$$; exec "$0" "$@"`}, argv...)
}

const (
	logVar = "AGYHOOK_LOG"
	pidVar = "AGYHOOK_PID"
)

// Files are the plugin with the hooks, by path relative to the home
// directory. agy's --settings takes no hooks. The plugin serves every agy
// on the machine. It logs only for an agy that Command started with a log.
// The hooks need sh, jq, tac and flock. Without them the log stays empty.
func (Agent) Files() map[string]string {
	hook := []map[string]string{{"type": "command", "command": hookCommand}}
	hooks, _ := json.Marshal(map[string]any{"agyhook": map[string]any{"PreInvocation": hook, "Stop": hook}})
	return map[string]string{
		".gemini/config/plugins/agyhook/plugin.json": `{"name":"agyhook"}`,
		".gemini/config/plugins/agyhook/hooks.json":  string(hooks),
	}
}

// hookCommand logs a start line for a turn's first model call and a stop
// line for its Stop. It reads from agy's transcript what no hook carries:
// who started the turn, and its reply (ADR-0020).
const hookCommand = `in=$(cat); ` +
	// Without a tool, a line would lack what Reply needs. Better none.
	`if [ -n "$` + logVar + `" ] && [ "$PPID" = "$` + pidVar + `" ] && ` +
	`command -v jq >/dev/null && command -v tac >/dev/null && command -v flock >/dev/null; then ` +
	// A later model call of a turn reads no transcript. agy waits for its
	// hooks.
	`t=$(printf '%s' "$in" | jq -r 'select(.hookEventName == "Stop" or (.invocationNum // 0) == 0) | "+" + (.transcriptPath // "")'); ` +
	`if [ -n "$t" ]; then ` +
	`L="$HOME/$` + logVar + `" && mkdir -p "$(dirname "$L")" && ` +
	// tac would join a last line that has no newline to the one before.
	// The end of the transcript holds the turn. A long session's whole
	// transcript would slow every turn.
	`{ printf '%s' "$in" | jq -c .; { tail -c 8000000 "${t#+}" 2>/dev/null; echo; } | tac; } | jq -nRc '` + hookProgram + `' | ` +
	// Two hooks may run at once. The append takes a lock.
	`flock "$L.lock" sh -c 'cat >> "$1"' sh "$L"; ` +
	`fi; fi; echo '{}'`

// text keeps a line readable by Reply if agy changes a field's type.
const hookProgram = `def steps: inputs | fromjson? | objects;` +
	` def text: if . == null then "" elif type == "string" then . else tojson end;` +
	` (input | fromjson) as $e` +
	` | {event: (if $e.hookEventName == "Stop" then "stop" else "start" end),` +
	` conversationId: ($e.conversationId | text), rootConversationId: ($e.rootConversationId | text), input: ($e.lastUserInput | text)}` +
	// A stop notes the last answer after the last user input. The scan
	// stops at that input. So a failed user's turn takes no older answer.
	` + if $e.hookEventName == "Stop" then` +
	` {reason: ($e.terminationReason | text), error: ($e.error | text)}` +
	` + ((first(steps | select(.type == "USER_INPUT" or (.type == "PLANNER_RESPONSE" and (.content // "") != ""))) // {})` +
	` | if .type == "PLANNER_RESPONSE" then {reply: (.content | text)} else {} end)` +
	// A start notes the type of the step before the turn. It is USER_INPUT
	// for a user's turn, and something else for a wakeup.
	` else ($e.initialNumSteps | tonumber? // 0) as $n` +
	` | {steps: $n, by: ((first(steps | select(.step_index == $n - 1)) // {}).type // "")} end`

// Reply finds in log, the text of a turn log, the end of the turn that
// took message. The first skip lines of log were there before message was
// sent. A turn took message if a user's input that holds it started the
// turn. It took it too if its input turned to one that holds it. agy's
// Reply is never turn.Queued. A stop with no reply in the transcript gives
// a note in its place.
func (Agent) Reply(log string, skip int, message string) (turn.Reply, turn.Progress) {
	// Each conversation has its own turns. An agy that the agent runs from
	// its shell inherits the log's path, and logs its own.
	turns := map[string]*current{}
	running := false // a turn took message and has not ended
	for i, line := range turn.Lines(log) {
		var e event
		if json.Unmarshal([]byte(line), &e) != nil || e.RootID != "" && e.RootID != e.ID {
			continue
		}
		c := turns[e.ID]
		if c == nil {
			c = &current{}
			turns[e.ID] = c
		}
		switch e.Event {
		case "start":
			// A wakeup after Esc follows a user input too. But no step
			// came since the cut turn started.
			c.user = e.By == "USER_INPUT" && (!c.open || e.Steps != c.start.Steps)
			c.start, c.at, c.open = e, i, true
			running = running || c.user && i >= skip && holds(e.Input, message)
		case "stop":
			// A stop whose start is lost pairs with nothing.
			took := c.user && c.at >= skip && holds(c.start.Input, message)
			steered := c.open && normalize(e.Input) != normalize(c.start.Input) && holds(e.Input, message)
			c.open = false
			if i >= skip && (took || steered) {
				if e.Error != "" || e.Reason == "ERROR" {
					return turn.Reply{Text: e.Error, Failed: true}, turn.Ended
				}
				if e.Reply == nil {
					return turn.Reply{Text: noReply}, turn.Ended
				}
				return turn.Reply{Text: *e.Reply}, turn.Ended
			}
		}
	}
	if running {
		return turn.Reply{}, turn.Running
	}
	return turn.Reply{}, turn.Unseen
}

// noReply stands in for a reply the hook did not find. The turn may have
// ended on a tool call. Or agy's transcript changed its format.
const noReply = "(no reply in agy's transcript)"

// current is a conversation's last turn, as its start line tells it.
type current struct {
	start event
	at    int  // the start's line
	open  bool // no stop came since the start
	user  bool // a user's input started the turn
}

// holds reports whether input, a turn's input, has message as whole lines.
// Messages that waited share one input.
func holds(input, message string) bool {
	message = normalize(message)
	return message != "" && strings.Contains("\n"+normalize(input)+"\n", "\n"+message+"\n")
}

func normalize(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	return strings.Join(lines, "\n")
}

// event is one line of a turn log.
type event struct {
	Event  string  `json:"event"`
	ID     string  `json:"conversationId"`
	RootID string  `json:"rootConversationId"`
	Input  string  `json:"input"`
	Steps  int     `json:"steps"`
	By     string  `json:"by"`
	Reason string  `json:"reason"`
	Error  string  `json:"error"`
	Reply  *string `json:"reply"`
}
