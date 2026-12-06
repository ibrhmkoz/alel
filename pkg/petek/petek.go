// Package petek runs programs on throwaway boxd VMs, each program in
// its own tab of the VM's Rex session, so a laptop or a phone can watch
// it and type to it, and it keeps working while they are away. A
// program may be anything that reports its status over OSC 7501 (Rex's
// Program Status Protocol), even a shell.
//
// Up gives a ready VM, made as a repo's Config says; List shows every VM
// Up made, whatever its repo; Remove takes one away. A VM is a
// boxd machine (package boxd) and a Rex session named as the machine on
// the Rex host NAME.petek (package rex), which reaches the machine over
// ssh. Up and Remove are idempotent: Up on a ready VM and Remove on a
// missing one succeed and change nothing.
//
// Start puts a program in a new tab of a VM. FindTab finds a tab again
// by its label, from another process, to Send it a message, Wait for it
// and read its Screen.
package petek

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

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

// A name becomes a hostname and an argument to boxd, rex and ssh. This
// is boxd's own rule, checked here so a bad name fails before boxd runs:
// a lowercase first letter, then letters, digits and dashes, no dash
// last, 2 to 63 characters. boxd also reserves every one-letter name.
var validName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,61}[a-z0-9]$`)

func checkName(name string) error {
	if validName.MatchString(name) {
		return nil
	}
	msg := fmt.Sprintf("bad VM name %q: start with a lowercase letter, then lowercase letters, digits and dashes; do not end with a dash; 2 to 63 characters", name)
	hint := "item-" + name
	if name != "" && name[0] >= '0' && name[0] <= '9' && validName.MatchString(hint) {
		msg += fmt.Sprintf("; try %q", hint)
	}
	return errors.New(msg)
}

// rexHost returns the Rex host label for a VM (e.g. "feat-a" -> "feat-a.petek").
// The ".petek" suffix marks hosts managed by petek so List ignores other Rex hosts.
func rexHost(name string) string { return name + ".petek" }

// vmName is the VM whose Rex host is label, if label is one of petek's.
func vmName(label string) (string, bool) { return strings.CutSuffix(label, ".petek") }

// ownLabels marks the boxd machines Up makes, so List leaves out ones
// made by hand. It is a func, not a var: a shared map could be changed.
func ownLabels() map[string]string { return map[string]string{"managed-by": "petek"} }

// ErrNoRepo means Up got no snapshot or no repo directory.
var ErrNoRepo = errors.New("no snapshot or repo dir")

// Up makes VM name ready for programs and returns it: running, with Files
// copied, the repo synced, and a Rex session in Dir.
func Up(ctx context.Context, name string, cfg Config) (*VM, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	if cfg.Snapshot == "" || cfg.Dir == "" {
		return nil, ErrNoRepo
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
	// Two Ups at once would race on the repo's git lock and on the
	// session. So they take turns.
	unlock, err := m.Lock(ctx, lockFile)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unlock() }()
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
	// Fix other VMs' hosts too. Then a user who never runs ls keeps no
	// dead host. A failure is left to the next command.
	var wg sync.WaitGroup
	wg.Go(func() { _ = tidyHosts(ctx) })
	defer wg.Wait()
	vm.session, err = ensureSession(ctx, vm.Host(), name, cfg.Dir)
	if err != nil {
		return nil, fmt.Errorf("session on %s: %w", vm.Host(), err)
	}
	return vm, nil
}

// ensureSession returns the VM's session, made if missing. Right after a
// VM boots, ssh answers before Rex does. So it tries for a minute.
func ensureSession(ctx context.Context, host, label, dir string) (*rex.Session, error) {
	deadline := time.Now().Add(time.Minute)
	for {
		session, err := rex.Remote(host).EnsureSession(ctx, label, dir)
		if err == nil || time.Now().After(deadline) {
			return session, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// lockFile is the lock Up and Start take on the VM, relative to home.
const lockFile = ".petek/lock"

// syncRepo brings a VM made from an older snapshot up to date, so the
// program doesn't branch off stale code. It moves only a clean default
// branch that can fast-forward: an earlier program's branch, edits or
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

// Host is the VM's Rex host label, NAME.petek.
func (v *VM) Host() string { return rexHost(v.machine.Name()) }

// Endpoint is where the Rex host reaches the VM, such as
// ssh://feat-a.boxd. Host is only a label in Rex's host list; Endpoint is
// what Rex's connect box and rex -S take.
func (v *VM) Endpoint() string { return endpoint(v.machine.Name()) }

func endpoint(name string) string { return "ssh://" + boxd.Host(name) }

// Info returns the VM's status and tabs. A VM that is not running has
// no tabs.
func (v *VM) Info(ctx context.Context) (VMInfo, error) {
	machine, err := v.machine.Info(ctx)
	if err != nil {
		return VMInfo{}, fmt.Errorf("read %s: %w", v.machine.Name(), err)
	}
	info := VMInfo{Name: machine.Name, Status: machine.Status}
	// Reading tabs over ssh would wake a VM in standby or hibernation.
	if machine.Status != "running" {
		return info, nil
	}
	info.Tabs, err = tabs(ctx, v.machine.Name())
	if err != nil {
		return VMInfo{}, err
	}
	return info, nil
}

// tabs returns the tabs of every session labeled name on VM name. A race
// can leave two such sessions. Then the user still sees every tab.
func tabs(ctx context.Context, name string) ([]rex.BlockInfo, error) {
	host := rexHost(name)
	sessions, err := rex.Remote(host).Sessions(ctx, rex.SessionFilter{Label: name})
	if err != nil {
		return nil, fmt.Errorf("list sessions on %s: %w", host, err)
	}
	var tabs []rex.BlockInfo
	for _, s := range sessions {
		info, err := s.Info(ctx)
		if err != nil {
			return nil, fmt.Errorf("list tabs on %s: %w", host, err)
		}
		tabs = append(tabs, info.Blocks...)
	}
	return tabs, nil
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

// Start runs argv in a new tab in the repo. It returns once the
// program first reports. A taken label gets a number, like claude-2.
func (v *VM) Start(ctx context.Context, label string, argv ...string) (*rex.Block, error) {
	// Two Starts at once would pick the same free label. So they take
	// turns, until the program first reports. Programs report within a
	// second.
	unlock, err := v.machine.Lock(ctx, lockFile)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unlock() }()
	tabs, err := tabs(ctx, v.machine.Name())
	if err != nil {
		return nil, err
	}
	taken := make([]string, len(tabs))
	for i, tab := range tabs {
		taken[i] = tab.Label
	}
	label = freeLabel(taken, label)
	b, err := v.session.Start(ctx, label, v.dir, loginShell(argv)...)
	if err != nil {
		return b, fmt.Errorf("start %s on %s: %w", label, v.Host(), err)
	}
	return b, nil
}

// freeLabel returns label, or the first free of label-2, label-3 and so
// on.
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
	return append([]string{"bash", "-lc", `exec "$@"`, "petek"}, argv...)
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

// VMInfo is a VM as List or Info saw it: its status, its tabs, and a
// Note when its tabs can't be read.
type VMInfo struct {
	Name   string          `json:"name"`
	Status string          `json:"status"`
	Note   string          `json:"note,omitempty"`
	Tabs   []rex.BlockInfo `json:"tabs,omitempty"`
}

// String prints the VM and its tabs as a listing of VMs does.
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
	VMs []VMInfo `json:"vms"`
}

// List returns petek's VMs and their tabs. It also fixes Rex hosts. It
// adds a missing one and deletes one whose VM is gone. An unreachable VM
// gets a Note. A stopped VM is not asked, so it stays asleep.
func List(ctx context.Context) (Fleet, error) {
	// Read hosts first, as tidyHosts does.
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		return Fleet{}, fmt.Errorf("list Rex hosts: %w", err)
	}
	machines, err := boxd.List(ctx, boxd.Filter{Labels: ownLabels()})
	if err != nil {
		return Fleet{}, fmt.Errorf("list machines: %w", err)
	}
	failed := fixHosts(ctx, hosts, machines)
	fleet := Fleet{VMs: make([]VMInfo, len(machines))}
	var wg sync.WaitGroup
	for i, m := range machines {
		fleet.VMs[i] = VMInfo{Name: m.Name, Status: m.Status}
		host := rexHost(m.Name)
		if err := failed[m.Name]; err != nil {
			fleet.VMs[i].Note = fmt.Sprintf("can't add Rex host %s: %v", host, err)
			continue
		}
		if m.Status != "running" {
			continue
		}
		// Each VM is a few ssh round trips away. Asking them one by one
		// made ls take seconds per VM.
		wg.Go(func() {
			tabs, err := tabs(ctx, m.Name)
			if err != nil {
				fleet.VMs[i].Note = "unreachable: " + err.Error()
				return
			}
			fleet.VMs[i].Tabs = tabs
		})
	}
	wg.Wait()
	return fleet, nil
}

// tidyHosts reads Rex hosts and petek's VMs, then fixes the hosts.
func tidyHosts(ctx context.Context) error {
	// Read hosts first. Up adds a host only after its VM exists. So a VM
	// being made never looks gone.
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		return err
	}
	machines, err := boxd.List(ctx, boxd.Filter{Labels: ownLabels()})
	if err != nil {
		return err
	}
	fixHosts(ctx, hosts, machines)
	return nil
}

// fixHosts adds the Rex host of each VM that lacks one, and deletes each
// host whose VM is gone. Read hosts before machines. It returns why a
// VM's host could not be added.
func fixHosts(ctx context.Context, hosts []string, machines []boxd.Info) map[string]error {
	failed := map[string]error{}
	for _, m := range machines {
		host := rexHost(m.Name)
		if slices.Contains(hosts, host) {
			continue
		}
		if err := rex.EnsureHost(ctx, host, endpoint(m.Name)); err != nil {
			failed[m.Name] = err
		}
	}
	for _, host := range hosts {
		name, ok := vmName(host)
		if ok && !slices.ContainsFunc(machines, func(m boxd.Info) bool { return m.Name == name }) {
			// A failed delete is tried again by the next command.
			_ = rex.RemoveHost(ctx, host)
		}
	}
	return failed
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
