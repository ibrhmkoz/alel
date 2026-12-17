package repolint_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/internal/repolint"
	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/command"
)

func TestCheck(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	validItem := "---\ntitle: Good\nstatus: open\n---\n- **Files:** a\n- **Problem:** p\n- **Goal:** g\n- **Done when:** d\n"
	files := map[string]string{
		"Makefile": strings.Join([]string{
			"BASE ?= $(shell git merge-base HEAD origin/main)",
			".PHONY: ci",
			"# comment",
			"ci: vet",
			"\tgo vet ./...",
			"\tgo run ./tool/ci && echo done",
			"\tgo run ./tool/ci \"$$TASK\"",
			"\t@go run ./tool/ci",
			"bench:",
			"\tscripts/bench",
			"\tgo run ./tool/bench",
			"\tgo run ./scripts/samecode",
		}, "\n") + "\n",
		"ROADMAP.md":                           "# Roadmap\n\n## Measured and dropped\n",
		"docs/dropped.md":                      "# Dropped\n\n### good-entry\n- **Trap / Idea:** t\n- **Evidence:** e\n- **Revisit only if:** r\n\n### bad-entry\n- **Trap / Idea:** t\n",
		"tool/ci/main.go":                      "package main\n",
		"docs/corpus.sh":                       "set -eu\n",
		"tool/setup.bash":                      "set -eu\n",
		"rc.zsh":                               "set -eu\n",
		"scripts/devbox":                       "#!/usr/bin/env bash\nset -eu\n",
		"scripts/shrun":                        "#!/bin/sh\n",
		"docs/notebook.py":                     "#!/usr/bin/env python3\n",
		"deleted":                              "#!/bin/sh\n",
		"backlog/001-stray.md":                 "# stray\n",
		"docs/backlog/README.md":               "# Backlog\n",
		"docs/backlog/inbox/raw.md":            "# raw note without fields\n",
		"docs/backlog/inbox/notes.txt":         "bad\n",
		"docs/backlog/inbox/done/old.md":       "bad\n",
		"docs/backlog/.gitkeep":                "\n",
		"docs/backlog/Archive/old.md":          "bad\n",
		"docs/backlog/done/closed.md":          "# banned done dir\n",
		"docs/backlog/notes.txt":               "not markdown\n",
		"docs/backlog/wip/nested.md":           validItem,
		"docs/backlog/ui.md":                   validItem,
		"docs/backlog/04-enum-ordering-ror.md": validItem,
		"docs/backlog/deleted-item.md":         validItem,
		"docs/backlog/01-new-number.md":        "---\nstatus:  in-progress\n---\n",
		"docs/backlog/bad-.md":                 "---\nclaimed_at: 2026-01-01\n---\n- **Files:** a\n- **Problem:** p\n- **Goal:** g\n- **Done when:** d\n",
		"docs/backlog/has-assignee.md":         "---\nassignee: vm1\n---\n- **Files:** a\n- **Problem:** p\n- **Goal:** g\n- **Done when:** d\n",
		"docs/backlog/has-done.md":             "---\nstatus: done\n---\n- **Files:** a\n- **Problem:** p\n- **Goal:** g\n- **Done when:** d\n",
	}
	for name, text := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		if err := command.Run(t.Context(), append([]string{"git", "-C", dir}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	// A tracked file gone from the work tree is not checked.
	if err := os.Remove(filepath.Join(dir, "deleted")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "docs/backlog/deleted-item.md")); err != nil {
		t.Fatal(err)
	}

	problems, err := repolint.Check(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, strings.Join(problems, "\n"), `ROADMAP.md: move Measured and dropped entries to docs/dropped.md
backlog/001-stray.md: move to docs/backlog/ (or docs/backlog/inbox/ for raw notes)
docs/backlog/.gitkeep: unexpected path under docs/backlog/
docs/backlog/01-new-number.md: filename must be a lowercase boxd-valid slug
docs/backlog/01-new-number.md: missing **Files:**
docs/backlog/01-new-number.md: missing **Problem:**
docs/backlog/01-new-number.md: missing **Goal:**
docs/backlog/01-new-number.md: missing **Done when:**
docs/backlog/01-new-number.md: do not store transient status or assignee in item files
docs/backlog/Archive/old.md: unexpected path under docs/backlog/
docs/backlog/bad-.md: filename must be a lowercase boxd-valid slug
docs/backlog/bad-.md: do not store transient status or assignee in item files
docs/backlog/done/closed.md: unexpected path under docs/backlog/
docs/backlog/has-assignee.md: do not store transient status or assignee in item files
docs/backlog/has-done.md: do not store transient status or assignee in item files
docs/backlog/inbox/done/old.md: unexpected path under docs/backlog/
docs/backlog/inbox/notes.txt: unexpected path under docs/backlog/
docs/backlog/notes.txt: unexpected path under docs/backlog/
docs/backlog/wip/nested.md: unexpected path under docs/backlog/
docs/corpus.sh: a shell script; write it in Go under tool/
docs/dropped.md: bad-entry: missing **Evidence:**
docs/dropped.md: bad-entry: missing **Revisit only if:**
rc.zsh: a shell script; write it in Go under tool/
scripts/devbox: a shell script; write it in Go under tool/
scripts/shrun: a shell script; write it in Go under tool/
tool/setup.bash: a shell script; write it in Go under tool/
Makefile:1: only targets, comments and go run ./tool/NAME lines
Makefile:4: only targets, comments and go run ./tool/NAME lines
Makefile:5: a recipe line runs one tool: go run ./tool/NAME
Makefile:6: a recipe line runs one tool: go run ./tool/NAME
Makefile:7: a recipe line runs one tool: go run ./tool/NAME
Makefile:10: a recipe line runs one tool: go run ./tool/NAME
Makefile:11: no tool/bench
Makefile:12: a recipe line runs one tool: go run ./tool/NAME`)

	// Unreadable files return an error instead of passing.
	for _, unreadable := range []string{"docs/notebook.py", "docs/backlog/ui.md"} {
		full := filepath.Join(dir, unreadable)
		if err := os.Chmod(full, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := repolint.Check(t.Context(), dir); err == nil {
			t.Errorf("check read past unreadable file %s", unreadable)
		}
		if err := os.Chmod(full, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.Remove(filepath.Join(dir, "Makefile")); err != nil {
		t.Fatal(err)
	}
	if _, err := repolint.Check(t.Context(), dir); err == nil {
		t.Error("check passed a repository without a Makefile")
	}

	// A clean ROADMAP.md without Measured and dropped reports no ROADMAP problem.
	if err := os.WriteFile(filepath.Join(dir, "ROADMAP.md"), []byte("# Roadmap\n\n## Open\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Makefile"), []byte(".PHONY: ci\n\nci:\n\tgo run ./tool/ci\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cleanProblems, err := repolint.Check(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(cleanProblems, "\n"), "ROADMAP.md") {
		t.Errorf("clean ROADMAP.md flagged: %v", cleanProblems)
	}

	if _, err := repolint.Check(t.Context(), t.TempDir()); err == nil {
		t.Error("check passed a directory that is no git repository")
	}
}
