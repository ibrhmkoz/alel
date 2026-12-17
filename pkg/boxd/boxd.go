// Package boxd drives boxd (boxd.sh) machines through the boxd CLI and
// ssh on PATH. boxd machines are Linux VMs that scale to zero.
//
//	spec := boxd.Spec{
//		Snapshot: "alel-base",
//		TTL:      "7d",
//		Labels:   map[string]string{"managed-by": "petek"},
//	}
//	m, err := boxd.Ensure(ctx, "feat-a", spec) // returns once ssh answers
//	out, err := m.Exec(ctx, "/home/boxd/alel", "make ci")
//	machines, err := boxd.List(ctx, boxd.Filter{Labels: spec.Labels})
//	err = boxd.Remove(ctx, "feat-a")
//
// List and Machine.Info return plain Info. A listed machine may be asleep
// or stopped. Ensure hands out a ready Machine. Open returns one without
// checking.
//
// Quirks of boxd:
//   - A machine NAME is the ssh host NAME.boxd. The host answers a few
//     seconds after boxd says the machine exists.
//   - A bare ssh command runs under /bin/sh with a fixed PATH. Exec
//     uses a login shell.
//   - The ssh server has no SFTP. Write goes through cat.
package boxd

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ibrhmkoz/alel/pkg/command"
)

type Info struct {
	Name, Status string
}

func (i Info) String() string { return i.Name + "  " + i.Status }

// Machine is a boxd VM that answered ssh when Ensure returned it.
type Machine struct {
	name string
}

// Filter picks machines by label. A zero Filter matches every machine.
type Filter struct {
	Labels map[string]string // a machine must have every label
}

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
	Snapshot string            // a new machine starts from it
	TTL      string            // lifetime of a new machine, such as "7d"
	Labels   map[string]string // set on a new machine, added to an existing one
}

// Ensure returns machine name once it answers ssh. It makes the machine
// if missing and wakes it if boxd scaled it to zero. An existing machine
// keeps its snapshot and TTL, because boxd can't change them. It still
// gets spec's labels. It always matches a Filter of them.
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
		// On a terminal, boxd asks "Connect now?" and waits. An empty stdin
		// skips the question.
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

// Open returns machine name without asking it. Calls reach it over ssh,
// which wakes a machine on standby. They fail if it is missing or stopped.
func Open(name string) *Machine { return &Machine{name: name} }

// statusOf returns "" if the machine is not listed.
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

// labelFlags sorts by key. The command line is the same on every run.
func labelFlags(labels map[string]string) []string {
	flags := []string{}
	for _, key := range slices.Sorted(maps.Keys(labels)) {
		flags = append(flags, "--label", key+"="+labels[key])
	}
	return flags
}

func (m *Machine) Name() string { return m.name }

func (m *Machine) Host() string { return Host(m.name) }

// Host is machine name's ssh host.
func Host(name string) string { return name + ".boxd" }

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

func (m *Machine) Exec(ctx context.Context, dir, script string) (string, error) {
	line := command.ShellJoin("cd", dir) + " && " + command.ShellJoin("bash", "-lc", script)
	out, err := command.Exec(ctx, nil, "ssh", "-o", "BatchMode=yes", m.Host(), line)
	return string(out), err
}

// Write puts content in file, a path relative to the home directory. It
// makes the directory first. A reader never sees a partial file.
func (m *Machine) Write(ctx context.Context, file, content string) error {
	_, err := command.Exec(ctx, strings.NewReader(content), "ssh", "-o", "BatchMode=yes", m.Host(), writeLine(file))
	return err
}

// The shell pid in the temp name keeps concurrent writes apart.
func writeLine(file string) string {
	temp := command.ShellJoin(file+".tmp") + `"$$"`
	return command.ShellJoin("mkdir", "-p", path.Dir(file)) + " && cat > " + temp + " && mv " + temp + " " + command.ShellJoin(file)
}

// Read returns file. A missing file reads as empty. A directory is an
// error. See ReadFile.
func (m *Machine) Read(ctx context.Context, file string) (string, error) {
	content, err := m.ReadFile(ctx, file)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return content, err
}

// ReadFile returns file, an absolute path or one relative to the home
// directory, or ~/ for it. A missing file is a *fs.PathError that is
// os.ErrNotExist. So is a file under a directory the user can't search.
// Any other answer of the remote shell, such as a directory or a file it
// can't read, is a *fs.PathError too. IsAnswer tells these from an ssh
// failure, which is worth a retry.
func (m *Machine) ReadFile(ctx context.Context, file string) (string, error) {
	return read(ctx, file, "ssh", "-o", "BatchMode=yes", m.Host())
}

// IsAnswer reports whether err is what the remote shell said about a
// file, not a failure to reach it.
func IsAnswer(err error) bool {
	_, ok := errors.AsType[*fs.PathError](err)
	return ok
}

// missingCode is the remote exit code for a missing file. ssh itself
// exits 255, which never clashes.
const (
	missingCode = 66
	sshCode     = 255
)

// readLine puts ./ before a relative file. cat reads a file named - as
// stdin even after --. A leading ~/ means the home directory, which a
// quoted path would not expand.
func readLine(file string) string {
	file = strings.TrimPrefix(file, "~/")
	if !strings.HasPrefix(file, "/") {
		file = "./" + file
	}
	quoted := command.ShellJoin(file)
	return "test -e " + quoted + " || exit " + strconv.Itoa(missingCode) + "; cat -- " + quoted
}

// read runs the read line with argv in front of it. Any exit but ssh's
// own is the remote shell's answer.
func read(ctx context.Context, file string, argv ...string) (string, error) {
	cmd := exec.CommandContext(ctx, argv[0], append(argv[1:], readLine(file))...) //lint:ignore noexec needs exit code 42 vs 255
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return string(out), nil
	}
	var exit *exec.ExitError
	if ctx.Err() != nil || !errors.As(err, &exit) || exit.ExitCode() == sshCode || exit.ExitCode() < 0 {
		return "", fmt.Errorf("read %s: %w", file, withStderr(err, stderr.Bytes()))
	}
	if exit.ExitCode() == missingCode {
		return "", &fs.PathError{Op: "read", Path: file, Err: fs.ErrNotExist}
	}
	return "", &fs.PathError{Op: "read", Path: file, Err: withStderr(err, stderr.Bytes())}
}

func withStderr(err error, stderr []byte) error {
	if msg := bytes.TrimSpace(stderr); len(msg) > 0 {
		return fmt.Errorf("%w: %s", err, msg)
	}
	return err
}

// Lock holds a lock on file, a path relative to the home directory, until
// unlock. A second Lock of file waits. An ssh session holds the lock. It
// frees when ctx ends or the caller dies.
func (m *Machine) Lock(ctx context.Context, file string) (unlock func() error, err error) {
	line := command.ShellJoin("mkdir", "-p", path.Dir(file)) + " && exec flock " + command.ShellJoin(file) + " sh -c 'echo locked && exec cat >/dev/null'"
	cmd := exec.CommandContext(ctx, "ssh", "-o", "BatchMode=yes", m.Host(), line) //lint:ignore noexec holds stdin and stdout pipes for flock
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

// SaveSnapshot saves this machine's disk as snapshot.
func (m *Machine) SaveSnapshot(ctx context.Context, snapshot string) error {
	return command.Run(ctx, "boxd", "snapshots", "save", m.name, snapshot)
}

// Remove deletes machine name. It returns once List no longer shows it,
// a few seconds later. A machine already gone is no error.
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
