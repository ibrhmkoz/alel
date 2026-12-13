package rex_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// echo reports working, then done with the text as its message. It does so
// for its first argument, then for each line it reads.
var echo = []string{"sh", "-c", `
	report() { printf '\033]7501;state=%s:app=echo:msg=%s\033\\' "$1" "$(printf %s "$2" | base64 | tr -d '\n')"; }
	answer() { report working "$1"; sleep 1; report done "$1"; }
	[ -n "$1" ] && answer "$1"
	while IFS= read -r line; do answer "$line"; done`, "echo"}

func TestTalkToAProgram(t *testing.T) {
	if os.Getenv("REX_E2E") == "" {
		t.Skip("set REX_E2E=1 to open a session in this machine's Rex; see README.md, Development")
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

	b, err := s.Start(ctx, "echo", dir, append(echo, "fix item 4")...)
	if err != nil {
		t.Fatal(err)
	}
	status, err := b.Wait(ctx, rex.Status{})
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, "[done]: fix item 4")
	info, err := b.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, info, "echo [done]: fix item 4")

	// The message holds what a shell would expand. It arrives as typed.
	if err := b.Send(ctx, `it's "$HOME", `+"`id`"); err != nil {
		t.Fatal(err)
	}
	status, err = b.Wait(ctx, status)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, `[done]: it's "$HOME", `+"`id`")

	// Text sent before a program starts is lost. Wait for its first report.
	busy, err := s.Start(ctx, "busy", dir, append(echo, "long task")...)
	if err != nil {
		t.Fatal(err)
	}
	status, err = busy.Wait(ctx, rex.Status{})
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, "[done]: long task")

	// next goes while the program works on first. It waits in the terminal.
	if err := busy.Send(ctx, "first"); err != nil {
		t.Fatal(err)
	}
	if err := busy.Send(ctx, "next"); err != nil {
		t.Fatal(err)
	}
	// Wait may see the answer to first. Then wait again.
	for status.Msg != "next" {
		status, err = busy.Wait(ctx, status)
		if err != nil {
			t.Fatal(err)
		}
	}
	assert.Prints(t, status, "[done]: next")

	if err := busy.Press(ctx, "o", "k", "enter"); err != nil {
		t.Fatal(err)
	}
	status, err = busy.Wait(ctx, status)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, "[done]: ok")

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
		  busy [done]: ok
	`)

	found, err := s.Block(ctx, "busy")
	if err != nil {
		t.Fatal(err)
	}
	info, err = found.Info(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, info, "busy [done]: ok")
	if _, err := s.Block(ctx, "nothing"); err == nil {
		t.Errorf("Block of a missing label found one")
	}
	if _, err := s.Start(ctx, "busy", dir, append(echo, "twin")...); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Block(ctx, "busy"); err == nil {
		t.Errorf("Block of a label two tabs share found one")
	}

	// Closing twice succeeds.
	if err := b.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if err := b.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Block(ctx, "echo"); err == nil {
		t.Errorf("closed tab echo still found")
	}

	sessions, err := rex.Local().Sessions(ctx, rex.SessionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(sessions, func(o *rex.Session) bool { return o.Label() == "rex-test" }) {
		t.Errorf("rex-test not among %v", sessions)
	}

	// A run that died halfway may have left sessions of this label.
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

func TestExists(t *testing.T) {
	if os.Getenv("REX_E2E") == "" {
		t.Skip("set REX_E2E=1; see README.md, Development")
	}
	ctx := t.Context()
	s, err := rex.Local().NewSession(ctx, "rex-test-exists", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Kill(context.Background()) })
	sleeper := []string{"sh", "-c", `printf '\033]7501;state=done:app=sleeper\033\\'; sleep 600`}

	old, err := s.Start(ctx, "tab", t.TempDir(), sleeper...)
	if err != nil {
		t.Fatal(err)
	}
	exists, err := old.Exists(ctx)
	if err != nil || !exists {
		t.Errorf("Exists of an open tab = %v, %v, want true", exists, err)
	}
	if err := old.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Start(ctx, "tab", t.TempDir(), sleeper...); err != nil {
		t.Fatal(err)
	}
	exists, err = old.Exists(ctx)
	if err != nil || exists {
		t.Errorf("Exists of a closed tab whose label is taken again = %v, %v, want false", exists, err)
	}

	fresh, err := s.Block(ctx, "tab")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Kill(ctx); err != nil {
		t.Fatal(err)
	}
	exists, err = fresh.Exists(ctx)
	if err != nil || exists {
		t.Errorf("Exists in a killed session = %v, %v, want false", exists, err)
	}
}

func TestSilentProgram(t *testing.T) {
	if os.Getenv("REX_E2E") == "" {
		t.Skip("set REX_E2E=1; see README.md, Development")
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

	// A program that never reports makes Start wait until ctx ends. It
	// still returns the block, since the program runs on.
	short, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	b, err := s.Start(short, "sleep", dir, "sleep", "600")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Start = %v, want the deadline", err)
	}
	status, err := b.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, status, "[-]")

	short, cancel = context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if _, err := b.Wait(short, rex.Status{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Wait = %v, want the deadline", err)
	}
}

func TestEnsureSessionAtOnce(t *testing.T) {
	if os.Getenv("REX_E2E") == "" {
		t.Skip("set REX_E2E=1 to open a session in this machine's Rex; see README.md, Development")
	}
	ctx := t.Context()
	dir := t.TempDir()
	server := rex.Local()
	t.Cleanup(func() {
		sessions, err := server.Sessions(context.Background(), rex.SessionFilter{Label: "rex-test-ensure"})
		if err != nil {
			t.Errorf("cleanup: %v", err)
		}
		for _, s := range sessions {
			if err := s.Kill(context.Background()); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})

	var g errgroup.Group
	for range 4 {
		g.Go(func() error {
			_, err := server.EnsureSession(ctx, "rex-test-ensure", dir)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	sessions, err := server.Sessions(ctx, rex.SessionFilter{Label: "rex-test-ensure"})
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Errorf("%d sessions labeled rex-test-ensure, want 1", len(sessions))
	}
}

func TestHostsAtOnce(t *testing.T) {
	if os.Getenv("REX_E2E") == "" {
		t.Skip("set REX_E2E=1; see README.md, Development")
	}
	ctx := t.Context()
	t.Cleanup(func() {
		if err := rex.RemoveHost(context.Background(), "rex-test.example"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	var g errgroup.Group
	for range 4 {
		g.Go(func() error { return rex.EnsureHost(ctx, "rex-test.example", "ssh://rex-test.example") })
	}
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		g.Go(func() error { return rex.RemoveHost(ctx, "rex-test.example") })
	}
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	hosts, err := rex.Hosts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(hosts, "rex-test.example") {
		t.Errorf("rex-test.example still in %q", hosts)
	}
}
