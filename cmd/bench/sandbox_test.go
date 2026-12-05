package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Every run of the build under test, the untimed one too, gets its own
// HOME, XDG_CACHE_HOME, TMPDIR and GOCACHE. A build that keeps verdicts
// on disk cannot carry them from rep 0 into the timed reps, and one
// that leaves files in the Go cache cannot make the next run faster.
func TestEachRunGetsFreshDirectories(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	writeFile(t, filepath.Join(corpus, "m", "m.go"), "package m\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	realHome := t.TempDir()
	t.Setenv("HOME", realHome)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(realHome, ".cache"))

	bins := t.TempDir()
	log := filepath.Join(bins, "env.log")
	script := `#!/bin/sh
echo "$HOME|$XDG_CACHE_HOME|$TMPDIR|$GOCACHE" >> ` + log + `
echo "gocache: $(ls "$GOCACHE" | tr '\n' ' ')" >> ` + log + `
touch "$HOME/verdicts" "$XDG_CACHE_HOME/verdicts" "$TMPDIR/verdicts" "$GOCACHE/leak"
echo '{"file":"p.go","line":1,"verdict":"killed"}'
`
	if err := os.WriteFile(filepath.Join(bins, "fake"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	code := cli(t.Context(), []string{"-corpus", corpus, "-ref", ref, "-rerun", rerun, "-repos", "m", "-reps", "2", "-j", "1", "-seeds", "1", filepath.Join(bins, "fake")}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d: %s%s", code, stdout.String(), stderr.String())
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 6 {
		t.Fatalf("want 3 runs of 2 lines (one untimed, two timed), got:\n%s", data)
	}
	homes := map[string]bool{}
	for i := 0; i < len(lines); i += 2 {
		dirs := strings.Split(lines[i], "|")
		if len(dirs) != 4 {
			t.Fatalf("env line %q", lines[i])
		}
		for _, d := range dirs {
			if d == "" || strings.HasPrefix(d, realHome) {
				t.Errorf("run %d uses %q, a directory of the invoking user or none", i/2, d)
			}
			if _, err := os.Stat(d); err == nil {
				t.Errorf("run %d: %q still exists after the run", i/2, d)
			}
		}
		if homes[dirs[0]] {
			t.Errorf("run %d shares HOME %q with an earlier run", i/2, dirs[0])
		}
		homes[dirs[0]] = true
		if strings.Contains(lines[i+1], "leak") {
			t.Errorf("run %d sees a file an earlier run left in GOCACHE: %s", i/2, lines[i+1])
		}
		if !strings.Contains(lines[i+1], "README") {
			t.Errorf("run %d: GOCACHE is not a warm copy: %s", i/2, lines[i+1])
		}
	}
}

// The Go cache is warmed by building the corpus where it is, not wherever
// bench runs. A toolexec wrapper logs which packages the warm-up compiles.
func TestWarmUpBuildsEachRepository(t *testing.T) {
	corpus := t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	writeFile(t, filepath.Join(corpus, "m", "m.go"), "package m\n")
	log := filepath.Join(t.TempDir(), "compiled.log")
	wrapper := filepath.Join(t.TempDir(), "wrap")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\necho \"$*\" >> "+log+"\nexec \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOFLAGS", "-toolexec="+wrapper)
	_, done, err := findToolchain(t.Context(), corpus, []string{"m"})
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "-p example.com/m ") {
		t.Errorf("the warm-up did not compile the repository:\n%s", data)
	}
}

func TestRunsPassTheRestOfTheEnvironmentOn(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BENCH_PROBE", "kept")
	bins := t.TempDir()
	log := filepath.Join(bins, "probe.log")
	script := "#!/bin/sh\necho \"$BENCH_PROBE $GOTOOLCHAIN $(command -v go)\" >> " + log + "\necho '{\"file\":\"p.go\",\"line\":1,\"verdict\":\"killed\"}'\n"
	if err := os.WriteFile(filepath.Join(bins, "fake"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	code := cli(t.Context(), []string{"-corpus", corpus, "-ref", ref, "-rerun", rerun, "-repos", "m", "-reps", "1", "-j", "1", "-seeds", "1", filepath.Join(bins, "fake")}, &stdout, &stderr)
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(string(data), "\n")
	if code != 0 || !strings.HasPrefix(first, "kept local /") {
		t.Errorf("exit %d, want the probe kept, GOTOOLCHAIN=local and a go on PATH: %q", code, first)
	}
}

func TestSandboxFailures(t *testing.T) {
	// No go on PATH: bench cannot find the toolchain.
	corpus, ref := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	var stdout, stderr strings.Builder
	code := cli(t.Context(), []string{"-corpus", corpus, "-ref", ref, "-repos", "m", "-reps", "1", "/bin/true"}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "go") {
		t.Errorf("no go: exit %d: %s%s", code, stdout.String(), stderr.String())
	}
}

func TestSandboxNeedsAWarmCacheAndATempDir(t *testing.T) {
	if _, err := (toolchain{warm: filepath.Join(t.TempDir(), "gone")}).newSandbox(); err == nil {
		t.Error("a missing warm cache gave a sandbox")
	}
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "gone"))
	if _, err := (toolchain{warm: t.TempDir()}).newSandbox(); err == nil {
		t.Error("a missing TMPDIR gave a sandbox")
	}
	if _, _, err := findToolchain(t.Context(), t.TempDir(), nil); err == nil {
		t.Error("a missing TMPDIR gave a warm cache")
	}
	b := bench{tools: toolchain{warm: filepath.Join(t.TempDir(), "gone")}}
	// The error is the sandbox's, not a later step's: it names the missing cache.
	if _, _, err := b.mutantOn(t.Context(), bin{"x", "/bin/true"}, t.TempDir(), "./..."); err == nil || !strings.Contains(err.Error(), "gone") {
		t.Errorf("a run without a sandbox: %v, want the sandbox's error", err)
	}
}

// The wall time of a run is the build's own. Making the sandbox (a copy of
// the warm Go cache) and removing it must fall outside the two readings of
// the clock: the sandbox exists at both.
func TestTimingExcludesTheSandbox(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(corpus, "m", "good.json"), line(reported(1, "p.go", "killed")))
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	var sandboxes []int
	clock := func() time.Time {
		found, _ := filepath.Glob(filepath.Join(tmp, "bench-run-*"))
		sandboxes = append(sandboxes, len(found))
		return time.Unix(int64(len(sandboxes)), 0)
	}
	var stdout, stderr strings.Builder
	b := bench{corpus: corpus, ref: ref, rerun: rerun, reps: 1, jobs: 1, seeds: 1, repos: []string{"m"}, stdout: &stdout, stderr: &stderr, now: clock}
	if err := b.run(t.Context(), []bin{{"good", fakeMutant(t, "good")}}); err != nil {
		t.Fatal(err)
	}
	// An untimed run and a timed one, two readings each.
	if got := fmt.Sprint(sandboxes); got != "[1 1 1 1]" {
		t.Errorf("sandboxes at each reading of the clock = %s, want [1 1 1 1]", got)
	}
	if !strings.Contains(stderr.String(), "1.00s") {
		t.Errorf("the timed run should read 1s on the fake clock: %s", stderr.String())
	}
}

