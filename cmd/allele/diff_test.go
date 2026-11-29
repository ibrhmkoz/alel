package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/pkg/assert"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestChangedSeesUntrackedFiles(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	writeFile(t, filepath.Join(repo, ".gitignore"), "ignored.go\n")
	writeFile(t, filepath.Join(repo, "p", "old.go"), "package p\n\nfunc A() int { return 1 }\n")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "init")

	writeFile(t, filepath.Join(repo, "p", "old.go"), "package p\n\nfunc A() int { return 2 }\n")
	writeFile(t, filepath.Join(repo, "p", "new.go"), "package p\n\nfunc B() int {\n\treturn 3\n}\n")
	writeFile(t, filepath.Join(repo, "p", "nonl.go"), "package p\n\nvar C = 4")
	writeFile(t, filepath.Join(repo, "p", "empty.go"), "")
	writeFile(t, filepath.Join(repo, "p", "notes.txt"), "not Go\n")
	writeFile(t, filepath.Join(repo, "ignored.go"), "package p\n")

	// Run from a subdirectory: paths stay relative to the repository root.
	d, root, err := changed(t.Context(), filepath.Join(repo, "p"), "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, d, `
		p/new.go: 1, 2, 3, 4, 5
		p/nonl.go: 1, 2, 3
		p/old.go: 3
	`)
	want, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := filepath.EvalSymlinks(root); err != nil || got != want {
		t.Errorf("root = %s (%v), want %s", root, err, want)
	}
}

func TestChangedAfterAddingIntentToAddCountsFileOnce(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	writeFile(t, filepath.Join(repo, "a.go"), "package p\n")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "init")

	writeFile(t, filepath.Join(repo, "b.go"), "package p\n\nvar B = 1\n")
	gitIn(t, repo, "add", "-N", "b.go")

	d, _, err := changed(t.Context(), repo, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, d, `
		b.go: 1, 2, 3
	`)
}

func TestChangedFailsOutsideARepository(t *testing.T) {
	_, _, err := changed(t.Context(), t.TempDir(), "HEAD")
	if err == nil || !strings.Contains(err.Error(), "git rev-parse") {
		t.Fatalf("got %v, want the git rev-parse error", err)
	}
}

func TestChangedFailsOnAnUnknownRevision(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q")
	_, _, err := changed(t.Context(), repo, "no-such-revision")
	if err == nil || !strings.Contains(err.Error(), "git diff") {
		t.Fatalf("got %v, want the git diff error", err)
	}
}

func TestAddedHunk(t *testing.T) {
	assert.EqualText(t, string(addedHunk("p/a.go", []byte("x\ny\n"))), "+++ b/p/a.go\n@@ -0,0 +1,2 @@\n")
	assert.EqualText(t, string(addedHunk("a.go", []byte("x\ny"))), "+++ b/a.go\n@@ -0,0 +1,2 @@\n")
	assert.EqualText(t, string(addedHunk("a.go", []byte("x\t"))), "+++ b/a.go\n@@ -0,0 +1,1 @@\n")
	assert.EqualText(t, string(addedHunk("a.go", nil)), "")
}
