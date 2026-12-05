package kovan_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kovan"
	"github.com/ibrhmkoz/alel/pkg/petek"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// It makes VM kovan-e2e (a minute, a machine slot, a cent, a short
// Claude turn), so it runs only with KOVAN_E2E=1, as make e2e sets. The
// VM, its tabs and the host are petek's, tested in its own e2e test.
// This tests what kovan adds: real Claude, and the VM's only agent.
func TestClaudeOnARealVM(t *testing.T) {
	if os.Getenv("KOVAN_E2E") == "" {
		t.Skip("set KOVAN_E2E=1 to make a boxd VM; see make e2e")
	}
	ctx := t.Context()
	cfg := petek.Config{Snapshot: "alel-base", TTL: "1h", Dir: "/home/boxd/alel"}
	// A run that died halfway leaves kovan-e2e behind; start clean.
	if err := petek.Remove(ctx, "kovan-e2e"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := petek.Remove(context.Background(), "kovan-e2e"); err != nil {
			t.Errorf("cleanup: %v; remove VM kovan-e2e by hand", err)
		}
	})
	vm, err := petek.Up(ctx, "kovan-e2e", cfg)
	if err != nil {
		t.Fatal(err)
	}

	// With no agent, FindTab says how to start one.
	_, err = kovan.FindTab(ctx, "kovan-e2e", "")
	assert.EqualText(t, fmt.Sprint(err), "no tab: kovan-e2e has no agent: kovan run kovan-e2e AGENT")
	if !errors.Is(err, petek.ErrNoTab) {
		t.Errorf("%v is not ErrNoTab", err)
	}

	// Claude reports done with no message, so its answers are read off
	// the screen.
	claude, err := vm.Start(ctx, "claude", kovan.Claude("Reply with only the word PONG.")...)
	if err != nil {
		t.Fatal(err)
	}
	status, err := claude.Wait(ctx, rex.Status{})
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, "[done]")
	screen, err := claude.Screen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(screen, "● PONG") {
		t.Errorf("no PONG after the first turn:\n%s", screen)
	}
	// kovan send and wait, as the orchestrating agent runs them: each a
	// new process that knows no earlier status. With no label, they find
	// the VM's only agent.
	found, err := kovan.FindTab(ctx, "kovan-e2e", "")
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
	answer, err := found.Wait(ctx)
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

	// With two agents, FindTab needs the label.
	if _, err := vm.Start(ctx, "echo", "sh", "-c", `printf '\033]7501;state=done:app=echo\033\\'; sleep 600`); err != nil {
		t.Fatal(err)
	}
	_, err = kovan.FindTab(ctx, "kovan-e2e", "")
	assert.EqualText(t, fmt.Sprint(err), "kovan-e2e has agents claude, echo: name one")
}
