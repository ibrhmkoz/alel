package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// readyAgents marks the first-run screens of Claude Code and agy as done
// for repo (default ~/alel). It runs on the base VM before the snapshot.
// For agy that accepts its terms and data collection, as pressing Done does.
func readyAgents(repo string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if repo == "" {
		repo = filepath.Join(home, "alel")
	}
	repo, err = filepath.Abs(repo)
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(repo); err == nil {
		repo = resolved
	}
	// Sign-ins need no cleanup. boxd mounts them over FUSE at boot. A
	// snapshot never holds them.
	edits := []struct {
		path   string
		change func(map[string]any)
	}{
		{".claude.json", func(d map[string]any) {
			d["hasCompletedOnboarding"] = true
			object(object(d, "projects"), repo)["hasTrustDialogAccepted"] = true
		}},
		{".claude/settings.json", func(d map[string]any) {
			object(d, "env")["CLAUDE_CODE_AUTO_COMPACT_WINDOW"] = "400000"
			d["skipDangerousModePermissionPrompt"] = true
		}},
		{".gemini/antigravity-cli/settings.json", func(d map[string]any) {
			trusted, _ := d["trustedWorkspaces"].([]any)
			if !slices.Contains(trusted, any(repo)) {
				d["trustedWorkspaces"] = append(trusted, repo)
			}
		}},
		{".gemini/antigravity-cli/cache/onboarding.json", func(d map[string]any) {
			d["consumerOnboardingComplete"] = true
			d["onboardingComplete"] = true
		}},
	}
	for _, edit := range edits {
		if err := updateJSON(filepath.Join(home, edit.path), edit.change); err != nil {
			return err
		}
	}
	fmt.Println("agents ready in " + repo)
	return nil
}

// updateJSON applies change to the object in path. A missing or broken
// file counts as an empty object. Numbers keep their digits: ~/.claude.json
// holds ids too large for a float64.
func updateJSON(path string, change func(map[string]any)) error {
	data := map[string]any{}
	if raw, err := os.ReadFile(path); err == nil {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if decoder.Decode(&data) != nil || data == nil {
			data = map[string]any{}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	change(data)
	out, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o644)
}

// object returns d[key] as an object, making it if it is missing or not one.
func object(d map[string]any, key string) map[string]any {
	if inner, ok := d[key].(map[string]any); ok {
		return inner
	}
	inner := map[string]any{}
	d[key] = inner
	return inner
}
