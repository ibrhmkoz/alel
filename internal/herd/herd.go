// Package herd runs coding agents on throwaway boxd VMs, each agent in
// its own tab of the VM's Rex session, so a laptop or a phone can watch
// it and type to it, and it keeps working while they are away.
//
// A Herd is the collection of one repo's VMs: Up gives a ready VM,
// Remove takes it away, List shows them all. A VM named NAME is the Rex
// host NAME.boxd, with a session NAME in the repo's directory. Up and
// Remove are idempotent: Up on a ready VM and Remove on a missing one
// succeed and change nothing.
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
	TTL      string // boxd deletes a VM this long after it was made; DefaultTTL if empty
	Dir      string // the repo on the VM
	Files    []File // copied to each VM by Up
}

// DefaultTTL keeps a forgotten VM a week.
const DefaultTTL = "7d"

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

// Up makes VM name ready for agents and returns it: running, reachable
// over ssh, with Files copied, a Rex host and a session in Dir.
func (h *Herd) Up(ctx context.Context, name string) (*VM, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	if h.Snapshot == "" || h.Dir == "" {
		return nil, errNoRepo
	}
	ttl := h.TTL
	if ttl == "" {
		ttl = DefaultTTL
	}
	ms, err := machines(ctx)
	if err != nil {
		return nil, fmt.Errorf("list machines: %w", err)
	}
	if !slices.ContainsFunc(ms, func(m Machine) bool { return m.Name == name }) {
		if err := createMachine(ctx, name, h.Snapshot, ttl); err != nil {
			return nil, fmt.Errorf("create %s: %w", name, err)
		}
	}
	vm := &VM{name: name, dir: h.Dir}
	if err := sshReady(ctx, vm.Host()); err != nil {
		return nil, err
	}
	// Files go over on every Up, not just the first: the laptop's copy
	// may have changed since.
	for _, f := range h.Files {
		if err := vm.Write(ctx, f.Path, f.Content); err != nil {
			return nil, err
		}
	}
	hosts, err := rexHosts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list Rex hosts: %w", err)
	}
	if !slices.Contains(hosts, vm.Host()) {
		if err := rexAddHost(ctx, vm.Host()); err != nil {
			return nil, fmt.Errorf("add Rex host %s: %w", vm.Host(), err)
		}
	}
	sessions, err := rexSessions(ctx, vm.Host())
	if err != nil {
		return nil, fmt.Errorf("list sessions on %s: %w", vm.Host(), err)
	}
	if !slices.Contains(sessions, name) {
		if err := rexNewSession(ctx, vm.Host(), name, h.Dir); err != nil {
			return nil, fmt.Errorf("new session on %s: %w", vm.Host(), err)
		}
	}
	return vm, nil
}

// VM is a ready VM, as Up returns it.
type VM struct {
	name, dir string
}

// Host is the VM's Rex host and ssh alias.
func (v *VM) Host() string { return hostOf(v.name) }

// String says where the VM's agents are: its Rex host and session.
func (v *VM) String() string { return v.Host() + "/" + v.name }

// Run runs script in the repo, in a login shell, and returns its stdout.
func (v *VM) Run(ctx context.Context, script string) (string, error) {
	out, err := sshRun(ctx, v.Host(), v.dir, script)
	if err != nil {
		return out, fmt.Errorf("on %s: %w", v.Host(), err)
	}
	return out, nil
}

// Write puts content in file path, relative to the home directory.
func (v *VM) Write(ctx context.Context, path, content string) error {
	if err := sshWrite(ctx, v.Host(), path, content); err != nil {
		return fmt.Errorf("copy %s to %s: %w", path, v.Host(), err)
	}
	return nil
}

// Panes lists the tabs in the VM's Rex session, each with its program's
// status.
func (v *VM) Panes(ctx context.Context) (Panes, error) {
	return rexPanes(ctx, v.Host(), v.name)
}

