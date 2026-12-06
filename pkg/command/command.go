// Package command runs external programs and reports their failures
// with what they wrote to stderr, which is where CLIs explain them.
package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Exec runs argv as a process. A nil stdin reads as empty, never the
// terminal: some CLIs ask a question on a terminal and wait for it.
func Exec(ctx context.Context, stdin io.Reader, argv ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdin = stdin
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		// A deadline that ends mid-call kills the program. Report the
		// deadline, which the caller asked for, not "signal: killed".
		if ctx.Err() != nil {
			return out, fmt.Errorf("%s: %w", strings.Join(argv, " "), ctx.Err())
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return out, fmt.Errorf("%s: %w: %s", strings.Join(argv, " "), err, msg)
		}
		return out, fmt.Errorf("%s: %w", strings.Join(argv, " "), err)
	}
	return out, nil
}

// Run runs argv as Exec does and drops its stdout.
func Run(ctx context.Context, argv ...string) error {
	_, err := Exec(ctx, nil, argv...)
	return err
}

// Decode runs argv as Exec does and decodes its stdout, JSON, into v.
func Decode(ctx context.Context, v any, argv ...string) error {
	out, err := Exec(ctx, nil, argv...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, v); err != nil {
		return fmt.Errorf("%s: output is not JSON: %w", strings.Join(argv, " "), err)
	}
	return nil
}

// ShellJoin joins argv into one line that a POSIX shell reads back as
// argv, for programs that take a command as shell text, such as ssh,
// which joins its arguments and hands them to the remote shell.
func ShellJoin(argv ...string) string {
	words := make([]string, len(argv))
	for i, a := range argv {
		words[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(words, " ")
}
