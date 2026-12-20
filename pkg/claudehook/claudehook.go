// Package claudehook runs Claude Code with a log of its turns, kept by its
// hooks. It reads from the log the reply to a message, even one that waited
// behind a busy turn (ADR-0018).
//
// Claude Code fires UserPromptSubmit when a message is submitted, busy or
// not. A busy Claude takes the message into the running turn at its next
// tool batch. If the turn ends first, the message starts the next turn.
// That turn has no UserPromptSubmit of its own.
package claudehook

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/turn"
)

// Agent is Claude Code as kovan or any other program runs it. Its zero
// value is ready to use.
type Agent struct{}

// Command is the command line that starts Claude Code on task. It skips
// permission prompts, because nobody may be watching to answer them. The
// task goes after --. A dash at its start is not an option. With a log,
// Claude appends its hook events to that file. See Settings.
func (Agent) Command(task, log string) []string {
	argv := []string{"claude", "--permission-mode", "bypassPermissions"}
	if log != "" {
		argv = append(argv, "--settings", Settings(log))
	}
	if task != "" {
		argv = append(argv, "--", task)
	}
	return argv
}

// Files is nil. Claude Code takes its hooks on the command line.
func (Agent) Files() map[string]string { return nil }

// Settings is the value of claude's --settings flag that appends each
// hook event to file. file is a plain path relative to the home directory.
// The shell reads quotes or a $ in it. The hooks need jq and flock.
// Without them the log stays empty.
func Settings(file string) string {
	type command struct {
		Type    string `json:"type"`
		Command string `json:"command"`
	}
	hook := []map[string]any{{"hooks": []command{{"command", hookCommand(file)}}}}
	settings := map[string]any{"hooks": map[string]any{
		"UserPromptSubmit": hook, "PostToolBatch": hook, "Stop": hook, "StopFailure": hook,
	}}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(settings)
	return strings.TrimSuffix(out.String(), "\n")
}

func hookCommand(file string) string {
	// jq keeps the fields Reply reads, and prompt_id for people who read the
	// log. It puts the event on one line. A tool batch carries every
	// tool's output, which would bloat the log.
	// Two hooks may run at once. The append takes a lock.
	return `L="$HOME/` + file + `" && mkdir -p "$(dirname "$L")" && ` +
		`jq -c '{hook_event_name, prompt_id, agent_id, prompt, last_assistant_message}' | ` +
		`flock "$L.lock" sh -c 'cat >> "$1"' sh "$L" || true`
}

// Reply finds in log, the text of a turn log, the end of the turn that
// took message. The first skip lines of log were there before message was
// sent. Reply replays Claude Code's queue from the first line. So it knows
// if a turn ran when message came, even a turn that has no event yet.
// Messages that wait out a turn all go into the next turn together. The
// reply that comes with turn.Queued is the reply of the turn the message
// waited out. That is a guess for when no next turn comes. It happens when
// two hooks wrote out of order, or after Esc.
func (Agent) Reply(log string, skip int, message string) (turn.Reply, turn.Progress) {
	running := false // a turn runs
	queued := false  // messages wait for the turn to end
	seen := false    // a prompt holds message
	waits := false   // message is one of the queued
	moved := false   // message waited out a turn
	var guess turn.Reply
	for i, e := range events(log) {
		switch e.Name {
		case "UserPromptSubmit":
			ours := !seen && i >= skip && holds(e.Prompt, message)
			seen = seen || ours
			if running {
				queued = true
				waits = waits || ours
			}
			running = true
		case "PostToolBatch":
			running, queued, waits = true, false, false
		case "Stop", "StopFailure":
			reply := turn.Reply{Text: e.Message, Failed: e.Name == "StopFailure"} //alel:ignore only Stop and StopFailure get here
			if seen && !waits {
				return reply, turn.Ended
			}
			if waits {
				moved, guess = true, reply
			}
			running, queued, waits = queued, false, false
		}
	}
	switch {
	case moved:
		return guess, turn.Queued
	case seen:
		return turn.Reply{}, turn.Running
	}
	return turn.Reply{}, turn.Unseen
}

// holds reports whether prompt is message. Claude wraps a long paste in a
// <pasted_content> tag. A wrapped prompt need only contain it.
func holds(prompt, message string) bool {
	prompt, message = strings.TrimSpace(prompt), strings.TrimSpace(message)
	if strings.HasPrefix(prompt, "<pasted_content") {
		return strings.Contains(prompt, message)
	}
	return prompt == message
}

// event is one line of a turn log.
type event struct {
	Name    string `json:"hook_event_name"`
	AgentID string `json:"agent_id"`
	Prompt  string `json:"prompt"`
	Message string `json:"last_assistant_message"`
}

// events reads the complete lines of the log. A line that does not parse
// keeps its place as an empty event. Subagents' events are dropped the
// same way. They are not steps of the main turn.
func events(log string) []event {
	lines := turn.Lines(log)
	events := make([]event, len(lines))
	for i, line := range lines {
		var e event
		if json.Unmarshal([]byte(line), &e) == nil && e.AgentID == "" {
			events[i] = e
		}
	}
	return events
}
