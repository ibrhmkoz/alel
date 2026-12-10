# Dev VMs on boxd

One clean [boxd](https://boxd.sh) VM per feature: create it from a ready base snapshot, build the feature, run `make ci`, open the PR, delete the VM. Rex connects to it from a laptop or phone.

```
alel-base (snapshot) ──new──▶ feat-xyz ──make ci──▶ PR ──▶ boxd machine rm
```

## Base snapshot (once, and after toolchain bumps)

From the laptop, in this repo:

```sh
boxd new alel-base
make vm-bootstrap NAME=alel-base
ssh alel-base.boxd 'git config --global user.name "Your Name" && git config --global user.email "you@example.com"'
```

`make vm-bootstrap` ([`tool/devbox`](../tool/devbox)) drives the VM (Ubuntu 24.04, user `boxd`) over ssh. It makes sure the apt basics (git, make, curl, build-essential) and gh are there, installs mise and the toolchain from `mise.lock`, and clones the repo into `~/alel`. Then it runs `go mod download` and `make ci`, so the snapshot carries the module and build caches. Last, the agents skip their first-run screens (see Refreshing the base). It is idempotent: a rerun on a ready VM takes a few seconds. On a 2 vCPU boxd VM the first run takes about 1.5 minutes.

From the laptop, install the Rex server (it asks before each change; `--yes` skips the questions), seal its `host-id` so every VM from the snapshot gets its own identity, then save the snapshot:

```sh
rex server install ssh://alel-base.boxd
ssh alel-base.boxd 'systemctl --user stop rex.service && rm -f ~/.local/state/rex/host-id'
boxd snapshots save alel-base alel-base
```

`rex.socket` stays enabled in the snapshot, so each VM auto-starts `rex.service` with a fresh `host-id` on first connect (otherwise the Rex app merges VMs from the same snapshot into one host). Once it is saved, the base VM can go: a plan without a payment method allows only 2 machines, and the snapshot is all feature VMs need.

```sh
boxd machine rm -y alel-base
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

Install any other agent on `alel-base` before saving the snapshot.

## Feature VM

From the laptop, in this repo:

```sh
make vm NAME=feat-xyz      # VM from the snapshot; run from Rex, a new tab opens on it in ~/alel
make vm NAME=feat-xyz      # again on a running VM: just another tab
make vm-agent NAME=feat-xyz TASK='implement item 13 of docs/backlog/'   # Claude Code on it
make vm-agent NAME=feat-xyz AGENT=agy TASK='review PR #18'               # or agy (Gemini)
TASK='use $(go env GOPATH)' make vm-agent NAME=feat-xyz                 # a TASK with $ goes before make
make vm-ls                 # your VMs and snapshots
make vm-rm NAME=feat-xyz   # VM and Rex host gone; fine if already gone
```

The recipes call [`tool/devbox`](../tool/devbox) (`new`, `agent`, `rm`, `ls`, `refresh`, `bootstrap`), which also runs on its own: `go run ./tool/devbox new feat-xyz`. make expands `$(...)` and `$$` in a variable given after `make`, so a `TASK` with `$` goes in the environment instead.

`make vm` runs `boxd machine new feat-xyz --from-snapshot alel-base --delete-after 7d`, waits for ssh, adds the VM to your Rex hosts with a session in `~/alel` (so the Rex app on your phone reaches it too) and, when run from a Rex terminal, opens a tab with an ssh shell there; elsewhere, `boxd connect feat-xyz`. `--delete-after` destroys a forgotten VM a week later, whatever state it is in; push work before then, set another with `make vm NAME=feat-xyz VM_TTL=2d`, or move it with `boxd machine config set feat-xyz delete-after <duration>`.

`make vm` also copies the laptop's `~/.claude/CLAUDE.md`, if there is one, to `~/.claude/rules/laptop-CLAUDE.md` on the VM. Claude Code reads both that file and boxd's own `~/.claude/CLAUDE.md`, which is a link to boxd's `AGENTS.md`, so don't write to the link.

`make vm-agent` starts the agent interactively, not headless, in the VM's Rex session as its own tab. The Rex app shows it under host `feat-xyz.boxd` (Switch Host), on the laptop or the phone, and you can type to it there. The task goes in as the agent's first message. Claude Code runs with `--permission-mode bypassPermissions` and agy with `--dangerously-skip-permissions`: the VM is throwaway, and the agent would otherwise wait for an approval nobody sees.

On the VM:

```sh
cd ~/alel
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
ssh feat-xyz.boxd 'bash -lc "cd ~/alel && make ci"'
```

When the PR is open (or merged), from the laptop: `make vm-rm NAME=feat-xyz`.

## Refreshing the base

The snapshot's caches go stale as `main` moves; `make ci` still works, just slower on the first run. After a change to `mise.toml`/`mise.lock` or `go.sum`, or now and then, refresh from the laptop:

```sh
make vm-refresh
```

It makes `alel-base` from the snapshot (with a 1h TTL, in case a step fails), pulls `main` and reruns the bootstrap there, saves a new snapshot version and removes the VM again; about a minute. It needs a free machine slot, and refuses to start while an `alel-base` VM runs.

The bootstrap's last step, `go run ./tool/devbox agents` on the VM, marks the first-run screens of Claude Code (onboarding, trust for `~/alel`, the bypass-permissions warning) and agy (terms, trust for `~/alel`) as done, so agents on new VMs start straight on their task. Skipping agy's screen means you accept the Antigravity CLI terms and its interaction-data collection, as pressing Done there does; agy's settings let you opt out. The snapshot holds no sign-ins: boxd's integrations mount them (`~/.claude/.credentials.json`, agy's OAuth token) over FUSE at boot, so they never reach the saved disk.
