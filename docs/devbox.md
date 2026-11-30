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

### GitHub access

The bootstrap points git's credential helper at gh, and boxd's `gh` (a wrapper in `/usr/local/bin`) takes a token from one of two places:

- `GH_TOKEN`, when set. Set it once as a boxd secret; it reaches every VM's login shell and never lands in the snapshot:

  ```sh
  boxd env set GH_TOKEN --secret --scope private   # prompts for the value
  ```

- Otherwise, the boxd GitHub App, if you connect it at https://app.boxd.sh. No token to manage.

Never run `gh auth login` on the base VM: it writes the token to `~/.config/gh/hosts.yml`, and the snapshot would keep it.

## Coding agents

boxd VMs come with Claude Code, Codex, OpenCode and agy installed. Their logins or API keys go in as boxd secrets (`boxd env set NAME --secret --scope private`), never into the snapshot. Install any other agent on `allele-base` before saving the snapshot, and give its credentials the same way.

## Feature VM

```sh
boxd machine new feat-xyz --from-snapshot allele-base --delete-after 7d
rex -S ssh://feat-xyz.boxd   # or: boxd connect feat-xyz
```

`--delete-after 7d` destroys a forgotten VM a week later, whatever state it is in; push work before then, or move the deadline with `boxd machine config set feat-xyz delete-after <duration>`. While `allele-base` still runs, `boxd machine fork allele-base feat-xyz` copies it as it is now instead, so keep it clean.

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

The first `make ci` on a new VM takes about 40 seconds on 2 vCPUs, the ones after it about 1 second. Go keys its test cache on PATH, and every kind of shell (Rex, `boxd connect`, `bash -lc`) has its own, so the snapshot can carry built code but not test results.

To run a command without opening a shell, wrap it in `bash -lc`: boxd runs `ssh host cmd` with `/bin/sh` and a fixed PATH, so mise's tools are missing without it.

```sh
ssh feat-xyz.boxd 'bash -lc "cd ~/allele && make ci"'
```

When the PR is open (or merged), from the laptop:

```sh
boxd machine rm -y feat-xyz
```

## Refreshing the base

The snapshot's caches go stale as `main` moves; `make ci` still works, just slower on the first run. After a change to `mise.toml`/`mise.lock` or `go.sum`, refresh:

```sh
boxd machine new allele-base --from-snapshot allele-base
ssh allele-base.boxd 'bash -lc "cd ~/allele && git pull --ff-only && scripts/devbox-bootstrap.sh"'
boxd snapshots save allele-base allele-base
boxd machine rm -y allele-base
```
