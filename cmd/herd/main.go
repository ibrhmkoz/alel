// Command herd runs coding agents on throwaway boxd VMs, each in a tab
// of the VM's Rex session, where a laptop or phone can watch it:
//
//	herd up NAME                  VM NAME from the repo's snapshot, ready for agents
//	herd run NAME AGENT [TASK]    AGENT (claude or agy) on it, TASK its first message
//	herd ls                       VMs and what each agent is doing
//	herd rm NAME                  VM and its Rex host gone
//
// Run it in a repo: VMs start from the boxd snapshot REPO-base, with the
// repo in /home/boxd/REPO. up and rm are idempotent; run starts one
// more agent each time.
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

	"github.com/ibrhmkoz/allele/internal/herd"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	repo, _ := exec.Command("git", "rev-parse", "--show-toplevel").Output() //allele:ignore outside a repo, flags name the snapshot and dir
	home, _ := os.UserHomeDir()                                             //allele:ignore no home only means no files to copy
	h := defaults(strings.TrimSpace(string(repo)), home, os.ReadFile)
	os.Exit(run(ctx, os.Args[1:], h, os.Stdout, os.Stderr))
}

// defaults derives the VM settings from the repo at top and the home dir. The
// laptop's Claude Code instructions go along as a rules file: on boxd
// the VM's own ~/.claude/CLAUDE.md links to boxd's AGENTS.md.
func defaults(top, home string, readFile func(string) ([]byte, error)) herd.Herd {
	h := herd.Herd{TTL: herd.DefaultTTL}
	if top != "" {
		repo := filepath.Base(top)
		h.Snapshot, h.Dir = repo+"-base", "/home/boxd/"+repo
	}
	if home != "" {
		if b, err := readFile(filepath.Join(home, ".claude", "CLAUDE.md")); err == nil {
			h.Files = append(h.Files, herd.File{Path: ".claude/rules/laptop-CLAUDE.md", Content: string(b)})
		}
	}
	return h
}

const usage = `usage: herd [flags] COMMAND

  herd up NAME                  VM NAME from the snapshot, ready for agents
  herd run NAME AGENT [TASK]    AGENT (claude or agy) on it, TASK its first message
  herd ls                       VMs and what each agent is doing
  herd rm NAME                  VM and its Rex host gone

flags:
`

func run(ctx context.Context, args []string, h herd.Herd, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("herd", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	fs.StringVar(&h.Snapshot, "snapshot", h.Snapshot, "boxd snapshot new VMs start from")
	fs.StringVar(&h.TTL, "ttl", h.TTL, "boxd deletes a new VM this long after making it")
	fs.StringVar(&h.Dir, "dir", h.Dir, "the repo's directory on the VM")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	err := command(ctx, fs.Args(), &h, stdout)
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

// agents are the command lines herd run starts, by name.
var agents = map[string]func(task string) []string{
	"claude": herd.Claude,
	"agy":    herd.Agy,
}

func command(ctx context.Context, args []string, f *herd.Herd, stdout io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	cmd, args := args[0], args[1:]
	switch {
	case cmd == "up" && len(args) == 1:
		vm, err := f.Up(ctx, args[0])
		if err != nil {
			return err
		}
		_, _ = fmt.Fprint(stdout, vm)
	case cmd == "run" && (len(args) == 2 || len(args) == 3):
		agent, ok := agents[args[1]]
		if !ok {
			return fmt.Errorf("no agent %q; claude or agy", args[1])
		}
		task := ""
		if len(args) == 3 {
			task = args[2]
		}
		vm, err := f.Up(ctx, args[0])
		if err != nil {
			return err
		}
		if _, err := vm.Start(ctx, args[1], agent(task)...); err != nil {
			return err
		}
		// The Rex app shows another host's sessions only once you switch
		// to it; nothing outside the app can switch it yet.
		_, _ = fmt.Fprintf(stdout, "%swatch it: Rex app, Switch Host, %s\n", vm, vm.Host())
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
