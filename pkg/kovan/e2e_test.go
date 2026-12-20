package kovan_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kovan"
	"github.com/ibrhmkoz/alel/pkg/petek"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

func TestClaudeOnARealVM(t *testing.T) {
	if os.Getenv("KOVAN_E2E") == "" {
		t.Skip("set KOVAN_E2E=1 to make a boxd VM; see README.md, Development")
	}
	ctx := t.Context()
	cfg := petek.Config{Snapshot: "alel-base", TTL: "1h", Dir: "/home/boxd/alel"}
	// A run that died halfway leaves kovan-e2e behind.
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

	// Claude reports done with no message. Read its answers off the screen.
	claude, err := kovan.Start(ctx, vm, "claude", "Reply with only the word PONG.")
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
	// kovan send and wait run as new processes that know no earlier
	// status.
	found, err := kovan.FindTab(ctx, "kovan-e2e", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := found.Send(ctx, "Two lines follow; reply with only their words joined by a dash.\nPING\nPANG"); err != nil {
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
	assert.Prints(t, answer, "claude [done]\nPING-PANG")

	// A message sent while Claude writes, with no tool call left, waits
	// for a turn of its own. Wait returns that turn's reply, not the
	// story's (ADR-0018).
	if err := found.Send(ctx, "Without using any tools, write a 1200-word story about a lighthouse. End with the word DELTA."); err != nil {
		t.Fatal(err)
	}
	// Send the second message only once the story turn runs.
	for {
		status, err := found.Status(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if status.State == "working" {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err := found.Send(ctx, "Then reply with only the word ECHO."); err != nil {
		t.Fatal(err)
	}
	answer, err = found.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, answer, "claude [done]\nECHO")
	// The log shows ECHO waited. The story turn ended right after ECHO
	// came, with the story.
	tab, err := kovan.ReadFile(ctx, "kovan-e2e", ".kovan/tabs/claude")
	if err != nil {
		t.Fatal(err)
	}
	id, _, _ := strings.Cut(strings.TrimSpace(tab), " ")
	log, err := kovan.ReadFile(ctx, "kovan-e2e", ".kovan/turns/"+id+".ndjson")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(log, "\n")
	at := slices.IndexFunc(lines, func(line string) bool {
		return strings.Contains(line, `"prompt":"Then reply with only the word ECHO."`)
	})
	if at < 0 || !strings.Contains(lines[at+1], `"hook_event_name":"Stop"`) || strings.Contains(lines[at+1], `"last_assistant_message":"ECHO"`) {
		t.Errorf("ECHO did not wait behind the story:\n%s", log)
	}

	// With two agents, FindTab needs the label.
	if _, err := vm.Start(ctx, "echo", "sh", "-c", `printf '\033]7501;state=done:app=echo\033\\'; sleep 600`); err != nil {
		t.Fatal(err)
	}
	_, err = kovan.FindTab(ctx, "kovan-e2e", "")
	assert.EqualText(t, fmt.Sprint(err), "kovan-e2e has agents claude, echo: name one")
}

func TestAgyOnARealVM(t *testing.T) {
	if os.Getenv("KOVAN_E2E") == "" {
		t.Skip("set KOVAN_E2E=1 to make a boxd VM; see README.md, Development")
	}
	ctx := t.Context()
	cfg := petek.Config{Snapshot: "alel-base", TTL: "1h", Dir: "/home/boxd/alel"}
	// A run that died halfway leaves kovan-e2e behind.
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
	if _, err := kovan.Start(ctx, vm, "agy", ""); err != nil {
		t.Fatal(err)
	}

	// kovan send and wait run as new processes that know no earlier
	// status.
	found, err := kovan.FindTab(ctx, "kovan-e2e", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := found.Send(ctx, "Two lines follow; reply with only their words joined by a dash.\nPING\nPANG"); err != nil {
		t.Fatal(err)
	}
	found, err = kovan.FindTab(ctx, "kovan-e2e", "agy")
	if err != nil {
		t.Fatal(err)
	}
	answer, err := found.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, answer, "agy [done]\nPING-PANG")

	// A message sent while agy writes waits for a turn of its own. Wait
	// returns that turn's reply, not the story's (ADR-0020).
	if err := found.Send(ctx, "Without using any tools, write a 1200-word story about a lighthouse. End with the word DELTA."); err != nil {
		t.Fatal(err)
	}
	// Send the second message only once the story turn runs.
	for {
		status, err := found.Status(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if status.State == "working" {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err := found.Send(ctx, "Then reply with only the word ECHO."); err != nil {
		t.Fatal(err)
	}
	answer, err = found.Wait(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, answer, "agy [done]\nECHO")
	// The log shows ECHO waited. The story stopped after ECHO was sent.
	// ECHO's turn started after that.
	data, err := kovan.ReadFile(ctx, "kovan-e2e", ".kovan/sent/agy")
	if err != nil {
		t.Fatal(err)
	}
	var sent kovan.Sent
	if err := json.Unmarshal([]byte(data), &sent); err != nil {
		t.Fatal(err)
	}
	tab, err := kovan.ReadFile(ctx, "kovan-e2e", ".kovan/tabs/agy")
	if err != nil {
		t.Fatal(err)
	}
	id, _, _ := strings.Cut(strings.TrimSpace(tab), " ")
	log, err := kovan.ReadFile(ctx, "kovan-e2e", ".kovan/turns/"+id+".ndjson")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(log, "\n")
	at := slices.IndexFunc(lines, func(line string) bool {
		return strings.Contains(line, `"event":"start"`) && strings.Contains(line, `"input":"Then reply with only the word ECHO."`)
	})
	if at < 1 || at-1 < sent.Skip || !strings.Contains(lines[at-1], `"event":"stop"`) || !strings.Contains(lines[at-1], "write a 1200-word story") {
		t.Errorf("ECHO did not wait behind the story; sent after line %d:\n%s", sent.Skip, log)
	}
}
