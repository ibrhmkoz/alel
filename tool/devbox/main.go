// Command devbox keeps the alel-base boxd snapshot, which kovan starts its
// VMs from (docs/devbox.md).
//
//	go run ./tool/devbox refresh        a new snapshot version, up to date with main
//	go run ./tool/devbox agents [DIR]   on a VM: agents skip their first-run screens
//
// refresh starts alel-base from the snapshot, or uses a running alel-base.
// So the first snapshot comes from a plain `boxd machine new alel-base`.
// Every step is safe to rerun.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/boxd"
	"github.com/ibrhmkoz/alel/pkg/command"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// base is the snapshot and the machine that makes it. kovan looks for
// REPO-base.
const base = "alel-base"

// miseVersion stays equal to the version in .github/actions/toolchain/action.yml.
// A test checks it.
const miseVersion = "2026.11.15"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var err error
	switch args := os.Args[1:]; {
	case len(args) == 1 && args[0] == "refresh":
		err = refresh(ctx)
	case len(args) == 1 && args[0] == "agents":
		err = readyAgents("")
	case len(args) == 2 && args[0] == "agents":
		err = readyAgents(args[1])
	default:
		fmt.Fprintln(os.Stderr, "usage: devbox refresh | devbox agents [DIR]")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "devbox:", err)
		os.Exit(1)
	}
}

// refresh readies alel-base and saves it as a new snapshot version. The
// machine goes after. Its 1h TTL cleans up after a run that fails halfway.
func refresh(ctx context.Context) error {
	m, err := boxd.Ensure(ctx, base, boxd.Spec{Snapshot: base, TTL: "1h"})
	if err != nil {
		return err
	}
	if err := bootstrap(ctx, m); err != nil {
		return err
	}
	// Rex's host id is sealed out of the snapshot. Each VM then gets its own
	// on first connect. Else the Rex app merges VMs from one snapshot.
	if err := command.Run(ctx, "rex", "server", "install", "--yes", "--label", m.Host(), "ssh://"+m.Host()); err != nil {
		return err
	}
	if err := rex.RemoveHost(ctx, m.Host()); err != nil {
		return err
	}
	if _, err := m.Exec(ctx, "/home/boxd", "systemctl --user stop rex.service && rm -f ~/.local/state/rex/host-id"); err != nil {
		return err
	}
	if err := command.Run(ctx, "boxd", "snapshots", "save", base, base); err != nil {
		return err
	}
	return boxd.Remove(ctx, base)
}

// bootstrap readies an Ubuntu 24.04 machine for alel work. It writes no
// secret: gh reads GH_TOKEN from the VM's environment at use time.
func bootstrap(ctx context.Context, m *boxd.Machine) error {
	bashrc, err := m.Read(ctx, ".bashrc")
	if err != nil {
		return err
	}
	if err := m.Write(ctx, ".bashrc", withMise(bashrc)); err != nil {
		return err
	}
	const apt = "sudo env DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends"
	const keyring = "/etc/apt/keyrings/githubcli-archive-keyring.gpg"
	const mise = "~/.local/bin/mise"
	for _, step := range []struct{ name, dir, script string }{
		{"apt packages", "/home/boxd", "dpkg -s git make curl ca-certificates build-essential >/dev/null 2>&1 || " +
			"{ sudo apt-get update -qq && " + apt + " git make curl ca-certificates build-essential; }"},
		// Ubuntu's own gh lags releases. cli.github.com is gh's apt repo.
		{"gh", "/home/boxd", "dpkg -s gh >/dev/null 2>&1 || { " +
			"curl -fsSL https://cli.github.com/packages/githubcli-archive-keyring.gpg | sudo install -D -m 644 /dev/stdin " + keyring + " && " +
			`echo "deb [arch=$(dpkg --print-architecture) signed-by=` + keyring + `] https://cli.github.com/packages stable main" | sudo tee /etc/apt/sources.list.d/github-cli.list >/dev/null && ` +
			"sudo apt-get update -qq && " + apt + " gh; }"},
		{"git credentials", "/home/boxd", `git config --global credential.https://github.com.helper '!gh auth git-credential'`},
		{"mise " + miseVersion, "/home/boxd", mise + " --version 2>/dev/null | grep -q '^" + miseVersion + " ' || " +
			"curl -fsSL https://mise.run | MISE_VERSION=v" + miseVersion + " sh"},
		{"alel checkout", "/home/boxd", "[ -d alel/.git ] || git clone -q https://github.com/ibrhmkoz/alel.git alel; git -C alel pull -q --ff-only"},
		{"toolchain", "/home/boxd/alel", mise + " trust && " + mise + " install --locked"},
		// make ci fills the module, build and test caches the snapshot keeps.
		{"cache warm-up", "/home/boxd/alel", mise + " exec -- go mod download && " + mise + " exec -- make ci"},
		{"agents", "/home/boxd/alel", mise + " exec -- go run ./tool/devbox agents"},
	} {
		fmt.Println("==> " + step.name)
		if out, err := m.Exec(ctx, step.dir, step.script); err != nil {
			fmt.Print(out)
			return err
		}
	}
	return nil
}

// withMise returns bashrc with mise's two lines. Shims before the
// interactive guard serve login shells (Rex commands, bash -lc). `mise
// activate` at the end serves interactive ones.
func withMise(bashrc string) string {
	const shims = `export PATH="$HOME/.local/bin:$HOME/.local/share/mise/shims:$PATH" # mise`
	const activate = `eval "$("$HOME/.local/bin/mise" activate bash)" # mise`
	var lines []string
	if bashrc != "" {
		lines = strings.Split(strings.TrimSuffix(bashrc, "\n"), "\n")
	}
	if !slices.Contains(lines, shims) {
		lines = append([]string{shims}, lines...)
	}
	if !slices.Contains(lines, activate) {
		lines = append(lines, activate)
	}
	return strings.Join(lines, "\n") + "\n"
}
