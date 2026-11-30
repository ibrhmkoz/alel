package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/pkg/assert"
)

const applySrc = `package p

func Max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
`

func applyRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	writeFile(t, filepath.Join(repo, "go.mod"), "module p\n\ngo 1.21\n")
	writeFile(t, filepath.Join(repo, "p.go"), applySrc)
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "init")
	return repo
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestApplyWritesTheMutantAndPrintsUndo(t *testing.T) {
	repo := applyRepo(t)

	msg, err := apply(t.Context(), repo, "p.go:4", false)
	if err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, msg, `
		applied p.go:4:5 COR a > b → true (1 of 7 on the line)
		undo: git -C `+repo+` checkout -- p.go
	`)
	assert.EqualText(t, readFile(t, filepath.Join(repo, "p.go")), strings.Replace(applySrc, "a > b", "true", 1))
}

func TestApplyPicksTheNthMutantOnTheLine(t *testing.T) {
	repo := applyRepo(t)

	msg, err := apply(t.Context(), repo, "p.go:4:3", false)
	if err != nil {
		t.Fatal(err)
	}

	first, _, _ := strings.Cut(msg, "\n")
	assert.EqualText(t, first, "applied p.go:4:7 ROR a > b → a < b (3 of 7 on the line)")
}

func TestApplyRefusesAFileWithUncommittedChanges(t *testing.T) {
	repo := applyRepo(t)
	dirty := applySrc + "\n// wip\n"
	writeFile(t, filepath.Join(repo, "p.go"), dirty)

	_, err := apply(t.Context(), repo, "p.go:4", false)
	if err == nil {
		t.Fatal("want an error for a dirty file")
	}
	assert.EqualText(t, err.Error(), "p.go has uncommitted changes; commit or stash them, or add -force")
	assert.EqualText(t, readFile(t, filepath.Join(repo, "p.go")), dirty)

	if _, err := apply(t.Context(), repo, "p.go:4", true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, filepath.Join(repo, "p.go")), "true") {
		t.Error("-force did not apply the mutant")
	}
}

func TestApplyRejectsBadTargets(t *testing.T) {
	repo := applyRepo(t)
	for _, tc := range []struct{ target, want string }{
		{"p.go", `want file:line[:n], got "p.go"`},
		{"p.go:x", `want file:line[:n], got "p.go:x"`},
		{"p.go:4:0", `want file:line[:n], got "p.go:4:0"`},
		{"p.go:1", "no mutant on p.go:1"},
		{"p.go:4:8", "p.go:4 has 7 mutants, not 8"},
		{"missing.go:4", "missing.go is not in a package of this module"},
	} {
		_, err := apply(t.Context(), repo, tc.target, false)
		if err == nil {
			t.Errorf("apply(%q): want error %q", tc.target, tc.want)
			continue
		}
		assert.EqualText(t, err.Error(), tc.want)
	}
	assert.EqualText(t, readFile(t, filepath.Join(repo, "p.go")), applySrc)
}

func TestApplyForcedOnADirtyFileUndoesFromABackup(t *testing.T) {
	repo := applyRepo(t)
	dirty := applySrc + "\n// wip\n"
	writeFile(t, filepath.Join(repo, "p.go"), dirty)

	msg, err := apply(t.Context(), repo, "p.go:4", true)
	if err != nil {
		t.Fatal(err)
	}

	_, undo, _ := strings.Cut(strings.TrimSpace(msg), "undo: ")
	if !strings.HasPrefix(undo, "cp ") {
		t.Fatalf("want a cp undo, as git would lose the changes, got %q", undo)
	}
	args := strings.Fields(undo)
	assert.EqualText(t, readFile(t, args[1]), dirty)
}

func TestApplyLeavesTheTreeAloneWhenTheMutantDoesNotCompile(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	writeFile(t, filepath.Join(repo, "go.mod"), "module p\n\ngo 1.21\n")
	src := "package p\n\nfunc F(n int) int {\n\treturn n - 0\n}\n"
	writeFile(t, filepath.Join(repo, "p.go"), src)
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "init")

	_, err := apply(t.Context(), repo, "p.go:4:3", false)
	if err == nil || !strings.Contains(err.Error(), "does not compile") {
		t.Fatalf("want a compile error, got %v", err)
	}
	assert.EqualText(t, readFile(t, filepath.Join(repo, "p.go")), src)
}

func TestApplyFindsTheFileAmongSeveralInASubdirectory(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	writeFile(t, filepath.Join(repo, "go.mod"), "module p\n\ngo 1.21\n")
	writeFile(t, filepath.Join(repo, "main.go"), "package main\n\nfunc main() {}\n")
	writeFile(t, filepath.Join(repo, "sub", "a.go"), "package sub\n\nfunc A() int { return 1 }\n")
	src := "package sub\n\nfunc B(n int) int {\n\treturn n - 0\n}\n"
	writeFile(t, filepath.Join(repo, "sub", "b.go"), src)
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "init")

	_, err := apply(t.Context(), repo, "sub/b.go:4:3", false)
	if err == nil || !strings.Contains(err.Error(), "does not compile") {
		t.Fatalf("want the sub package's compile error, got %v", err)
	}
	assert.EqualText(t, readFile(t, filepath.Join(repo, "sub", "b.go")), src)

	msg, err := apply(t.Context(), repo, "sub/b.go:4:1", false)
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(msg, "\n")
	assert.EqualText(t, first, "applied b.go:4:11 AOR n - 0 → n + 0 (1 of 4 on the line)")
}

func TestApplyOutsideAGitRepositoryFails(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module p\n\ngo 1.21\n")
	writeFile(t, filepath.Join(dir, "p.go"), applySrc)

	_, err := apply(t.Context(), dir, "p.go:4", false)
	if err == nil || !strings.Contains(err.Error(), "git status") {
		t.Fatalf("want a git error, got %v", err)
	}
	assert.EqualText(t, readFile(t, filepath.Join(dir, "p.go")), applySrc)
}

func TestApplyCommandReportsOnTheRightStream(t *testing.T) {
	repo := applyRepo(t)
	var out, errs strings.Builder

	code := applyCommand(t.Context(), repo, "p.go:1", false, &out, &errs)
	assert.EqualText(t, fmt.Sprintf("exit %d\nstdout: %q\nstderr: %q", code, out.String(), errs.String()),
		"exit 2\nstdout: \"\"\nstderr: \"allele: no mutant on p.go:1\\n\"")

	out.Reset()
	errs.Reset()
	code = applyCommand(t.Context(), repo, "p.go:4", false, &out, &errs)
	first, _, _ := strings.Cut(out.String(), "\n")
	assert.EqualText(t, fmt.Sprintf("exit %d\nstdout: %s\nstderr: %q", code, first, errs.String()),
		"exit 0\nstdout: applied p.go:4:5 COR a > b → true (1 of 7 on the line)\nstderr: \"\"")
}
