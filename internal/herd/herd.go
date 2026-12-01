// Package herd runs coding agents on throwaway boxd VMs, each agent in
// its own tab of the VM's Rex session, so a laptop or a phone can watch
// it and type to it, and it keeps working while they are away.
//
// A Herd is the collection of one repo's VMs: Up gives a ready VM,
// Remove takes it away, List shows them all. A VM is a boxd machine
// (package boxd) and a Rex session named as the machine on its host
// NAME.boxd (package rex). Up and Remove are idempotent: Up on a ready
// VM and Remove on a missing one succeed and change nothing.
package herd

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/ibrhmkoz/allele/pkg/boxd"
	"github.com/ibrhmkoz/allele/pkg/rex"
)

// Herd holds the VM settings shared by every VM of one repo.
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

// find returns machine name from ms, or nil.
func find(ms []*boxd.Machine, name string) *boxd.Machine {
	i := slices.IndexFunc(ms, func(m *boxd.Machine) bool { return m.Name() == name })
	if i < 0 {
		return nil
	}
	return ms[i]
}

// Up makes VM name ready for agents and returns it: running, reachable
// over ssh, with Files copied, the repo up to date, a Rex host and a
// session in Dir.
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
	ms, err := boxd.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list machines: %w", err)
	}
	m := find(ms, name)
	if m == nil {
		if m, err = boxd.Create(ctx, name, h.Snapshot, ttl); err != nil {
			return nil, fmt.Errorf("create %s: %w", name, err)
		}
	} else if err := m.Ready(ctx); err != nil {
		return nil, err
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
	if !slices.Contains(hosts, m.Host()) {
		if err := rex.AddHost(ctx, m.Host(), "ssh://"+m.Host()); err != nil {
			return nil, fmt.Errorf("add Rex host %s: %w", m.Host(), err)
		}
	}
	if err := vm.findSession(ctx); errors.Is(err, errNoSession) {
		if vm.session, err = rex.Host(m.Host()).NewSession(ctx, name, h.Dir); err != nil {
			return nil, fmt.Errorf("new session on %s: %w", m.Host(), err)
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
	dir     string       // the repo; empty in a VM from List
	session *rex.Session // nil until found
	note    string       // why tabs are unknown

	mu   sync.Mutex   // guards tabs: Start and Run may run at once
	tabs []*rex.Block // as of the last Up, Start, Run or List
}

// Host is the VM's Rex host and ssh alias.
func (v *VM) Host() string { return v.machine.Host() }

var (
	errNoSession = errors.New("no Rex session")
	errListed    = errors.New("a VM from List only prints itself; herd up it for one that runs")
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

// String prints the VM as herd ls does: its name and status, then a
// line per tab.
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
		return out, fmt.Errorf("on %s: %w", v.Host(), err)
	}
	return out, nil
}

// Write puts content in file path, relative to the home directory.
func (v *VM) Write(ctx context.Context, path, content string) error {
	if v.dir == "" {
		return errListed
	}
	if err := v.machine.Write(ctx, path, content); err != nil {
		return fmt.Errorf("copy %s to %s: %w", path, v.Host(), err)
	}
	return nil
}

// Run starts argv as Start does and waits until the program finishes
// its first turn, as rex.Session.Run does. If the wait fails, it still
// returns the tab: the program runs on.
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

// Start runs argv, such as Claude(task), in a new tab labeled label in
// the repo and returns the tab once it is open, leaving the program
// running. Each call starts one more tab. Quotes and $ in a task reach
// the program untouched.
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
// on PATH, passing it as arguments, never as shell text.
func loginShell(argv []string) []string {
	return append([]string{"bash", "-lc", `exec "$@"`, "herd"}, argv...)
}

// Remove deletes VM name and its Rex host. A VM boxd already deleted
// for its TTL leaves the host behind; Remove takes that too.
func (h *Herd) Remove(ctx context.Context, name string) error {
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
	host := boxd.Host(name)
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

// Fleet is every VM List found, and the Rex hosts whose VMs are gone.
type Fleet struct {
	VMs     []*VM
	Orphans []string
}

// List returns every VM with its tabs, and Rex hosts left without a VM.
// A VM that can't be reached is reported, not an error: the others are
// still worth seeing. Only running VMs with a Rex host are asked about
// their tabs: ssh would wake a stopped one, and a VM herd didn't make
// has no session to ask about. The VMs only print themselves: List
// can't know each one's repo.
func (h *Herd) List(ctx context.Context) (Fleet, error) {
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
		case !slices.Contains(hosts, m.Host()):
			vm.note = "no Rex host; herd up " + m.Name()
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
		name, ok := boxd.NameOf(host)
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
		name, _ := boxd.NameOf(host)
		fmt.Fprintf(&b, "%s: Rex host without a VM; herd rm %s\n", host, name)
	}
	return b.String()
}
