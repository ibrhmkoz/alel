// Package herd runs coding agents on throwaway boxd VMs, each agent in
// its own tab of the VM's Rex session, so a laptop or a phone can watch
// it and type to it, and it keeps working while they are away.
//
// A VM named NAME is the Rex host NAME.boxd, with a session NAME in the
// repo's directory. Up and Remove are idempotent: Up on a ready VM and
// Remove on a missing one succeed and change nothing. Run starts one
// more agent each time.
package herd

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Herd holds the VM settings shared by every VM of one repo. It drives
// the boxd, rex and ssh commands on PATH.
type Herd struct {
	Snapshot string // boxd snapshot new VMs start from
	TTL      string // boxd deletes a VM this long after it was made
	Dir      string // the repo on the VM
	Files    []File // copied to each VM by Up
}

// File is copied to a VM, its Path relative to the home directory.
type File struct {
	Path, Content string
}

const hostSuffix = ".boxd"

func hostOf(name string) string { return name + hostSuffix }

// A name becomes a hostname and an argument to boxd, rex and ssh, so it
// may not start with a dash or hold anything a shell or DNS would mind.
var validName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func checkName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("bad VM name %q: lowercase letters, digits and inner dashes, at most 63", name)
	}
	return nil
}

var errNoRepo = errors.New("no snapshot or repo dir: run herd in a repo, or pass -snapshot and -dir")

// Up makes VM name ready for agents: running, reachable over ssh, with
// Files copied, a Rex host and a session in Dir.
func (h *Herd) Up(ctx context.Context, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	if h.Snapshot == "" || h.Dir == "" {
		return errNoRepo
	}
	ms, err := machines(ctx)
	if err != nil {
		return fmt.Errorf("list machines: %w", err)
	}
	if !slices.ContainsFunc(ms, func(m Machine) bool { return m.Name == name }) {
		if err := createMachine(ctx, name, h.Snapshot, h.TTL); err != nil {
			return fmt.Errorf("create %s: %w", name, err)
		}
	}
	host := hostOf(name)
	if err := sshReady(ctx, host); err != nil {
		return err
	}
	// Files go over on every Up, not just the first: the laptop's copy
	// may have changed since.
	for _, f := range h.Files {
		if err := sshWrite(ctx, host, f.Path, f.Content); err != nil {
			return fmt.Errorf("copy %s to %s: %w", f.Path, host, err)
		}
	}
	hosts, err := rexHosts(ctx)
	if err != nil {
		return fmt.Errorf("list Rex hosts: %w", err)
	}
	if !slices.Contains(hosts, host) {
		if err := rexAddHost(ctx, host); err != nil {
			return fmt.Errorf("add Rex host %s: %w", host, err)
		}
	}
	sessions, err := rexSessions(ctx, host)
	if err != nil {
		return fmt.Errorf("list sessions on %s: %w", host, err)
	}
	if !slices.Contains(sessions, name) {
		if err := rexNewSession(ctx, host, name, h.Dir); err != nil {
			return fmt.Errorf("new session on %s: %w", host, err)
		}
	}
	return nil
}

// Launch is an agent Run started.
type Launch struct {
	Host, Session string
	Pane
}

func (l Launch) String() string {
	return fmt.Sprintf("%s in %s/%s (%s)", l.Label, l.Host, l.Session, l.Block)
}

// syncRepo brings a VM made from an older snapshot up to date, so the
// agent doesn't branch off stale code. It moves only a clean default
// branch that can fast-forward: an earlier agent's branch, edits or
// commits on the same VM stay as they are.
const syncRepo = `git fetch -q origin && b=$(git symbolic-ref --short refs/remotes/origin/HEAD 2>/dev/null) && b=${b#origin/} && ` +
	`if [ "$(git branch --show-current)" = "$b" ] && [ -z "$(git status --porcelain)" ]; then git merge -q --ff-only "origin/$b" || true; fi`

// Run brings VM name Up, updates its repo, and starts agent a there in a
// new tab with task as its first message; an empty task starts it idle.
func (h *Herd) Run(ctx context.Context, name string, a Agent, task string) (Launch, error) {
	if err := h.Up(ctx, name); err != nil {
		return Launch{}, err
	}
	host := hostOf(name)
	if err := sshRun(ctx, host, h.Dir, syncRepo); err != nil {
		return Launch{}, fmt.Errorf("update repo on %s: %w", host, err)
	}
	p, err := rexStart(ctx, host, name, h.Dir, a.Name, a.argv(task))
	if err != nil {
		return Launch{}, fmt.Errorf("start %s on %s: %w", a.Name, host, err)
	}
	return Launch{Host: host, Session: name, Pane: p}, nil
}

// Remove deletes VM name and its Rex host. A VM boxd already deleted
// for its TTL leaves the host behind; Remove takes that too.
func (h *Herd) Remove(ctx context.Context, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	ms, err := machines(ctx)
	if err != nil {
		return fmt.Errorf("list machines: %w", err)
	}
	if slices.ContainsFunc(ms, func(m Machine) bool { return m.Name == name }) {
		if err := removeMachine(ctx, name); err != nil {
			return fmt.Errorf("remove %s: %w", name, err)
		}
	}
	host := hostOf(name)
	hosts, err := rexHosts(ctx)
	if err != nil {
		return fmt.Errorf("list Rex hosts: %w", err)
	}
	if slices.Contains(hosts, host) {
		if err := rexRemoveHost(ctx, host); err != nil {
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

// VM is a boxd machine and the tabs in its Rex session. Note says why
// the tabs are unknown.
type VM struct {
	Machine
	Panes []Pane
	Note  string
}

// List reports every VM, the state of each agent on it, and Rex hosts
// left without a VM. A VM that can't be reached is reported, not an
// error: the others are still worth seeing. Only running VMs with a Rex
// host are asked about their tabs: ssh would wake a stopped one, and a
// VM herd didn't make has no session to ask about.
func (h *Herd) List(ctx context.Context) (Fleet, error) {
	ms, err := machines(ctx)
	if err != nil {
		return Fleet{}, fmt.Errorf("list machines: %w", err)
	}
	hosts, err := rexHosts(ctx)
	if err != nil {
		return Fleet{}, fmt.Errorf("list Rex hosts: %w", err)
	}
	f := Fleet{VMs: make([]VM, len(ms))}
	var wg sync.WaitGroup
	for i, m := range ms {
		f.VMs[i].Machine = m
		switch {
		case m.Status != "running":
		case !slices.Contains(hosts, hostOf(m.Name)):
			f.VMs[i].Note = "no Rex host; herd up " + m.Name
		default:
			// Each VM is a few ssh round trips away; asking them one by one
			// made ls take seconds per VM.
			wg.Go(func() {
				ps, err := rexPanes(ctx, hostOf(m.Name), m.Name)
				f.VMs[i].Panes = ps
				if err != nil {
					f.VMs[i].Note = fmt.Sprintf("unreachable: %v", err)
				}
			})
		}
	}
	wg.Wait()
	for _, host := range hosts {
		name, ok := strings.CutSuffix(host, hostSuffix)
		if ok && !slices.ContainsFunc(ms, func(m Machine) bool { return m.Name == name }) {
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
		if vm.Note != "" {
			fmt.Fprintf(&b, "  %s\n", vm.Note)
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
