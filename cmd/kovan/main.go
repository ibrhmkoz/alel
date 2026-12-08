// Command kovan runs coding agents on throwaway boxd VMs. Each runs in a
// tab of the VM's Rex session. A laptop or phone can watch it.
//
//	kovan up NAME                  start VM NAME from the repo's snapshot
//	kovan run NAME AGENT [TASK]    start claude or agy (- reads stdin)
//	kovan ls                       VMs and what each agent is doing
//	kovan rm NAME                  VM and its Rex host gone
//	kovan send NAME [TAB] MESSAGE  MESSAGE to the agent, - reads stdin
//	kovan wait NAME [TAB]          until the agent stops working
//	kovan screen NAME [TAB]        what the agent's tab shows
//	kovan read NAME PATH           a file on the VM, such as the agent's report
//
// Run it in a repo. VMs start from the boxd snapshot REPO-base, with the
// repo in /home/boxd/REPO. up and rm are idempotent. run starts one more
// agent each time. With no TAB, send, wait and screen pick the VM's only
// agent. read takes an absolute PATH, or one relative to the VM's home.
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
	"github.com/ibrhmkoz/alel/pkg/petek"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	repo, _ := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	home, _ := os.UserHomeDir()
	cfg := defaults(strings.TrimSpace(string(repo)), home, os.ReadFile)
	os.Exit(run(ctx, os.Args[1:], cfg, os.Stdin, os.Stdout, os.Stderr))
}

var agentRules = []string{".agents/AGENTS.md", ".claude/CLAUDE.md", ".gemini/GEMINI.md", ".codex/AGENTS.md"}

func defaults(top, home string, readFile func(string) ([]byte, error)) petek.Config {
	cfg := petek.Config{TTL: petek.DefaultTTL}
	if top != "" {
		repo := filepath.Base(top)
		cfg.Snapshot, cfg.Dir = repo+"-base", "/home/boxd/"+repo
	}
	if home == "" {
		return cfg
	}
	for _, path := range agentRules {
		if b, err := readFile(filepath.Join(home, path)); err == nil {
			cfg.Files = append(cfg.Files, petek.File{Path: path, Content: string(b)})
		}
	}
	return cfg
}

const usage = `usage: kovan [flags] COMMAND

  kovan up NAME                  VM NAME from the snapshot, ready for agents
  kovan run NAME AGENT [TASK]    AGENT (claude or agy) on it, TASK its first message, - reads stdin
  kovan ls                       VMs and what each agent is doing
  kovan rm NAME                  VM and its Rex host gone
  kovan send NAME [TAB] MESSAGE  MESSAGE to the agent, - reads stdin
  kovan wait NAME [TAB]          until the agent stops working
  kovan screen NAME [TAB]        what the agent's tab shows
  kovan read NAME PATH           a file on the VM, as is; PATH absolute or relative to home

TAB defaults to the VM's only agent.

flags:
`

func run(ctx context.Context, args []string, cfg petek.Config, stdin io.Reader, stdout, stderr io.Writer) int {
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
	err := command(ctx, fs.Args(), cfg, stdin, stdout)
	if errors.Is(err, petek.ErrNoRepo) {
		err = fmt.Errorf("%w: run kovan in a repo, or pass -snapshot and -dir", err)
	}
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

func command(ctx context.Context, args []string, cfg petek.Config, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	cmd, args := args[0], args[1:]
	switch {
	case cmd == "up" && len(args) == 1:
		vm, err := petek.Up(ctx, args[0], cfg)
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
			var err error
			if task, err = text(args[2], stdin); err != nil {
				return err
			}
		}
		vm, err := petek.Up(ctx, args[0], cfg)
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
		// Nothing outside the Rex app can switch hosts yet. Host is a label
		// in the app's host list. The connect box needs Endpoint.
		_, _ = fmt.Fprintf(stdout, "%swatch it in the Rex app:\n  Switch Host: %s\n  or connect to: %s\n", info, vm.Host(), vm.Endpoint())
	case cmd == "ls" && len(args) == 0:
		fleet, err := petek.List(ctx)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprint(stdout, fleet)
	case cmd == "rm" && len(args) == 1:
		if err := petek.Remove(ctx, args[0]); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(stdout, "%s gone\n", args[0])
	case cmd == "send" && (len(args) == 2 || len(args) == 3):
		message, err := text(args[len(args)-1], stdin)
		if err != nil {
			return err
		}
		if strings.TrimSpace(message) == "" {
			return errors.New("nothing to send")
		}
		tab, err := kovan.FindTab(ctx, args[0], tabLabel(args[:len(args)-1]))
		if err != nil {
			return err
		}
		if err := tab.Send(ctx, message); err != nil {
			return err
		}
	case cmd == "wait" && (len(args) == 1 || len(args) == 2):
		tab, err := kovan.FindTab(ctx, args[0], tabLabel(args))
		if err != nil {
			return err
		}
		info, err := tab.Wait(ctx)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(stdout, info)
	case cmd == "screen" && (len(args) == 1 || len(args) == 2):
		tab, err := kovan.FindTab(ctx, args[0], tabLabel(args))
		if err != nil {
			return err
		}
		screen, err := tab.Screen(ctx)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprint(stdout, screen)
	case cmd == "read" && len(args) == 2:
		content, err := kovan.ReadFile(ctx, args[0], args[1])
		if err != nil {
			return err
		}
		_, _ = fmt.Fprint(stdout, content)
	default:
		return errUsage
	}
	return nil
}

// text reads stdin if arg is -. It drops trailing newlines. A heredoc's
// would reach the agent as an empty line.
func text(arg string, stdin io.Reader) (string, error) {
	if arg == "-" {
		b, err := io.ReadAll(stdin)
		if err != nil {
			return "", err
		}
		arg = string(b)
	}
	return strings.TrimRight(arg, "\n"), nil
}

func tabLabel(args []string) string {
	if len(args) == 2 {
		return args[1]
	}
	return ""
}
