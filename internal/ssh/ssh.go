// Package ssh runs shell scripts and writes files on hosts through the
// system ssh, so the user's keys, agent and ssh_config apply.
package ssh

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ibrhmkoz/allele/internal/command"
)

// Client runs ssh through run.
type Client struct {
	run command.Runner
	// Ready tries this many times, this long apart.
	tries int
	pause time.Duration
}

// New returns a Client that runs the ssh on PATH, or through run if not
// nil.
func New(run command.Runner) *Client {
	if run == nil {
		run = command.Exec
	}
	return &Client{run: run, tries: 30, pause: 2 * time.Second}
}

// WithRetry returns c with Ready trying tries times, pause apart.
func (c *Client) WithRetry(tries int, pause time.Duration) *Client {
	d := *c
	d.tries, d.pause = tries, pause
	return &d
}

// Ready waits until host answers ssh. A new boxd VM gets its ssh alias
// a moment after boxd says it exists.
func (c *Client) Ready(ctx context.Context, host string) error {
	var err error
	for i := range c.tries {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.pause):
			}
		}
		if _, err = c.run(ctx, nil, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", host, "true"); err == nil {
			return nil
		}
	}
	return fmt.Errorf("%s: no ssh after %d tries: %w", host, c.tries, err)
}

// Run runs script on host in a login shell: boxd runs a bare ssh
// command with /bin/sh and a fixed PATH, which lacks mise's tools.
func (c *Client) Run(ctx context.Context, host, script string) error {
	_, err := c.run(ctx, nil, "ssh", host, "bash -lc "+Quote(script))
	return err
}

// Write puts content in file path on host, relative to the home
// directory, making its directory. It goes through cat, since boxd's
// ssh has no SFTP for scp.
func (c *Client) Write(ctx context.Context, host, path, content string) error {
	q := Quote(path)
	_, err := c.run(ctx, strings.NewReader(content), "ssh", host, `mkdir -p "$(dirname `+q+`)" && cat > `+q)
	return err
}

// Quote makes s one word for a POSIX shell.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
