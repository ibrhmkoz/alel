// Package command runs external programs and reports their failures
// with what they wrote to stderr, which is where CLIs explain them.
package command

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Runner runs argv with stdin and returns its stdout. Packages that
// drive a CLI take one, so tests can give them canned output.
type Runner func(ctx context.Context, stdin io.Reader, argv ...string) ([]byte, error)

// Exec runs argv as a process. A nil stdin reads as empty, never the
// terminal: some CLIs ask a question on a terminal and wait for it.
func Exec(ctx context.Context, stdin io.Reader, argv ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdin = stdin
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return out, fmt.Errorf("%s: %w: %s", strings.Join(argv, " "), err, msg)
		}
		return out, fmt.Errorf("%s: %w", strings.Join(argv, " "), err)
	}
	return out, nil
}
