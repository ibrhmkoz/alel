package kovan_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kovan"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// It makes VM kovan-e2e (a minute, a machine slot, a cent, a short
// Claude turn), so it runs only with KOVAN_E2E=1, as make e2e sets.
func TestOnARealVM(t *testing.T) {
	if os.Getenv("KOVAN_E2E") == "" {
		t.Skip("set KOVAN_E2E=1 to make a boxd VM; see make e2e")
	}
	ctx := t.Context()
	cfg := kovan.Config{
		Snapshot: "alel-base", TTL: "1h", Dir: "/home/boxd/alel",
		Files: []kovan.File{{Path: ".kovan-e2e/rules.md", Content: "be brief\n"}},
	}
	// A run that died halfway leaves kovan-e2e behind; start clean.
	if err := kovan.Remove(ctx, "kovan-e2e"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := kovan.Remove(context.Background(), "kovan-e2e"); err != nil {
			t.Errorf("cleanup: %v; remove VM kovan-e2e by hand", err)
		}
	})

	vm, err := kovan.Up(ctx, "kovan-e2e", cfg)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, vm.Host(), "kovan-e2e.kovan")
	assert.EqualText(t, vm.Endpoint(), "ssh://kovan-e2e.boxd")
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(hosts, "kovan-e2e.kovan") {
		t.Errorf("Rex hosts %q lack kovan-e2e.kovan", hosts)
	}
	info, err := vm.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, info, `
		kovan-e2e  running
		  shell [-]
	`)
	out, err := vm.Exec(ctx, "cat ~/.kovan-e2e/rules.md && pwd")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, out, "be brief\n/home/boxd/alel\n")

	vm, err = kovan.Up(ctx, "kovan-e2e", cfg)
	if err != nil {
		t.Fatal(err)
	}
	info, err = vm.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, info, `
		kovan-e2e  running
		  shell [-]
	`)

	// echo speaks Rex's Program Status Protocol as Claude Code and agy
	// do: for its task, then for each message, it reports working, then
	// done with the message as its msg.
	echo := []string{"sh", "-c", `
		report() { printf '\033]7501;state=%s:app=echo:msg=%s\033\\' "$1" "$(printf %s "$2" | base64 | tr -d '\n')"; }
		answer() { report working "$1"; sleep 1; report done "$1"; }
		answer "$1"
		while IFS= read -r line; do answer "$line"; done`, "echo"}
	task := `fix "item 4": it's $HOME, ` + "`id`" + `, -x`
	tab, err := vm.Start(ctx, "echo", append(echo, task)...)
	if err != nil {
		t.Fatal(err)
	}
	status, err := tab.Wait(ctx, rex.Status{})
	if err != nil {
		t.Fatal(err)
	}
	info, err = vm.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, info, `
		kovan-e2e  running
		  shell [-]
		  echo [done]: fix "item 4": it's $HOME, `+"`id`"+`, -x
	`)

	if err := tab.Send(ctx, "and run make ci"); err != nil {
		t.Fatal(err)
	}
	status, err = tab.Wait(ctx, status)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, "[done]: and run make ci")
	screen, err := tab.Screen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(screen, "and run make ci") {
		t.Errorf("screen lacks the message:\n%s", screen)
	}

	// FindTab finds a tab by the VM's name alone, as kovan send, wait
	// and screen do. With no label it finds the VM's only agent.
	found, err := kovan.FindTab(ctx, "kovan-e2e", "")
	if err != nil {
		t.Fatal(err)
	}
	// Send returns once the agent took the message. So the Wait after
	// it sees the answer, not the report before.
	sent, err := found.Send(ctx, "then open a PR")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, sent.Status.Msg, "then open a PR")
	answer, err := found.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, answer, "echo [done]: then open a PR")
	screen, err = found.Screen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(screen, "then open a PR") {
		t.Errorf("screen lacks the message:\n%s", screen)
	}
	_, err = kovan.FindTab(ctx, "kovan-e2e", "nothing")
	if !errors.Is(err, kovan.ErrNoTab) {
		t.Errorf("FindTab of a missing label: %v, want ErrNoTab", err)
	}
	assert.EqualText(t, err.Error(), `no tab: kovan-e2e has no tab "nothing"`)

	// A second tab with the same label gets a number.
	again, err := vm.Start(ctx, "echo", append(echo, "again")...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := again.Wait(ctx, rex.Status{}); err != nil {
		t.Fatal(err)
	}
	info2, err := again.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, info2, "echo-2 [done]: again")
	assert.EqualText(t, again.Label(), "echo-2")
	// With two agents, FindTab needs the label.
	_, err = kovan.FindTab(ctx, "kovan-e2e", "")
	assert.EqualText(t, fmt.Sprint(err), "kovan-e2e has agents echo, echo-2: name one")
	found, err = kovan.FindTab(ctx, "kovan-e2e", "echo-2")
	if err != nil {
		t.Fatal(err)
	}
	answer, err = found.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, answer, "echo-2 [done]: again")

	var a, b *rex.Block
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		a, err = vm.Start(gctx, "a", append(echo, "first")...)
		return err
	})
	g.Go(func() (err error) {
		b, err = vm.Start(gctx, "b", append(echo, "second")...)
		return err
	})
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	status, err = a.Wait(ctx, rex.Status{})
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, "[done]: first")
	status, err = b.Wait(ctx, rex.Status{})
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, "[done]: second")

	// Start waits for a program's first report. For a program that
	// never reports, it waits until ctx ends.
	short, cancel := context.WithTimeout(ctx, 15*time.Second)
	quiet, err := vm.Start(short, "sleep", "sleep", "600")
	cancel()
	if !errors.Is(err, context.DeadlineExceeded) || quiet == nil {
		t.Fatalf("Start of a silent program: %v, want the deadline and a tab", err)
	}
	status, err = quiet.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, "[-]")

	// List and Info read the same tabs, in Rex's order.
	info, err = vm.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	f, err := kovan.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.String(), info.String()) {
		t.Errorf("List lacks\n%s\nin\n%s", info, f)
	}

	// Claude reports done with no message, so its answers are read off
	// the screen.
	claude, err := vm.Start(ctx, "claude", kovan.Claude("Reply with only the word PONG.")...)
	if err != nil {
		t.Fatal(err)
	}
	status, err = claude.Wait(ctx, rex.Status{})
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, "[done]")
	screen, err = claude.Screen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(screen, "● PONG") {
		t.Errorf("no PONG after the first turn:\n%s", screen)
	}
	// kovan send and wait, as the orchestrating agent runs them: each a
	// new process that knows no earlier status.
	found, err = kovan.FindTab(ctx, "kovan-e2e", "claude")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := found.Send(ctx, "Two lines follow; reply with only their words joined by a dash.\nPING\nPANG"); err != nil {
		t.Fatal(err)
	}
	found, err = kovan.FindTab(ctx, "kovan-e2e", "claude")
	if err != nil {
		t.Fatal(err)
	}
	answer, err = found.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, answer, "claude [done]")
	screen, err = found.Screen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(screen, "● PING-PANG") {
		t.Errorf("no PING-PANG after the second turn:\n%s", screen)
	}

	// List puts back a Rex host that went missing, and shows the tabs.
	if err := rex.RemoveHost(ctx, "kovan-e2e.kovan"); err != nil {
		t.Fatal(err)
	}
	f, err = kovan.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.String(), info.String()) {
		t.Errorf("List lacks\n%s\nin\n%s", info, f)
	}

	// Up starts a stopped VM. ssh alone would not wake it.
	if out, err := exec.CommandContext(ctx, "boxd", "machine", "stop", "kovan-e2e").CombinedOutput(); err != nil {
		t.Fatalf("boxd machine stop: %v: %s", err, out)
	}
	// ssh would not wake a stopped VM. So FindTab says so.
	_, err = kovan.FindTab(ctx, "kovan-e2e", "claude")
	assert.EqualText(t, fmt.Sprint(err), "no tab: kovan-e2e is stopped: kovan up kovan-e2e")
	vm, err = kovan.Up(ctx, "kovan-e2e", cfg)
	if err != nil {
		t.Fatal(err)
	}
	info, err = vm.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, info, `
		kovan-e2e  running
		  shell [-]
	`)
	// A restarted VM has only its shell: no agent to find.
	_, err = kovan.FindTab(ctx, "kovan-e2e", "")
	assert.EqualText(t, fmt.Sprint(err), "no tab: kovan-e2e has no agent: kovan run kovan-e2e AGENT")

	// Up fast-forwards a clean main that fell behind origin, and leaves
	// a dirty one where it is.
	out, err = vm.Exec(ctx, "git switch -q main && git reset -q --hard origin/main~1 && git rev-parse origin/main")
	if err != nil {
		t.Fatal(err)
	}
	vm, err = kovan.Up(ctx, "kovan-e2e", cfg)
	if err != nil {
		t.Fatal(err)
	}
	head, err := vm.Exec(ctx, "git rev-parse HEAD")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, head, out)

	out, err = vm.Exec(ctx, "git reset -q --hard origin/main~1 && echo x >> README.md && git rev-parse HEAD")
	if err != nil {
		t.Fatal(err)
	}
	vm, err = kovan.Up(ctx, "kovan-e2e", cfg)
	if err != nil {
		t.Fatal(err)
	}
	head, err = vm.Exec(ctx, "git rev-parse HEAD")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, head, out)

	if err := kovan.Remove(ctx, "kovan-e2e"); err != nil {
		t.Fatal(err)
	}
	f, err = kovan.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.String(), "kovan-e2e") {
		t.Errorf("kovan-e2e still listed:\n%s", f)
	}
	_, err = kovan.FindTab(ctx, "kovan-e2e", "claude")
	assert.EqualText(t, fmt.Sprint(err), "no tab: VM kovan-e2e is gone")
}

// No VM is made: a Rex host alone stands in for one whose VM boxd
// deleted for its TTL. List removes it, since no command could use it.
func TestListRemovesOrphanHost(t *testing.T) {
	if os.Getenv("KOVAN_E2E") == "" {
		t.Skip("set KOVAN_E2E=1; see make e2e")
	}
	ctx := t.Context()
	if err := rex.EnsureHost(ctx, "kovan-orphan.kovan", "ssh://kovan-orphan.boxd"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := kovan.Remove(context.Background(), "kovan-orphan"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	f, err := kovan.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.String(), "kovan-orphan") {
		t.Errorf("kovan-orphan listed:\n%s", f)
	}
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(hosts, "kovan-orphan.kovan") {
		t.Errorf("List left orphan host kovan-orphan.kovan in %q", hosts)
	}
}
