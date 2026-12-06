package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The judge is what scores a build: cmd/bench, the reference matrices, the
// labels, the corpus pins and the scripts that run them. The gate takes
// them from the base commit. A change to any of them cannot be judged by
// itself, so the gate fails and a human merges it.
func TestGuardFailsWhenTheJudgeChanges(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	for _, name := range []string{"cmd/alel/main.go", "docs/data/glob/mutants.ndjson", "README.md"} {
		writeFile(t, filepath.Join(repo, name), "x\n")
	}
	git("add", "-A")
	git("commit", "-q", "-m", "base")

	t.Chdir(repo)
	run := func(args ...string) (int, string) {
		var stdout, stderr strings.Builder
		code := cli(t.Context(), append([]string{"-guard", "main"}, args...), &stdout, &stderr)
		return code, stdout.String() + stderr.String()
	}

	// The branch changes a mutant path only: the judge is untouched.
	git("checkout", "-q", "-b", "change")
	writeFile(t, filepath.Join(repo, "cmd/alel/main.go"), "y\n")
	git("commit", "-q", "-am", "mutant change")
	if code, out := run(); code != 0 {
		t.Errorf("a mutant change: exit %d: %s", code, out)
	}

	for _, name := range []string{
		"cmd/bench/main.go",
		"docs/data/glob/mutants.ndjson",
		"docs/data-faults-heldout/x/rows.ndjson",
		"docs/data-rerun/glob/mutants.ndjson",
		"docs/labels/sample.ndjson",
		"docs/corpus.sh",
		"scripts/bench",
		".github/workflows/bench.yml",
		".github/workflows/ci.yml",
		".github/workflows/judge-guard.yml",
		".github/workflows/pass.yml",
		".github/workflows/release.yml",
		"mise.toml",
		"mise.lock",
		"Makefile",
		".golangci.yml",
		".github/actions/toolchain/action.yml",
		"pkg/adequacy/adequacy.go",
		"go.mod",
		"go.sum",
	} {
		git("checkout", "-q", "-B", "change", "main")
		writeFile(t, filepath.Join(repo, name), "z\n")
		git("add", "-A")
		git("commit", "-q", "-m", "judge change")
		code, out := run()
		if code != 4 || !strings.Contains(out, name) || !strings.Contains(out, "a human must merge") {
			t.Errorf("%s: exit %d, want 4 naming the file and a human: %s", name, code, out)
		}
	}

	// A change to docs/DATA.md, prose about the data, is not the data.
	git("checkout", "-q", "-B", "change", "main")
	writeFile(t, filepath.Join(repo, "docs/DATA.md"), "z\n")
	git("add", "-A")
	git("commit", "-q", "-m", "prose")
	if code, out := run(); code != 0 {
		t.Errorf("docs/DATA.md: exit %d: %s", code, out)
	}

	var stdout, stderr strings.Builder
	code := cli(t.Context(), []string{"-guard", "no-such-ref"}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "no-such-ref") {
		t.Errorf("an unknown base: exit %d: %s%s", code, stdout.String(), stderr.String())
	}
}

func TestJudgeChangesNamesTheFilesWhereverBenchRuns(t *testing.T) {
	repo := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}} {
		if args[0] == "add" {
			writeFile(t, filepath.Join(repo, "cmd/alel/main.go"), "x\n")
			writeFile(t, filepath.Join(repo, "cmd/bench/main.go"), "x\n")
		}
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	commit := exec.CommandContext(t.Context(), "git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "one")
	commit.Dir = repo
	if out, err := commit.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	writeFile(t, filepath.Join(repo, "cmd/bench/main.go"), "y\n")
	writeFile(t, filepath.Join(repo, "cmd/alel/main.go"), "y\n")
	commit = exec.CommandContext(t.Context(), "git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-am", "two")
	commit.Dir = repo
	if out, err := commit.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	changed, err := judgeChanges(t.Context(), repo, "HEAD~1", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(changed, "|"); got != "cmd/bench/main.go" {
		t.Errorf("changed = %q, want only cmd/bench/main.go", got)
	}
	_, err = judgeChanges(t.Context(), repo, "no-such-ref", "")
	if err == nil || !strings.Contains(err.Error(), "bad revision") {
		t.Errorf("an unknown base: %v, want git's own words", err)
	}
}

// git quotes a non-ASCII path ("cmd/bench/\303\251.go", quotes included) in
// its default output, which would slip past a prefix match.
func TestJudgeChangesSeesNonASCIIPaths(t *testing.T) {
	repo := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "base"},
	} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	writeFile(t, filepath.Join(repo, "cmd/bench/é.go"), "package main\n")
	for _, args := range [][]string{
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "init func"},
	} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}

	changed, err := judgeChanges(t.Context(), repo, "HEAD~1", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(changed, "|"); got != "cmd/bench/é.go" {
		t.Errorf("changed = %q, want cmd/bench/é.go", got)
	}
}

// -guard-head names the commit to diff, so the checkout can stay at base.
func TestGuardHeadDiffsThatCommit(t *testing.T) {
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		cmd.Dir = repo
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	writeFile(t, filepath.Join(repo, "README.md"), "x\n")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	git("checkout", "-q", "-b", "change")
	writeFile(t, filepath.Join(repo, "Makefile"), "ci:\n")
	git("add", "-A")
	git("commit", "-q", "-m", "judge change")
	head := git("rev-parse", "HEAD")
	git("checkout", "-q", "main")

	t.Chdir(repo)
	var stdout, stderr strings.Builder
	code := cli(t.Context(), []string{"-guard", "main", "-guard-head", head}, &stdout, &stderr)
	if code != 4 || !strings.Contains(stdout.String(), "Makefile") {
		t.Errorf("exit %d, want 4 naming Makefile: %s%s", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = cli(t.Context(), []string{"-guard", "main", "-guard-head", strings.Repeat("0", 40)}, &stdout, &stderr)
	if code != 1 {
		t.Errorf("an unknown head: exit %d, want 1 (fail closed): %s%s", code, stdout.String(), stderr.String())
	}
}
