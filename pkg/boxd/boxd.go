// Package boxd drives boxd (boxd.sh) machines, scale-to-zero Linux
// VMs, through the boxd CLI and ssh on PATH: list, ensure (create from a
// snapshot or reuse), run scripts, write files, remove.
//
//	m, err := boxd.Ensure(ctx, "feat-a", "alel-base", "7d") // returns once ssh answers
//	out, err := m.Exec(ctx, "/home/boxd/alel", "make ci")
//	err = boxd.Remove(ctx, "feat-a")
//
// List returns plain Info, not Machines: a listed machine may be asleep
// or stopped, so only Ensure hands out a Machine to run things on.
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

// Info is a machine as boxd machine list reports it.
type Info struct {
	Name, Status string
}

// Machine is a boxd VM that answered ssh when Ensure returned it.
type Machine struct {
	name string
}

// List returns the org's machines.
func List(ctx context.Context) ([]Info, error) {
	var raw []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if err := command.Decode(ctx, &raw, "boxd", "machine", "list", "--json"); err != nil {
		return nil, err
	}
	machines := make([]Info, len(raw))
	for i, r := range raw {
		machines[i] = Info{Name: r.Name, Status: r.Status}
	}
	return machines, nil
}

// Ensure returns machine name once it answers ssh, making it if it
// doesn't exist and waking it if boxd scaled it to zero. snapshot and
// ttl (such as "7d") apply only to a new machine: an existing one keeps
// its own.
func Ensure(ctx context.Context, name, snapshot, ttl string) (*Machine, error) {
	machines, err := List(ctx)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(machines, func(i Info) bool { return i.Name == name }) {
		// On a terminal boxd asks "Connect now?" and waits; Exec's empty
		// stdin skips the question.
		if err := command.Run(ctx, "boxd", "machine", "new", name, "--from-snapshot", snapshot, "--delete-after", ttl); err != nil {
			return nil, err
		}
	}
	m := &Machine{name: name}
	return m, m.ready(ctx)
}

// Name is the machine's name.
func (m *Machine) Name() string { return m.name }

// Host is the machine's ssh host.
func (m *Machine) Host() string { return m.name + ".boxd" }

// ready waits until the machine answers ssh, waking it if boxd scaled
// it to zero.
func (m *Machine) ready(ctx context.Context) error {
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

// Remove deletes machine name and returns once List no longer shows it,
// which takes boxd a few seconds. A machine already gone is no error.
func Remove(ctx context.Context, name string) error {
	rmErr := command.Run(ctx, "boxd", "machine", "rm", "-y", name)
	for range 30 {
		machines, err := List(ctx)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(machines, func(i Info) bool { return i.Name == name }) {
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
	return fmt.Errorf("%s: still listed 30s after boxd machine rm", name)
}
