package petek_test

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
	"github.com/ibrhmkoz/alel/pkg/petek"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

func TestOnARealVM(t *testing.T) {
	if os.Getenv("PETEK_E2E") == "" {
		t.Skip("set PETEK_E2E=1 to make a boxd VM; see README.md, Development")
	}
	ctx := t.Context()
	cfg := petek.Config{
		Snapshot: "alel-base", TTL: "1h", Dir: "/home/boxd/alel",
		Files: []petek.File{{Path: ".petek-e2e/rules.md", Content: "be brief\n"}},
	}
	// A run that died halfway leaves petek-e2e behind. Start clean.
	if err := petek.Remove(ctx, "petek-e2e"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := petek.Remove(context.Background(), "petek-e2e"); err != nil {
			t.Errorf("cleanup: %v; remove VM petek-e2e by hand", err)
		}
	})

	vm, err := petek.Up(ctx, "petek-e2e", cfg)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, vm.Host(), "petek-e2e.petek")
	assert.EqualText(t, vm.Endpoint(), "ssh://petek-e2e.boxd")
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(hosts, "petek-e2e.petek") {
		t.Errorf("Rex hosts %q lack petek-e2e.petek", hosts)
	}
	info, err := vm.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, info, `
		petek-e2e  running
		  shell [-]
	`)
	out, err := vm.Exec(ctx, "cat ~/.petek-e2e/rules.md && pwd")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, out, "be brief\n/home/boxd/alel\n")

	// ReadFile takes a home-relative or an absolute path, and a missing
	// file is an error, not an empty answer.
	rules, err := petek.ReadFile(ctx, "petek-e2e", ".petek-e2e/rules.md")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, rules, "be brief\n")
	rules, err = petek.ReadFile(ctx, "petek-e2e", "/home/boxd/.petek-e2e/rules.md")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, rules, "be brief\n")
	_, err = petek.ReadFile(ctx, "petek-e2e", "/tmp/petek-e2e-missing.md")
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("err = %v, want ErrNotExist", err)
	}

	vm, err = petek.Up(ctx, "petek-e2e", cfg)
	if err != nil {
		t.Fatal(err)
	}
	info, err = vm.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, info, `
		petek-e2e  running
		  shell [-]
	`)

	// echo speaks Rex's Program Status Protocol as Claude Code and agy do.
	// For its task and for each message, it reports working, then done
	// with the message as its msg.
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
		petek-e2e  running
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

	// Ask: send, then wait, each from a fresh FindTab, as two kovan
	// processes would. Send returns at once. The Wait after it sees the
	// answer, not the report before.
	sender, err := petek.FindTab(ctx, "petek-e2e", "echo")
	if err != nil {
		t.Fatal(err)
	}
	if err := sender.Send(ctx, "then open a PR"); err != nil {
		t.Fatal(err)
	}
	waiter, err := petek.FindTab(ctx, "petek-e2e", "echo")
	if err != nil {
		t.Fatal(err)
	}
	answer, err := waiter.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, answer, "echo [done]: then open a PR")
	screen, err = waiter.Screen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(screen, "then open a PR") {
		t.Errorf("screen lacks the message:\n%s", screen)
	}

	// Interrupt and queue: Send never waits. The second goes while echo
	// works on the first, and waits in the terminal until echo reads it.
	// Both get answered.
	busy, err := petek.FindTab(ctx, "petek-e2e", "echo")
	if err != nil {
		t.Fatal(err)
	}
	if err := busy.Send(ctx, "first"); err != nil {
		t.Fatal(err)
	}
	if err := busy.Send(ctx, "second"); err != nil {
		t.Fatal(err)
	}
	// Wait may end at the answer to first, which was the turn running.
	// Then wait again, as ADR-0010 says.
	for {
		answer, err = busy.Wait(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if answer.Status.Msg == "second" {
			break
		}
		assert.Prints(t, answer, "echo [done]: first")
	}
	assert.Prints(t, answer, "echo [done]: second")
	screen, err = busy.Screen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, message := range []string{"first", "second"} {
		if !strings.Contains(screen, message) {
			t.Errorf("screen lacks %q:\n%s", message, screen)
		}
	}
	_, err = petek.FindTab(ctx, "petek-e2e", "nothing")
	if !errors.Is(err, petek.ErrNoTab) {
		t.Errorf("FindTab of a missing label: %v, want ErrNoTab", err)
	}
	assert.EqualText(t, err.Error(), `no tab: petek-e2e has no tab "nothing"`)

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
	found, err := petek.FindTab(ctx, "petek-e2e", "echo-2")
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
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Start of a silent program: %v, want the deadline", err)
	}
	// Over a slow ssh the deadline can end inside rex run. Then there is
	// no tab to look at, and the deadline error is all Start owes us.
	if quiet != nil {
		status, err = quiet.Status(ctx)
		if err != nil {
			t.Fatal(err)
		}
		assert.Prints(t, status, "[-]")
	}

	// List and Info read the same tabs, in Rex's order.
	info, err = vm.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	f, err := petek.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.String(), info.String()) {
		t.Errorf("List lacks\n%s\nin\n%s", info, f)
	}

	// List puts back a Rex host that went missing, and shows the tabs.
	if err := rex.RemoveHost(ctx, "petek-e2e.petek"); err != nil {
		t.Fatal(err)
	}
	f, err = petek.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.String(), info.String()) {
		t.Errorf("List lacks\n%s\nin\n%s", info, f)
	}

	// Up starts a stopped VM. ssh alone would not wake it.
	if out, err := exec.CommandContext(ctx, "boxd", "machine", "stop", "petek-e2e").CombinedOutput(); err != nil {
		t.Fatalf("boxd machine stop: %v: %s", err, out)
	}
	// ssh cannot wake a stopped VM. FindTab says so.
	_, err = petek.FindTab(ctx, "petek-e2e", "echo")
	assert.EqualText(t, fmt.Sprint(err), "no tab: petek-e2e is stopped")
	if !errors.Is(err, petek.ErrStopped) {
		t.Errorf("FindTab of a stopped VM: %v, want ErrStopped", err)
	}
	vm, err = petek.Up(ctx, "petek-e2e", cfg)
	if err != nil {
		t.Fatal(err)
	}
	info, err = vm.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, info, `
		petek-e2e  running
		  shell [-]
	`)
	// A restarted VM has only its shell.
	_, err = petek.FindTab(ctx, "petek-e2e", "echo")
	assert.EqualText(t, fmt.Sprint(err), `no tab: petek-e2e has no tab "echo"`)

	// Up fast-forwards a clean main that fell behind origin, and leaves
	// a dirty one where it is.
	out, err = vm.Exec(ctx, "git switch -q main && git reset -q --hard origin/main~1 && git rev-parse origin/main")
	if err != nil {
		t.Fatal(err)
	}
	vm, err = petek.Up(ctx, "petek-e2e", cfg)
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
	vm, err = petek.Up(ctx, "petek-e2e", cfg)
	if err != nil {
		t.Fatal(err)
	}
	head, err = vm.Exec(ctx, "git rev-parse HEAD")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, head, out)

	if err := petek.Remove(ctx, "petek-e2e"); err != nil {
		t.Fatal(err)
	}
	f, err = petek.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.String(), "petek-e2e") {
		t.Errorf("petek-e2e still listed:\n%s", f)
	}
	_, err = petek.FindTab(ctx, "petek-e2e", "echo")
	assert.EqualText(t, fmt.Sprint(err), "no tab: VM petek-e2e is gone")
}

