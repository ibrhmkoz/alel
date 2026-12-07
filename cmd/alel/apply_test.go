package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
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

func TestApplyNamesTheIgnoreDirectiveOfALine(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	writeFile(t, filepath.Join(repo, "go.mod"), "module p\n\ngo 1.21\n")
	writeFile(t, filepath.Join(repo, "p.go"), strings.Replace(applySrc, "if a > b {", "if a > b { //alel:ignore", 1))
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "init")

	msg, err := apply(t.Context(), repo, "p.go:4", false)
	if err != nil {
		t.Fatal(err)
	}

	first, _, _ := strings.Cut(msg, "\n")
	assert.EqualText(t, first, "applied p.go:4:5 COR a > b → true [arid: alel:ignore] (1 of 7 on the line)")
}

func TestApplyPicksTheNthMutantOnTheLine(t *testing.T) {
	repo := applyRepo(t)

	msg, err := apply(t.Context(), repo, "p.go:4:3", false)
	if err != nil {
		t.Fatal(err)
	}

	first, _, _ := strings.Cut(msg, "\n")
	assert.EqualText(t, first, "applied p.go:4:7 ROR a > b → a < b (3 of 7 on the line)")
	assert.EqualText(t, readFile(t, filepath.Join(repo, "p.go")), strings.Replace(applySrc, "a > b", "a < b", 1))
}

func TestApplyRefusesAFileWithUncommittedChanges(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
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
	assert.EqualText(t, readFile(t, filepath.Join(repo, "p.go")), strings.Replace(dirty, "a > b", "true", 1))
}

func TestApplyRejectsBadTargets(t *testing.T) {
	repo := applyRepo(t)
	for _, tc := range []struct{ target, want string }{
		{"p.go", `want file:line[:n], got "p.go"`},
		{"p.go:x", `want file:line[:n], got "p.go:x"`},
		{":4", `want file:line[:n], got ":4"`},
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
	t.Setenv("TMPDIR", t.TempDir())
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
	runUndo(t, undo)
	assert.EqualText(t, readFile(t, filepath.Join(repo, "p.go")), dirty)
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

func TestApplyFailsWhenGitStatusFails(t *testing.T) {
	repo := applyRepo(t)
	// GIT_DIR makes git fail wherever the repository sits: a temp dir inside
	// another repository (TMPDIR under a checkout) is not "outside a repo".
	t.Setenv("GIT_DIR", filepath.Join(t.TempDir(), "no-such-git-dir"))

	_, err := apply(t.Context(), repo, "p.go:4", false)
	if err == nil || !strings.Contains(err.Error(), "git status") {
		t.Fatalf("want a git error, got %v", err)
	}
	assert.EqualText(t, readFile(t, filepath.Join(repo, "p.go")), applySrc)
}

func TestApplyRejectsABadTargetBeforeLookingAtAnyFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-dir")

	_, err := apply(t.Context(), missing, "p.go", false)

	if err == nil {
		t.Fatal("want an error")
	}
	assert.EqualText(t, err.Error(), `want file:line[:n], got "p.go"`)
}

func TestApplyCommandReportsOnTheRightStream(t *testing.T) {
	repo := applyRepo(t)
	var out, errs strings.Builder

	code := applyCommand(t.Context(), repo, "p.go:1", false, &out, &errs)
	assert.EqualText(t, fmt.Sprintf("exit %d\nstdout: %q\nstderr: %q", code, out.String(), errs.String()),
		"exit 2\nstdout: \"\"\nstderr: \"alel: no mutant on p.go:1\\n\"")

	out.Reset()
	errs.Reset()
	code = applyCommand(t.Context(), repo, "p.go:4", false, &out, &errs)
	first, _, _ := strings.Cut(out.String(), "\n")
	assert.EqualText(t, fmt.Sprintf("exit %d\nstdout: %s\nstderr: %q", code, first, errs.String()),
		"exit 0\nstdout: applied p.go:4:5 COR a > b → true (1 of 7 on the line)\nstderr: \"\"")
}

func runUndo(t *testing.T, undo string) {
	t.Helper()
	if out, err := exec.Command("sh", "-c", undo).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", undo, err, out)
	}
}

func undoOf(msg string) string {
	_, undo, _ := strings.Cut(strings.TrimSpace(msg), "undo: ")
	return undo
}

