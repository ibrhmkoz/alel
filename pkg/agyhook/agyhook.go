// Package agyhook runs agy with a log of its turns, kept by its hooks. It
// reads from the log the reply to a message, even one that waited behind
// a busy turn (ADR-0020).
//
// agy fires no hook when a message is submitted. Each hook carries
// lastUserInput instead: the input of the turn's last user message. A busy
// agy queues a message until the turn ends, tool calls or not. Messages
// that wait start the next turn together, joined by newlines. With Send
// Immediately, a message joins the running turn, and lastUserInput turns
// to it.
package agyhook

import (
	"encoding/json"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/turn"
)

// Agent is agy as kovan or any other program runs it. Its zero value is
// ready to use.
type Agent struct{}

// Command is the command line that starts agy on task. It skips
// permission prompts, because nobody may be watching to answer them. With
// a log, a path relative to the home directory, the hooks Files installs
// append agy's turns to that file.
func (Agent) Command(task, log string) []string {
	var argv []string
	if log != "" {
		argv = []string{"env", logVar + "=" + log}
	}
	// A shared agy server would run the hooks with its own environment.
	// They would not see the log's path.
	argv = append(argv, "agy", "--dangerously-skip-permissions", "--no-server")
	if task != "" {
		argv = append(argv, "-i", task)
	}
	return argv
}

const logVar = "AGYHOOK_LOG"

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
	`if [ -n "$` + logVar + `" ]; then ` +
	// A later model call of a turn reads no transcript. agy waits for its
	// hooks.
	`t=$(printf '%s' "$in" | jq -r 'select(.hookEventName == "Stop" or (.invocationNum // 0) == 0) | "+" + (.transcriptPath // "")'); ` +
	`if [ -n "$t" ]; then ` +
	`L="$HOME/$` + logVar + `" && mkdir -p "$(dirname "$L")" && ` +
	// tac would join a last line that has no newline to the one before.
	`{ printf '%s' "$in" | jq -c .; { cat "${t#+}" 2>/dev/null; echo; } | tac; } | jq -nRc '` + hookProgram + `' | ` +
	// Two hooks may run at once. The append takes a lock.
	`flock "$L.lock" sh -c 'cat >> "$1"' sh "$L"; ` +
	`fi; fi; echo '{}'`

const hookProgram = `def steps: inputs | fromjson?;` +
	` (input | fromjson) as $e` +
	` | {event: (if $e.hookEventName == "Stop" then "stop" else "start" end),` +
	` conversationId: $e.conversationId, rootConversationId: ($e.rootConversationId // ""), input: ($e.lastUserInput // "")}` +
	// A stop notes the last answer after the last user input. The scan
	// stops at that input. So a failed user's turn takes no older answer.
	// reason is for people who read the log.
	` + if $e.hookEventName == "Stop" then` +
	` {reason: ($e.terminationReason // ""), error: ($e.error // "")}` +
	` + ((first(steps | select(.type == "USER_INPUT" or (.type == "PLANNER_RESPONSE" and (.content // "") != ""))) // {})` +
	` | if .type == "PLANNER_RESPONSE" then {reply: .content} else {} end)` +
	// A start notes the type of the step before the turn. It is USER_INPUT
	// for a user's turn, and something else for a wakeup.
	` else ($e.initialNumSteps // 0) as $n` +
	` | {steps: $n, by: ((first(steps | select(.step_index == $n - 1)) // {}).type // "")} end`

// Reply finds in log, the text of a turn log, the end of the turn that
// took message. The first skip lines of log were there before message was
// sent. A turn took message if a user's input that holds it started the
// turn. It took it too if its input turned to one that holds it. agy's
// Reply is never turn.Queued. Each stop names its turn's input.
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
			c = &current{at: -1}
			turns[e.ID] = c
		}
		switch e.Event {
		case "start":
			// A wakeup after Esc follows a user input too. But no step
			// came since the cut turn started.
			c.user = e.By == "USER_INPUT" && (c.at < 0 || e.Steps != c.start.Steps)
			c.start, c.at = e, i
			running = running || c.user && i >= skip && holds(e.Input, message)
		case "stop":
			took := c.user && c.at >= skip && holds(c.start.Input, message)
			steered := e.Input != c.start.Input && holds(e.Input, message)
			if i >= skip && (took || steered) {
				if e.Error != "" {
					return turn.Reply{Text: e.Error, Failed: true}, turn.Ended
				}
				return turn.Reply{Text: e.Reply}, turn.Ended
			}
		}
	}
	if running {
		return turn.Reply{}, turn.Running
	}
	return turn.Reply{}, turn.Unseen
}

// current is a conversation's last turn, as its start line tells it.
type current struct {
	start event
	at    int  // the start's line, or -1 before any start
	user  bool // a user's input started the turn
}

// holds reports whether input, a turn's input, has message as whole lines.
// Messages that waited share one input, joined by newlines.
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
	Event  string `json:"event"`
	ID     string `json:"conversationId"`
	RootID string `json:"rootConversationId"`
	Input  string `json:"input"`
	Steps  int    `json:"steps"`
	By     string `json:"by"`
	Error  string `json:"error"`
	Reply  string `json:"reply"`
}
