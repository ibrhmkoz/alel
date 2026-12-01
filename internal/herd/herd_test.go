package herd_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/internal/boxd"
	"github.com/ibrhmkoz/allele/internal/herd"
	"github.com/ibrhmkoz/allele/internal/rex"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

func TestUpMakesAReadyVMAndIsIdempotent(t *testing.T) {
	w := &world{}
	h := &herd.Herd{
		Machines: w, Mux: w, Shell: w,
		Snapshot: "allele-base", TTL: "7d", Dir: "/home/boxd/allele",
		Files: []herd.File{{Path: ".claude/rules/laptop-CLAUDE.md", Content: "be brief"}},
	}

	if err := h.Up(t.Context(), "feat-a"); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, w, `
		machine feat-a running from allele-base, ttl 7d
		host feat-a.boxd
		session feat-a.boxd/feat-a in /home/boxd/allele
		file feat-a.boxd:.claude/rules/laptop-CLAUDE.md: be brief
	`)

	if err := h.Up(t.Context(), "feat-a"); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, w, `
		machine feat-a running from allele-base, ttl 7d
		host feat-a.boxd
		session feat-a.boxd/feat-a in /home/boxd/allele
		file feat-a.boxd:.claude/rules/laptop-CLAUDE.md: be brief
	`)
}

func TestUpWaitsForSSHBeforeTouchingTheVM(t *testing.T) {
	w := &world{sshDown: true}
	h := &herd.Herd{Machines: w, Mux: w, Shell: w, Snapshot: "allele-base", TTL: "7d", Dir: "/home/boxd/allele"}

	err := h.Up(t.Context(), "feat-a")

	if err == nil || !strings.Contains(err.Error(), "feat-a.boxd: no ssh") {
		t.Fatalf("err = %v, want the ssh error", err)
	}
	assert.Prints(t, w, `
		machine feat-a running from allele-base, ttl 7d
	`)
}

func TestRunStartsTheAgentOnAnUpToDateRepo(t *testing.T) {
	w := &world{}
	h := &herd.Herd{Machines: w, Mux: w, Shell: w, Snapshot: "allele-base", TTL: "7d", Dir: "/home/boxd/allele"}

	p, err := h.Run(t.Context(), "feat-a", herd.Claude, `fix "item 4"`)
	if err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, p.String(), "claude in feat-a.boxd/feat-a (block:1)")
	assert.Prints(t, w, `
		machine feat-a running from allele-base, ttl 7d
		host feat-a.boxd
		session feat-a.boxd/feat-a in /home/boxd/allele
		ran on feat-a.boxd: cd '/home/boxd/allele' && git fetch -q origin && if [ "$(git branch --show-current)" = main ] && [ -z "$(git status --porcelain)" ]; then git merge -q --ff-only origin/main; fi
		pane block:1 claude in feat-a.boxd/feat-a: bash -lc exec "$@" herd claude --permission-mode bypassPermissions -- fix "item 4"
	`)
}

func TestRunGivesAgyTheTaskAfterI(t *testing.T) {
	w := &world{machines: []boxd.Machine{{Name: "feat-a", Status: "running", TTL: "7d"}}}
	h := &herd.Herd{Machines: w, Mux: w, Shell: w, Snapshot: "allele-base", TTL: "7d", Dir: "/home/boxd/allele"}

	if _, err := h.Run(t.Context(), "feat-a", herd.Agy, "review PR 18"); err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, w.panes[0].argv, `bash -lc exec "$@" herd agy --dangerously-skip-permissions -i review PR 18`)
}

func TestRunWithoutATaskStartsAnIdleAgent(t *testing.T) {
	w := &world{machines: []boxd.Machine{{Name: "feat-a", Status: "running", TTL: "7d"}}}
	h := &herd.Herd{Machines: w, Mux: w, Shell: w, Snapshot: "allele-base", TTL: "7d", Dir: "/home/boxd/allele"}

	if _, err := h.Run(t.Context(), "feat-a", herd.Claude, ""); err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, w.panes[0].argv, `bash -lc exec "$@" herd claude --permission-mode bypassPermissions`)
}

