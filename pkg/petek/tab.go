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

// ErrNoTab means FindTab found no such tab. The VM may be gone or
// stopped.
var ErrNoTab = errors.New("no tab")

// ErrStopped is why a stopped VM has no tab. Such an error is also
// ErrNoTab.
var ErrStopped = errors.New("stopped")

// Tab is a program's tab on a VM. Each caller may be a new process. A Tab
// keeps no status between calls.
type Tab struct {
	block   *rex.Block
	name    string
	machine *boxd.Machine
}

// FindTab returns the tab labeled label on VM name. It waits until ctx
// ends for a VM that boxd lists but ssh can't reach yet, as while it
// boots. A VM that is gone or stopped is ErrNoTab at once.
func FindTab(ctx context.Context, name, label string) (*Tab, error) {
	return FindTabFunc(ctx, name, func(tabs []rex.BlockInfo) (string, error) {
		return label, nil
	})
}

// FindTabFunc returns the tab that choose picks from the tabs of VM name,
// in one lookup. choose returns a label, or an error to give up. A label
// no tab has is ErrNoTab. It waits like FindTab.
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

// vmError says why VM name has no tabs. It is nil if the VM is among
// machines and not stopped.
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

type lookResult struct {
	sessions []*rex.Session
	tabs     []rex.BlockInfo
}

// look finds the sessions of VM name and their tabs. It waits for a
// booting VM, as Tab.Wait does. See ride.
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

func rideVM[T any](ctx context.Context, name string, try func(context.Context) (T, error), list func(context.Context) ([]boxd.Info, error), pause time.Duration) (T, error) {
	return ride(ctx, try, func(ctx context.Context) error { return vmGone(ctx, name, list) }, pause)
}

// Returns nil when boxd fails so ride retries.
func vmGone(ctx context.Context, name string, list func(context.Context) ([]boxd.Info, error)) error {
	machines, err := list(ctx)
	if err != nil {
		return nil
	}
	return vmError(machines, name)
}

func lookOnce(ctx context.Context, name string) (lookResult, error) {
	machines, err := listOwn(ctx)
	if err != nil {
		return lookResult{}, fmt.Errorf("list VMs: %w", err)
	}
	if err := vmError(machines, name); err != nil {
		return lookResult{}, err
	}
	// Someone may have deleted the host. List puts it back, and so does
	// look.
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
// never waits, not even for the program's turn to end. The caller can
// interrupt a busy agent, queue a message, or call Wait for the answer.
//
// Each Send and Wait may be a new process. Send keeps the time of the
// program's last report in ~/.petek/sent/LABEL on the VM. Wait reads it.
// Rex stamps that time on the VM. The laptop's clock skew does not matter.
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
// Rex's status has no turn id (ADR-0005). A message queued while the
// program works can make Wait end at the end of the current turn. The
// caller waits again if the answer is not to its message.
//
// Wait rides out network drops. See ride.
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

const retryPause = 2 * time.Second

// ride calls try until it works or ctx ends. Only gone ends it early.
// Any other failure counts as a network drop, as when a laptop sleeps.
// ride never reads error text. It asks if the VM and tab still exist,
// which no wording of ssh or rex changes. Only petek knows which to ask.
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

func (t *Tab) gone(ctx context.Context) error {
	return checkTab(ctx, t.name, t.block.Label(), listOwn, func(ctx context.Context) error {
		return rex.EnsureHost(ctx, rexHost(t.name), endpoint(t.name))
	}, t.block.Exists)
}

// checkTab returns ErrNoTab if the tab or its VM is really gone. It
// returns nil if they are there or the answer is unknown. It also puts
// back a deleted Rex host, as look does. It finds the tab by its block,
// not its label, as a tab closed and made again is another tab.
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

func sentFile(label string) string { return ".petek/sent/" + label }

func formatSent(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) + "\n" }

// parseSent reads what formatSent wrote. Empty or unreadable text is the
// zero time, which means no send.
func parseSent(content string) time.Time {
	at, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(content))
	if err != nil {
		return time.Time{}
	}
	return at
}

// ReadFile returns file on VM name, an absolute path or one relative to
// the home directory, as Write takes it. It does not start the VM or
// copy anything to it. It waits like FindTab for a VM that is booting or
// out of reach. A VM that is gone or stopped is ErrNoTab at once. A
// missing file is os.ErrNotExist. A directory or an unreadable file
// fails at once, with no retry.
func ReadFile(ctx context.Context, name, file string) (string, error) {
	if err := checkName(name); err != nil {
		return "", err
	}
	machine := boxd.Open(name)
	// What the VM says about the file is an answer, not a drop. It comes
	// back as a value so ride does not retry it.
	type result struct {
		content string
		answer  error
	}
	got, err := rideVM(ctx, name, func(ctx context.Context) (result, error) {
		content, err := machine.ReadFile(ctx, file)
		if boxd.IsAnswer(err) {
			return result{answer: err}, nil
		}
		return result{content: content}, err
	}, listOwn, retryPause)
	if err != nil {
		return "", err
	}
	return got.content, got.answer
}

// WriteFile puts content in file on VM name, a path relative to the home
// directory. A reader never sees half of it. It tries once, as Send does.
func WriteFile(ctx context.Context, name, file, content string) error {
	if err := checkName(name); err != nil {
		return err
	}
	return boxd.Open(name).Write(ctx, file, content)
}

// Label is the tab's name in the Rex session, such as claude or claude-2.
func (t *Tab) Label() string { return t.block.Label() }

// Status returns the program's last report now. It rides out network
// drops like Wait.
func (t *Tab) Status(ctx context.Context) (rex.Status, error) {
	return ride(ctx, t.block.Status, t.gone, retryPause)
}

// Screen returns what the tab shows, with its scrollback.
func (t *Tab) Screen(ctx context.Context) (string, error) {
	return t.block.Screen(ctx)
}
