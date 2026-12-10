package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// miseVersion stays equal to the version in .github/actions/toolchain/action.yml.
// A test checks it.
const miseVersion = "2026.11.15"

const repoURL = "https://github.com/ibrhmkoz/alel.git"

// bootstrap readies an Ubuntu 24.04 VM for alel work over ssh. It installs
// apt basics, gh, mise and the toolchain, clones ~/alel and warms Go caches.
// It is safe to rerun. It writes no secret. A later snapshot holds none.
func bootstrap(ctx context.Context, host string) error {
	uid, err := output(ctx, nil, "ssh", host, "id -u")
	if err != nil {
		return err
	}
	sudo := "sudo "
	if strings.TrimSpace(uid) == "0" {
		sudo = ""
	}

	step("apt packages")
	if err := aptInstall(ctx, host, sudo, "git", "make", "curl", "ca-certificates", "build-essential"); err != nil {
		return err
	}

	// Ubuntu's own gh lags releases. cli.github.com is gh's official apt repo.
	step("gh")
	if missing, err := missingPackages(ctx, host, "gh"); err != nil {
		return err
	} else if len(missing) > 0 {
		const keyring = "/etc/apt/keyrings/githubcli-archive-keyring.gpg"
		if err := remote(ctx, host,
			sudo+"install -d -m 755 /etc/apt/keyrings",
			"curl -fsSL https://cli.github.com/packages/githubcli-archive-keyring.gpg | "+sudo+"tee "+keyring+" >/dev/null",
			sudo+"chmod go+r "+keyring,
			`echo "deb [arch=$(dpkg --print-architecture) signed-by=`+keyring+`] https://cli.github.com/packages stable main" | `+
				sudo+"tee /etc/apt/sources.list.d/github-cli.list >/dev/null",
		); err != nil {
			return err
		}
		if err := aptInstall(ctx, host, sudo, "gh"); err != nil {
			return err
		}
	}
	// The helper asks gh, which reads GH_TOKEN. No credential lands on disk.
	if err := remote(ctx, host, `git config --global credential.https://github.com.helper '!gh auth git-credential'`); err != nil {
		return err
	}

	step("mise " + miseVersion)
	version, _ := output(ctx, nil, "ssh", host, "~/.local/bin/mise --version 2>/dev/null")
	if fields := strings.Fields(version); len(fields) == 0 || fields[0] != miseVersion {
		if err := remote(ctx, host, "curl -fsSL https://mise.run | MISE_VERSION=v"+miseVersion+" sh"); err != nil {
			return err
		}
	}
	bashrc, err := output(ctx, nil, "ssh", host, "touch ~/.bashrc && cat ~/.bashrc")
	if err != nil {
		return err
	}
	if updated := withMise(bashrc); updated != bashrc {
		if _, err := output(ctx, strings.NewReader(updated), "ssh", host, "cat > ~/.bashrc"); err != nil {
			return err
		}
	}

	step("alel checkout")
	if err := remote(ctx, host, "[ -d ~/alel/.git ] || git clone -q "+repoURL+" ~/alel"); err != nil {
		return err
	}

	const mise = "~/.local/bin/mise"
	step("toolchain (mise.lock)")
	if err := remote(ctx, host, "cd ~/alel", mise+" trust", mise+" install --locked"); err != nil {
		return err
	}

	// make ci fills the module, build and test caches the snapshot keeps.
	// make test's fixed environment lets every shell on a new VM reuse them.
	step("cache warm-up")
	if err := remote(ctx, host, "cd ~/alel", mise+" exec -- go mod download", mise+" exec -- make ci"); err != nil {
		return err
	}

	step("agents")
	return remote(ctx, host, "cd ~/alel", mise+" exec -- go run ./tool/devbox agents")
}

// withMise returns bashrc with mise's two lines. Shims before the
// interactive guard serve login shells (Rex commands, bash -lc). `mise
// activate` at the end serves interactive ones.
func withMise(bashrc string) string {
	const shims = `export PATH="$HOME/.local/bin:$HOME/.local/share/mise/shims:$PATH" # mise`
	const activate = `eval "$("$HOME/.local/bin/mise" activate bash)" # mise`
	lines := strings.Split(strings.TrimSuffix(bashrc, "\n"), "\n")
	if bashrc == "" {
		lines = nil
	}
	if !slices.Contains(lines, shims) {
		lines = append([]string{shims}, lines...)
	}
	if !slices.Contains(lines, activate) {
		lines = append(lines, activate)
	}
	return strings.Join(lines, "\n") + "\n"
}

func aptInstall(ctx context.Context, host, sudo string, packages ...string) error {
	missing, err := missingPackages(ctx, host, packages...)
	if err != nil || len(missing) == 0 {
		return err
	}
	return remote(ctx, host,
		sudo+"apt-get update -qq",
		sudo+"env DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends "+strings.Join(missing, " "))
}

func missingPackages(ctx context.Context, host string, packages ...string) ([]string, error) {
	// dpkg-query exits 1 when it knows a package not at all. Its output
	// still lists the ones it knows.
	out, _ := output(ctx, nil, "ssh", host, `dpkg-query -W -f='${Package} ${Status}\n' `+strings.Join(packages, " ")+" 2>/dev/null")
	installed := map[string]bool{}
	for line := range strings.Lines(out) {
		name, status, _ := strings.Cut(strings.TrimSpace(line), " ")
		installed[name] = strings.HasSuffix(status, "ok installed")
	}
	var missing []string
	for _, p := range packages {
		if !installed[p] {
			missing = append(missing, p)
		}
	}
	return missing, nil
}

// remote runs commands on host in one ssh call, joined by &&.
func remote(ctx context.Context, host string, commands ...string) error {
	return run(ctx, "ssh", host, strings.Join(commands, " && "))
}

func step(name string) {
	fmt.Printf("\n==> %s\n", name)
}

// run runs name with its output on this process's own and stdin closed.
func run(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

func output(ctx context.Context, stdin io.Reader, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = stdin
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return string(out), nil
}
