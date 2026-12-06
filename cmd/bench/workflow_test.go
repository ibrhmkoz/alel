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
	// The filter is not a `paths:` key: GitHub then skips the whole job, and
	// a required check that never runs blocks every PR that skips it. The job
	// always runs and decides itself, from the BENCH_PATHS block.
	if strings.Contains(string(data), "\n    paths:") {
		t.Error("bench.yml filters the pull_request event by paths; the job must always report")
	}
	var got []string
	inPaths := false
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		switch {
		case line == "BENCH_PATHS: |":
			inPaths = true
		case inPaths && line != "" && !strings.Contains(line, ":"):
			got = append(got, line)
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

// judge-guard.yml runs on pull_request_target, so GitHub takes it from the
// base branch and a PR cannot edit it to pass. That event also hands the
// job a write token and secrets, so the job must stay read-only and must
// never run code from the PR: it builds cmd/bench from the base checkout,
// and only then checks out the PR's files, to diff them.
func TestJudgeGuardWorkflowIsSafeOnPullRequestTarget(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/judge-guard.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"pull_request_target:",
		"\n  judge-guard:\n",
		"permissions:\n  contents: read\n",
		"-guard ",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("judge-guard.yml lacks %q", want)
		}
	}
	for _, banned := range []string{"secrets.", "write", "make ", "go run", "go test", "./scripts", "uses: ./.github/workflows"} {
		if strings.Contains(text, banned) {
			t.Errorf("judge-guard.yml contains %q: the job must not run PR code or hold a write token", banned)
		}
	}
	// The PR's files are never checked out: -guard-head diffs the pinned SHA.
	for _, banned := range []string{"git checkout", "ref:", "git switch", "git merge ", "git pull"} {
		if strings.Contains(text, banned) {
			t.Errorf("judge-guard.yml contains %q: diff the head SHA, do not check out the PR", banned)
		}
	}
	if !strings.Contains(text, "-guard-head") || !strings.Contains(text, "github.event.pull_request.head.sha") {
		t.Error("judge-guard.yml must diff the pinned head SHA with -guard-head")
	}
}

// mise-action exports the PR's mise.toml [env] before the bench step, so
// the step must not trust variables the script reads.
func TestBenchStepClearsTheScriptsVariables(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/bench.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "unset JUDGE NOISE BENCH_FLAGS BASH_ENV") {
		t.Error("bench.yml's Bench step must unset JUDGE NOISE BENCH_FLAGS BASH_ENV")
	}
}

// A PR aimed at another branch gets green checks for its diff against that
// branch. Retargeting it to main fires "edited" and must run them again.
func TestPullRequestWorkflowsRunForMainAndOnRetarget(t *testing.T) {
	for _, name := range []string{"bench", "ci", "judge-guard"} {
		data, err := os.ReadFile("../../.github/workflows/" + name + ".yml")
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for _, want := range []string{"branches: [main]", "types: [opened, synchronize, reopened, edited]"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s.yml lacks %q", name, want)
			}
		}
	}
}

// An A/A dispatch is how the paired time noise of the runner is measured
// (docs/data-bench/aa). Its rows must outlive the run, and its rep count
// must be an input: 25 paired reps do not fit one job's time limit, so
// they come from several dispatches on several runners.
func TestAADispatchTakesRepsAndKeepsRows(t *testing.T) {
	data, err := os.ReadFile("../../.github/workflows/bench.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"      reps:\n",
		`-reps ${{ inputs.reps }}`,
		"uses: actions/upload-artifact@",
		"path: .bench/aa-*.ndjson",
		// .bench is a hidden directory, which upload-artifact skips by default.
		"include-hidden-files: true",
		// Dispatches on one ref run side by side, on different runners.
		"github.run_id || ''",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("bench.yml lacks %q", want)
		}
	}
}
