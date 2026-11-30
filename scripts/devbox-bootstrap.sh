#!/usr/bin/env bash
# Prepares an Ubuntu 24.04 VM (a boxd base VM) for allele work: apt
# basics and gh, mise and the pinned toolchain, warm Go caches. Safe to
# rerun. It never reads or writes secrets: GH_TOKEN comes from the VM's
# environment at use time, so a snapshot taken after this holds none.
#
#   curl -fsSL https://raw.githubusercontent.com/ibrhmkoz/allele/main/scripts/devbox-bootstrap.sh | bash
#
# Run from a checkout, it warms that checkout; piped, it clones into
# $ALLELE_DIR (default ~/allele).
set -euo pipefail

# Keep equal to the version in .github/actions/toolchain/action.yml.
MISE_VERSION=2026.11.15
REPO_URL=https://github.com/ibrhmkoz/allele.git

log() { printf '\n==> %s\n' "$*"; }
as_root() { if [ "$(id -u)" -eq 0 ]; then "$@"; else sudo "$@"; fi; }
installed() { dpkg-query -W -f='${Status}' "$1" 2>/dev/null | grep -q 'ok installed'; }

apt_install() {
	local missing=()
	for p in "$@"; do installed "$p" || missing+=("$p"); done
	[ ${#missing[@]} -eq 0 ] && return
	as_root apt-get update -qq
	as_root env DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends "${missing[@]}"
}

log "apt packages"
apt_install git make curl ca-certificates build-essential

# Ubuntu's own gh lags releases; cli.github.com is gh's official apt repo.
log "gh"
if ! installed gh; then
	keyring=/etc/apt/keyrings/githubcli-archive-keyring.gpg
	as_root install -d -m 755 /etc/apt/keyrings
	curl -fsSL https://cli.github.com/packages/githubcli-archive-keyring.gpg | as_root tee "$keyring" >/dev/null
	as_root chmod go+r "$keyring"
	echo "deb [arch=$(dpkg --print-architecture) signed-by=$keyring] https://cli.github.com/packages stable main" |
		as_root tee /etc/apt/sources.list.d/github-cli.list >/dev/null
	apt_install gh
fi
# The helper asks gh, which reads GH_TOKEN, so no credential lands on disk.
git config --global credential.https://github.com.helper '!gh auth git-credential'

log "mise $MISE_VERSION"
export PATH="$HOME/.local/bin:$PATH"
if [ "$(mise --version 2>/dev/null | cut -d' ' -f1)" != "$MISE_VERSION" ]; then
	curl -fsSL https://mise.run | MISE_VERSION="v$MISE_VERSION" sh
fi
# Shims on PATH before .bashrc's interactive guard serve login shells
# (Rex commands, `bash -lc`); `mise activate` at the end serves
# interactive ones. boxd runs `ssh host cmd` with /bin/sh and a fixed
# PATH, reading no rc file, so such commands need `bash -lc`.
# shellcheck disable=SC2016 # these lines go into .bashrc unexpanded.
shims='export PATH="$HOME/.local/bin:$HOME/.local/share/mise/shims:$PATH" # mise'
# shellcheck disable=SC2016
activate='eval "$("$HOME/.local/bin/mise" activate bash)" # mise'
touch "$HOME/.bashrc"
# sed's 1i writes nothing into an empty file, so an empty .bashrc gets echo.
if ! grep -qxF "$shims" "$HOME/.bashrc"; then
	if [ -s "$HOME/.bashrc" ]; then sed -i "1i $shims" "$HOME/.bashrc"; else echo "$shims" >"$HOME/.bashrc"; fi
fi
grep -qxF "$activate" "$HOME/.bashrc" || echo "$activate" >>"$HOME/.bashrc"

log "allele checkout"
src=${BASH_SOURCE[0]:-}
if [ -n "$src" ] && [ -f "$src" ]; then
	repo=$(cd "$(dirname "$src")/.." && pwd)
else
	repo=${ALLELE_DIR:-$HOME/allele}
	[ -d "$repo/.git" ] || git clone -q "$REPO_URL" "$repo"
fi
cd "$repo"
echo "$repo"

log "toolchain (mise.lock)"
mise trust
mise install --locked

# make ci fills the module and build caches the snapshot keeps. Go's
# test cache only matches a later run with the same PATH, and each kind
# of shell has its own, so a new VM's first make ci reruns the tests.
log "cache warm-up"
mise exec -- go mod download
mise exec -- make ci

log "done: open a new shell (or 'source ~/.bashrc') to get the toolchain"
