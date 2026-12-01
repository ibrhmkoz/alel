package herd

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ibrhmkoz/allele/internal/command"
)

// This file holds the boxd and ssh command lines herd runs; Rex is
// driven through package rex.

type machine struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

func decode(ctx context.Context, what string, v any, argv ...string) error {
	out, err := command.Exec(ctx, nil, argv...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, v); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func run(ctx context.Context, argv ...string) error {
	_, err := command.Exec(ctx, nil, argv...)
	return err
}

func machines(ctx context.Context) ([]machine, error) {
	var ms []machine
	return ms, decode(ctx, "boxd machine list", &ms, "boxd", "machine", "list", "--json")
}

func createMachine(ctx context.Context, name, snapshot, ttl string) error {
	return run(ctx, "boxd", "machine", "new", name, "--from-snapshot", snapshot, "--delete-after", ttl)
}

func removeMachine(ctx context.Context, name string) error {
	return run(ctx, "boxd", "machine", "rm", "-y", name)
}

// sshReady waits until host answers ssh: boxd writes a new VM's ssh
// alias a moment after it says the VM exists.
func sshReady(ctx context.Context, host string) error {
	const tries = 30
	var err error
	for i := range tries {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
		if err = run(ctx, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", host, "true"); err == nil {
			return nil
		}
	}
	return fmt.Errorf("%s: no ssh after %d tries: %w", host, tries, err)
}

// sshRun runs script in dir on host, in a login shell, and returns its
// stdout: boxd runs a bare ssh command with /bin/sh and a fixed PATH,
// which lacks mise's tools.
func sshRun(ctx context.Context, host, dir, script string) (string, error) {
	out, err := command.Exec(ctx, nil, "ssh", "-o", "BatchMode=yes", host, "cd "+quote(dir)+" && bash -lc "+quote(script))
	return string(out), err
}

// sshWrite puts content in file path on host, relative to the home
// directory. It goes through cat: boxd's ssh has no SFTP for scp.
func sshWrite(ctx context.Context, host, path, content string) error {
	q := quote(path)
	_, err := command.Exec(ctx, strings.NewReader(content), "ssh", "-o", "BatchMode=yes", host, `mkdir -p "$(dirname `+q+`)" && cat > `+q)
	return err
}

// quote makes s one word for a POSIX shell.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
