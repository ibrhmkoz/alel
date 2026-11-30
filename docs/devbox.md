# Dev VMs on boxd

One clean [boxd](https://boxd.sh) VM per feature: fork it from a ready base snapshot, build the feature, run `make ci`, open the PR, delete the VM. Rex connects to it from a laptop or phone.

```
allele-base (snapshot) ──fork──▶ feat-xyz ──make ci──▶ PR ──▶ boxd machine rm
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

[`scripts/devbox-bootstrap.sh`](../scripts/devbox-bootstrap.sh) installs the apt basics (git, make, curl, build-essential) and gh, installs mise and the toolchain from `mise.lock`, clones the repo into `~/allele`, then runs `go mod download` and `make ci` so the snapshot carries warm module, build, test and allele caches. It is idempotent: a rerun on a ready VM takes about a second.

From the laptop, install the Rex server, then save the snapshot:

```sh
rex server install ssh://allele-base.boxd
boxd snapshots save allele-base allele-base
```

The GitHub token stays out of the snapshot. Set it once as a boxd secret; it reaches every VM's login shell, gh reads `GH_TOKEN`, and the bootstrap points git's credential helper at gh:

```sh
boxd env set GH_TOKEN --secret --scope private   # prompts for the value
```

Never run `gh auth login` on the base VM: it writes the token to `~/.config/gh/hosts.yml`, and the snapshot would keep it.

## Coding agents

boxd VMs come with Claude Code installed. Like `GH_TOKEN`, its login or API key goes in as a boxd secret (`boxd env set NAME --secret --scope private`), never into the snapshot. To add other agents (such as agy), install them on `allele-base` before saving the snapshot, and give their credentials the same way.

## Feature VM

```sh
boxd machine new feat-xyz --from-snapshot allele-base --delete-after 7d
# or: boxd machine fork allele-base feat-xyz --delete-after 7d
rex -S ssh://feat-xyz.boxd   # or: boxd connect feat-xyz
```

`fork` copies `allele-base` as it is now, so keep that VM clean; `--from-snapshot` always starts from the saved state. `--delete-after 7d` destroys a forgotten VM a week later, whatever state it is in; push work before then, or move the deadline with `boxd machine config set feat-xyz delete-after <duration>`.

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

When the PR is open (or merged), from the laptop:

```sh
boxd machine rm feat-xyz
```

## Refreshing the base

The snapshot's caches go stale as `main` moves; `make ci` still works, just slower on the first run. After a change to `mise.toml`/`mise.lock` or `go.sum`, refresh:

```sh
boxd connect allele-base
cd ~/allele && git pull --ff-only && scripts/devbox-bootstrap.sh && exit
boxd snapshots save allele-base allele-base
```
