// Package kovan runs coding agents on throwaway boxd VMs, each agent in
// its own tab of the VM's Rex session, so a laptop or a phone can watch
// it and type to it, and it keeps working while they are away.
//
// A Kovan is the collection of one repo's VMs: Up gives a ready VM,
// Remove takes it away, List shows them all. A VM is a boxd machine
// (package boxd) and a Rex session named as the machine on the Rex host
// NAME.kovan (package rex), which reaches the machine over ssh. Up and Remove are idempotent: Up on a ready
// VM and Remove on a missing one succeed and change nothing.
package kovan

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/ibrhmkoz/alel/pkg/boxd"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// Kovan holds the VM settings shared by every VM of one repo.
type Kovan struct {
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

// A name becomes a hostname and an argument to boxd, rex and ssh, so it
// may not start with a dash or hold anything a shell or DNS would mind.
var validName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func checkName(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("bad VM name %q: lowercase letters, digits and inner dashes, at most 63", name)
	}
	return nil
}

// rexHost is the Rex host label of VM name. kovan owns the label, apart
// from boxd's ssh host, so List can tell its hosts from ones added by
// hand for boxd machines.
func rexHost(name string) string { return name + ".kovan" }

// vmName is the VM whose Rex host is label, if label is one of kovan's.
func vmName(label string) (string, bool) { return strings.CutSuffix(label, ".kovan") }

var errNoRepo = errors.New("no snapshot or repo dir: run kovan in a repo, or pass -snapshot and -dir")

func find(ms []*boxd.Machine, name string) *boxd.Machine {
	i := slices.IndexFunc(ms, func(m *boxd.Machine) bool { return m.Name() == name })
	if i < 0 {
		return nil
	}
	return ms[i]
}

// Up makes VM name ready for agents and returns it: running, with Files
// copied, the repo synced, and a Rex session in Dir.
func (h *Kovan) Up(ctx context.Context, name string) (*VM, error) {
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
	m, err := boxd.Ensure(ctx, name, h.Snapshot, ttl)
	if err != nil {
		return nil, fmt.Errorf("ensure %s: %w", name, err)
	}
	vm := &VM{machine: m, dir: h.Dir}
	// Files go over on every Up, not just the first: the laptop's copy
	// may have changed since.
	for _, f := range h.Files {
		if err := m.Write(ctx, f.Path, f.Content); err != nil {
			return nil, fmt.Errorf("copy %s to %s: %w", f.Path, m.Host(), err)
		}
	}
	if _, err := vm.Exec(ctx, syncRepo); err != nil {
		return nil, fmt.Errorf("update repo: %w", err)
	}
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list Rex hosts: %w", err)
	}
	if !slices.Contains(hosts, vm.Host()) {
		if err := rex.AddHost(ctx, vm.Host(), "ssh://"+m.Host()); err != nil {
			return nil, fmt.Errorf("add Rex host %s: %w", vm.Host(), err)
		}
	}
	if err := vm.findSession(ctx); errors.Is(err, errNoSession) {
		if vm.session, err = rex.Host(vm.Host()).NewSession(ctx, name, h.Dir); err != nil {
			return nil, fmt.Errorf("new session on %s: %w", vm.Host(), err)
		}
	} else if err != nil {
		return nil, err
	}
	return vm, vm.loadTabs(ctx)
}

// syncRepo brings a VM made from an older snapshot up to date, so the
// agent doesn't branch off stale code. It moves only a clean default
// branch that can fast-forward: an earlier agent's branch, edits or
// commits on the same VM stay as they are. A clone without origin/HEAD
// (git init and remote add) has no default branch to move, so it only
// fetches.
const syncRepo = `git fetch -q origin && if b=$(git symbolic-ref --short refs/remotes/origin/HEAD 2>/dev/null); then b=${b#origin/}; ` +
	`if [ "$(git branch --show-current)" = "$b" ] && [ -z "$(git status --porcelain)" ]; then git merge -q --ff-only "origin/$b" || true; fi; fi`

// VM is a boxd machine and the tabs of its Rex session, each with the
// state its program last reported. Up returns a VM that can Exec, Write,
// Run and Start; one from List only prints itself.
type VM struct {
	machine *boxd.Machine
	dir     string // the repo; empty in a VM from List
	session *rex.Session
	note    string // why tabs are unknown

	mu   sync.Mutex   // guards tabs: Start and Run may run at once
	tabs []*rex.Block // as of the last Up, Start, Run or List
}

// Host is the VM's Rex host label, NAME.kovan.
func (v *VM) Host() string { return rexHost(v.machine.Name()) }

var (
	errNoSession = errors.New("no Rex session")
	errListed    = errors.New("a VM from List only prints itself; kovan up it for one that runs")
)

// findSession finds the VM's session, named as the VM.
func (v *VM) findSession(ctx context.Context) error {
	ss, err := rex.Host(v.Host()).Sessions(ctx)
	if err != nil {
		return fmt.Errorf("list sessions on %s: %w", v.Host(), err)
	}
	i := slices.IndexFunc(ss, func(s *rex.Session) bool { return s.Label() == v.machine.Name() })
	if i < 0 {
		return fmt.Errorf("%s on %s: %w", v.machine.Name(), v.Host(), errNoSession)
	}
	v.session = ss[i]
	return nil
}

