// Package turn holds what a coding agent's turn log says about one
// message. A package that reads one agent's log returns it. A program that
// waits for replies reads it without knowing the agent.
//
// A turn log holds one event per line. The agent appends to it while it
// runs. So the last line may be torn, and only complete lines count.
package turn

import (
	"fmt"
	"strings"
)

// Lines returns the complete lines of log, without their newlines.
func Lines(log string) []string {
	lines := strings.Split(log, "\n")
	return lines[:len(lines)-1]
}

// Reply is how the turn that took a message ended. On a failed turn, Text
// is the agent's error, such as "API Error: Rate limit reached".
type Reply struct {
	Text   string
	Failed bool
}

func (r Reply) String() string {
	if r.Failed && r.Text == "" {
		return "(the turn failed)"
	}
	return r.Text
}

// Progress is how far a turn log has got with a message.
type Progress int

const (
	// Unseen means no turn shows the message yet.
	Unseen Progress = iota
	// Running means a turn took the message, or will. It has not ended.
	Running
	// Queued means the log says the message waits for a next turn. The
	// reply that comes with it is a guess, for when no next turn comes.
	Queued
	// Ended means the turn that took the message ended.
	Ended
)

func (p Progress) String() string {
	names := [...]string{"unseen", "running", "queued", "ended"}
	if p < 0 || int(p) >= len(names) {
		return fmt.Sprintf("Progress(%d)", int(p))
	}
	return names[p]
}
