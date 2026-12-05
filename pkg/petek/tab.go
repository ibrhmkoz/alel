package petek

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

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
	block   *rex.Block
	name    string // the VM
	machine *boxd.Machine
}

// FindTab returns the tab labeled label on VM name. A VM that boxd lists
// but ssh can't reach yet, as while it boots, is waited for until ctx
// ends. Then the tab is found, or it is ErrNoTab. A VM that is gone or
// stopped is ErrNoTab at once.
func FindTab(ctx context.Context, name, label string) (*Tab, error) {
	return FindTabFunc(ctx, name, func(tabs []rex.BlockInfo) (string, error) {
		return label, nil
	})
}

// FindTabFunc returns the tab that choose picks from the tabs of VM name,
// in one lookup. choose returns the tab's label, or an error to give up.
// A label no tab has is ErrNoTab. It waits for a booting VM, as FindTab
// does.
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
			return &Tab{block: b, name: name, machine: boxd.Open(name)}, nil
		}
	}
	return nil, fmt.Errorf("%w: %s has no tab %q", ErrNoTab, name, label)
}

// vmError says why VM name has no tabs: it is gone or stopped. It is nil
// if the VM is among machines and ssh can reach it.
func vmError(machines []boxd.Info, name string) error {
	i := slices.IndexFunc(machines, func(m boxd.Info) bool { return m.Name == name })
	if i < 0 {
		return fmt.Errorf("%w: VM %s is gone", ErrNoTab, name)
	}
	// ssh wakes a VM on standby, but not a stopped one.
	if machines[i].Status == "stopped" {
		return fmt.Errorf("%w: %s is %w", ErrNoTab, name, ErrStopped)
	}
	return nil
}

// lookResult is what one try of look reads from the VM.
type lookResult struct {
	sessions []*rex.Session
	tabs     []rex.BlockInfo
}

// look finds the sessions of VM name and their tabs. A VM that boxd lists
// may not be reachable yet, as while it boots. Then look waits for it, as
// Tab.Wait does: see ride. It stops at once with ErrNoTab if the VM is
// gone or stopped.
func look(ctx context.Context, name string) ([]*rex.Session, []rex.BlockInfo, error) {
	if err := checkName(name); err != nil {
		return nil, nil, err
	}
	found, err := rideVM(ctx, name, func(ctx context.Context) (lookResult, error) {
		return lookOnce(ctx, name)
	}, listOwn, retryPause)
	if err != nil {
		return nil, nil, err
	}
	return found.sessions, found.tabs, nil
}

func listOwn(ctx context.Context) ([]boxd.Info, error) {
	return boxd.List(ctx, boxd.Filter{Labels: ownLabels()})
}

// rideVM is ride for a call on VM name that has no tab to check yet. The
// VM is gone if boxd says so, as in vmGone.
func rideVM[T any](ctx context.Context, name string, try func(context.Context) (T, error), list func(context.Context) ([]boxd.Info, error), pause time.Duration) (T, error) {
	return ride(ctx, try, func(ctx context.Context) error { return vmGone(ctx, name, list) }, pause)
}

// vmGone returns ErrNoTab if boxd says VM name is gone or stopped. It
// returns nil if the VM is there, or if boxd can't say now.
func vmGone(ctx context.Context, name string, list func(context.Context) ([]boxd.Info, error)) error {
	machines, err := list(ctx)
	if err != nil {
		return nil
	}
	return vmError(machines, name)
}

// lookOnce is one try of look.
func lookOnce(ctx context.Context, name string) (lookResult, error) {
	machines, err := listOwn(ctx)
	if err != nil {
		return lookResult{}, fmt.Errorf("list VMs: %w", err)
	}
	if err := vmError(machines, name); err != nil {
		return lookResult{}, err
	}
	// Someone may have deleted the host. List would put it back, so this
	// does too.
	host := rexHost(name)
	if err := rex.EnsureHost(ctx, host, endpoint(name)); err != nil {
		return lookResult{}, fmt.Errorf("add Rex host %s: %w", host, err)
	}
	sessions, err := rex.Remote(host).Sessions(ctx, rex.SessionFilter{Label: name})
	if err != nil {
		return lookResult{}, fmt.Errorf("list sessions on %s: %w", host, err)
	}
	tabs, err := tabs(ctx, name)
	if err != nil {
		return lookResult{}, err
	}
	return lookResult{sessions, tabs}, nil
}

