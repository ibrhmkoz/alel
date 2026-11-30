#!/usr/bin/env bash
# Run on the base VM by `scripts/devbox refresh` before it saves the
# snapshot: Claude Code and agy start on every VM made from the snapshot
# without first-run screens, and the snapshot holds no sign-in.
#
# Skipping agy's first-run screen means you accept the Antigravity CLI
# terms and its interaction-data collection, as pressing Done there does;
# opt out in agy's settings.
#
#   scripts/devbox-agents.sh [REPO_DIR]   (default ~/allele)
set -euo pipefail

repo=${1:-$HOME/allele}

python3 - "$repo" <<'EOF'
import json, os, sys

repo = sys.argv[1]
home = os.path.expanduser("~")

def update(path, change):
    try:
        with open(path) as f:
            data = json.load(f)
    except (FileNotFoundError, json.JSONDecodeError):
        data = {}
    change(data)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        json.dump(data, f, indent=2)
        f.write("\n")

def claude_state(d):
    d["hasCompletedOnboarding"] = True
    d.setdefault("projects", {}).setdefault(repo, {})["hasTrustDialogAccepted"] = True

def agy_trust(d):
    ws = d.setdefault("trustedWorkspaces", [])
    if repo not in ws:
        ws.append(repo)

update(f"{home}/.claude.json", claude_state)
update(f"{home}/.claude/settings.json", lambda d: d.update(skipDangerousModePermissionPrompt=True))
update(f"{home}/.gemini/antigravity-cli/settings.json", agy_trust)
update(f"{home}/.gemini/antigravity-cli/cache/onboarding.json",
       lambda d: d.update(consumerOnboardingComplete=True, onboardingComplete=True))
EOF

# boxd's integrations write these on every boot of a private VM; a
# snapshot that kept them would hand the sign-in to every VM made from it.
rm -f "$HOME/.claude/.credentials.json" "$HOME/.gemini/antigravity-cli/antigravity-oauth-token"
echo "agents ready in $repo; sign-ins removed"
