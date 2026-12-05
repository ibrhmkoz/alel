package main

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

// The bench workflow runs for a pull request that touches what makes or
// runs mutants, or the judge that scores them (guard.go). Its path filter
// is the repo packages that internal/mutant, pkg/gotest and cmd/alel
// import, so a new import there must show up in it, plus the judge.
func TestWorkflowPathsAreTheMutantDeps(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", "{{.ImportPath}}",
		"github.com/ibrhmkoz/alel/internal/mutant",
		"github.com/ibrhmkoz/alel/pkg/gotest",
		"github.com/ibrhmkoz/alel/cmd/alel",
		"github.com/ibrhmkoz/alel/cmd/bench").Output()
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for pkg := range strings.Lines(string(out)) {
		if dir, ok := strings.CutPrefix(strings.TrimSpace(pkg), "github.com/ibrhmkoz/alel/"); ok {
			want = append(want, dir+"/**")
		}
	}
	for _, entry := range judge {
		want = append(want, judgeGlob(entry))
	}
	slices.Sort(want)
	want = slices.Compact(want)

	data, err := os.ReadFile("../../.github/workflows/bench.yml")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	inPaths := false
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		switch {
		case line == "paths:":
			inPaths = true
		case inPaths && strings.HasPrefix(line, "- "):
			got = append(got, strings.Trim(strings.TrimPrefix(line, "- "), `'"`))
		default:
			inPaths = false
		}
	}
	slices.Sort(got)
	assert.EqualText(t, strings.Join(got, "\n"), strings.Join(want, "\n"))
}

// What cmd/bench imports from this repository is part of the judge.
func TestJudgeCoversWhatBenchImports(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-f", `{{join .Imports "\n"}}`, ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for imp := range strings.Lines(string(out)) {
		dir, ok := strings.CutPrefix(strings.TrimSpace(imp), "github.com/ibrhmkoz/alel/")
		if !ok {
			continue
		}
		covered := false
		for _, entry := range judge {
			covered = covered || strings.HasPrefix(dir+"/", entry)
		}
		if !covered {
			t.Errorf("cmd/bench imports %s, which is not in the judge (guard.go)", dir)
		}
	}
}
