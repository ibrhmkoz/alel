// Package herd runs coding agents on throwaway boxd VMs, each agent in
// its own tab of the VM's Rex session, so a laptop or a phone can watch
// it and type to it, and it keeps working while they are away.
//
// A VM named NAME is the Rex host NAME.boxd, with a session NAME in the
// repo's directory. Every operation is idempotent: Up on a ready VM and
// Remove on a missing one succeed and change nothing.
package herd

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/ibrhmkoz/allele/internal/boxd"
	"github.com/ibrhmkoz/allele/internal/rex"
)

// Herd holds the VM settings shared by every VM of one repo.
type Herd struct {
	Machines machines
	Mux      mux
	Shell    shell

	Snapshot string // boxd snapshot new VMs start from
	TTL      string // boxd deletes a VM this long after it was made
	Dir      string // the repo on the VM
	Files    []File // copied to each VM by Up
}

// File is copied to a VM, its Path relative to the home directory.
type File struct {
	Path, Content string
}

type machines interface {
	List(ctx context.Context) ([]boxd.Machine, error)
	Create(ctx context.Context, name, snapshot, ttl string) error
	Remove(ctx context.Context, name string) error
}

type mux interface {
	Hosts(ctx context.Context) ([]string, error)
	AddHost(ctx context.Context, label string) error
	RemoveHost(ctx context.Context, label string) error
	Sessions(ctx context.Context, host string) ([]string, error)
	NewSession(ctx context.Context, host, name, dir string) error
	Start(ctx context.Context, host, session, dir, label string, argv []string) (rex.Pane, error)
	Panes(ctx context.Context, host, session string) ([]rex.Pane, error)
}

type shell interface {
	Ready(ctx context.Context, host string) error
	Run(ctx context.Context, host, script string) error
	Write(ctx context.Context, host, path, content string) error
}

const hostSuffix = ".boxd"

func hostOf(name string) string { return name + hostSuffix }

// Up makes VM name ready for agents: running, reachable over ssh, with
// Files copied, a Rex host and a session in Dir.
func (h *Herd) Up(ctx context.Context, name string) error {
	ms, err := h.Machines.List(ctx)
	if err != nil {
		return fmt.Errorf("list machines: %w", err)
	}
	if !slices.ContainsFunc(ms, func(m boxd.Machine) bool { return m.Name == name }) {
		if err := h.Machines.Create(ctx, name, h.Snapshot, h.TTL); err != nil {
			return fmt.Errorf("create %s: %w", name, err)
		}
	}
	host := hostOf(name)
	if err := h.Shell.Ready(ctx, host); err != nil {
		return err
	}
	// Files go over on every Up, not just the first: the laptop's copy
	// may have changed since.
	for _, f := range h.Files {
		if err := h.Shell.Write(ctx, host, f.Path, f.Content); err != nil {
			return fmt.Errorf("copy %s to %s: %w", f.Path, host, err)
		}
	}
	hosts, err := h.Mux.Hosts(ctx)
	if err != nil {
		return fmt.Errorf("list Rex hosts: %w", err)
	}
	if !slices.Contains(hosts, host) {
		if err := h.Mux.AddHost(ctx, host); err != nil {
			return fmt.Errorf("add Rex host %s: %w", host, err)
		}
	}
	sessions, err := h.Mux.Sessions(ctx, host)
	if err != nil {
		return fmt.Errorf("list sessions on %s: %w", host, err)
	}
	if !slices.Contains(sessions, name) {
		if err := h.Mux.NewSession(ctx, host, name, h.Dir); err != nil {
			return fmt.Errorf("new session on %s: %w", host, err)
		}
	}
	return nil
}

// Launch is an agent Run started.
type Launch struct {
	Host, Session string
	rex.Pane
}

func (l Launch) String() string {
	return fmt.Sprintf("%s in %s/%s (%s)", l.Label, l.Host, l.Session, l.Block)
}

// syncRepo brings a VM made from an older snapshot up to date, so the
// agent doesn't branch off stale code. It moves only a clean main: an
// earlier agent's branch or edits on the same VM stay as they are.
const syncRepo = `git fetch -q origin && if [ "$(git branch --show-current)" = main ] && [ -z "$(git status --porcelain)" ]; then git merge -q --ff-only origin/main; fi`

