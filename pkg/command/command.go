// Package command runs external programs. A failure carries the program's
// stderr, where CLIs explain themselves.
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
// terminal. Some CLIs wait for an answer on a terminal.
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

func Run(ctx context.Context, argv ...string) error {
	_, err := Exec(ctx, nil, argv...)
	return err
}

// Text runs argv with an empty stdin and returns stdout with outer
// whitespace trimmed.
func Text(ctx context.Context, argv ...string) (string, error) {
	out, err := Exec(ctx, nil, argv...)
	return strings.TrimSpace(string(out)), err
}

// Show runs argv with stdout and stderr going to w, for output a person reads
// as it comes. A failure names the program and wraps its *exec.ExitError. A
// caller can pass on its exit code.
func Show(ctx context.Context, w io.Writer, argv ...string) error {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdout = w
	cmd.Stderr = w
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%s: %w", strings.Join(argv, " "), ctx.Err())
		}
		return fmt.Errorf("%s: %w", strings.Join(argv, " "), err)
	}
	return nil
}

// Decode runs argv as Exec does and decodes its JSON stdout into v.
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

// ShellJoin joins argv into one line that a POSIX shell reads back as argv.
// Use it for programs that take shell text, such as ssh. ssh joins its
// arguments and hands them to the remote shell.
func ShellJoin(argv ...string) string {
	words := make([]string, len(argv))
	for i, a := range argv {
		words[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(words, " ")
}
