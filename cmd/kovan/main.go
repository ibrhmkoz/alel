// Command kovan runs coding agents on throwaway boxd VMs, each in a tab
// of the VM's Rex session, where a laptop or phone can watch it:
//
//	kovan up NAME                  VM NAME from the repo's snapshot, ready for agents
//	kovan run NAME AGENT [TASK]    AGENT (claude or agy) on it, TASK its first message
//	kovan ls                       VMs and what each agent is doing
//	kovan rm NAME                  VM and its Rex host gone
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

	"github.com/ibrhmkoz/alel/pkg/kovan"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	repo, _ := exec.Command("git", "rev-parse", "--show-toplevel").Output() //alel:ignore outside a repo, flags name the snapshot and dir
	home, _ := os.UserHomeDir()                                             //alel:ignore no home only means no files to copy
	cfg := defaults(strings.TrimSpace(string(repo)), home, os.ReadFile)
	os.Exit(run(ctx, os.Args[1:], cfg, os.Stdout, os.Stderr))
}

// agentRules maps each agent's instructions on the laptop to where that
// agent reads them on a VM. On boxd, ~/.claude/CLAUDE.md and
// ~/.codex/AGENTS.md link to boxd's own AGENTS.md. Writing to them would
// overwrite it. So Claude's go in its rules folder, and Codex's in
// AGENTS.override.md, which Codex reads instead.
var agentRules = []struct{ laptop, vm string }{
	{".claude/CLAUDE.md", ".claude/rules/laptop-CLAUDE.md"},
	{".gemini/GEMINI.md", ".gemini/GEMINI.md"},
	{".codex/AGENTS.md", ".codex/AGENTS.override.md"},
}

func defaults(top, home string, readFile func(string) ([]byte, error)) kovan.Config {
	cfg := kovan.Config{TTL: kovan.DefaultTTL}
	if top != "" {
		repo := filepath.Base(top)
		cfg.Snapshot, cfg.Dir = repo+"-base", "/home/boxd/"+repo
	}
	if home == "" {
		return cfg
	}
	for _, rule := range agentRules {
		if b, err := readFile(filepath.Join(home, rule.laptop)); err == nil {
			cfg.Files = append(cfg.Files, kovan.File{Path: rule.vm, Content: string(b)})
		}
	}
	return cfg
}

const usage = `usage: kovan [flags] COMMAND

  kovan up NAME                  VM NAME from the snapshot, ready for agents
  kovan run NAME AGENT [TASK]    AGENT (claude or agy) on it, TASK its first message
  kovan ls                       VMs and what each agent is doing
  kovan rm NAME                  VM and its Rex host gone

flags:
`

func run(ctx context.Context, args []string, cfg kovan.Config, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("kovan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	fs.StringVar(&cfg.Snapshot, "snapshot", cfg.Snapshot, "boxd snapshot new VMs start from")
	fs.StringVar(&cfg.TTL, "ttl", cfg.TTL, "boxd deletes a new VM this long after making it")
	fs.StringVar(&cfg.Dir, "dir", cfg.Dir, "the repo's directory on the VM")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	err := command(ctx, fs.Args(), cfg, stdout)
	if errors.Is(err, errUsage) {
		fs.Usage()
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "kovan:", err)
		return 1
	}
	return 0
}

var errUsage = errors.New("usage")

var agents = map[string]func(task string) []string{
	"claude": kovan.Claude,
	"agy":    kovan.Agy,
}

func command(ctx context.Context, args []string, cfg kovan.Config, stdout io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	cmd, args := args[0], args[1:]
	switch {
	case cmd == "up" && len(args) == 1:
		vm, err := kovan.Up(ctx, args[0], cfg)
		if err != nil {
			return err
		}
		info, err := vm.Info(ctx)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprint(stdout, info)
	case cmd == "run" && (len(args) == 2 || len(args) == 3):
		agent, ok := agents[args[1]]
		if !ok {
			return fmt.Errorf("no agent %q; claude or agy", args[1])
		}
		task := ""
		if len(args) == 3 {
			task = args[2]
		}
		vm, err := kovan.Up(ctx, args[0], cfg)
		if err != nil {
			return err
		}
		if _, err := vm.Start(ctx, args[1], agent(task)...); err != nil {
			return err
		}
		info, err := vm.Info(ctx)
		if err != nil {
			return err
		}
		// The Rex app shows another host's sessions only once you switch
		// to it; nothing outside the app can switch it yet. Host is a
		// label in the app's host list, not an address: the connect box
		// needs Endpoint.
		_, _ = fmt.Fprintf(stdout, "%swatch it in the Rex app:\n  Switch Host: %s\n  or connect to: %s\n", info, vm.Host(), vm.Endpoint())
	case cmd == "ls" && len(args) == 0:
		fleet, err := kovan.List(ctx)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprint(stdout, fleet)
	case cmd == "rm" && len(args) == 1:
		if err := kovan.Remove(ctx, args[0]); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "%s gone\n", args[0])
	default:
		return errUsage
	}
	return nil
}
