package herd

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Tab is a program in a tab of a VM's Rex session: a coding agent, or
// the session's first shell. Anyone on the session (a laptop, a phone)
// sees it and can type to it too.
//
// The methods block until done and honor ctx, and leave nothing running
// behind; to work with several tabs at once, call them from your own
// goroutines, as in errgroup.
type Tab struct {
	host, session, block, label string
	status                      status // as of the last call that read it
	// sent is when the program last reported before the latest Send (or
	// zero after Start): Wait waits for a report after it.
	sent time.Time
}

// Wait blocks until the program finishes the turn the latest Start or
// Send began: until it reports any state but working, after that
// Start or Send. It reads what the program reports by Rex's Program
// Status Protocol, which Claude Code and agy send; for a program that
// sends none, Wait returns when ctx ends. A finished turn returns at
// once, so Wait can be called again.
func (t *Tab) Wait(ctx context.Context) error {
	// Rex has no stream of status changes yet, so Wait polls; a second
	// is well below an agent's turn.
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		st, err := rexStatus(ctx, t.host, t.block)
		// A deadline that ends rex mid-call kills it; the caller asked for
		// the deadline, not "signal: killed".
		if ctx.Err() != nil {
			return fmt.Errorf("%s on %s: %w", t.label, t.host, ctx.Err())
		}
		if err != nil {
			return fmt.Errorf("%s on %s: %w", t.label, t.host, err)
		}
		t.status = st
		if st.State != "" && st.State != "working" && st.UpdatedAt.After(t.sent) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s on %s: %w", t.label, t.host, ctx.Err())
		case <-tick.C:
		}
	}
}

// Send types text into the tab as one paste and presses Enter: a
// message to an agent, a line to a shell. Text with newlines stays one
// message.
func (t *Tab) Send(ctx context.Context, text string) error {
	st, err := rexStatus(ctx, t.host, t.block)
	if err != nil {
		return fmt.Errorf("%s on %s: %w", t.label, t.host, err)
	}
	t.status, t.sent = st, st.UpdatedAt
	if err := rexPaste(ctx, t.host, t.session, t.block, text); err != nil {
		return fmt.Errorf("send to %s on %s: %w", t.label, t.host, err)
	}
	if err := rexKey(ctx, t.host, t.block, "enter"); err != nil {
		return fmt.Errorf("send to %s on %s: %w", t.label, t.host, err)
	}
	return nil
}

// Screen returns what the tab shows, with its scrollback.
func (t *Tab) Screen(ctx context.Context) (string, error) {
	out, err := rexCapture(ctx, t.host, t.block)
	if err != nil {
		return "", fmt.Errorf("%s on %s: %w", t.label, t.host, err)
	}
	return out, nil
}

// String is the tab's label, its program's state ("-" if it sent none)
// and message, as of the last call that read them.
func (t *Tab) String() string {
	state := t.status.State
	if state == "" {
		state = "-"
	}
	return strings.TrimRight(fmt.Sprintf("%s  %-7s  %s", t.label, state, t.status.Msg), " ")
}

// Claude is the command line that starts Claude Code with task as its
// first message, or idle if task is empty. The VM is throwaway, so it
// skips permission prompts: nobody may be watching to answer them. The
// task goes after --, so one starting with a dash is not an option.
func Claude(task string) []string {
	argv := []string{"claude", "--permission-mode", "bypassPermissions"}
	if task != "" {
		argv = append(argv, "--", task)
	}
	return argv
}

// Agy is the command line that starts agy (Gemini) with task as its
// first message, or idle if task is empty, skipping permission prompts
// as Claude does.
func Agy(task string) []string {
	argv := []string{"agy", "--dangerously-skip-permissions"}
	if task != "" {
		argv = append(argv, "-i", task)
	}
	return argv
}
