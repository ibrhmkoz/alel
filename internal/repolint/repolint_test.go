package repolint

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

func TestIsShellScript(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, firstLine string
		want            bool
	}{
		{"docs/corpus.sh", "", true},
		{"tool/setup.bash", "", true},
		{"rc.zsh", "", true},
		{"scripts/bench", "#!/bin/sh", true},
		{"scripts/devbox", "#!/usr/bin/env bash", true},
		{"run", "#!/bin/zsh -e", true},
		{"run", "#!/usr/bin/env dash", true},
		{"docs/the_metric.py", "#!/usr/bin/env python3", false},
		{"docs/report", "#!/usr/bin/env shellcheck", false},
		{"README.md", "# alel", false},
		{"tool/ci/main.go", "// Command ci runs the checks.", false},
		{"Makefile", ".PHONY: ci", false},
	}
	for _, tt := range tests {
		if got := isShellScript(tt.name, tt.firstLine); got != tt.want {
			t.Errorf("isShellScript(%q, %q) = %v, want %v", tt.name, tt.firstLine, got, tt.want)
		}
	}
}

func TestCheckMakefile(t *testing.T) {
	t.Parallel()
	tools := map[string]bool{"tool/ci": true, "tool/devbox": true}
	exists := func(path string) bool { return tools[path] }

	thin := `.PHONY: ci vm

# The checks, then mutate.
ci:
	go run ./tool/ci

vm:
	@go run ./tool/devbox new $(NAME)
`
	assert.EqualText(t, strings.Join(checkMakefile(thin, exists), "\n"), "")

	thick := `BASE ?= $(shell git merge-base HEAD origin/main)
ci: vet
	go vet ./...
	go run ./tool/ci && echo done
	go run ./tool/ci "$$TASK"
bench:
	scripts/bench
	go run ./tool/bench
	go run ./scripts/samecode
`
	assert.EqualText(t, strings.Join(checkMakefile(thick, exists), "\n"), `Makefile:1: only targets, comments and go run ./tool/NAME lines
Makefile:2: only targets, comments and go run ./tool/NAME lines
Makefile:3: a recipe line runs one tool: go run ./tool/NAME
Makefile:4: a recipe line runs one tool: go run ./tool/NAME
Makefile:5: a recipe line runs one tool: go run ./tool/NAME
Makefile:7: a recipe line runs one tool: go run ./tool/NAME
Makefile:8: no tool/bench
Makefile:9: a recipe line runs one tool: go run ./tool/NAME`)
}

func TestCheck(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"Makefile":         ".PHONY: ci\n\nci:\n\tgo run ./tool/ci\n\nbench:\n\tgo run ./tool/bench\n\tscripts/bench\n",
		"tool/ci/main.go":  "package main\n",
		"docs/corpus.sh":   "set -eu\n",
		"scripts/devbox":   "#!/usr/bin/env bash\nset -eu\n",
		"docs/notebook.py": "#!/usr/bin/env python3\n",
		"deleted":          "#!/bin/sh\n",
	}
	for name, text := range files {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	// A tracked file gone from the work tree is not checked.
	if err := os.Remove(filepath.Join(dir, "deleted")); err != nil {
		t.Fatal(err)
	}

	problems, err := Check(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, strings.Join(problems, "\n"), `docs/corpus.sh: a shell script; write it in Go under tool/
scripts/devbox: a shell script; write it in Go under tool/
Makefile:7: no tool/bench
Makefile:8: a recipe line runs one tool: go run ./tool/NAME`)

	// A file it cannot read is an error, not a pass.
	if err := os.Chmod(filepath.Join(dir, "docs/notebook.py"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(t.Context(), dir); err == nil {
		t.Error("check read past an unreadable file")
	}
	if err := os.Chmod(filepath.Join(dir, "docs/notebook.py"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(filepath.Join(dir, "Makefile")); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(t.Context(), dir); err == nil {
		t.Error("check passed a repository without a Makefile")
	}

	if _, err := Check(t.Context(), t.TempDir()); err == nil {
		t.Error("check passed a directory that is no git repository")
	}
}
