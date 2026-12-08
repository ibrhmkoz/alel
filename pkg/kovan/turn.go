package kovan

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Claude's hooks tell which turn took a message (ADR-0018). The hook
// UserPromptSubmit fires at Enter, with the id of the turn that runs then.
// A busy Claude takes the message into that turn at its next tool batch.
// With no tool batch left, the message waits for a turn of its own. That
// turn has no UserPromptSubmit.

// hookEvent is one line of a turn log.
type hookEvent struct {
	Name     string `json:"hook_event_name"`
	PromptID string `json:"prompt_id"`
	AgentID  string `json:"agent_id"`
	Prompt   string `json:"prompt"`
	Message  string `json:"last_assistant_message"`
}

func (e hookEvent) ends() bool { return e.Name == "Stop" || e.Name == "StopFailure" }

// Reply is how the turn that took a message ended.
type Reply struct {
	Text   string
	Failed bool
}

func (r Reply) String() string {
	if r.Failed {
		return "(the turn failed)"
	}
	return r.Text
}

// Progress is how far a turn log has got with a message.
type Progress int

const (
	// Unseen means no prompt holds the message yet.
	Unseen Progress = iota
	// Running means a turn took the message, or will. It has not ended.
	Running
	// Queued means the turn that ran at Enter ended with no tool batch. The
	// next turn takes the message. Its reply is a guess for when no next
	// turn comes, as when two hooks wrote out of order.
	Queued
	// Ended means the turn that took the message ended.
	Ended
)

func (p Progress) String() string {
	return [...]string{"unseen", "running", "queued", "ended"}[p]
}

// Log is a Claude tab's turn log: one hook event per line, as the hooks
// of Claude's command line write it.
type Log string

// Reply finds the end of the turn that took message. The first skip
// lines of the log were there before message was sent.
func (l Log) Reply(skip int, message string) (Reply, Progress) {
	events := l.events()
	at := -1
	for i := skip; i < len(events); i++ {
		if events[i].Name == "UserPromptSubmit" && holds(events[i].Prompt, message) {
			at = i
			break
		}
	}
	if at < 0 {
		return Reply{}, Unseen
	}
	turn := events[at].PromptID
	// A turn already running took the message only if a tool batch
	// followed it.
	taken := true
	for _, e := range events[:at] {
		if e.PromptID == turn {
			taken = false
		}
	}
	var guess Reply
	state := Running
	for _, e := range events[at+1:] {
		switch {
		case e.Name == "PostToolBatch" && e.PromptID == turn:
			taken = true
		case e.ends() && taken:
			return Reply{Text: e.Message, Failed: e.Name == "StopFailure"}, Ended
		case e.ends():
			taken = true
			guess, state = Reply{Text: e.Message, Failed: e.Name == "StopFailure"}, Queued
		}
	}
	return guess, state
}

// holds reports whether prompt is message. Claude wraps a long paste in
// a <pasted_content> tag. A wrapped prompt need only contain it.
func holds(prompt, message string) bool {
	prompt, message = strings.TrimSpace(prompt), strings.TrimSpace(message)
	if strings.HasPrefix(prompt, "<pasted_content") {
		return strings.Contains(prompt, message)
	}
	return prompt == message
}

// events reads the complete lines of the log. A line that does not
// parse keeps its place as an empty event. Subagents' events are dropped
// the same way. They are not steps of the main turn.
func (l Log) events() []hookEvent {
	events := make([]hookEvent, l.Lines())
	for i, line := range strings.SplitN(string(l), "\n", len(events)+1)[:len(events)] {
		var e hookEvent
		if json.Unmarshal([]byte(line), &e) == nil && e.AgentID == "" {
			events[i] = e
		}
	}
	return events
}

// Lines counts the complete lines of the log. A hook may be writing the
// last one.
func (l Log) Lines() int { return strings.Count(string(l), "\n") }

// Where kovan keeps a Claude tab's state, relative to the VM's home. A
// tab's label is known only once it starts. So the log is named by a
// random id, and tabLog(label) holds the id.
func turnLog(id string) string    { return ".kovan/turns/" + id + ".ndjson" }
func tabLog(label string) string  { return ".kovan/tabs/" + label }
func sentLog(label string) string { return ".kovan/sent/" + label }
func hookCommand(log string) string {
	// jq keeps the fields kovan reads and puts the event on one line. A
	// tool batch carries every tool's output, which would bloat the log.
	// Two hooks may run at once. The append takes a lock.
	return `L="$HOME/` + log + `" && mkdir -p "$(dirname "$L")" && ` +
		`jq -c '{hook_event_name, prompt_id, agent_id, prompt, last_assistant_message}' | ` +
		`flock "$L.lock" sh -c 'cat >> "$1"' sh "$L" || true`
}

// claudeHooks is the --settings value that appends each hook event to
// log. It needs jq and flock on the VM. Without them the log stays empty.
// Wait then ends on the status alone.
func claudeHooks(log string) string {
	type command struct {
		Type    string `json:"type"`
		Command string `json:"command"`
	}
	hook := []map[string]any{{"hooks": []command{{"command", hookCommand(log)}}}}
	settings := map[string]any{"hooks": map[string]any{
		"UserPromptSubmit": hook, "PostToolBatch": hook, "Stop": hook, "StopFailure": hook,
	}}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(settings)
	return strings.TrimSuffix(out.String(), "\n")
}
