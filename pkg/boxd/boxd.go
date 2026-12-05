// Package boxd drives boxd (boxd.sh) machines through the boxd CLI and
// ssh on PATH. boxd machines are Linux VMs that scale to zero. The
// package lists machines by label, ensures one (makes it from a snapshot
// or reuses it), runs scripts, writes files, locks and removes machines.
//
//	spec := boxd.Spec{Snapshot: "alel-base", TTL: "7d", Labels: map[string]string{"managed-by": "petek"}}
//	m, err := boxd.Ensure(ctx, "feat-a", spec) // returns once ssh answers
//	out, err := m.Exec(ctx, "/home/boxd/alel", "make ci")
//	machines, err := boxd.List(ctx, boxd.Filter{Labels: spec.Labels})
//	err = boxd.Remove(ctx, "feat-a")
//
// List and Machine.Info return plain Info. A listed machine may be
// asleep or stopped. So only Ensure hands out a Machine to run things on.
//
// The package hides boxd's quirks:
//   - A machine NAME is the ssh host NAME.boxd. The host answers a few
//     seconds after boxd says the machine exists.
//   - A bare ssh command runs under /bin/sh with a fixed PATH. So Exec
//     uses a login shell.
//   - The ssh server has no SFTP. So Write goes through cat.
package boxd

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ibrhmkoz/alel/pkg/command"
)

// Info is a machine as boxd reports it.
type Info struct {
	Name, Status string
}

// String prints the name and status, as in "feat-a  running".
func (i Info) String() string { return i.Name + "  " + i.Status }

// Machine is a boxd VM that answered ssh when Ensure returned it.
type Machine struct {
	name string
}

// Filter picks machines by label. A zero Filter matches every machine.
type Filter struct {
	Labels map[string]string // a machine must have every label, with the same value
}

// List returns the org's machines that filter matches. boxd does the
// matching.
func List(ctx context.Context, filter Filter) ([]Info, error) {
	var raw []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	args := append([]string{"boxd", "machine", "list", "--json"}, labelFlags(filter.Labels)...)
	if err := command.Decode(ctx, &raw, args...); err != nil {
		return nil, err
	}
	machines := make([]Info, len(raw))
	for i, r := range raw {
		machines[i] = Info{Name: r.Name, Status: r.Status}
	}
	return machines, nil
}

// Spec is how Ensure makes a machine.
type Spec struct {
	Snapshot string            // the snapshot a new machine starts from
	TTL      string            // boxd deletes a new machine this long after making it, such as "7d"
	Labels   map[string]string // set on a new machine, and added to an existing one
}

// Ensure returns machine name once it answers ssh. It makes the machine
// if it doesn't exist, and wakes it if boxd scaled it to zero. An
// existing machine keeps its snapshot and TTL, because boxd can't change
// them. But it gets spec's labels. So a machine from Ensure always
// matches a Filter of them.
func Ensure(ctx context.Context, name string, spec Spec) (*Machine, error) {
	machines, err := List(ctx, Filter{})
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(machines, func(i Info) bool { return i.Name == name }); i >= 0 {
		// boxd sets one label per call.
		for _, key := range slices.Sorted(maps.Keys(spec.Labels)) {
			if err := command.Run(ctx, "boxd", "machine", "label", "set", name, key, spec.Labels[key]); err != nil {
				return nil, err
			}
		}
		// ssh wakes a machine in standby or hibernation. A stopped one
		// needs start.
		if machines[i].Status == "stopped" {
			// Another Ensure may have started it meanwhile.
			if err := command.Run(ctx, "boxd", "machine", "start", name); err != nil {
				if status, listErr := statusOf(ctx, name); listErr != nil || status == "" || status == "stopped" {
					return nil, err
				}
			}
		}
	} else {
		// On a terminal, boxd asks "Connect now?" and waits. Exec's empty
		// stdin skips the question.
		args := append([]string{"boxd", "machine", "new", name, "--from-snapshot", spec.Snapshot, "--delete-after", spec.TTL}, labelFlags(spec.Labels)...)
		// Another Ensure may have made it meanwhile.
		if err := command.Run(ctx, args...); err != nil {
			if status, listErr := statusOf(ctx, name); listErr != nil || status == "" {
				return nil, err
			}
		}
	}
	m := &Machine{name: name}
	return m, m.ready(ctx)
}

