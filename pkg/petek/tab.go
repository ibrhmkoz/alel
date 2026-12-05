package petek

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/ibrhmkoz/alel/pkg/boxd"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// ErrNoTab means the tab FindTab looks for is not there: its VM is gone
// or stopped, or has no such tab.
var ErrNoTab = errors.New("no tab")

// ErrStopped is why a stopped VM has no tab. An error that is
// ErrStopped is also ErrNoTab.
var ErrStopped = errors.New("stopped")

// Tab is a program's tab on a VM, as FindTab finds it. Each caller may
// be a new process. So a Tab keeps no status between calls, and each
// call reads what it needs.
type Tab struct {
	block *rex.Block
}

// FindTab returns the tab labeled label on VM name.
func FindTab(ctx context.Context, name, label string) (*Tab, error) {
	return FindTabFunc(ctx, name, func(tabs []rex.BlockInfo) (string, error) {
		return label, nil
	})
}

// FindTabFunc returns the tab that choose picks from the tabs of VM name,
// in one lookup. choose returns the tab's label, or an error to give up.
// A label no tab has is ErrNoTab.
func FindTabFunc(ctx context.Context, name string, choose func(tabs []rex.BlockInfo) (label string, err error)) (*Tab, error) {
	sessions, tabs, err := look(ctx, name)
	if err != nil {
		return nil, err
	}
	label, err := choose(slices.Clone(tabs))
	if err != nil {
		return nil, err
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

// look finds the sessions of VM name and their tabs.
func look(ctx context.Context, name string) ([]*rex.Session, []rex.BlockInfo, error) {
	if err := checkName(name); err != nil {
		return nil, nil, err
	}
	machines, err := boxd.List(ctx, boxd.Filter{Labels: ownLabels()})
	if err != nil {
		return nil, nil, fmt.Errorf("list VMs: %w", err)
	}
	i := slices.IndexFunc(machines, func(m boxd.Info) bool { return m.Name == name })
	if i < 0 {
		return nil, nil, fmt.Errorf("%w: VM %s is gone", ErrNoTab, name)
	}
	// ssh wakes a VM on standby, but not a stopped one.
	if machines[i].Status == "stopped" {
		return nil, nil, fmt.Errorf("%w: %s is %w", ErrNoTab, name, ErrStopped)
	}
	// Someone may have deleted the host. List would put it back, so this
	// does too.
	host := rexHost(name)
	if err := rex.EnsureHost(ctx, host, endpoint(name)); err != nil {
		return nil, nil, fmt.Errorf("add Rex host %s: %w", host, err)
	}
	sessions, err := rex.Remote(host).Sessions(ctx, rex.SessionFilter{Label: name})
	if err != nil {
		return nil, nil, fmt.Errorf("list sessions on %s: %w", host, err)
	}
	tabs, err := tabs(ctx, name)
	if err != nil {
		return nil, nil, err
	}
	return sessions, tabs, nil
}

// Send gives the program message, as if pasted and sent with Enter. It
// waits for the program's turn to end first. Text sent mid-turn waits in
// the terminal, and the next report would be the old turn's. Then Send
// returns once the program reports after the message. So a Wait after it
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

// Wait waits until the program is not working: done, idle, failed, or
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
