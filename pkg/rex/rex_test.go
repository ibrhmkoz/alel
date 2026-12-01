package rex_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ibrhmkoz/allele/pkg/assert"
	"github.com/ibrhmkoz/allele/pkg/rex"
)

// These tests drive this machine's Rex server: package rex only runs
// the rex CLI, so a fake of it would test the fake. They open a session
// the Rex app shows for a few seconds, so they run only with REX_E2E=1:
//
//	make e2e

// echo speaks Rex's Program Status Protocol as Claude Code and agy do:
// for its first argument, then for each line it reads, it reports
// working, then done with the text as its message.
var echo = []string{"sh", "-c", `
	report() { printf '\033]7501;state=%s:app=echo:msg=%s\033\\' "$1" "$(printf %s "$2" | base64 | tr -d '\n')"; }
	answer() { report working "$1"; sleep 1; report done "$1"; }
	[ -n "$1" ] && answer "$1"
	while IFS= read -r line; do answer "$line"; done`, "echo"}

func TestTalkToAProgram(t *testing.T) {
	if os.Getenv("REX_E2E") == "" {
		t.Skip("set REX_E2E=1 to open a session in this machine's Rex; see make e2e")
	}
	ctx := t.Context()
	dir := t.TempDir()
	s, err := rex.Local().NewSession(ctx, "rex-test", dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Kill(context.Background()); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	b, err := s.Run(ctx, "echo", dir, append(echo, "fix item 4")...)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, b, `
		echo  done     fix item 4
	`)

	// The message holds what a shell would expand; it arrives as typed.
	if err := b.Send(ctx, `it's "$HOME", `+"`id`"); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, b, `
		echo  done     it's "$HOME", `+"`id`"+`
	`)

	// Start returns while echo still works on its task. A Send then
	// waits for that turn to end before it types, so it doesn't take
	// that turn's end for its own.
	busy, err := s.Start(ctx, "busy", dir, append(echo, "long task")...)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, busy, `
		busy  -
	`)
	if err := busy.Send(ctx, "next"); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, busy, `
		busy  done     next
	`)

	screen, err := b.Screen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(screen, `it's "$HOME", `+"`id`") {
		t.Errorf("screen lacks the message:\n%s", screen)
	}

	bs, err := s.Blocks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, fmt.Sprint(bs), `[shell  - echo  done     it's "$HOME", `+"`id` busy  done     next]")

	ss, err := rex.Local().Sessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(ss, func(o *rex.Session) bool { return o.Label() == "rex-test" }) {
		t.Errorf("rex-test not among %v", ss)
	}
}

func TestRunOfASilentProgramEndsWithCtx(t *testing.T) {
	if os.Getenv("REX_E2E") == "" {
		t.Skip("set REX_E2E=1; see make e2e")
	}
	ctx := t.Context()
	dir := t.TempDir()
	s, err := rex.Local().NewSession(ctx, "rex-test-silent", dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Kill(context.Background()); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	short, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	b, err := s.Run(short, "sleep", dir, "sleep", "600")

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Run = %v, want the deadline", err)
	}
	assert.Prints(t, b, `
		sleep  -
	`)
}

func TestHosts(t *testing.T) {
	if os.Getenv("REX_E2E") == "" {
		t.Skip("set REX_E2E=1; see make e2e")
	}
	ctx := t.Context()

	if err := rex.AddHost(ctx, "rex-test.invalid", "ssh://rex-test.invalid"); err != nil {
		t.Fatal(err)
	}
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(hosts, "rex-test.invalid") {
		t.Errorf("added host missing from %v", hosts)
	}

	if err := rex.RemoveHost(ctx, "rex-test.invalid"); err != nil {
		t.Fatal(err)
	}
	hosts, err = rex.Hosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(hosts, "rex-test.invalid") {
		t.Errorf("removed host still in %v", hosts)
	}
}
