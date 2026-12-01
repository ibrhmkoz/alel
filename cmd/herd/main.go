// Command herd runs coding agents on throwaway boxd VMs, each in a tab
// of the VM's Rex session, where a laptop or phone can watch it:
//
//	herd up NAME                  VM NAME from the repo's snapshot, ready for agents
//	herd run NAME AGENT [TASK]    AGENT (claude or agy) on it, TASK its first message
//	herd ls                       VMs and what each agent is doing
//	herd rm NAME                  VM and its Rex host gone
//
// Run it in a repo: VMs start from the boxd snapshot REPO-base, with the
// repo in /home/boxd/REPO. Every command is idempotent.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/ibrhmkoz/allele/internal/boxd"
	"github.com/ibrhmkoz/allele/internal/herd"
	"github.com/ibrhmkoz/allele/internal/rex"
	"github.com/ibrhmkoz/allele/internal/ssh"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	repo, _ := exec.Command("git", "rev-parse", "--show-toplevel").Output() //allele:ignore outside a repo, flags name the snapshot and dir
	home, _ := os.UserHomeDir()                                             //allele:ignore no home only means no files to copy
	s := defaults(strings.TrimSpace(string(repo)), home, os.ReadFile)
	os.Exit(run(ctx, os.Args[1:], s, newHerd, os.Stdout, os.Stderr)) //allele:ignore process wiring; run and newHerd are tested
}

func newHerd(s settings) fleet {
	return &herd.Herd{
		Machines: boxd.New(nil), Mux: rex.New(nil), Shell: ssh.New(nil),
		Snapshot: s.snapshot, TTL: s.ttl, Dir: s.dir, Files: s.files,
	}
}

// fleet is what the commands need from herd.Herd.
type fleet interface {
	Up(ctx context.Context, name string) error
	Run(ctx context.Context, name string, a herd.Agent, task string) (herd.Launch, error)
	List(ctx context.Context) (herd.Fleet, error)
	Remove(ctx context.Context, name string) error
}

// settings are the VM settings, before flags change them.
type settings struct {
	snapshot, ttl, dir string
	files              []herd.File
}

// defaults derives settings from the repo at top and the home dir. The
// laptop's Claude Code instructions go along as a rules file: on boxd
// the VM's own ~/.claude/CLAUDE.md links to boxd's AGENTS.md.
func defaults(top, home string, readFile func(string) ([]byte, error)) settings {
	s := settings{ttl: "7d"}
	if top != "" {
		repo := filepath.Base(top)
		s.snapshot, s.dir = repo+"-base", "/home/boxd/"+repo
	}
	if home != "" {
		if b, err := readFile(filepath.Join(home, ".claude", "CLAUDE.md")); err == nil {
			s.files = append(s.files, herd.File{Path: ".claude/rules/laptop-CLAUDE.md", Content: string(b)})
		}
	}
	return s
}

const usage = `usage: herd [flags] COMMAND

  herd up NAME                  VM NAME from the snapshot, ready for agents
  herd run NAME AGENT [TASK]    AGENT (claude or agy) on it, TASK its first message
  herd ls                       VMs and what each agent is doing
  herd rm NAME                  VM and its Rex host gone

flags:
`

func run(ctx context.Context, args []string, s settings, newFleet func(settings) fleet, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("herd", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	fs.StringVar(&s.snapshot, "snapshot", s.snapshot, "boxd snapshot new VMs start from")
	fs.StringVar(&s.ttl, "ttl", s.ttl, "boxd deletes a new VM this long after making it")
	fs.StringVar(&s.dir, "dir", s.dir, "the repo's directory on the VM")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	err := command(ctx, fs.Args(), newFleet(s), stdout)
	if errors.Is(err, errUsage) {
		fs.Usage()
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "herd:", err)
		return 1
	}
	return 0
}

var errUsage = errors.New("usage")

func command(ctx context.Context, args []string, f fleet, stdout io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	cmd, args := args[0], args[1:]
	switch {
	case cmd == "up" && len(args) == 1:
		if err := f.Up(ctx, args[0]); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "%s ready: Rex host %s.boxd, session %s\n", args[0], args[0], args[0])
	case cmd == "run" && (len(args) == 2 || len(args) == 3):
		a, ok := herd.AgentNamed(args[1])
		if !ok {
			return fmt.Errorf("no agent %q; claude or agy", args[1])
		}
		task := ""
		if len(args) == 3 {
			task = args[2]
		}
		l, err := f.Run(ctx, args[0], a, task)
		if err != nil {
			return err
		}
		// The Rex app shows another host's sessions only once you switch
		// to it; nothing outside the app can switch it yet.
		_, _ = fmt.Fprintf(stdout, "%s\nwatch it: Rex app, Switch Host, %s\n", l, l.Host)
	case cmd == "ls" && len(args) == 0:
		fl, err := f.List(ctx)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprint(stdout, fl)
	case cmd == "rm" && len(args) == 1:
		if err := f.Remove(ctx, args[0]); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "%s gone\n", args[0])
	default:
		return errUsage
	}
	return nil
}