func TestAgentNamed(t *testing.T) {
	for _, name := range []string{"claude", "agy"} {
		a, ok := herd.AgentNamed(name)
		if !ok || a.Name != name {
			t.Errorf("AgentNamed(%q) = %v, %v", name, a.Name, ok)
		}
	}
	if _, ok := herd.AgentNamed("vim"); ok {
		t.Error(`AgentNamed("vim") found an agent`)
	}
}

func TestRemoveIsIdempotent(t *testing.T) {
	w := &world{}
	h := &herd.Herd{Machines: w, Mux: w, Shell: w, Snapshot: "allele-base", TTL: "7d", Dir: "/home/boxd/allele"}
	if err := h.Up(t.Context(), "feat-a"); err != nil {
		t.Fatal(err)
	}
	if err := h.Up(t.Context(), "feat-b"); err != nil {
		t.Fatal(err)
	}

	if err := h.Remove(t.Context(), "feat-a"); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, w, `
		machine feat-b running from allele-base, ttl 7d
		host feat-b.boxd
		session feat-b.boxd/feat-b in /home/boxd/allele
	`)

	if err := h.Remove(t.Context(), "feat-a"); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, w, `
		machine feat-b running from allele-base, ttl 7d
		host feat-b.boxd
		session feat-b.boxd/feat-b in /home/boxd/allele
	`)
}

func TestRemoveCleansUpAHostWhoseVMExpired(t *testing.T) {
	w := &world{hosts: []string{"feat-x.boxd"}}
	h := &herd.Herd{Machines: w, Mux: w, Shell: w}

	if err := h.Remove(t.Context(), "feat-x"); err != nil {
		t.Fatal(err)
	}

	assert.Prints(t, w, ``)
}

func TestListShowsAgentsAndOrphanHosts(t *testing.T) {
	w := &world{
		machines: []boxd.Machine{
			{Name: "feat-a", Status: "running", TTL: "6d 23h"},
			{Name: "docs-backlog", Status: "suspended", TTL: "2h"},
		},
		hosts: []string{"feat-a.boxd", "docs-backlog.boxd", "feat-x.boxd", "studio"},
		panes: []pane{
			{host: "feat-a.boxd", session: "feat-a", Block: "block:1", Label: "claude", Status: rex.Status{State: "working", Msg: "Running make ci"}},
			{host: "feat-a.boxd", session: "feat-a", Block: "block:2", Label: "agy", Status: rex.Status{State: "waiting"}},
			{host: "feat-a.boxd", session: "feat-a", Block: "block:3", Label: "shell"},
		},
		unreachable: map[string]bool{"docs-backlog.boxd": true},
	}
	h := &herd.Herd{Machines: w, Mux: w, Shell: w}

	f, err := h.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	assert.Prints(t, f, `
		feat-a        running    ttl 6d 23h
		  claude  working  Running make ci
		  agy     waiting
		  shell   -
		docs-backlog  suspended  ttl 2h
		  unreachable: docs-backlog.boxd: connection refused
		feat-x.boxd: Rex host without a VM; herd rm feat-x
	`)
}

func TestListWithNothingRunning(t *testing.T) {
	h := &herd.Herd{Machines: &world{}, Mux: &world{}, Shell: &world{}}

	f, err := h.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	assert.Prints(t, f, `
		no VMs
	`)
}

