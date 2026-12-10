package main

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

func TestWorkflowPathsAreTheMutantDeps(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", "{{.ImportPath}}",
		"github.com/ibrhmkoz/alel/pkg/mutant",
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
	// The filter is not a `paths:` key. GitHub then skips the whole job.
	// A required check that never runs blocks every PR that skips it. The job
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

func TestJudgeGuardWorkflowIsSafeOnPullRequestTarget(t *testing.T) {
	// judge-guard.yml runs on pull_request_target. GitHub takes it from the
	// base branch. A PR cannot edit it to pass. That event also gives the job a
	// write token and secrets. The job must stay read-only and never run code
	// from the PR. It builds cmd/bench from the base checkout and only then
	// checks out the PR's files, to diff them.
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
	for _, banned := range []string{"secrets.", "write", "make ", "go run", "go test", "./tool", "uses: ./.github/workflows"} {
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

func TestBenchStepClearsTheScriptsVariables(t *testing.T) {
	// mise-action exports the PR's mise.toml [env] before the bench step. The
	// step must not trust variables tool/bench reads.
	data, err := os.ReadFile("../../.github/workflows/bench.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "unset JUDGE NOISE BENCH_FLAGS BENCH_OUT BASH_ENV") {
		t.Error("bench.yml's Bench step must unset JUDGE NOISE BENCH_FLAGS BENCH_OUT BASH_ENV")
	}
}

func TestPullRequestWorkflowsRunForMainAndOnRetarget(t *testing.T) {
	// A PR aimed at another branch gets green checks for its diff against that
	// branch. Retargeting it to main fires "edited" and must run them again.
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

func TestAADispatchTakesRepsAndKeepsRows(t *testing.T) {
	// An A/A dispatch measures the paired time noise of the runner
	// (docs/data-bench/aa). Its rows must outlive the run. The rep count is an
	// input. 25 paired reps do not fit one job's time limit. They come from
	// several dispatches on several runners.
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