func TestApplyUndoWorksInADirectoryWithSpaces(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	repo := filepath.Join(t.TempDir(), "my repo")
	writeFile(t, filepath.Join(repo, "go.mod"), "module p\n\ngo 1.21\n")
	writeFile(t, filepath.Join(repo, "p.go"), applySrc)
	gitIn(t, repo, "init", "-q")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "init")

	msg, err := apply(t.Context(), repo, "p.go:4", false)
	if err != nil {
		t.Fatal(err)
	}
	runUndo(t, undoOf(msg))
	assert.EqualText(t, readFile(t, filepath.Join(repo, "p.go")), applySrc)

	dirty := applySrc + "\n// wip\n"
	writeFile(t, filepath.Join(repo, "p.go"), dirty)
	msg, err = apply(t.Context(), repo, "p.go:4", true)
	if err != nil {
		t.Fatal(err)
	}
	runUndo(t, undoOf(msg))
	assert.EqualText(t, readFile(t, filepath.Join(repo, "p.go")), dirty)
}

func TestApplyForcedTwiceKeepsTheOriginalBackup(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	repo := applyRepo(t)
	dirty := applySrc + "\n// wip\n"
	writeFile(t, filepath.Join(repo, "p.go"), dirty)

	first, err := apply(t.Context(), repo, "p.go:4:1", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := apply(t.Context(), repo, "p.go:4:2", true); err != nil {
		t.Fatal(err)
	}

	runUndo(t, undoOf(first))
	assert.EqualText(t, readFile(t, filepath.Join(repo, "p.go")), dirty)
}

func TestApplyLeavesNoBackupWhenTheMutantDoesNotCompile(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	writeFile(t, filepath.Join(repo, "go.mod"), "module p\n\ngo 1.21\n")
	writeFile(t, filepath.Join(repo, "p.go"), "package p\n\nfunc F(n int) int {\n\treturn n - 0\n}\n")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "init")
	dirty := "package p\n\nfunc F(n int) int {\n\treturn n - 0 // wip\n}\n"
	writeFile(t, filepath.Join(repo, "p.go"), dirty)

	if _, err := apply(t.Context(), repo, "p.go:4:3", true); err == nil {
		t.Fatal("want a compile error")
	}

	left, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, fmt.Sprint(len(left)), "0")
	assert.EqualText(t, readFile(t, filepath.Join(repo, "p.go")), dirty)
}

func TestApplyAcceptsAnAbsolutePath(t *testing.T) {
	repo := applyRepo(t)

	msg, err := apply(t.Context(), repo, filepath.Join(repo, "p.go")+":4", false)
	if err != nil {
		t.Fatal(err)
	}

	first, _, _ := strings.Cut(msg, "\n")
	assert.EqualText(t, first, "applied p.go:4:5 COR a > b → true (1 of 7 on the line)")
}

func TestApplyTreatsAnIgnoredFileAsHavingChangesGitWouldNotRestore(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	repo := applyRepo(t)
	writeFile(t, filepath.Join(repo, ".gitignore"), "ign.go\n")
	writeFile(t, filepath.Join(repo, "ign.go"), strings.Replace(applySrc, "Max", "Min", 1))
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "ignore")

	_, err := apply(t.Context(), repo, "ign.go:4", false)
	if err == nil {
		t.Fatal("want a refusal: git cannot restore an ignored file")
	}
	assert.EqualText(t, err.Error(), "ign.go has uncommitted changes; commit or stash them, or add -force")
}

func TestApplyNamesTheBrokenFileNotTheMutant(t *testing.T) {
	for name, sibling := range map[string]string{
		"empty":      "",
		"no package": "func x(",
		"type error": "package p\n\nvar X int = \"s\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			repo := applyRepo(t)
			writeFile(t, filepath.Join(repo, "z.go"), sibling)

			_, err := apply(t.Context(), repo, "p.go:4", false)
			if err == nil || strings.Contains(err.Error(), "does not compile") || !strings.Contains(err.Error(), "z.go") {
				t.Fatalf("want an error naming z.go, not the mutant, got %v", err)
			}
			assert.EqualText(t, readFile(t, filepath.Join(repo, "p.go")), applySrc)
		})
	}
}
