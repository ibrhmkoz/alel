package herd_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/ibrhmkoz/allele/internal/herd"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

// TestOnARealVM runs herd against real boxd, Rex and ssh: herd only
// composes those commands, so a fake of them would test the fake. It
// makes VM herd-e2e from allele-base (about a minute, one of the org's
// machine slots, a cent of credit), so it runs only with HERD_E2E=1:
//
//	make herd-e2e
func TestOnARealVM(t *testing.T) {
	if os.Getenv("HERD_E2E") == "" {
		t.Skip("set HERD_E2E=1 to make a boxd VM; see make herd-e2e")
	}
	ctx := t.Context()
	h := &herd.Herd{
		Snapshot: "allele-base", TTL: "1h", Dir: "/home/boxd/allele",
		Files: []herd.File{{Path: ".herd-e2e/rules.md", Content: "be brief\n"}},
	}
	// A run that died halfway leaves herd-e2e behind; start clean.
	if err := h.Remove(ctx, "herd-e2e"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.Remove(context.Background(), "herd-e2e"); err != nil {
			t.Errorf("cleanup: %v; remove VM herd-e2e by hand", err)
		}
	})

	vm, err := h.Up(ctx, "herd-e2e")
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, vm, `
		herd-e2e  running
		  shell  -
	`)
	out, err := vm.Run(ctx, "cat ~/.herd-e2e/rules.md && pwd")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, out, "be brief\n/home/boxd/allele\n")

	vm, err = h.Up(ctx, "herd-e2e")
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, vm, `
		herd-e2e  running
		  shell  -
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
	if err := tab.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, vm, `
		herd-e2e  running
		  shell  -
		  echo  done     fix "item 4": it's $HOME, `+"`id`"+`, -x
	`)

	if err := tab.Send(ctx, "and run make ci"); err != nil {
		t.Fatal(err)
	}
	if err := tab.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, tab, `
		echo  done     and run make ci
	`)
	screen, err := tab.Screen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(screen, "and run make ci") {
		t.Errorf("screen lacks the message:\n%s", screen)
	}

	// Two agents at once: the caller runs each Send and Wait in its own
	// goroutine and waits for both.
	a, err := vm.Start(ctx, "a", echo...)
	if err != nil {
		t.Fatal(err)
	}
	b, err := vm.Start(ctx, "b", echo...)
	if err != nil {
		t.Fatal(err)
	}
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		if err := a.Send(gctx, "first"); err != nil {
			return err
		}
		return a.Wait(gctx)
	})
	g.Go(func() error {
		if err := b.Send(gctx, "second"); err != nil {
			return err
		}
		return b.Wait(gctx)
	})
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, vm, `
		herd-e2e  running
		  shell  -
		  echo  done     and run make ci
		  a  done     first
		  b  done     second
	`)

	// A program that reports no state leaves Wait waiting until ctx ends.
	quiet, err := vm.Start(ctx, "sleep", "sleep", "600")
	if err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 3*time.Second)
	err = quiet.Wait(short)
	cancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Wait on a silent program: %v, want the deadline", err)
	}

	f, err := h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.String(), vm.String()) {
		t.Errorf("List lacks\n%s\nin\n%s", vm, f)
	}

	// Up fast-forwards a clean main that fell behind origin, and leaves
	// a dirty one where it is.
	out, err = vm.Run(ctx, "git switch -q main && git reset -q --hard origin/main~1 && git rev-parse origin/main")
	if err != nil {
		t.Fatal(err)
	}
	vm, err = h.Up(ctx, "herd-e2e")
	if err != nil {
		t.Fatal(err)
	}
	head, err := vm.Run(ctx, "git rev-parse HEAD")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, head, out)

	out, err = vm.Run(ctx, "git reset -q --hard origin/main~1 && echo x >> README.md && git rev-parse HEAD")
	if err != nil {
		t.Fatal(err)
	}
	vm, err = h.Up(ctx, "herd-e2e")
	if err != nil {
		t.Fatal(err)
	}
	head, err = vm.Run(ctx, "git rev-parse HEAD")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, head, out)

	if err := h.Remove(ctx, "herd-e2e"); err != nil {
		t.Fatal(err)
	}
	f, err = h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.String(), "herd-e2e") {
		t.Errorf("herd-e2e still listed:\n%s", f)
	}
}

// A Rex host whose VM boxd deleted for its TTL shows in List as an
// orphan, and Remove takes it. No VM is made.
func TestOrphanHost(t *testing.T) {
	if os.Getenv("HERD_E2E") == "" {
		t.Skip("set HERD_E2E=1; see make herd-e2e")
	}
	ctx := t.Context()
	h := &herd.Herd{}
	if out, err := exec.CommandContext(ctx, "rex", "hosts", "add", "herd-orphan.boxd", "ssh://herd-orphan.boxd").CombinedOutput(); err != nil {
		t.Fatalf("rex hosts add: %v: %s", err, out)
	}
	t.Cleanup(func() {
		if err := h.Remove(context.Background(), "herd-orphan"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	f, err := h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.String(), "herd-orphan.boxd: Rex host without a VM; herd rm herd-orphan\n") {
		t.Fatalf("no orphan line in\n%s", f)
	}

	if err := h.Remove(ctx, "herd-orphan"); err != nil {
		t.Fatal(err)
	}
	f, err = h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.String(), "herd-orphan") {
		t.Errorf("herd-orphan still listed:\n%s", f)
	}
}