func TestErrorsNameTheStepThatFailed(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name string
		w    *world
		want string
	}{
		{"listing machines", &world{failOn: "List"}, "list machines: boom"},
		{"creating", &world{failOn: "Create"}, "create feat-a: boom"},
		{"listing hosts", &world{failOn: "Hosts"}, "list Rex hosts: boom"},
		{"adding the host", &world{failOn: "AddHost"}, "add Rex host feat-a.boxd: boom"},
		{"listing sessions", &world{failOn: "Sessions"}, "list sessions on feat-a.boxd: boom"},
		{"making the session", &world{failOn: "NewSession"}, "new session on feat-a.boxd: boom"},
		{"copying a file", &world{failOn: "Write"}, "copy x to feat-a.boxd: boom"},
		{"syncing the repo", &world{failOn: "Run"}, "update repo on feat-a.boxd: boom"},
		{"starting the agent", &world{failOn: "Start"}, "start claude on feat-a.boxd: boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.w.err = boom
			h := &herd.Herd{Machines: tt.w, Mux: tt.w, Shell: tt.w, Files: []herd.File{{Path: "x"}}}

			_, err := h.Run(t.Context(), "feat-a", herd.Claude, "")

			if !errors.Is(err, boom) || err.Error() != tt.want {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestRemoveAndListReportFailures(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name string
		run  func(*herd.Herd) error
		w    *world
		want string
	}{
		{"remove, listing machines", remove, &world{failOn: "List"}, "list machines: boom"},
		{"remove, the machine", remove, &world{failOn: "Remove", machines: []boxd.Machine{{Name: "feat-a"}}}, "remove feat-a: boom"},
		{"remove, listing hosts", remove, &world{failOn: "Hosts"}, "list Rex hosts: boom"},
		{"remove, the host", remove, &world{failOn: "RemoveHost", hosts: []string{"feat-a.boxd"}}, "remove Rex host feat-a.boxd: boom"},
		{"list, machines", list, &world{failOn: "List"}, "list machines: boom"},
		{"list, hosts", list, &world{failOn: "Hosts"}, "list Rex hosts: boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.w.err = boom
			h := &herd.Herd{Machines: tt.w, Mux: tt.w, Shell: tt.w}

			err := tt.run(h)

			if !errors.Is(err, boom) || err.Error() != tt.want {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func remove(h *herd.Herd) error { return h.Remove(context.Background(), "feat-a") }

func list(h *herd.Herd) error {
	_, err := h.List(context.Background())
	return err
}

// world fakes boxd, Rex and ssh at once, and prints what exists, so a
// test reads as the state each step leaves behind.
type world struct {
	machines    []boxd.Machine
	snapshots   map[string]string
	hosts       []string
	sessions    []session
	files       []string
	ran         []string
	panes       []pane
	sshDown     bool
	unreachable map[string]bool
	failOn      string
	err         error
}

type session struct{ host, name, dir string }

type pane struct {
	rex.Pane
	host, session, argv string
}

func (w *world) fail(op string) error {
	if w.failOn == op {
		return w.err
	}
	return nil
}

func (w *world) List(context.Context) ([]boxd.Machine, error) {
	return slices.Clone(w.machines), w.fail("List")
}

func (w *world) Create(_ context.Context, name, snapshot, ttl string) error {
	if err := w.fail("Create"); err != nil {
		return err
	}
	if slices.ContainsFunc(w.machines, func(m boxd.Machine) bool { return m.Name == name }) {
		return fmt.Errorf("machine %s already exists", name)
	}
	w.machines = append(w.machines, boxd.Machine{Name: name, Status: "running", TTL: ttl})
	if w.snapshots == nil {
		w.snapshots = map[string]string{}
	}
	w.snapshots[name] = snapshot
	return nil
}

func (w *world) Remove(_ context.Context, name string) error {
	if err := w.fail("Remove"); err != nil {
		return err
	}
	if !slices.ContainsFunc(w.machines, func(m boxd.Machine) bool { return m.Name == name }) {
		return fmt.Errorf("no machine %s", name)
	}
	w.machines = slices.DeleteFunc(w.machines, func(m boxd.Machine) bool { return m.Name == name })
	host := name + ".boxd"
	w.sessions = slices.DeleteFunc(w.sessions, func(s session) bool { return s.host == host })
	w.files = slices.DeleteFunc(w.files, func(f string) bool { return strings.HasPrefix(f, host+":") })
	return nil
}

func (w *world) Hosts(context.Context) ([]string, error) {
	return slices.Clone(w.hosts), w.fail("Hosts")
}

func (w *world) AddHost(_ context.Context, label string) error {
	if err := w.fail("AddHost"); err != nil {
		return err
	}
	if slices.Contains(w.hosts, label) {
		return fmt.Errorf("host %s already exists", label)
	}
	w.hosts = append(w.hosts, label)
	return nil
}

func (w *world) RemoveHost(_ context.Context, label string) error {
	if err := w.fail("RemoveHost"); err != nil {
		return err
	}
	if !slices.Contains(w.hosts, label) {
		return fmt.Errorf("no host %s", label)
	}
	w.hosts = slices.DeleteFunc(w.hosts, func(h string) bool { return h == label })
	return nil
}

func (w *world) Sessions(_ context.Context, host string) ([]string, error) {
	var names []string
	for _, s := range w.sessions {
		if s.host == host {
			names = append(names, s.name)
		}
	}
	return names, w.fail("Sessions")
}

func (w *world) NewSession(_ context.Context, host, name, dir string) error {
	if err := w.fail("NewSession"); err != nil {
		return err
	}
	if slices.Contains(w.sessions, session{host, name, dir}) {
		return fmt.Errorf("session %s already exists", name)
	}
	w.sessions = append(w.sessions, session{host, name, dir})
	return nil
}

func (w *world) Start(_ context.Context, host, session, dir, label string, argv []string) (rex.Pane, error) {
	if err := w.fail("Start"); err != nil {
		return rex.Pane{}, err
	}
	p := rex.Pane{Block: fmt.Sprintf("block:%d", len(w.panes)+1), Label: label}
	w.panes = append(w.panes, pane{Pane: p, host: host, session: session, argv: strings.Join(argv, " ")})
	return p, nil
}

func (w *world) Panes(_ context.Context, host, session string) ([]rex.Pane, error) {
	if w.unreachable[host] {
		return nil, fmt.Errorf("%s: connection refused", host)
	}
	var ps []rex.Pane
	for _, p := range w.panes {
		if p.host == host && p.session == session {
			ps = append(ps, p.Pane)
		}
	}
	return ps, nil
}

func (w *world) Ready(_ context.Context, host string) error {
	if w.sshDown {
		return fmt.Errorf("%s: no ssh", host)
	}
	return nil
}

func (w *world) Run(_ context.Context, host, script string) error {
	if err := w.fail("Run"); err != nil {
		return err
	}
	w.ran = append(w.ran, host+": "+script)
	return nil
}

func (w *world) Write(_ context.Context, host, path, content string) error {
	if err := w.fail("Write"); err != nil {
		return err
	}
	key := host + ":" + path + ": "
	w.files = slices.DeleteFunc(w.files, func(f string) bool { return strings.HasPrefix(f, key) })
	w.files = append(w.files, key+content)
	return nil
}

func (w *world) String() string {
	var b strings.Builder
	for _, m := range w.machines {
		fmt.Fprintf(&b, "machine %s %s from %s, ttl %s\n", m.Name, m.Status, w.snapshots[m.Name], m.TTL)
	}
	for _, h := range w.hosts {
		fmt.Fprintf(&b, "host %s\n", h)
	}
	for _, s := range w.sessions {
		fmt.Fprintf(&b, "session %s/%s in %s\n", s.host, s.name, s.dir)
	}
	for _, f := range w.files {
		fmt.Fprintf(&b, "file %s\n", f)
	}
	for _, r := range w.ran {
		fmt.Fprintf(&b, "ran on %s\n", r)
	}
	for _, p := range w.panes {
		fmt.Fprintf(&b, "pane %s %s in %s/%s: %s\n", p.Block, p.Label, p.host, p.session, p.argv)
	}
	return b.String()
}