// Send gives the program message, as if pasted and sent with Enter. It
// never waits, not even for the program's turn to end. So the caller can
// interrupt a busy agent, queue a message for after its turn, or call
// Wait for the answer.
//
// Each Send and Wait may be a new process. So Send keeps the time of the
// program's last report on the VM, in ~/.petek/sent/LABEL, and Wait
// reads it. Rex stamps that time on the VM. So the VM's clock is the only
// one involved, and the laptop's skew does not matter.
func (t *Tab) Send(ctx context.Context, message string) error {
	before, err := t.block.Status(ctx)
	if err != nil {
		return err
	}
	if err := t.machine.Write(ctx, sentFile(t.block.Label()), formatSent(before.UpdatedAt)); err != nil {
		return fmt.Errorf("keep send time of %s: %w", t.block.Label(), err)
	}
	return t.block.Send(ctx, message)
}

// Wait waits for a report that is not working and is newer than the
// report the last Send saw. With no Send, any report that is not working
// ends it: done, idle, failed, or blocked on a question.
//
// Known limit: Rex's status has no turn id (ADR-0005). A message queued
// while the program works can make Wait end at the end of the current
// turn. The caller waits again if the answer is not to its message.
//
// Wait rides out drops of the network: see ride.
func (t *Tab) Wait(ctx context.Context) (rex.BlockInfo, error) {
	status, err := ride(ctx, func(ctx context.Context) (rex.Status, error) {
		sent, err := t.machine.Read(ctx, sentFile(t.block.Label()))
		if err != nil {
			return rex.Status{}, err
		}
		return t.block.Wait(ctx, rex.Status{UpdatedAt: parseSent(sent)})
	}, t.gone, retryPause)
	if err != nil {
		return rex.BlockInfo{}, err
	}
	return rex.BlockInfo{Label: t.block.Label(), Status: status}, nil
}

// retryPause is how long ride rests after a failed try.
const retryPause = 2 * time.Second

// ride calls try until it works or ctx ends. A failed try ends it only
// if gone says the tab or its VM is gone. Any other failure is taken for
// a drop of the network, as when a laptop sleeps, and try runs again.
//
// This is petek's job, not Rex's: rex stays a thin reader, and only petek
// knows the VM and the tab to ask about. It does not read the error's
// text. It asks if the VM and tab still exist, which no wording of ssh
// or rex can change.
func ride[T any](ctx context.Context, try func(context.Context) (T, error), gone func(context.Context) error, pause time.Duration) (T, error) {
	for {
		value, err := try(ctx)
		if err == nil {
			return value, nil
		}
		var zero T
		if ctx.Err() != nil {
			if errors.Is(err, ctx.Err()) {
				return zero, err
			}
			return zero, fmt.Errorf("%w: last error: %w", ctx.Err(), err)
		}
		if goneErr := gone(ctx); goneErr != nil {
			return zero, goneErr
		}
		select {
		case <-ctx.Done():
			return zero, fmt.Errorf("%w: last error: %w", ctx.Err(), err)
		case <-time.After(pause):
		}
	}
}

// gone is checkTab on the real boxd and Rex.
func (t *Tab) gone(ctx context.Context) error {
	return checkTab(ctx, t.name, t.block.Label(), listOwn, func(ctx context.Context) error {
		return rex.EnsureHost(ctx, rexHost(t.name), endpoint(t.name))
	}, t.block.Exists)
}

// checkTab returns ErrNoTab if the tab, or its VM, is really gone. It
// returns nil if they are there, or if the answer can't be had now.
//
// It also puts the Rex host back. Someone may have deleted it, as look
// does. Then every call fails and nothing else would heal it. The tab is
// found by its block, not its label: a tab closed and made again with the
// same label is another tab, and this one is gone.
func checkTab(ctx context.Context, name, label string, list func(context.Context) ([]boxd.Info, error), heal func(context.Context) error, exists func(context.Context) (bool, error)) error {
	machines, err := list(ctx)
	if err != nil {
		return nil
	}
	if err := vmError(machines, name); err != nil {
		return err
	}
	if err := heal(ctx); err != nil {
		return nil
	}
	ok, err := exists(ctx)
	if err != nil {
		return nil
	}
	if !ok {
		return fmt.Errorf("%w: %s has no tab %q", ErrNoTab, name, label)
	}
	return nil
}

// sentFile is where Send keeps the time for tab label, relative to the
// home directory.
func sentFile(label string) string { return ".petek/sent/" + label }

// formatSent writes the time a report was stamped, to the nanosecond.
func formatSent(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) + "\n" }

// parseSent reads what formatSent wrote. Nothing, or text it can't read,
// is the zero time: no send.
func parseSent(content string) time.Time {
	at, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(content))
	if err != nil {
		return time.Time{}
	}
	return at
}

// Screen returns what the tab shows, with its scrollback.
func (t *Tab) Screen(ctx context.Context) (string, error) {
	return t.block.Screen(ctx)
}
