// Package kovan runs coding agents on throwaway boxd VMs, each agent in
// its own tab of the VM's Rex session, so a laptop or a phone can watch
// it and type to it, and it keeps working while they are away.
//
// Up gives a ready VM, made as a repo's Config says; List shows every VM
// Up made, whatever its repo; Remove takes one away. A VM is a
// boxd machine (package boxd) and a Rex session named as the machine on
// the Rex host NAME.kovan (package rex), which reaches the machine over
// ssh. Up and Remove are idempotent: Up on a ready VM and Remove on a
// missing one succeed and change nothing.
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

// Config holds the settings Up makes a repo's VMs with.
type Config struct {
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

// rexHost returns the Rex host label for a VM (e.g. "feat-a" -> "feat-a.kovan").
// The ".kovan" suffix marks hosts managed by kovan so List ignores other Rex hosts.
func rexHost(name string) string { return name + ".kovan" }

// vmName is the VM whose Rex host is label, if label is one of kovan's.
func vmName(label string) (string, bool) { return strings.CutSuffix(label, ".kovan") }

// ownLabels marks the boxd machines Up makes, so List leaves out ones
// made by hand. It is a func, not a var: a shared map could be changed.
func ownLabels() map[string]string { return map[string]string{"managed-by": "kovan"} }

var errNoRepo = errors.New("no snapshot or repo dir: run kovan in a repo, or pass -snapshot and -dir")

// Up makes VM name ready for agents and returns it: running, with Files
// copied, the repo synced, and a Rex session in Dir.
func Up(ctx context.Context, name string, cfg Config) (*VM, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	if cfg.Snapshot == "" || cfg.Dir == "" {
		return nil, errNoRepo
	}
	ttl := cfg.TTL
	if ttl == "" {
		ttl = DefaultTTL
	}
	m, err := boxd.Ensure(ctx, name, boxd.Spec{Snapshot: cfg.Snapshot, TTL: ttl, Labels: ownLabels()})
	if err != nil {
		return nil, fmt.Errorf("ensure %s: %w", name, err)
	}
	vm := &VM{machine: m, dir: cfg.Dir}
	// Files go over on every Up, not just the first: the laptop's copy
	// may have changed since.
	for _, f := range cfg.Files {
		if err := m.Write(ctx, f.Path, f.Content); err != nil {
			return nil, fmt.Errorf("copy %s to %s: %w", f.Path, m.Host(), err)
		}
	}
	if _, err := vm.Exec(ctx, syncRepo); err != nil {
		return nil, fmt.Errorf("update repo: %w", err)
	}
	if err := rex.EnsureHost(ctx, vm.Host(), vm.Endpoint()); err != nil {
		return nil, fmt.Errorf("add Rex host %s: %w", vm.Host(), err)
	}
	server := rex.Remote(vm.Host())
	sessions, err := server.Sessions(ctx, rex.SessionFilter{Label: name})
	if err != nil {
		return nil, fmt.Errorf("list sessions on %s: %w", vm.Host(), err)
	}
	if len(sessions) > 0 {
		vm.session = sessions[0]
	} else {
		vm.session, err = server.NewSession(ctx, name, cfg.Dir)
		if err != nil {
			return nil, fmt.Errorf("new session on %s: %w", vm.Host(), err)
		}
	}
	return vm, nil
}

// syncRepo brings a VM made from an older snapshot up to date, so the
// agent doesn't branch off stale code. It moves only a clean default
// branch that can fast-forward: an earlier agent's branch, edits or
// commits on the same VM stay as they are. A clone without origin/HEAD
// (git init and remote add) has no default branch to move, so it only
// fetches.
const syncRepo = `git fetch -q origin && if b=$(git symbolic-ref --short refs/remotes/origin/HEAD 2>/dev/null); then b=${b#origin/}; ` +
	`if [ "$(git branch --show-current)" = "$b" ] && [ -z "$(git status --porcelain)" ]; then git merge -q --ff-only "origin/$b" || true; fi; fi`

// VM is a running boxd machine with a Rex session in its repo, as Up
// returns it: it can Exec, Write and Start. Info reads what it shows
// now; List gives the same view of every VM without a VM to drive.
type VM struct {
	machine *boxd.Machine
	dir     string // the repo
	session *rex.Session
}

// Host is the VM's Rex host label, NAME.kovan.
func (v *VM) Host() string { return rexHost(v.machine.Name()) }

// Endpoint is where the Rex host reaches the VM, such as
// ssh://feat-a.boxd. Host is only a label in Rex's host list; Endpoint is
// what Rex's connect box and rex -S take.
func (v *VM) Endpoint() string { return "ssh://" + v.machine.Host() }

// Info returns the VM's boxd status and its tabs as they are now. A VM
// that is not running shows no tabs.
func (v *VM) Info(ctx context.Context) (VMInfo, error) {
	machine, err := v.machine.Info(ctx)
	if err != nil {
		return VMInfo{}, fmt.Errorf("read %s: %w", v.machine.Name(), err)
	}
	info := VMInfo{Name: machine.Name, Status: machine.Status}
	// Reading tabs goes over ssh, which would wake a stopped VM.
	if machine.Status != "running" {
		return info, nil
	}
	session, err := v.session.Info(ctx)
	if err != nil {
		return VMInfo{}, fmt.Errorf("list tabs on %s: %w", v.Host(), err)
	}
	// The session's label is the VM's name, as Up made it. So Name
	// already holds it.
	info.Tabs = session.Blocks
	return info, nil
}

// Exec runs script in the repo, in a login shell, and returns its stdout.
func (v *VM) Exec(ctx context.Context, script string) (string, error) {
	out, err := v.machine.Exec(ctx, v.dir, script)
	if err != nil {
		return out, fmt.Errorf("on %s: %w", v.machine.Host(), err)
	}
	return out, nil
}

// Write puts content in file, a path relative to the home directory.
func (v *VM) Write(ctx context.Context, path, content string) error {
	if err := v.machine.Write(ctx, path, content); err != nil {
		return fmt.Errorf("copy %s to %s: %w", path, v.machine.Host(), err)
	}
	return nil
}

// Start runs argv, such as Claude(task), in a new tab in the repo and
// returns the tab without waiting for the program. A label already in
// use gets a number, as in claude-2. So each tab can be found by its
// label.
func (v *VM) Start(ctx context.Context, label string, argv ...string) (*rex.Block, error) {
	session, err := v.session.Info(ctx)
	if err != nil {
		return nil, fmt.Errorf("list tabs on %s: %w", v.Host(), err)
	}
	taken := make([]string, len(session.Blocks))
	for i, block := range session.Blocks {
		taken[i] = block.Label
	}
	label = freeLabel(taken, label)
	b, err := v.session.Start(ctx, label, v.dir, loginShell(argv)...)
	if err != nil {
		return nil, fmt.Errorf("start %s on %s: %w", label, v.Host(), err)
	}
	return b, nil
}

// freeLabel returns label, or label-N with the smallest N from 2 that
// is not taken.
func freeLabel(taken []string, label string) string {
	if !slices.Contains(taken, label) {
		return label
	}
	for n := 2; ; n++ {
		if candidate := fmt.Sprintf("%s-%d", label, n); !slices.Contains(taken, candidate) {
			return candidate
		}
	}
}

// loginShell runs argv in a login shell, where mise puts the toolchain
// on PATH. argv stays arguments, never shell text, so quotes and $ in a
// task reach the program untouched.
func loginShell(argv []string) []string {
	return append([]string{"bash", "-lc", `exec "$@"`, "kovan"}, argv...)
}

// Remove deletes VM name and its Rex host. A VM boxd already deleted
// for its TTL leaves the host behind; Remove takes that too.
func Remove(ctx context.Context, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	if err := boxd.Remove(ctx, name); err != nil {
		return fmt.Errorf("remove %s: %w", name, err)
	}
	if err := rex.RemoveHost(ctx, rexHost(name)); err != nil {
		return fmt.Errorf("remove Rex host %s: %w", rexHost(name), err)
	}
	return nil
}

// VMInfo is a VM as List or Info saw it: its boxd status, its tabs, and
// a Note when its tabs are unknown.
type VMInfo struct {
	Name, Status, Note string
	Tabs               []rex.BlockInfo
}

// String prints the VM and its tabs as kovan ls does.
func (i VMInfo) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s\n", i.Name, i.Status)
	if i.Note != "" {
		fmt.Fprintf(&b, "  %s\n", i.Note)
	}
	for _, t := range i.Tabs {
		fmt.Fprintf(&b, "  %s\n", t)
	}
	return b.String()
}