// syncRepo brings a VM made from an older snapshot up to date, so the
// agent doesn't branch off stale code. It moves only a clean default
// branch that can fast-forward: an earlier agent's branch, edits or
// commits on the same VM stay as they are.
// A clone without origin/HEAD (git init and remote add) has no default
// branch to move, so it only fetches.
const syncRepo = `git fetch -q origin && if b=$(git symbolic-ref --short refs/remotes/origin/HEAD 2>/dev/null); then b=${b#origin/}; ` +
	`if [ "$(git branch --show-current)" = "$b" ] && [ -z "$(git status --porcelain)" ]; then git merge -q --ff-only "origin/$b" || true; fi; fi`

// Start updates the repo and starts agent a in a new tab, with task as
// its first message; an empty task starts it idle. Each call starts one
// more agent.
func (v *VM) Start(ctx context.Context, a Agent, task string) (Pane, error) {
	if _, err := v.Run(ctx, syncRepo); err != nil {
		return Pane{}, fmt.Errorf("update repo: %w", err)
	}
	p, err := rexStart(ctx, v.Host(), v.name, v.dir, a.Name, a.argv(task))
	if err != nil {
		return Pane{}, fmt.Errorf("start %s on %s: %w", a.Name, v.Host(), err)
	}
	return p, nil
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

// Fleet is what List found, for people to read: each machine with its
// agents, and the Rex hosts whose VMs are gone.
type Fleet struct {
	Entries []Entry
	Orphans []string
}

// Entry is a boxd machine and the tabs in its Rex session. Note says
// why the tabs are unknown.
type Entry struct {
	Machine
	Panes Panes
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
	f := Fleet{Entries: make([]Entry, len(ms))}
	var wg sync.WaitGroup
	for i, m := range ms {
		f.Entries[i].Machine = m
		switch {
		case m.Status != "running":
		case !slices.Contains(hosts, hostOf(m.Name)):
			f.Entries[i].Note = "no Rex host; herd up " + m.Name
		default:
			// Each VM is a few ssh round trips away; asking them one by one
			// made ls take seconds per VM.
			wg.Go(func() {
				ps, err := rexPanes(ctx, hostOf(m.Name), m.Name)
				f.Entries[i].Panes = ps
				if err != nil {
					f.Entries[i].Note = fmt.Sprintf("unreachable: %v", err)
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
	if len(f.Entries) == 0 && len(f.Orphans) == 0 {
		return "no VMs\n"
	}
	var b strings.Builder
	name, status := 0, 0
	for _, e := range f.Entries {
		name, status = max(name, len(e.Name)), max(status, len(e.Status))
	}
	for _, e := range f.Entries {
		fmt.Fprintf(&b, "%-*s  %-*s  ttl %s\n", name, e.Name, status, e.Status, e.TTL)
		if e.Note != "" {
			fmt.Fprintf(&b, "  %s\n", e.Note)
			continue
		}
		for line := range strings.Lines(e.Panes.String()) {
			b.WriteString("  " + line)
		}
	}
	for _, host := range f.Orphans {
		fmt.Fprintf(&b, "%s: Rex host without a VM; herd rm %s\n", host, strings.TrimSuffix(host, hostSuffix))
	}
	return b.String()
}

// Panes are the tabs of a VM's Rex session.
type Panes []Pane

// String prints a line per tab: its label, its program's state ("-" if
// it sent none) and message.
func (ps Panes) String() string {
	label := 0
	for _, p := range ps {
		label = max(label, len(p.Label))
	}
	var b strings.Builder
	for _, p := range ps {
		state := p.Status.State
		if state == "" {
			state = "-"
		}
		line := fmt.Sprintf("%-*s  %-7s  %s", label, p.Label, state, p.Status.Msg)
		b.WriteString(strings.TrimRight(line, " "))
		b.WriteByte('\n')
	}
	return b.String()
}
