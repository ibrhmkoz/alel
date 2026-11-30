# Dev VMs on boxd

One clean [boxd](https://boxd.sh) VM per feature: create it from a ready base snapshot, build the feature, run `make ci`, open the PR, delete the VM. Rex connects to it from a laptop or phone.

```
allele-base (snapshot) ──new──▶ feat-xyz ──make ci──▶ PR ──▶ boxd machine rm
```

## Base snapshot (once, and after toolchain bumps)

```sh
boxd new allele-base
boxd connect allele-base
```

On the VM (Ubuntu 24.04, user `boxd`):

```sh
curl -fsSL https://raw.githubusercontent.com/ibrhmkoz/allele/main/scripts/devbox-bootstrap.sh | bash
git config --global user.name  "Your Name"
git config --global user.email "you@example.com"
exit
```

[`scripts/devbox-bootstrap.sh`](../scripts/devbox-bootstrap.sh) makes sure the apt basics (git, make, curl, build-essential) and gh are there, installs mise and the toolchain from `mise.lock`, clones the repo into `~/allele`, then runs `go mod download` and `make ci` so the snapshot carries the module and build caches. It is idempotent: a rerun on a ready VM takes about a second. On a 2 vCPU boxd VM the first run takes about 1.5 minutes.

From the laptop, install the Rex server (it asks before each change; `--yes` skips the questions), then save the snapshot:

```sh
rex server install ssh://allele-base.boxd
boxd snapshots save allele-base allele-base
```

The snapshot keeps memory too, so every VM made from it boots with the Rex server already running. Once it is saved, the base VM can go: a plan without a payment method allows only 2 machines, and the snapshot is all feature VMs need.

```sh
boxd machine rm -y allele-base
```

## Sign-ins: git, gh and coding agents (once per org)

boxd's integrations sign `git`, `gh` and the coding agents in on every private VM of yours, and keep the logins fresh. Connect each once from the laptop; each opens a browser to approve:

```sh
boxd manage integrations connect git           # git and gh
boxd manage integrations connect claude        # Claude Code
boxd manage integrations connect antigravity   # agy
boxd manage integrations connect codex         # optional
boxd manage integrations list                  # what is connected
```

boxd VMs come with Claude Code, Codex, OpenCode and agy installed; `boxd agent harnesses feat-xyz` lists the ones a VM can run, with their versions. VMs from `make vm` are private, so they are signed in from the start, and the snapshot needs no credentials.

Without the integrations, use boxd secrets instead: `boxd env set GH_TOKEN --secret --scope private` (it prompts for the value), and the same for an agent's API key. boxd's `gh` wrapper uses `GH_TOKEN` when set, and the bootstrap points git's credential helper at gh. Either way, never run `gh auth login` or an agent's own login on the base VM: the token would land in the snapshot.

Install any other agent on `allele-base` before saving the snapshot.

## Feature VM

From the laptop, in this repo:

```sh
make vm NAME=feat-xyz      # VM from the snapshot; run from Rex, a new tab opens on it in ~/allele
make vm NAME=feat-xyz      # again on a running VM: just another tab
make vm-ls                 # your VMs and snapshots
make vm-rm NAME=feat-xyz   # VM and Rex host gone; fine if already gone
```

The recipes call [`scripts/devbox`](../scripts/devbox) (`new`, `rm`, `ls`, `refresh`), which also runs on its own: `scripts/devbox new feat-xyz`.

`make vm` runs `boxd machine new feat-xyz --from-snapshot allele-base --delete-after 7d`, waits for ssh, adds the VM to your Rex hosts with a session in `~/allele` (so the Rex app on your phone reaches it too) and, when run from a Rex terminal, opens a tab with an ssh shell there; elsewhere, `boxd connect feat-xyz`. `--delete-after` destroys a forgotten VM a week later, whatever state it is in; push work before then, set another with `make vm NAME=feat-xyz VM_TTL=2d`, or move it with `boxd machine config set feat-xyz delete-after <duration>`.

On the VM:

```sh
cd ~/allele
git pull --ff-only
git switch -c feat/xyz
# ...change code...
make ci
git push -u origin HEAD
gh pr create --fill
```

`make ci` takes about 1 second on a new VM, the first run included: the snapshot carries test results, and `make test` runs in a fixed environment, so a Rex, `boxd connect` or `bash -lc` shell all reuse them. Without the snapshot's results, as after a big change, a 2 vCPU VM needs about 40 seconds.

To run a command without opening a shell, wrap it in `bash -lc`: boxd runs `ssh host cmd` with `/bin/sh` and a fixed PATH, so mise's tools are missing without it.

```sh
ssh feat-xyz.boxd 'bash -lc "cd ~/allele && make ci"'
```

When the PR is open (or merged), from the laptop: `make vm-rm NAME=feat-xyz`.

## Refreshing the base

The snapshot's caches go stale as `main` moves; `make ci` still works, just slower on the first run. After a change to `mise.toml`/`mise.lock` or `go.sum`, or now and then, refresh from the laptop:

```sh
make vm-refresh
```

It makes `allele-base` from the snapshot (with a 1h TTL, in case a step fails), pulls `main` and reruns the bootstrap there, saves a new snapshot version and removes the VM again; about a minute. It needs a free machine slot, and refuses to start while an `allele-base` VM runs.
