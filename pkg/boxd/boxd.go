// Package boxd drives boxd (boxd.sh) machines, scale-to-zero Linux
// VMs, through the boxd CLI and ssh on PATH: list, create from a
// snapshot, run scripts, write files, remove.
//
//	m, err := boxd.Create(ctx, "feat-a", "allele-base", "7d") // returns once ssh answers
//	out, err := m.Exec(ctx, "/home/boxd/allele", "make ci")
//	err = m.Remove(ctx)
//
// It hides boxd's quirks: a machine NAME is the ssh host NAME.boxd,
// which answers a few seconds after boxd says the machine exists; a bare
// ssh command runs under /bin/sh with a fixed PATH, so Exec uses a login
// shell; and ssh has no SFTP, so Write goes through cat.
package boxd

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ibrhmkoz/allele/internal/command"
)

// Machine is a boxd VM.
type Machine struct {
	name, status string
}

// List returns the org's machines.
func List(ctx context.Context) ([]*Machine, error) {
	out, err := command.Exec(ctx, nil, "boxd", "machine", "list", "--json")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("boxd machine list: %w", err)
	}
	ms := make([]*Machine, len(raw))
	for i, r := range raw {
		ms[i] = &Machine{name: r.Name, status: r.Status}
	}
	return ms, nil
}

// Create makes machine name from snapshot, deleted ttl later (such as
// "7d"), and returns it once it answers ssh.
func Create(ctx context.Context, name, snapshot, ttl string) (*Machine, error) {
	// On a terminal boxd asks "Connect now?" and waits; Exec's empty
	// stdin skips the question.
	if _, err := command.Exec(ctx, nil, "boxd", "machine", "new", name, "--from-snapshot", snapshot, "--delete-after", ttl); err != nil {
		return nil, err
	}
	m := &Machine{name: name, status: "running"}
	return m, m.Ready(ctx)
}

// Name is the machine's name.
func (m *Machine) Name() string { return m.name }

// Host is the machine's ssh host.
func (m *Machine) Host() string { return Host(m.name) }

// Host is the ssh host of machine name, whether or not it exists.
func Host(name string) string { return name + ".boxd" }

// NameOf is the machine name whose ssh host is host, if host is one.
func NameOf(host string) (string, bool) { return strings.CutSuffix(host, ".boxd") }

// Status is boxd's word for the machine's state when it was listed or
// made: running, stopped, ...
func (m *Machine) Status() string { return m.status }

// Ready waits until the machine answers ssh, waking it if boxd scaled
// it to zero: boxd writes a new machine's ssh alias a moment after it
// says the machine exists.
func (m *Machine) Ready(ctx context.Context) error {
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
		if _, err = command.Exec(ctx, nil, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", m.Host(), "true"); err == nil {
			return nil
		}
	}
	return fmt.Errorf("%s: no ssh after %d tries: %w", m.Host(), tries, err)
}

// Exec runs script in dir on the machine, in a login shell, and returns
// its stdout.
func (m *Machine) Exec(ctx context.Context, dir, script string) (string, error) {
	out, err := command.Exec(ctx, nil, "ssh", "-o", "BatchMode=yes", m.Host(), "cd "+quote(dir)+" && bash -lc "+quote(script))
	return string(out), err
}

// Write puts content in file path on the machine, relative to the home
// directory, making its directory.
func (m *Machine) Write(ctx context.Context, path, content string) error {
	q := quote(path)
	_, err := command.Exec(ctx, strings.NewReader(content), "ssh", "-o", "BatchMode=yes", m.Host(), `mkdir -p "$(dirname `+q+`)" && cat > `+q)
	return err
}

// Remove deletes the machine and returns once List no longer shows it,
// which takes boxd a few seconds. A machine already gone is no error.
func (m *Machine) Remove(ctx context.Context) error {
	_, rmErr := command.Exec(ctx, nil, "boxd", "machine", "rm", "-y", m.name)
	for range 30 {
		ms, err := List(ctx)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(ms, func(o *Machine) bool { return o.name == m.name }) {
			return nil
		}
		if rmErr != nil {
			return rmErr
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return fmt.Errorf("%s: still listed 30s after boxd machine rm", m.name)
}

// quote makes s one word for a POSIX shell.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
