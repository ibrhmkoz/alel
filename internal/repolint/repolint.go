// Package repolint checks four rules of the repository layout.
//
// No shell scripts: a tracked file may not end in .sh, .bash or .zsh, or
// start with a shell #! line. Code that runs things is Go, under tool/.
//
// A thin Makefile: each recipe line runs one tool, as go run ./tool/NAME,
// and tool/NAME exists. Besides recipes it holds only comments, .PHONY
// and target lines without prerequisites. Knobs such as BASE reach the
// tools through the environment: make exports command-line variables.
//
// Canonical backlog: items live under docs/backlog/, never root backlog/ or
// done/. Active items use a boxd-valid slug and omit transient status.
// Dropped ideas live only in docs/dropped.md.
package repolint

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/command"
)

// Check returns the problems of the git repository at dir.
func Check(ctx context.Context, dir string) ([]string, error) {
	out, err := command.Exec(ctx, nil, "git", "-C", dir, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	var problems []string
	for name := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		filePath := filepath.Join(dir, filepath.FromSlash(name))
		// A tracked file deleted in the work tree has nothing to check.
		if isActiveBacklogItem(name) || name == "docs/dropped.md" || name == "ROADMAP.md" {
			data, err := os.ReadFile(filePath)
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return nil, err
			}
			switch name {
			case "docs/dropped.md":
				problems = append(problems, checkDropped(string(data))...)
			case "ROADMAP.md":
				problems = append(problems, checkRoadmap(string(data))...)
			default:
				problems = append(problems, checkBacklogItem(name, string(data))...)
			}
			continue
		}
		head, err := firstLine(filePath)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		if strings.HasPrefix(name, "backlog/") {
			problems = append(problems, name+": move to docs/backlog/ (or docs/backlog/inbox/ for raw notes)")
		}
		if isUnexpectedBacklogPath(name) {
			problems = append(problems, name+": unexpected path under docs/backlog/")
		}
		if isShellScript(name, head) {
			problems = append(problems, name+": a shell script; write it in Go under tool/")
		}
	}
	makefile, err := os.ReadFile(filepath.Join(dir, "Makefile"))
	if err != nil {
		return nil, err
	}
	isDir := func(p string) bool {
		info, err := os.Stat(filepath.Join(dir, p))
		return err == nil && info.IsDir()
	}
	return append(problems, checkMakefile(string(makefile), isDir)...), nil
}

func firstLine(name string) (string, error) {
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }() //alel:ignore a leaked descriptor changes no result
	line, _ := bufio.NewReader(f).ReadSlice('\n')
	return string(bytes.TrimSpace(line)), nil
}

var shebang = regexp.MustCompile(`^#!\S*/(env\s+)?(ba|z|k|da|fi)?sh(\s|$)`)

func isShellScript(name, firstLine string) bool {
	switch path.Ext(name) {
	case ".sh", ".bash", ".zsh":
		return true
	}
	return shebang.MatchString(firstLine)
}

var (
	recipe         = regexp.MustCompile(`^\t@?go run \./tool/([a-z][a-z0-9-]*)(\s.*)?$`)
	target         = regexp.MustCompile(`^[a-z][a-z0-9-]*:$`)
	backlogSlug    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,61}[a-z0-9]\.md$`)
	transientField = regexp.MustCompile(`^(?:status\s*:\s*(?:in-progress|done|closed)|assignee\s*:|claimed_at\s*:)`)
	legacyBacklog  = map[string]bool{
		"04-enum-ordering-ror.md":        true,
		"08-confirm-flag.md":             true,
		"09-arid-blank-line-calls.md":    true,
		"10-regex-literal-blind-spot.md": true,
		"12-adjudicated-label-pool.md":   true,
	}
)

func isActiveBacklogItem(name string) bool {
	return path.Dir(name) == "docs/backlog" &&
		path.Ext(name) == ".md" &&
		path.Base(name) != "README.md"
}

func isUnexpectedBacklogPath(name string) bool {
	if !strings.HasPrefix(name, "docs/backlog/") {
		return false
	}
	if name == "docs/backlog/README.md" {
		return false
	}
	if path.Dir(name) == "docs/backlog/inbox" && path.Ext(name) == ".md" {
		return false
	}
	return true
}

func checkBacklogItem(name, text string) []string {
	var problems []string
	base := path.Base(name)
	if !legacyBacklog[base] && !backlogSlug.MatchString(base) {
		problems = append(problems, name+": filename must be a lowercase boxd-valid slug")
	}
	for _, field := range []string{"**Files:**", "**Problem:**", "**Goal:**", "**Done when:**"} {
		if !strings.Contains(text, field) {
			problems = append(problems, fmt.Sprintf("%s: missing %s", name, field))
		}
	}
	for line := range strings.SplitSeq(text, "\n") {
		if transientField.MatchString(line) {
			problems = append(problems, name+": do not store transient status or assignee in item files")
			break
		}
	}
	return problems
}

func checkRoadmap(text string) []string {
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) == "## Measured and dropped" {
			return []string{"ROADMAP.md: move Measured and dropped entries to docs/dropped.md"}
		}
	}
	return nil
}

func checkDropped(text string) []string {
	var problems []string
	sections := strings.Split(text, "\n### ")
	for _, sec := range sections[1:] {
		title, _, _ := strings.Cut(sec, "\n")
		for _, field := range []string{"**Trap / Idea:**", "**Evidence:**", "**Revisit only if:**"} {
			if !strings.Contains(sec, field) {
				problems = append(problems, fmt.Sprintf("docs/dropped.md: %s: missing %s", strings.TrimSpace(title), field))
			}
		}
	}
	return problems
}

// checkMakefile returns one problem per line that breaks the thin-Makefile
// rule. toolExists reports whether a path such as tool/ci is a directory.
// A recipe may pass make variables as arguments, never shell syntax: no
// operators, quotes or $$ that would hide a second command.
func checkMakefile(text string, toolExists func(string) bool) []string {
	var problems []string
	for i, line := range strings.Split(text, "\n") {
		at := fmt.Sprintf("Makefile:%d: ", i+1)
		switch {
		case strings.TrimSpace(line) == "", strings.HasPrefix(line, "#"), strings.HasPrefix(line, ".PHONY:"):
		case strings.HasPrefix(line, "\t"):
			m := recipe.FindStringSubmatch(line)
			switch {
			case m == nil, strings.ContainsAny(m[2], ";&|<>`'\"\\"), strings.Contains(m[2], "$$"):
				problems = append(problems, at+"a recipe line runs one tool: go run ./tool/NAME")
			case !toolExists("tool/" + m[1]):
				problems = append(problems, at+"no tool/"+m[1])
			}
		case target.MatchString(line):
		default:
			problems = append(problems, at+"only targets, comments and go run ./tool/NAME lines")
		}
	}
	return problems
}