func (v *VM) loadTabs(ctx context.Context) error {
	if v.session == nil {
		if err := v.findSession(ctx); err != nil {
			return err
		}
	}
	tabs, err := v.session.Blocks(ctx)
	if err != nil {
		return fmt.Errorf("list tabs on %s: %w", v.Host(), err)
	}
	v.mu.Lock()
	v.tabs = tabs
	v.mu.Unlock()
	return nil
}

// String prints the VM and its tabs as kovan ls does.
func (v *VM) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s\n", v.machine.Name(), v.machine.Status())
	if v.note != "" {
		fmt.Fprintf(&b, "  %s\n", v.note)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, t := range v.tabs {
		fmt.Fprintf(&b, "  %s\n", t)
	}
	return b.String()
}

// Exec runs script in the repo, in a login shell, and returns its stdout.
func (v *VM) Exec(ctx context.Context, script string) (string, error) {
	if v.dir == "" {
		return "", errListed
	}
	out, err := v.machine.Exec(ctx, v.dir, script)
	if err != nil {
		return out, fmt.Errorf("on %s: %w", v.machine.Host(), err)
	}
	return out, nil
}

// Write puts content in file, a path relative to the home directory.
func (v *VM) Write(ctx context.Context, path, content string) error {
	if v.dir == "" {
		return errListed
	}
	if err := v.machine.Write(ctx, path, content); err != nil {
		return fmt.Errorf("copy %s to %s: %w", path, v.machine.Host(), err)
	}
	return nil
}

// Run starts argv in a new tab and waits for its first turn to end. If
// the wait fails, it still returns the tab: the program runs on.
func (v *VM) Run(ctx context.Context, label string, argv ...string) (*rex.Block, error) {
	if v.dir == "" || v.session == nil {
		return nil, errListed
	}
	b, err := v.session.Run(ctx, label, v.dir, loginShell(argv)...)
	if b != nil {
		v.mu.Lock()
		v.tabs = append(v.tabs, b)
		v.mu.Unlock()
	}
	if err != nil {
		return b, fmt.Errorf("run %s on %s: %w", label, v.Host(), err)
	}
	return b, nil
}

// Start runs argv, such as Claude(task), in a new tab in the repo and
// returns the tab without waiting for the program.
func (v *VM) Start(ctx context.Context, label string, argv ...string) (*rex.Block, error) {
	if v.dir == "" || v.session == nil {
		return nil, errListed
	}
	b, err := v.session.Start(ctx, label, v.dir, loginShell(argv)...)
	if err != nil {
		return nil, fmt.Errorf("start %s on %s: %w", label, v.Host(), err)
	}
	v.mu.Lock()
	v.tabs = append(v.tabs, b)
	v.mu.Unlock()
	return b, nil
}

// loginShell runs argv in a login shell, where mise puts the toolchain
// on PATH. argv stays arguments, never shell text, so quotes and $ in a
// task reach the program untouched.
func loginShell(argv []string) []string {
	return append([]string{"bash", "-lc", `exec "$@"`, "kovan"}, argv...)
}

// Remove deletes VM name and its Rex host. A VM boxd already deleted
// for its TTL leaves the host behind; Remove takes that too.
func (h *Kovan) Remove(ctx context.Context, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	ms, err := boxd.List(ctx)
	if err != nil {
		return fmt.Errorf("list machines: %w", err)
	}
	if m := find(ms, name); m != nil {
		if err := m.Remove(ctx); err != nil {
			return fmt.Errorf("remove %s: %w", name, err)
		}
	}
	host := rexHost(name)
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		return fmt.Errorf("list Rex hosts: %w", err)
	}
	if slices.Contains(hosts, host) {
		if err := rex.RemoveHost(ctx, host); err != nil {
			return fmt.Errorf("remove Rex host %s: %w", host, err)
		}
	}
	return nil
}

// Fleet is every VM List found, and the Rex hosts (NAME.kovan) whose VMs
// are gone.
type Fleet struct {
	VMs     []*VM
	Orphans []string
}

// List returns every VM with its tabs, and Rex hosts left without a VM.
// A VM that can't be reached is reported, not an error: the others are
// still worth seeing. Only running VMs with a Rex host are asked about
// their tabs: ssh would wake a stopped one, and a VM kovan didn't make
// has no session to ask about. The VMs only print themselves: List
// can't know each one's repo.
func (h *Kovan) List(ctx context.Context) (Fleet, error) {
	ms, err := boxd.List(ctx)
	if err != nil {
		return Fleet{}, fmt.Errorf("list machines: %w", err)
	}
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		return Fleet{}, fmt.Errorf("list Rex hosts: %w", err)
	}
	f := Fleet{VMs: make([]*VM, len(ms))}
	var wg sync.WaitGroup
	for i, m := range ms {
		vm := &VM{machine: m}
		f.VMs[i] = vm
		switch {
		case m.Status() != "running":
		case !slices.Contains(hosts, vm.Host()):
			vm.note = "no Rex host; kovan up " + m.Name()
		default:
			// Each VM is a few ssh round trips away; asking them one by one
			// made ls take seconds per VM.
			wg.Go(func() {
				if err := vm.loadTabs(ctx); err != nil {
					vm.note = fmt.Sprintf("unreachable: %v", err)
				}
			})
		}
	}
	wg.Wait()
	for _, host := range hosts {
		name, ok := vmName(host)
		if ok && find(ms, name) == nil {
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
	for _, vm := range f.VMs {
		b.WriteString(vm.String())
	}
	for _, host := range f.Orphans {
		name, _ := vmName(host)
		fmt.Fprintf(&b, "%s: Rex host without a VM; kovan rm %s\n", host, name)
	}
	return b.String()
}