// Open returns machine name without asking it. Its calls reach the
// machine over ssh, which wakes one on standby. They fail if there is
// no such machine, or it is stopped.
func Open(name string) *Machine { return &Machine{name: name} }

// statusOf returns machine name's status, or "" if it is not listed.
func statusOf(ctx context.Context, name string) (string, error) {
	machines, err := List(ctx, Filter{})
	if err != nil {
		return "", err
	}
	if i := slices.IndexFunc(machines, func(i Info) bool { return i.Name == name }); i >= 0 {
		return machines[i].Status, nil
	}
	return "", nil
}

// labelFlags turns labels into boxd's repeated --label key=value. It
// sorts them by key, so the command line is the same on every run.
func labelFlags(labels map[string]string) []string {
	flags := []string{}
	for _, key := range slices.Sorted(maps.Keys(labels)) {
		flags = append(flags, "--label", key+"="+labels[key])
	}
	return flags
}

func (m *Machine) Name() string { return m.name }

// Host is the machine's ssh host.
func (m *Machine) Host() string { return Host(m.name) }

// Host is machine name's ssh host.
func Host(name string) string { return name + ".boxd" }

// Info returns the machine's name and status, read now.
func (m *Machine) Info(ctx context.Context) (Info, error) {
	var raw struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if err := command.Decode(ctx, &raw, "boxd", "machine", "get", m.name, "--json"); err != nil {
		return Info{}, err
	}
	return Info{Name: raw.Name, Status: raw.Status}, nil
}

// ready waits until the machine answers ssh. The ssh call wakes the
// machine if boxd scaled it to zero.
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

// Write puts content in file, a path relative to the home directory. It
// makes the file's directory first. A reader never sees a partial file.
func (m *Machine) Write(ctx context.Context, file, content string) error {
	_, err := command.Exec(ctx, strings.NewReader(content), "ssh", "-o", "BatchMode=yes", m.Host(), writeLine(file))
	return err
}

// writeLine is the shell line that reads stdin into file. It fills a
// temp file named with the shell's pid and moves it into place. A
// reader sees the old content or the new, never an empty file.
func writeLine(file string) string {
	temp := command.ShellJoin(file+".tmp") + `"$$"`
	return command.ShellJoin("mkdir", "-p", path.Dir(file)) + " && cat > " + temp + " && mv " + temp + " " + command.ShellJoin(file)
}

// Read returns file, a path relative to the home directory. A file that
// is not there reads as empty.
func (m *Machine) Read(ctx context.Context, file string) (string, error) {
	line := "test ! -f " + command.ShellJoin(file) + " || cat " + command.ShellJoin(file)
	out, err := command.Exec(ctx, nil, "ssh", "-o", "BatchMode=yes", m.Host(), line)
	return string(out), err
}

// Lock holds a lock on file, a path relative to the home directory,
// until unlock. A second Lock of file waits for it. An ssh session holds
// the lock. So it frees when ctx ends or the caller dies, and none is
// left behind.
func (m *Machine) Lock(ctx context.Context, file string) (unlock func() error, err error) {
	line := command.ShellJoin("mkdir", "-p", path.Dir(file)) + " && exec flock " + command.ShellJoin(file) + " sh -c 'echo locked && exec cat >/dev/null'"
	cmd := exec.CommandContext(ctx, "ssh", "-o", "BatchMode=yes", m.Host(), line)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	if got, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || got != "locked\n" {
		_ = stdin.Close()
		return nil, fmt.Errorf("lock %s on %s: %w: %s", file, m.Host(), errors.Join(err, cmd.Wait()), bytes.TrimSpace(stderr.Bytes()))
	}
	return func() error {
		// cat ends at EOF, and flock lets go.
		if err := stdin.Close(); err != nil {
			return err
		}
		if err := cmd.Wait(); err != nil {
			return fmt.Errorf("unlock %s on %s: %w: %s", file, m.Host(), err, bytes.TrimSpace(stderr.Bytes()))
		}
		return nil
	}, nil
}

// Remove deletes machine name. It returns once List no longer shows it.
// That takes boxd a few seconds. A machine already gone is no error.
func Remove(ctx context.Context, name string) error {
	rmErr := command.Run(ctx, "boxd", "machine", "rm", "-y", name)
	for range 30 {
		machines, err := List(ctx, Filter{})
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
