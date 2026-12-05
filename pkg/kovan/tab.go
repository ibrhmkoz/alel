package kovan

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/boxd"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// ErrNoTab means the tab FindTab looks for is not there: its VM is gone
// or stopped, or has no such tab.
var ErrNoTab = errors.New("no tab")

// Tab is an agent's tab on a VM, as FindTab finds it. Each kovan send,
// wait and screen is a new process. So a Tab keeps no status between
// calls, and each call reads what it needs.
type Tab struct {
	block *rex.Block
}

// FindTab returns the tab labeled label on VM name. An empty label means
// the VM's only agent: its one tab that is not the shell.
func FindTab(ctx context.Context, name, label string) (*Tab, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	machines, err := boxd.List(ctx, boxd.Filter{Labels: ownLabels()})
	if err != nil {
		return nil, fmt.Errorf("list VMs: %w", err)
	}
	i := slices.IndexFunc(machines, func(m boxd.Info) bool { return m.Name == name })
	if i < 0 {
		return nil, fmt.Errorf("%w: VM %s is gone", ErrNoTab, name)
	}
	// ssh wakes a VM on standby, but not a stopped one.
	if machines[i].Status == "stopped" {
		return nil, fmt.Errorf("%w: %s is stopped: kovan up %s", ErrNoTab, name, name)
	}
	// Someone may have deleted the host. ls would put it back, so this
	// does too.
	host := rexHost(name)
	if err := rex.EnsureHost(ctx, host, endpoint(name)); err != nil {
		return nil, fmt.Errorf("add Rex host %s: %w", host, err)
	}
	sessions, err := rex.Remote(host).Sessions(ctx, rex.SessionFilter{Label: name})
	if err != nil {
		return nil, fmt.Errorf("list sessions on %s: %w", host, err)
	}
	tabs, err := tabs(ctx, name)
	if err != nil {
		return nil, err
	}
	if label == "" {
		label, err = onlyAgent(name, tabs)
		if err != nil {
			return nil, err
		}
	}
	if !slices.ContainsFunc(tabs, func(t rex.BlockInfo) bool { return t.Label == label }) {
		return nil, fmt.Errorf("%w: %s has no tab %q", ErrNoTab, name, label)
	}
	// A race can leave two sessions. The tab is in one of them.
	for _, s := range sessions {
		if b, err := s.Block(ctx, label); err == nil {
			return &Tab{block: b}, nil
		}
	}
	return nil, fmt.Errorf("%w: %s has no tab %q", ErrNoTab, name, label)
}

// shellTab is the tab every VM's session starts with.
const shellTab = "shell"

func onlyAgent(name string, tabs []rex.BlockInfo) (string, error) {
	var agents []string
	for _, t := range tabs {
		if t.Label != shellTab {
			agents = append(agents, t.Label)
		}
	}
	switch len(agents) {
	case 0:
		return "", fmt.Errorf("%w: %s has no agent: kovan run %s AGENT", ErrNoTab, name, name)
	case 1:
		return agents[0], nil
	}
	return "", fmt.Errorf("%s has agents %s: name one", name, strings.Join(agents, ", "))
}

// Send gives the agent message, as if pasted and sent with Enter. It
// waits for the agent's turn to end first. Text sent mid-turn waits in
// the terminal, and the next report would be the old turn's. Then Send
// returns once the agent reports after the message. So a Wait after it
// sees the answer, not an older report.
func (t *Tab) Send(ctx context.Context, message string) (rex.BlockInfo, error) {
	before, err := t.block.Wait(ctx, rex.Status{})
	if err != nil {
		return rex.BlockInfo{}, err
	}
	if err := t.block.Send(ctx, message); err != nil {
		return rex.BlockInfo{}, err
	}
	status, err := t.block.Next(ctx, before)
	if err != nil {
		return rex.BlockInfo{}, err
	}
	return rex.BlockInfo{Label: t.block.Label(), Status: status}, nil
}

// Wait waits until the agent is not working: done, idle, failed, or
// blocked on a question.
func (t *Tab) Wait(ctx context.Context) (rex.BlockInfo, error) {
	status, err := t.block.Wait(ctx, rex.Status{})
	if err != nil {
		return rex.BlockInfo{}, err
	}
	return rex.BlockInfo{Label: t.block.Label(), Status: status}, nil
}

// Screen returns what the tab shows, with its scrollback.
func (t *Tab) Screen(ctx context.Context) (string, error) {
	return t.block.Screen(ctx)
}
