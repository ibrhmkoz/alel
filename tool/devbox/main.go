// Command devbox manages boxd dev VMs for alel, one per feature, made from
// the $VM_BASE snapshot. See docs/devbox.md. Rex reaches each as host
// NAME.boxd.
//
//	go run ./tool/devbox new NAME      VM from the snapshot; on a running VM, another tab
//	go run ./tool/devbox agent NAME [claude|agy]
//	                                   the agent in the VM's Rex session, given $TASK
//	go run ./tool/devbox rm NAME       VM and Rex host gone; fine if already gone
//	go run ./tool/devbox ls            VMs and snapshots
//	go run ./tool/devbox refresh       snapshot brought up to date with main
//	go run ./tool/devbox bootstrap NAME
//	                                   readies a fresh Ubuntu VM as a base
//	go run ./tool/devbox agents [DIR]  on a VM: agents skip their first-run screens
//
// VM_BASE (default alel-base) and VM_TTL (default 7d) come from the
// environment, as make passes them.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"time"
)

const usage = `usage:
  devbox new NAME
  devbox agent NAME [claude|agy]    (the task comes from $TASK)
  devbox rm NAME
  devbox ls
  devbox refresh
  devbox bootstrap NAME
  devbox agents [DIR]`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	args := os.Args[1:]
	if len(args) == 0 {
		fail(usage)
	}
	var err error
	switch cmd, name := args[0], argument(args, 1); {
	case cmd == "new" && name != "" && len(args) == 2:
		err = newVM(ctx, name)
	case cmd == "agent" && name != "" && len(args) <= 3:
		err = agent(ctx, name, argument(args, 2), os.Getenv("TASK"))
	case cmd == "rm" && name != "" && len(args) == 2:
		err = remove(ctx, name)
	case cmd == "ls" && len(args) == 1:
		err = list(ctx)
	case cmd == "refresh" && len(args) == 1:
		err = refresh(ctx)
	case cmd == "bootstrap" && name != "" && len(args) == 2:
		err = bootstrap(ctx, name+".boxd")
	case cmd == "agents" && len(args) <= 2:
		err = readyAgents(name)
	default:
		fail(usage)
	}
	if err != nil {
		fail("devbox: " + err.Error())
	}
}

func argument(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(2)
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func newVM(ctx context.Context, name string) error {
	if running, err := hasVM(ctx, name); err != nil {
		return err
	} else if running {
		fmt.Println(name + ": already runs")
	} else if err := create(ctx, name, "--from-snapshot", env("VM_BASE", "alel-base"), "--delete-after", env("VM_TTL", "7d")); err != nil {
		return err
	}
	host := name + ".boxd"
	if err := waitSSH(ctx, host); err != nil {
		return err
	}
	if err := copyRules(ctx, host); err != nil {
		return err
	}
	if !hasRex() {
		fmt.Println("rex not on PATH: skipped Rex host, session and tab; run: boxd connect " + name)
		return nil
	}
	if err := ensureRexHost(ctx, host); err != nil {
		return err
	}
	// The session waits on the VM for other devices, such as a phone.
	if err := ensureSession(ctx, host, name); err != nil {
		return err
	}
	// The Rex app takes no outside request to show the VM's session. From a
	// Rex terminal the tab is an ssh shell in ~/alel instead.
	if os.Getenv("REX_BLOCK") == "" {
		fmt.Printf("Rex session %s waits on host %s; or run: boxd connect %s\n", name, host, name)
		return nil
	}
	_, err := output(ctx, nil, "rex", "window", "new", name, "--", "ssh", "-t", host, "cd ~/alel && exec bash -l")
	return err
}

// agent starts an interactive agent, not a headless one. Anyone on the VM's
// Rex session, on a laptop or a phone, watches it and can type to it. The
// snapshot skips the agents' first-run screens (devbox agents).
func agent(ctx context.Context, name, harness, task string) error {
	var cmd string
	switch harness {
	case "", "claude":
		harness = "claude"
		cmd = "claude --permission-mode bypassPermissions"
	case "agy":
		cmd = "agy --dangerously-skip-permissions"
	default:
		return fmt.Errorf("agent %q: want claude or agy", harness)
	}
	if !hasRex() {
		return fmt.Errorf("rex not on PATH")
	}
	host := name + ".boxd"
	if ok, err := rexHasHost(ctx, host); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("%s: no Rex host; run: make vm NAME=%s", host, name)
	}
	if task != "" {
		// The task goes in as a file. Quoting it through rex, ssh and two
		// shells would break on its quotes.
		file, err := output(ctx, strings.NewReader(task), "ssh", host, `f=$(mktemp /tmp/task.XXXXXX) && cat > "$f" && echo "$f"`)
		if err != nil {
			return err
		}
		// agy takes the task after -i, claude after --. A task that starts
		// with a dash is then not read as an option.
		if harness == "agy" {
			cmd += " -i"
		} else {
			cmd += " --"
		}
		cmd += ` "$(cat ` + strings.TrimSpace(file) + `)"`
	}
	if err := ensureSession(ctx, host, name); err != nil {
		return err
	}
	if err := run(ctx, "rex", "-S", host, "run", "-s", name, "-c", "/home/boxd/alel", "--label", harness, "--", "bash", "-lc", cmd); err != nil {
		return err
	}
	fmt.Printf("%s runs in Rex session %s on host %s\n", harness, name, host)
	return nil
}