// Fleet is every VM List found.
type Fleet struct {
	VMs []VMInfo
}

// List returns all kovan VMs with their tabs. Unreachable VMs are noted
// in VMInfo.Note instead of failing the call. Stopped VMs are not
// queried so ssh does not wake them. List also removes Rex hosts whose
// VM boxd deleted, since no command can use them.
func List(ctx context.Context) (Fleet, error) {
	// Read hosts before machines. Up adds a host only after its machine
	// exists. So every host read here has its machine in the list read
	// next. A VM another kovan is making never looks deleted.
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		return Fleet{}, fmt.Errorf("list Rex hosts: %w", err)
	}
	machines, err := boxd.List(ctx, boxd.Filter{Labels: ownLabels()})
	if err != nil {
		return Fleet{}, fmt.Errorf("list machines: %w", err)
	}
	fleet := Fleet{VMs: make([]VMInfo, len(machines))}
	var wg sync.WaitGroup
	wg.Go(func() { removeOrphanHosts(ctx, hosts, machines) })
	for i, m := range machines {
		fleet.VMs[i] = VMInfo{Name: m.Name, Status: m.Status}
		if m.Status != "running" {
			continue
		}
		if !slices.Contains(hosts, rexHost(m.Name)) {
			fleet.VMs[i].Note = "not ready"
			continue
		}
		// Each VM is a few ssh round trips away; asking them one by one
		// made ls take seconds per VM.
		wg.Go(func() {
			host := rexHost(m.Name)
			sessions, err := rex.Remote(host).Sessions(ctx, rex.SessionFilter{Label: m.Name})
			if err != nil {
				fleet.VMs[i].Note = fmt.Sprintf("unreachable: list sessions on %s: %v", host, err)
				return
			}
			if len(sessions) == 0 {
				fleet.VMs[i].Note = "not ready"
				return
			}
			session, err := sessions[0].Info(ctx)
			if err != nil {
				fleet.VMs[i].Note = fmt.Sprintf("unreachable: list tabs on %s: %v", host, err)
				return
			}
			fleet.VMs[i].Tabs = session.Blocks
		})
	}
	wg.Wait()
	return fleet, nil
}

// removeOrphanHosts deletes Rex hosts whose VM is gone.
func removeOrphanHosts(ctx context.Context, hosts []string, machines []boxd.Info) {
	for _, host := range hosts {
		name, ok := vmName(host)
		if ok && !slices.ContainsFunc(machines, func(m boxd.Info) bool { return m.Name == name }) {
			_ = rex.RemoveHost(ctx, host)
		}
	}
}

func (f Fleet) String() string {
	if len(f.VMs) == 0 {
		return "no VMs\n"
	}
	var b strings.Builder
	for _, vm := range f.VMs {
		b.WriteString(vm.String())
	}
	return b.String()
}
