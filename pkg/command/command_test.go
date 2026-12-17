package command_test

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"testing/quick"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/command"
)

func TestExecReturnsStdout(t *testing.T) {
	out, err := command.Exec(t.Context(), strings.NewReader("hi"), "sh", "-c", "cat; echo ' there'; echo noise >&2")
	if err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, string(out), "hi there\n")
}

func TestExecGivesAnEmptyStdinByDefault(t *testing.T) {
	out, err := command.Exec(t.Context(), nil, "sh", "-c", "wc -c")
	if err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, strings.TrimSpace(string(out)), "0")
}

func TestExecFailureCarriesStderr(t *testing.T) {
	_, err := command.Exec(t.Context(), nil, "sh", "-c", "echo 'no such VM' >&2; exit 3")

	assert.EqualText(t, err.Error(), "sh -c echo 'no such VM' >&2; exit 3: exit status 3: no such VM")
}

func TestExecFailureWithoutStderr(t *testing.T) {
	_, err := command.Exec(t.Context(), nil, "sh", "-c", "exit 1")

	assert.EqualText(t, err.Error(), "sh -c exit 1: exit status 1")
}

func TestExecReportsTheDeadlineThatKilledTheProgram(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	_, err := command.Exec(ctx, nil, "sleep", "30")

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Exec = %v, want the deadline, not signal: killed", err)
	}
	assert.EqualText(t, err.Error(), "sleep 30: context deadline exceeded")
}

func TestTextTrimsOuterWhitespace(t *testing.T) {
	got, err := command.Text(t.Context(), "sh", "-c", "printf '  hello world  \n\n'")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, got, "hello world")

	got, err = command.Text(t.Context(), "sh", "-c", "echo '  partial  '; echo 'bad input' >&2; exit 2")
	assert.EqualText(t, got, "partial")
	assert.EqualText(t, err.Error(), "sh -c echo '  partial  '; echo 'bad input' >&2; exit 2: exit status 2: bad input")
}

func TestRunDropsStdout(t *testing.T) {
	if err := command.Run(t.Context(), "sh", "-c", "echo ignored"); err != nil {
		t.Fatal(err)
	}

	err := command.Run(t.Context(), "sh", "-c", "echo 'no such VM' >&2; exit 3")

	assert.EqualText(t, err.Error(), "sh -c echo 'no such VM' >&2; exit 3: exit status 3: no such VM")
}

func TestDecodeReadsJSONFromStdout(t *testing.T) {
	var out struct {
		Name string `json:"name"`
	}

	if err := command.Decode(t.Context(), &out, "sh", "-c", `echo '{"name": "feat-a", "status": "running"}'`); err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, out.Name, "feat-a")
}

func TestDecodeNamesTheProgramWhoseOutputIsNotJSON(t *testing.T) {
	var out struct{}

	err := command.Decode(t.Context(), &out, "sh", "-c", "echo Sign in at https://boxd.sh")

	assert.EqualText(t, err.Error(), "sh -c echo Sign in at https://boxd.sh: output is not JSON: invalid character 'S' looking for beginning of value")
}

func TestDecodePassesOnTheProgramsFailure(t *testing.T) {
	var out struct{}

	err := command.Decode(t.Context(), &out, "sh", "-c", "exit 1")

	assert.EqualText(t, err.Error(), "sh -c exit 1: exit status 1")
}

func ExampleShellJoin() {
	fmt.Println(command.ShellJoin("cd", "/home/boxd/my repo"))
	fmt.Println(command.ShellJoin("bash", "-lc", `echo "it's $HOME"`))
	// Output:
	// 'cd' '/home/boxd/my repo'
	// 'bash' '-lc' 'echo "it'\''s $HOME"'
}

func TestShellJoinRoundTripsThroughAShell(t *testing.T) {
	f := func(argv []string) bool {
		for i, a := range argv {
			// A shell argument can't hold a NUL byte.
			argv[i] = strings.ReplaceAll(a, "\x00", "")
		}
		line := command.ShellJoin(append([]string{"printf", `%s\0`}, argv...)...)
		out, err := command.Exec(t.Context(), nil, "sh", "-c", line)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Split(string(out), "\x00")
		return slices.Equal(got[:len(got)-1], argv) || len(argv) == 0 && string(out) == "\x00"
	}
	if err := quick.Check(f, nil); err != nil {
		t.Error(err)
	}
}

func TestShowWritesBothStreamsAsTheyCome(t *testing.T) {
	var out strings.Builder
	if err := command.Show(t.Context(), &out, "sh", "-c", "echo building; echo 'warning: slow' >&2"); err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, out.String(), "building\nwarning: slow\n")
}

func TestShowKeepsTheExitCode(t *testing.T) {
	var out strings.Builder
	err := command.Show(t.Context(), &out, "sh", "-c", "echo 'M is lower'; exit 3")
	assert.EqualText(t, err.Error(), "sh -c echo 'M is lower'; exit 3: exit status 3")
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exit.ExitCode() != 3 {
		t.Errorf("Show = %v, want an *exec.ExitError with code 3", err)
	}
	assert.EqualText(t, out.String(), "M is lower\n")
}

func TestShowReadsAnEmptyStdinByDefault(t *testing.T) {
	var out strings.Builder
	if err := command.Show(t.Context(), &out, "sh", "-c", "wc -c"); err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, strings.TrimSpace(out.String()), "0")
}

func TestShowReportsTheDeadlineThatKilledTheProgram(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	var out strings.Builder
	err := command.Show(ctx, &out, "sleep", "30")

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Show = %v, want the deadline, not signal: killed", err)
	}
	assert.EqualText(t, err.Error(), "sleep 30: context deadline exceeded")
}
