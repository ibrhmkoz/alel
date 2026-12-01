package ssh_test

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/ibrhmkoz/allele/internal/ssh"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

// fake records each command with its stdin, and fails the first
// failures calls.
type fake struct {
	cmds     []string
	failures int
}

func (f *fake) run(_ context.Context, stdin io.Reader, argv ...string) ([]byte, error) {
	cmd := strings.Join(argv, " ")
	if stdin != nil {
		in, _ := io.ReadAll(stdin)
		cmd += " <<< " + string(in)
	}
	f.cmds = append(f.cmds, cmd)
	if len(f.cmds) <= f.failures {
		return nil, errors.New("Could not resolve hostname")
	}
	return nil, nil
}

func (f *fake) String() string { return strings.Join(f.cmds, "\n") }

func TestReadyRetriesUntilTheHostAnswers(t *testing.T) {
	f := &fake{failures: 2}
	c := ssh.New(f.run).WithRetry(5, time.Millisecond)

	if err := c.Ready(t.Context(), "feat-a.boxd"); err != nil {
		t.Fatal(err)
	}

	assert.Prints(t, f, `
		ssh -o BatchMode=yes -o ConnectTimeout=5 feat-a.boxd true
		ssh -o BatchMode=yes -o ConnectTimeout=5 feat-a.boxd true
		ssh -o BatchMode=yes -o ConnectTimeout=5 feat-a.boxd true
	`)
}

func TestReadyGivesUp(t *testing.T) {
	f := &fake{failures: 99}
	c := ssh.New(f.run).WithRetry(3, time.Millisecond)

	err := c.Ready(t.Context(), "feat-a.boxd")

	assert.EqualText(t, err.Error(), "feat-a.boxd: no ssh after 3 tries: Could not resolve hostname")
	if len(f.cmds) != 3 {
		t.Errorf("tried %d times, want 3", len(f.cmds))
	}
}

func TestReadyStopsWhenCanceled(t *testing.T) {
	f := &fake{failures: 99}
	c := ssh.New(f.run).WithRetry(3, time.Hour)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := c.Ready(ctx, "feat-a.boxd")

	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want canceled", err)
	}
}

func TestRunUsesALoginShell(t *testing.T) {
	f := &fake{}

	if err := ssh.New(f.run).Run(t.Context(), "feat-a.boxd", `cd ~/allele && echo "it's"`); err != nil {
		t.Fatal(err)
	}

	assert.Prints(t, f, `
		ssh feat-a.boxd bash -lc 'cd ~/allele && echo "it'\''s"'
	`)
}

func TestWrite(t *testing.T) {
	f := &fake{}

	if err := ssh.New(f.run).Write(t.Context(), "feat-a.boxd", ".claude/rules/laptop-CLAUDE.md", "be brief"); err != nil {
		t.Fatal(err)
	}

	assert.Prints(t, f, `
		ssh feat-a.boxd mkdir -p "$(dirname '.claude/rules/laptop-CLAUDE.md')" && cat > '.claude/rules/laptop-CLAUDE.md' <<< be brief
	`)
}

func TestQuoteSurvivesAShell(t *testing.T) {
	for _, s := range []string{"", "plain", "it's", `"$HOME" $(rm -rf /) ` + "`x`", "a\nb", `\'`} {
		out, err := exec.Command("sh", "-c", "printf %s "+ssh.Quote(s)).Output()
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != s {
			t.Errorf("sh read Quote(%q) as %q", s, out)
		}
	}
}

func TestNewDefaultsToTheRealCLI(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	err := ssh.New(nil).Run(t.Context(), "h", "true")

	if err == nil || !strings.Contains(err.Error(), "executable file not found") {
		t.Errorf("err = %v, want ssh not found", err)
	}
}

func TestNewTriesForAMinute(t *testing.T) {
	f := &fake{failures: 99}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	err := ssh.New(f.run).Ready(ctx, "h")

	if !errors.Is(err, context.DeadlineExceeded) || len(f.cmds) != 1 {
		t.Errorf("err = %v after %d tries; want a wait of seconds after the first", err, len(f.cmds))
	}
}

func TestWritePassesOnErrors(t *testing.T) {
	f := &fake{failures: 1}

	err := ssh.New(f.run).Write(t.Context(), "feat-a.boxd", "x", "y")

	if err == nil {
		t.Error("Write hid the ssh error")
	}
}
