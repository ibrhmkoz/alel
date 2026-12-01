package herd_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/ibrhmkoz/allele/internal/herd"
	"github.com/ibrhmkoz/allele/pkg/assert"
	"github.com/ibrhmkoz/allele/pkg/rex"
)

// TestOnARealVM runs herd against real boxd, Rex and ssh: herd only
// composes those commands, so a fake of them would test the fake. It
// makes VM herd-e2e from allele-base (about a minute, one of the org's
// machine slots, a cent of credit), so it runs only with HERD_E2E=1:
//
//	make e2e
func TestOnARealVM(t *testing.T) {
	if os.Getenv("HERD_E2E") == "" {
		t.Skip("set HERD_E2E=1 to make a boxd VM; see make e2e")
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
	out, err := vm.Exec(ctx, "cat ~/.herd-e2e/rules.md && pwd")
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
	tab, err := vm.Run(ctx, "echo", append(echo, task)...)
	if err != nil {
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

	// Two agents at once: each Run blocks, so the caller runs them in
	// goroutines and waits for both.
	var a, b *rex.Block
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		a, err = vm.Run(gctx, "a", append(echo, "first")...)
		return err
	})
	g.Go(func() (err error) {
		b, err = vm.Run(gctx, "b", append(echo, "second")...)
		return err
	})
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, a, `
		a  done     first
	`)
	assert.Prints(t, b, `
		b  done     second
	`)

	// A program that reports no state ends Run's wait only with ctx;
	// the tab stays.
	short, cancel := context.WithTimeout(ctx, 5*time.Second)
	quiet, err := vm.Run(short, "sleep", "sleep", "600")
	cancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Run of a silent program: %v, want the deadline", err)
	}
	assert.Prints(t, quiet, `
		sleep  -
	`)

	// List shows the tabs in Rex's order; Up reads them the same way,
	// while the two Runs above added theirs in whichever order they won.
	vm, err = h.Up(ctx, "herd-e2e")
	if err != nil {
		t.Fatal(err)
	}
	f, err := h.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.String(), vm.String()) {
		t.Errorf("List lacks\n%s\nin\n%s", vm, f)
	}

	// A real Claude Code: its first turn, then a message of two lines,
	// which must arrive as one. Claude reports done with no message, so
	// its answers are read off the screen; it is asked for exact words.
	claude, err := vm.Run(ctx, "claude", herd.Claude("Reply with only the word PONG.")...)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, claude, `
		claude  done
	`)
	screen, err = claude.Screen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(screen, "● PONG") {
		t.Errorf("no PONG after the first turn:\n%s", screen)
	}
	if err := claude.Send(ctx, "Two lines follow; reply with only their words joined by a dash.\nPING\nPANG"); err != nil {
		t.Fatal(err)
	}
	screen, err = claude.Screen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(screen, "● PING-PANG") {
		t.Errorf("no PING-PANG after the second turn:\n%s", screen)
	}

	// Up fast-forwards a clean main that fell behind origin, and leaves
	// a dirty one where it is.
	out, err = vm.Exec(ctx, "git switch -q main && git reset -q --hard origin/main~1 && git rev-parse origin/main")
	if err != nil {
		t.Fatal(err)
	}
	vm, err = h.Up(ctx, "herd-e2e")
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
	vm, err = h.Up(ctx, "herd-e2e")
	if err != nil {
		t.Fatal(err)
	}
	head, err = vm.Exec(ctx, "git rev-parse HEAD")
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
		t.Skip("set HERD_E2E=1; see make e2e")
	}
	ctx := t.Context()
	h := &herd.Herd{}
	if err := rex.AddHost(ctx, "herd-orphan.boxd", "ssh://herd-orphan.boxd"); err != nil {
		t.Fatal(err)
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