func remove(ctx context.Context, name string) error {
	if running, err := hasVM(ctx, name); err != nil {
		return err
	} else if running {
		if err := run(ctx, "boxd", "machine", "rm", "-y", name); err != nil {
			return err
		}
	} else {
		fmt.Println(name + ": no such VM")
	}
	host := name + ".boxd"
	if !hasRex() {
		fmt.Println("rex not on PATH: skipped removing Rex host " + host)
		return nil
	}
	if ok, err := rexHasHost(ctx, host); err != nil || !ok {
		return err
	}
	return run(ctx, "rex", "hosts", "remove", host)
}

func list(ctx context.Context) error {
	if err := run(ctx, "boxd", "machine", "list"); err != nil {
		return err
	}
	fmt.Println()
	return run(ctx, "boxd", "snapshots", "list")
}

// refresh makes a base VM from the snapshot, bootstraps it again on main,
// saves a new snapshot version, then removes the VM. The 1h TTL cleans up
// after a run that fails halfway.
func refresh(ctx context.Context) error {
	base := env("VM_BASE", "alel-base")
	host := base + ".boxd"
	if running, err := hasVM(ctx, base); err != nil {
		return err
	} else if running {
		return fmt.Errorf("%s already runs; make vm-rm NAME=%s first", base, base)
	}
	if err := create(ctx, base, "--from-snapshot", base, "--delete-after", "1h"); err != nil {
		return err
	}
	if err := waitSSH(ctx, host); err != nil {
		return err
	}
	if err := run(ctx, "ssh", host, "cd ~/alel && git pull -q --ff-only"); err != nil {
		return err
	}
	if err := bootstrap(ctx, host); err != nil {
		return err
	}
	if hasRex() {
		if err := run(ctx, "rex", "server", "install", "--yes", "--label", host, "ssh://"+host); err != nil {
			return err
		}
		// The host may be gone already. Snapshotting goes on either way.
		_ = run(ctx, "rex", "hosts", "remove", host)
	}
	if err := run(ctx, "ssh", host, "systemctl --user stop rex.service && rm -f ~/.local/state/rex/host-id"); err != nil {
		return err
	}
	if err := run(ctx, "boxd", "snapshots", "save", base, base); err != nil {
		return err
	}
	return run(ctx, "boxd", "machine", "rm", "-y", base)
}

func hasRex() bool {
	_, err := exec.LookPath("rex")
	return err == nil
}

func hasVM(ctx context.Context, name string) (bool, error) {
	return firstColumnHas(ctx, name, "boxd", "machine", "list")
}

func rexHasHost(ctx context.Context, host string) (bool, error) {
	return firstColumnHas(ctx, host, "rex", "hosts", "list")
}

func ensureRexHost(ctx context.Context, host string) error {
	if ok, err := rexHasHost(ctx, host); err != nil || ok {
		return err
	}
	return run(ctx, "rex", "hosts", "add", host, "ssh://"+host)
}

func ensureSession(ctx context.Context, host, name string) error {
	if ok, err := firstColumnHas(ctx, name, "rex", "-S", host, "session", "ls"); err != nil || ok {
		return err
	}
	_, err := output(ctx, nil, "rex", "-S", host, "new", name, "-c", "/home/boxd/alel")
	return err
}

func firstColumnHas(ctx context.Context, want, name string, args ...string) (bool, error) {
	out, err := output(ctx, nil, name, args...)
	if err != nil {
		return false, err
	}
	for line := range strings.Lines(out) {
		if fields := strings.Fields(line); len(fields) > 0 && fields[0] == want {
			return true, nil
		}
	}
	return false, nil
}

// create runs boxd machine new. On a terminal it asks "Connect to ... now?"
// and waits. A closed stdin skips the question.
func create(ctx context.Context, name string, args ...string) error {
	args = append([]string{"machine", "new", name}, args...)
	fmt.Println("+ boxd " + strings.Join(args, " "))
	return run(ctx, "boxd", args...)
}

// waitSSH waits for host's ssh alias. boxd writes it a moment after it
// creates the VM.
func waitSSH(ctx context.Context, host string) error {
	for range 30 {
		cmd := exec.CommandContext(ctx, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", host, "true")
		if cmd.Run() == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return fmt.Errorf("%s: no ssh after 60s", host)
}

// copyRules puts the laptop's ~/.claude/CLAUDE.md on the VM as a rules
// file. The VM's ~/.claude/CLAUDE.md is a link to boxd's own AGENTS.md.
func copyRules(ctx context.Context, host string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	rules, err := os.Open(home + "/.claude/CLAUDE.md")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = rules.Close() }()
	_, err = output(ctx, rules, "ssh", host, "mkdir -p ~/.claude/rules && cat > ~/.claude/rules/laptop-CLAUDE.md")
	return err
}
