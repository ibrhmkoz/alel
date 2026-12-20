package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

func TestMiseVersionMatchesCI(t *testing.T) {
	t.Parallel()
	action, err := os.ReadFile("../../.github/actions/toolchain/action.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(action), "version: "+miseVersion+"\n") {
		t.Errorf("action.yml does not pin mise %s; keep the two equal", miseVersion)
	}
}

func TestWithMise(t *testing.T) {
	t.Parallel()
	assert.EqualText(t, withMise(""), `export PATH="$HOME/.local/bin:$HOME/.local/share/mise/shims:$PATH" # mise
eval "$("$HOME/.local/bin/mise" activate bash)" # mise
`)

	ubuntu := "# ~/.bashrc\ncase $- in *i*) ;; *) return;; esac\nalias ll='ls -alF'\n"
	once := withMise(ubuntu)
	assert.EqualText(t, once, `export PATH="$HOME/.local/bin:$HOME/.local/share/mise/shims:$PATH" # mise
# ~/.bashrc
case $- in *i*) ;; *) return;; esac
alias ll='ls -alF'
eval "$("$HOME/.local/bin/mise" activate bash)" # mise
`)
	assert.EqualText(t, withMise(once), once)

	// A file without a final newline gets one.
	assert.EqualText(t, withMise(strings.TrimSuffix(once, "\n")), once)
}

func TestReadyAgents(t *testing.T) {
	// The repo path is stored resolved. On macOS the temp dir is under a link.
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	repo := filepath.Join(home, "alel")
	if err := os.Mkdir(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	// An existing file keeps its other keys and its large ids.
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"userID":12345678901234567890,"projects":{"/other":{"hasTrustDialogAccepted":false}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// A broken file counts as empty.
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude/settings.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := readyAgents(""); err != nil {
		t.Fatal(err)
	}
	// A second run changes nothing: the workspace is trusted once.
	if err := readyAgents(repo); err != nil {
		t.Fatal(err)
	}

	var got strings.Builder
	for _, name := range []string{
		".claude.json",
		".claude/settings.json",
		".gemini/antigravity-cli/settings.json",
		".gemini/antigravity-cli/cache/onboarding.json",
	} {
		data, err := os.ReadFile(filepath.Join(home, name))
		if err != nil {
			t.Fatal(err)
		}
		got.WriteString("== " + name + "\n")
		got.WriteString(strings.ReplaceAll(string(data), repo, "REPO"))
	}
	assert.EqualText(t, got.String(), `== .claude.json
{
  "hasCompletedOnboarding": true,
  "projects": {
    "/other": {
      "hasTrustDialogAccepted": false
    },
    "REPO": {
      "hasTrustDialogAccepted": true
    }
  },
  "userID": 12345678901234567890
}
== .claude/settings.json
{
  "env": {
    "CLAUDE_CODE_AUTO_COMPACT_WINDOW": "400000"
  },
  "skipDangerousModePermissionPrompt": true
}
== .gemini/antigravity-cli/settings.json
{
  "trustedWorkspaces": [
    "REPO"
  ]
}
== .gemini/antigravity-cli/cache/onboarding.json
{
  "consumerOnboardingComplete": true,
  "onboardingComplete": true
}
`)
}
