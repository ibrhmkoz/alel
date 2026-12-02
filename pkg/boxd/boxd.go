// Package boxd drives boxd (boxd.sh) machines, scale-to-zero Linux
// VMs, through the boxd CLI and ssh on PATH: list, ensure (create from a
// snapshot or reuse), run scripts, write files, remove.
//
//	m, err := boxd.Ensure(ctx, "feat-a", "alel-base", "7d") // returns once ssh answers
//	out, err := m.Exec(ctx, "/home/boxd/alel", "make ci")
//	err = m.Remove(ctx)
//
// It hides boxd's quirks: a machine NAME is the ssh host NAME.boxd,
// which answers a few seconds after boxd says the machine exists; a bare
// ssh command runs under /bin/sh with a fixed PATH, so Exec uses a login
// shell; and ssh has no SFTP, so Write goes through cat.
package boxd

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ibrhmkoz/alel/pkg/command"
)

// Machine is a boxd VM.
type Machine struct {
	name, status string
}

// List returns the org's machines.
func List(ctx context.Context) ([]*Machine, error) {
	var raw []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if err := command.Decode(ctx, &raw, "boxd", "machine", "list", "--json"); err != nil {
		return nil, err
	}
	ms := make([]*Machine, len(raw))
	for i, r := range raw {
		ms[i] = &Machine{name: r.Name, status: r.Status}
	}
	return ms, nil
}

// Ensure returns machine name once it answers ssh, making it if it
// doesn't exist and waking it if boxd scaled it to zero. snapshot and
// ttl (such as "7d") apply only to a new machine: an existing one keeps
// its own.
func Ensure(ctx context.Context, name, snapshot, ttl string) (*Machine, error) {
	ms, err := List(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(ms, func(m *Machine) bool { return m.name == name }) {
		// On a terminal boxd asks "Connect now?" and waits; Exec's empty
		// stdin skips the question.
		if err := command.Run(ctx, "boxd", "machine", "new", name, "--from-snapshot", snapshot, "--delete-after", ttl); err != nil {
			return nil, err
		}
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

// Status is the machine's state as of List, or "running" from Ensure.
func (m *Machine) Status() string { return m.status }

// Ready waits until the machine answers ssh, waking it if boxd scaled
// it to zero.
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
		if err = command.Run(ctx, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", m.Host(), "true"); err == nil {
			return nil
		}
	}
	return fmt.Errorf("%s: no ssh after %d tries: %w", m.Host(), tries, err)
}

// Exec runs script in dir in a login shell and returns its stdout.
func (m *Machine) Exec(ctx context.Context, dir, script string) (string, error) {
	line := command.ShellJoin("cd", dir) + " && " + command.ShellJoin("bash", "-lc", script)
	out, err := command.Exec(ctx, nil, "ssh", "-o", "BatchMode=yes", m.Host(), line)
	return string(out), err
}

// Write puts content in file, a path relative to the home directory,
// making its directory.
func (m *Machine) Write(ctx context.Context, file, content string) error {
	line := command.ShellJoin("mkdir", "-p", path.Dir(file)) + " && cat > " + command.ShellJoin(file)
	_, err := command.Exec(ctx, strings.NewReader(content), "ssh", "-o", "BatchMode=yes", m.Host(), line)
	return err
}

// Remove deletes the machine and returns once List no longer shows it,
// which takes boxd a few seconds. A machine already gone is no error.
func (m *Machine) Remove(ctx context.Context) error {
	rmErr := command.Run(ctx, "boxd", "machine", "rm", "-y", m.name)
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