// Run brings VM name Up, updates its repo, and starts agent a there in a
// new tab with task as its first message; an empty task starts it idle.
func (h *Herd) Run(ctx context.Context, name string, a Agent, task string) (Launch, error) {
	if err := h.Up(ctx, name); err != nil {
		return Launch{}, err
	}
	host := hostOf(name)
	if err := h.Shell.Run(ctx, host, "cd "+quote(h.Dir)+" && "+syncRepo); err != nil {
		return Launch{}, fmt.Errorf("update repo on %s: %w", host, err)
	}
	p, err := h.Mux.Start(ctx, host, name, h.Dir, a.Name, a.argv(task))
	if err != nil {
		return Launch{}, fmt.Errorf("start %s on %s: %w", a.Name, host, err)
	}
	return Launch{Host: host, Session: name, Pane: p}, nil
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Remove deletes VM name and its Rex host. A VM boxd already deleted
// for its TTL leaves the host behind; Remove takes that too.
func (h *Herd) Remove(ctx context.Context, name string) error {
	ms, err := h.Machines.List(ctx)
	if err != nil {
		return fmt.Errorf("list machines: %w", err)
	}
	if slices.ContainsFunc(ms, func(m boxd.Machine) bool { return m.Name == name }) {
		if err := h.Machines.Remove(ctx, name); err != nil {
			return fmt.Errorf("remove %s: %w", name, err)
		}
	}
	host := hostOf(name)
	hosts, err := h.Mux.Hosts(ctx)
	if err != nil {
		return fmt.Errorf("list Rex hosts: %w", err)
	}
	if slices.Contains(hosts, host) {
		if err := h.Mux.RemoveHost(ctx, host); err != nil {
			return fmt.Errorf("remove Rex host %s: %w", host, err)
		}
	}
	return nil
}

// Fleet is what List found: each VM with its agents, and the Rex hosts
// whose VMs are gone.
type Fleet struct {
	VMs     []VM
	Orphans []string
}

// VM is a boxd machine and the tabs in its Rex session. Err says why
// the tabs are unknown.
type VM struct {
	boxd.Machine
	Panes []rex.Pane
	Err   error
}

// List reports every VM, the state of each agent on it, and Rex hosts
// left without a VM. A VM that can't be reached is reported, not an
// error: the others are still worth seeing.
func (h *Herd) List(ctx context.Context) (Fleet, error) {
	ms, err := h.Machines.List(ctx)
	if err != nil {
		return Fleet{}, fmt.Errorf("list machines: %w", err)
	}
	hosts, err := h.Mux.Hosts(ctx)
	if err != nil {
		return Fleet{}, fmt.Errorf("list Rex hosts: %w", err)
	}
	var f Fleet
	for _, m := range ms {
		ps, err := h.Mux.Panes(ctx, hostOf(m.Name), m.Name)
		f.VMs = append(f.VMs, VM{Machine: m, Panes: ps, Err: err})
	}
	for _, host := range hosts {
		name, ok := strings.CutSuffix(host, hostSuffix)
		if ok && !slices.ContainsFunc(ms, func(m boxd.Machine) bool { return m.Name == name }) {
			f.Orphans = append(f.Orphans, host)
		}
	}
	return f, nil
}

func (f Fleet) String() string {
	if len(f.VMs) == 0 && len(f.Orphans) == 0 {
		return "no VMs\n"
	}
	var b strings.Builder
	name, status := 0, 0
	for _, vm := range f.VMs {
		name, status = max(name, len(vm.Name)), max(status, len(vm.Status))
	}
	for _, vm := range f.VMs {
		fmt.Fprintf(&b, "%-*s  %-*s  ttl %s\n", name, vm.Name, status, vm.Status, vm.TTL)
		if vm.Err != nil {
			fmt.Fprintf(&b, "  unreachable: %v\n", vm.Err)
			continue
		}
		label := 0
		for _, p := range vm.Panes {
			label = max(label, len(p.Label))
		}
		for _, p := range vm.Panes {
			state := p.Status.State
			if state == "" {
				state = "-"
			}
			line := fmt.Sprintf("  %-*s  %-7s  %s", label, p.Label, state, p.Status.Msg)
			b.WriteString(strings.TrimRight(line, " "))
			b.WriteByte('\n')
		}
	}
	for _, host := range f.Orphans {
		fmt.Fprintf(&b, "%s: Rex host without a VM; herd rm %s\n", host, strings.TrimSuffix(host, hostSuffix))
	}
	return b.String()
}