func TestListRemovesOrphanHost(t *testing.T) {
	if os.Getenv("PETEK_E2E") == "" {
		t.Skip("set PETEK_E2E=1; see README.md, Development")
	}
	// A Rex host alone stands in for a VM that boxd deleted for its TTL.
	ctx := t.Context()
	if err := rex.EnsureHost(ctx, "petek-orphan.petek", "ssh://petek-orphan.boxd"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := petek.Remove(context.Background(), "petek-orphan"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	f, err := petek.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.String(), "petek-orphan") {
		t.Errorf("petek-orphan listed:\n%s", f)
	}
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(hosts, "petek-orphan.petek") {
		t.Errorf("List left orphan host petek-orphan.petek in %q", hosts)
	}
}

func TestFindTabWaitsForABootingVM(t *testing.T) {
	if os.Getenv("PETEK_E2E") == "" {
		t.Skip("set PETEK_E2E=1 to make a boxd VM; see README.md, Development")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	cfg := petek.Config{Snapshot: "alel-base", TTL: "1h", Dir: "/home/boxd/alel"}
	if err := petek.Remove(ctx, "petek-e2e-boot"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := petek.Remove(context.Background(), "petek-e2e-boot"); err != nil {
			t.Errorf("cleanup: %v; remove VM petek-e2e-boot by hand", err)
		}
	})

	// The VM is not there yet: no tab, at once.
	_, err := petek.FindTab(ctx, "petek-e2e-boot", "echo")
	assert.EqualText(t, fmt.Sprint(err), "no tab: VM petek-e2e-boot is gone")

	upErr := make(chan error, 1)
	go func() {
		_, err := petek.Up(ctx, "petek-e2e-boot", cfg)
		upErr <- err
	}()
	// Poll from the start. Some calls land while boxd lists the VM and its
	// DNS is down. None may fail with an ssh error.
	for {
		_, err := petek.FindTab(ctx, "petek-e2e-boot", "echo")
		if err != nil && !errors.Is(err, petek.ErrNoTab) {
			t.Fatalf("FindTab while the VM boots: %v, want a tab or ErrNoTab", err)
		}
		select {
		case err := <-upErr:
			if err != nil {
				t.Fatal(err)
			}
			_, err = petek.FindTab(ctx, "petek-e2e-boot", "echo")
			assert.EqualText(t, fmt.Sprint(err), `no tab: petek-e2e-boot has no tab "echo"`)
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
}
