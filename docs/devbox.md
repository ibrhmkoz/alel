# Dev VMs on boxd

One clean [boxd](https://boxd.sh) VM per feature: create it from a ready base snapshot, build the feature, run `make ci`, open the PR, delete the VM. Rex connects to it from a laptop or phone.

```
alel-base (snapshot) ──new──▶ feat-xyz ──make ci──▶ PR ──▶ boxd machine rm
```

## Base snapshot (once, and after toolchain bumps)

From the laptop, in this repo:

```sh
boxd machine new alel-base
ssh alel-base.boxd 'git config --global user.name "Your Name" && git config --global user.email "you@example.com"'
go run ./tool/devbox refresh
```

`go run ./tool/devbox refresh` ([`tool/devbox`](../tool/devbox)) drives `alel-base` (Ubuntu 24.04, user `boxd`) over ssh. It installs the apt basics (git, make, curl, build-essential), gh, mise and the toolchain from `mise.lock`. It clones or pulls the repo in `~/alel` and runs `make ci`, so the snapshot carries the module and build caches. Agents skip their first-run screens. Then it installs the Rex server, seals its `host-id`, saves the snapshot `alel-base` and removes the VM. Each step is safe to rerun. On a 2 vCPU boxd VM the first run takes about 1.5 minutes.

`rex.socket` stays enabled in the snapshot, so each VM auto-starts `rex.service` with a fresh `host-id` on first connect (otherwise the Rex app merges VMs from the same snapshot into one host). A plan without a payment method allows only 2 machines, and the snapshot is all feature VMs need.

## Sign-ins: git, gh and coding agents (once per org)

boxd's integrations sign `git`, `gh` and the coding agents in on every private VM of yours, and keep the logins fresh. Connect each once from the laptop; each opens a browser to approve:

```sh
boxd manage integrations connect git           # git and gh
boxd manage integrations connect claude        # Claude Code
boxd manage integrations connect antigravity   # agy
boxd manage integrations connect codex         # optional
boxd manage integrations list                  # what is connected
```

boxd VMs come with Claude Code, Codex, OpenCode and agy installed; `boxd agent harnesses feat-xyz` lists the ones a VM can run, with their versions. VMs from `kovan up` are private, so they are signed in from the start, and the snapshot needs no credentials.

Without the integrations, use boxd secrets instead: `boxd env set GH_TOKEN --secret --scope private` (it prompts for the value), and the same for an agent's API key. boxd's `gh` wrapper uses `GH_TOKEN` when set, and the bootstrap points git's credential helper at gh. Either way, never run `gh auth login` or an agent's own login on the base VM: the token would land in the snapshot.

Install any other agent on `alel-base` before saving the snapshot.

## Feature VM

[`kovan`](../cmd/kovan) makes VMs from `alel-base` and runs agents on them (the `kovan` skill has the flow). From the laptop, in this repo:

```sh
go run ./cmd/kovan up feat-xyz                                  # VM from the snapshot, Rex session in ~/alel
go run ./cmd/kovan run feat-xyz claude 'implement item 13 of docs/backlog/'
go run ./cmd/kovan ls                                           # VMs and what each agent does
go run ./cmd/kovan rm feat-xyz                                  # VM and Rex host gone; fine if already gone
```

`kovan up` copies the laptop's agent rules, such as `~/.claude/CLAUDE.md`, to the VM. The agent runs interactively in the VM's Rex session. The Rex app shows it under the VM's host, on the laptop or the phone, and you can type to it there.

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

When the PR is open (or merged), from the laptop: `go run ./cmd/kovan rm feat-xyz`.

## Refreshing the base

The snapshot's caches go stale as `main` moves; `make ci` still works, just slower on the first run. After a change to `mise.toml`/`mise.lock` or `go.sum`, or now and then, refresh from the laptop:

```sh
go run ./tool/devbox refresh
```

It makes `alel-base` from the snapshot (with a 1h TTL, in case a step fails), or uses a running one, then does the steps above; about a minute. It needs a free machine slot.

One step, `go run ./tool/devbox agents` on the VM, marks the first-run screens of Claude Code (onboarding, trust for `~/alel`, the bypass-permissions warning) and agy (terms, trust for `~/alel`) as done, so agents on new VMs start straight on their task. Skipping agy's screen means you accept the Antigravity CLI terms and its interaction-data collection, as pressing Done there does; agy's settings let you opt out. The snapshot holds no sign-ins: boxd's integrations mount them (`~/.claude/.credentials.json`, agy's OAuth token) over FUSE at boot, so they never reach the saved disk.
