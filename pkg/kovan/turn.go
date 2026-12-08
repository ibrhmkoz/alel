package kovan

import (
	"bytes"
	"encoding/json"
	"path"
	"strings"
)

// Claude's hooks tell which turn took a message (ADR-0018). The hook
// UserPromptSubmit fires at Enter, with the id of the turn that runs then.
// A busy Claude takes the message into that turn at its next tool batch.
// With no tool batch left, the message waits for a turn of its own. That
// turn has no UserPromptSubmit.

// hookEvent is one line of a turn log, cut to the fields kovan reads.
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

// replyTo finds the end of the turn that took message. The first skip
// lines of log were there before message was sent.
func replyTo(log string, skip int, message string) (Reply, bool) {
	events := parseLog(log)
	want := strings.TrimSpace(message)
	at := -1
	for i := skip; i < len(events); i++ {
		if events[i].Name == "UserPromptSubmit" && strings.Contains(events[i].Prompt, want) {
			at = i
			break
		}
	}
	if at < 0 {
		return Reply{}, false
	}
	turn := events[at].PromptID
	// A turn already running took the message only if a tool batch
	// followed it. Else the next turn takes it.
	taken := true
	for _, e := range events[:at] {
		if e.PromptID == turn {
			taken = false
		}
	}
	for _, e := range events[at+1:] {
		switch {
		case e.Name == "PostToolBatch" && e.PromptID == turn:
			taken = true
		case e.ends() && taken:
			return Reply{Text: e.Message, Failed: e.Name == "StopFailure"}, true
		case e.ends():
			taken = true
		}
	}
	return Reply{}, false
}

// parseLog reads the complete lines of log. A line that does not parse
// keeps its place as an empty event. Subagents' events are dropped the
// same way, since they are not steps of the main turn.
func parseLog(log string) []hookEvent {
	events := make([]hookEvent, lines(log))
	for i, line := range strings.SplitN(log, "\n", len(events)+1)[:len(events)] {
		var e hookEvent
		if json.Unmarshal([]byte(line), &e) == nil && e.AgentID == "" {
			events[i] = e
		}
	}
	return events
}

// lines counts the complete lines of log. The hook may be writing the last.
func lines(log string) int { return strings.Count(log, "\n") }

// Where a Claude tab logs its turns, relative to the VM's home. A tab's
// label is known only once it starts. So the log is named by a random
// id, and tabLog(label) holds the id.
func turnLog(id string) string   { return ".kovan/turns/" + id + ".ndjson" }
func tabLog(label string) string { return ".kovan/tabs/" + label }
func hookCommand(log string) string {
	return `mkdir -p "$HOME/` + path.Dir(log) + `" && { tr -d '\n'; echo; } >> "$HOME/` + log + `" || true`
}

// claudeHooks is the --settings value that appends each hook event to
// log as one line. Claude sends the event on stdin. A JSON string never
// holds a raw newline. Dropping them is safe.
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
