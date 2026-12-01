package herd

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ibrhmkoz/allele/internal/command"
)

// This file holds the boxd, rex and ssh command lines herd runs.

// Machine is a boxd VM.
type Machine struct {
	Name   string `json:"name"`
	Status string `json:"status"` // running, stopped, ...
	TTL    string `json:"ttl"`    // time left until boxd deletes it, as "6d 23h"
}

// Pane is a tab in a VM's Rex session and the program in it.
type Pane struct {
	Block  string
	Label  string
	Status Status
}

// Status is what the program in a tab last said it was doing, by Rex's
// Program Status Protocol: idle, working, waiting, done or failed, with
// an optional message. Claude Code sends it; an empty State means the
// program sent none.
type Status struct {
	State string `json:"state"`
	Msg   string `json:"msg"`
}

// decode runs argv and decodes its JSON output into v; what names the
// command in errors, since argv may start with -S HOST or end in a task.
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

func machines(ctx context.Context) ([]Machine, error) {
	var ms []Machine
	return ms, decode(ctx, "boxd machine list", &ms, "boxd", "machine", "list", "--json")
}

func createMachine(ctx context.Context, name, snapshot, ttl string) error {
	return run(ctx, "boxd", "machine", "new", name, "--from-snapshot", snapshot, "--delete-after", ttl)
}

func removeMachine(ctx context.Context, name string) error {
	return run(ctx, "boxd", "machine", "rm", "-y", name)
}

func rexHosts(ctx context.Context) ([]string, error) {
	var out struct {
		Hosts []struct {
			Host struct {
				Label string `json:"label"`
			} `json:"host"`
		} `json:"hosts"`
	}
	if err := decode(ctx, "rex hosts list", &out, "rex", "hosts", "list", "--json"); err != nil {
		return nil, err
	}
	labels := make([]string, len(out.Hosts))
	for i, h := range out.Hosts {
		labels[i] = h.Host.Label
	}
	return labels, nil
}

func rexAddHost(ctx context.Context, host string) error {
	return run(ctx, "rex", "hosts", "add", host, "ssh://"+host)
}

func rexRemoveHost(ctx context.Context, host string) error {
	return run(ctx, "rex", "hosts", "remove", host)
}

func rexSessions(ctx context.Context, host string) ([]string, error) {
	var out struct {
		Sessions []struct {
			Label string `json:"label"`
		} `json:"sessions"`
	}
	if err := decode(ctx, "rex ls", &out, "rex", "-S", host, "ls", "--json"); err != nil {
		return nil, err
	}
	labels := make([]string, len(out.Sessions))
	for i, s := range out.Sessions {
		labels[i] = s.Label
	}
	return labels, nil
}

func rexNewSession(ctx context.Context, host, name, dir string) error {
	return run(ctx, "rex", "-S", host, "new", name, "-c", dir)
}

// rexStart runs argv in a new tab of session, without taking focus from
// whoever watches the session.
func rexStart(ctx context.Context, host, session, dir, label string, argv []string) (Pane, error) {
	var out struct {
		Blocks []string `json:"block_ids"`
	}
	args := append([]string{"rex", "-S", host, "run", "-s", session, "-c", dir, "--label", label, "--focus=false", "--json", "--"}, argv...)
	if err := decode(ctx, "rex run", &out, args...); err != nil {
		return Pane{}, err
	}
	if len(out.Blocks) == 0 {
		return Pane{}, fmt.Errorf("rex run: no block in the result")
	}
	return Pane{Block: out.Blocks[0], Label: label}, nil
}

func rexPanes(ctx context.Context, host, session string) (Panes, error) {
	var out struct {
		Blocks []struct {
			ID    string `json:"block_id"`
			Label string `json:"label"`
		} `json:"blocks"`
	}
	if err := decode(ctx, "rex block ls", &out, "rex", "-S", host, "block", "ls", "-s", session, "--short=false", "--json"); err != nil {
		return nil, err
	}
	ps := make(Panes, len(out.Blocks))
	for i, b := range out.Blocks {
		ps[i] = Pane{Block: b.ID, Label: b.Label}
		// A tab that closed since the listing has no status; it shows as
		// unknown rather than failing the whole list.
		var st struct {
			Records []Status `json:"records"`
		}
		if decode(ctx, "rex block call", &st, "rex", "-S", host, "block", "call", "-b", b.ID, "program_status") == nil && len(st.Records) > 0 {
			ps[i].Status = st.Records[0]
		}
	}
	return ps, nil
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