// Each run works in its own copy of the repository. A build that writes
// next to the sources (a cache in .git, a file in the tree) neither
// reaches the next run nor changes the corpus.
func TestEachRunWorksInACopyOfTheRepository(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	writeFile(t, filepath.Join(corpus, "m", "sub", "keep"), "x\n")
	if err := os.Symlink("sub/keep", filepath.Join(corpus, "m", "link")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	bins := t.TempDir()
	log := filepath.Join(bins, "cwd.log")
	script := "#!/bin/sh\necho \"$(pwd) $(ls -A | tr '\\n' ' ')\" >> " + log + "\ntouch leak-in-tree\necho '{\"file\":\"p.go\",\"line\":1,\"verdict\":\"killed\"}'\n"
	if err := os.WriteFile(filepath.Join(bins, "fake"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	code := cli(t.Context(), []string{"-corpus", corpus, "-ref", ref, "-rerun", rerun, "-repos", "m", "-reps", "2", "-j", "1", "-seeds", "1", filepath.Join(bins, "fake")}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d: %s%s", code, stdout.String(), stderr.String())
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	dirs := map[string]bool{}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 3 {
		t.Fatalf("want 3 runs, got:\n%s", data)
	}
	for i, l := range lines {
		cwd, listing, _ := strings.Cut(l, " ")
		if cwd == filepath.Join(corpus, "m") || dirs[cwd] {
			t.Errorf("run %d works in %s: the corpus, or a directory an earlier run used", i, cwd)
		}
		dirs[cwd] = true
		if strings.Contains(listing, "leak-in-tree") || !strings.Contains(listing, "go.mod") || !strings.Contains(listing, "link") {
			t.Errorf("run %d sees %q, want a clean copy with go.mod and the symlink", i, listing)
		}
	}
	if _, err := os.Stat(filepath.Join(corpus, "m", "leak-in-tree")); err == nil {
		t.Error("a run wrote into the corpus")
	}
}

func TestARepositoryThatCannotBeCopiedIsAnError(t *testing.T) {
	b := bench{tools: toolchain{warm: t.TempDir()}}
	_, _, err := b.mutantOn(t.Context(), bin{"x", "/bin/true"}, filepath.Join(t.TempDir(), "gone"), "./...")
	if err == nil || !strings.Contains(err.Error(), "copying") {
		t.Errorf("a missing repository: %v, want an error saying copying", err)
	}
}
