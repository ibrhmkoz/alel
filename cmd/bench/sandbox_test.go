package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
