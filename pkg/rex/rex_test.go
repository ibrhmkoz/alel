package rex_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// These tests open sessions in this machine's Rex, which its app shows
// for a few seconds, so they run only with REX_E2E=1, as make e2e sets.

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
	info, err := b.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, info, "echo [done]: fix item 4")

	// The message holds what a shell would expand; it arrives as typed.
	if err := b.Send(ctx, `it's "$HOME", `+"`id`"); err != nil {
		t.Fatal(err)
	}
	status, err := b.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, `[done]: it's "$HOME", `+"`id`")

	// Start returns mid-turn; Send waits for that turn before it types.
	busy, err := s.Start(ctx, "busy", dir, append(echo, "long task")...)
	if err != nil {
		t.Fatal(err)
	}
	if err := busy.Send(ctx, "next"); err != nil {
		t.Fatal(err)
	}
	status, err = busy.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, "[done]: next")

	screen, err := b.Screen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(screen, `it's "$HOME", `+"`id`") {
		t.Errorf("screen lacks the message:\n%s", screen)
	}

	sessionInfo, err := s.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, sessionInfo, `
		rex-test
		  shell [-]
		  echo [done]: it's "$HOME", `+"`id`"+`
		  busy [done]: next
	`)

	sessions, err := rex.Local().Sessions(ctx, rex.SessionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(sessions, func(o *rex.Session) bool { return o.Label() == "rex-test" }) {
		t.Errorf("rex-test not among %v", sessions)
	}

	// A filter keeps only the sessions of its label: this one, and any a
	// run that died halfway left behind.
	sessions, err = rex.Local().Sessions(ctx, rex.SessionFilter{Label: "rex-test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) == 0 || slices.ContainsFunc(sessions, func(o *rex.Session) bool { return o.Label() != "rex-test" }) {
		t.Errorf("Sessions labeled rex-test = %v", sessions)
	}

	sessions, err = rex.Local().Sessions(ctx, rex.SessionFilter{Label: "rex-test-nothing"})
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 0 {
		t.Errorf("Sessions labeled rex-test-nothing = %v, want none", sessions)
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
	status, err := b.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, "[-]")
}

func TestHosts(t *testing.T) {
	if os.Getenv("REX_E2E") == "" {
		t.Skip("set REX_E2E=1; see make e2e")
	}
	ctx := t.Context()
	t.Cleanup(func() {
		if err := rex.RemoveHost(context.Background(), "rex-test.invalid"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	// A second EnsureHost finds the host instead of failing on it.
	if err := rex.EnsureHost(ctx, "rex-test.invalid", "ssh://rex-test.invalid"); err != nil {
		t.Fatal(err)
	}
	if err := rex.EnsureHost(ctx, "rex-test.invalid", "ssh://rex-test.invalid"); err != nil {
		t.Fatal(err)
	}
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(hosts, "rex-test.invalid") {
		t.Errorf("ensured host missing from %v", hosts)
	}

	// Removing a host that's gone succeeds.
	if err := rex.RemoveHost(ctx, "rex-test.invalid"); err != nil {
		t.Fatal(err)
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
