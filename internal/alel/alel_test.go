package alel

import (
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/matrix"
	"github.com/ibrhmkoz/alel/pkg/mutant"
	"github.com/ibrhmkoz/alel/pkg/mutate"
	"github.com/ibrhmkoz/alel/pkg/unidiff"
)

func at(line int, mutated string, equivalent string) mutant.Mutant {
	return mutant.Mutant{Pos: token.Position{Line: line}, Mutated: mutated, Equivalent: equivalent}
}

func arid(line int, mutated string) mutant.Mutant {
	return mutant.Mutant{Pos: token.Position{Line: line}, Mutated: mutated, Arid: "logging"}
}

func TestChoose(t *testing.T) {
	ms := []mutant.Mutant{
		at(3, "a", ""), at(3, "b", ""), at(3, "c", ""),
		at(4, "d", "smallest value compared"), at(4, "e", ""),
		at(5, "f", "smallest value compared"),
		at(9, "g", ""),
		arid(10, "h"),
	}
	show := func(keep, _ []int) string {
		var s []string
		for _, i := range keep {
			s = append(s, ms[i].Mutated)
		}
		return strings.Join(s, " ")
	}
	assert.EqualText(t, show(choose(Options{}, "/src/p.go", ms)), "a b c e g")
	assert.EqualText(t, show(choose(Options{Arid: true}, "/src/p.go", ms)), "a b c e g h")
	diff := unidiff.Parse([]byte("+++ b/p.go\n@@ -4 +4 @@\n@@ -9 +9 @@\n"))
	assert.EqualText(t, show(choose(Options{All: true, Diff: &diff, DiffRoot: "/src"}, "/src/p.go", ms)), "e g")
	assert.EqualText(t, show(choose(Options{All: true, Diff: &diff, DiffRoot: "/src"}, "/src/q.go", ms)), "")
}

func TestChooseReturnsIgnoredLines(t *testing.T) {
	ms := []mutant.Mutant{
		at(3, "a", ""),
		{Pos: token.Position{Line: 7}, Mutated: "b", Arid: "alel:ignore", IgnoreReason: "same result"},
		{Pos: token.Position{Line: 7}, Mutated: "c", Arid: "alel:ignore", IgnoreReason: "same result"},
		arid(10, "h"),
	}
	keep, ignored := choose(Options{}, "/src/p.go", ms)
	assert.EqualText(t, fmt.Sprint(keep, ignored), "[0] [1 2]")

	// -arid runs them, so nothing is left out.
	keep, ignored = choose(Options{Arid: true}, "/src/p.go", ms)
	assert.EqualText(t, fmt.Sprint(keep, ignored), "[0 1 2 3] []")

	// A line outside the diff is not this run's to report.
	diff := unidiff.Parse([]byte("+++ b/p.go\n@@ -3 +3 @@\n"))
	keep, ignored = choose(Options{Diff: &diff, DiffRoot: "/src"}, "/src/p.go", ms)
	assert.EqualText(t, fmt.Sprint(keep, ignored), "[0] []")
}

func TestRunLeavesOutTheLinesMarkedAlelIgnore(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":      "module example.com/ign\n\ngo 1.21\n",
		"ign.go":      "package ign\n\nfunc A(x int) bool {\n\treturn x > 0 //alel:ignore same either way\n}\n\nfunc B(x int) bool {\n\treturn x < 0 //tool:ignore not alel's comment\n}\n",
		"ign_test.go": "package ign\n\nimport \"testing\"\n\nfunc TestAB(t *testing.T) {\n\tif !A(1) || A(-1) || !B(-1) || B(1) {\n\t\tt.Fatal(\"wrong\")\n\t}\n}\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	m, err := Run(t.Context(), dir, Options{All: true, NoCache: true, Workers: 2}, ".")
	if err != nil {
		t.Fatal(err)
	}

	var ignored []string
	for _, ig := range m.Ignored {
		ignored = append(ignored, fmt.Sprintf("%s:%d %s", filepath.Base(ig.Path), ig.Line, ig.Reason))
	}
	assert.EqualText(t, strings.Join(ignored, "\n"), "ign.go:4 same either way")
	lines := map[int]bool{}
	for _, mu := range m.Mutants {
		lines[mu.Line] = true
	}
	assert.EqualText(t, fmt.Sprint(lines), "map[8:true]")
}

func TestRunnerNamesAlelsVariables(t *testing.T) {
	assert.EqualText(t, runner(Options{}).Schema.Env.String(), "active=ALEL reach=ALEL_REACH")
}

func TestPick(t *testing.T) {
	c := func(op string, original, mutated string, reached, infected int) mutate.Candidate {
		return mutate.Candidate{Path: "/src/p.go", Line: 7, Operator: op, Original: original, Mutated: mutated, Reached: reached, Infected: infected}
	}
	show := func(cs []mutate.Candidate) string {
		k := cs[pick(cs)]
		return fmt.Sprintf("%s %s→%s", k.Operator, k.Original, k.Mutated)
	}
	// Every test that reaches the line infects every mutant: the fewest win.
	cs := []mutate.Candidate{
		c("ROR", "n > 0", "n >= 0", 4, 3),
		c("ROR", "n > 0", "n < 0", 4, 1),
		c("COR", "n > 0 && ok", "true", 4, 2),
		c("COR", "ok", "false", 4, 4),
	}
	assert.EqualText(t, show(cs), "ROR n > 0→n < 0")
	// A mutant no test infects shows only when it is an untaken branch.
	cs[0].Infected = 0
	assert.EqualText(t, show(cs), "ROR n > 0→n < 0")
	cs[2].Infected = 0
	assert.EqualText(t, show(cs), "COR n > 0 && ok→true")
	// Of two untaken branches, the one fewer tests reach.
	cs[3].Infected, cs[3].Reached = 0, 2
	assert.EqualText(t, show(cs), "COR ok→false")
	// Only a condition forced true or false counts as an untaken branch.
	// Of two untaken branches that are not the first candidate, the one
	// fewer tests reach, whichever comes first.
	cs[3].Reached = 9
	assert.EqualText(t, show(cs), "COR n > 0 && ok→true")
	cs[3].Reached = 2
	cs[3].Operator = "ROR"
	assert.EqualText(t, show(cs), "COR n > 0 && ok→true")
	cs[3].Operator = "AOR"
	assert.EqualText(t, show(cs), "COR n > 0 && ok→true")
	cs[3].Operator = "COR"
	// A nil check forced either way is mostly a defensive path.
	cs[2].Original, cs[3].Original = "err != nil", "p == nil"
	assert.EqualText(t, show(cs), "ROR n > 0→n < 0")
	// The right side of a short circuit that never runs comes first.
	cs[3].Reached = 0
	assert.EqualText(t, show(cs), "COR p == nil→false")
	cs[1].Reached = -1
	if a, b := pick(cs), pick(cs); a != b {
		t.Errorf("hash picked %d then %d", a, b)
	}
}

func TestPickHash(t *testing.T) {
	picks := func(path string) []int {
		var out []int
		for line := 1; line <= 40; line++ {
			var cs []mutate.Candidate
			for range 4 {
				cs = append(cs, mutate.Candidate{Path: path, Line: line, Reached: -1, Infected: -1})
			}
			out = append(out, pick(cs))
		}
		return out
	}
	p, q := picks("/src/p.go"), picks("/src/q.go")
	if slices.Equal(p, q) || len(slices.Compact(slices.Sorted(slices.Values(p)))) < 2 {
		t.Errorf("hash picks %v and %v", p, q)
	}
}

func TestDiffSkipped(t *testing.T) {
	skipped := []string{"/src/proto/foo.pb.go", "/src/pkg/bar.pb.go"}
	diff := unidiff.Parse([]byte("+++ b/pkg/bar.pb.go\n@@ -4 +4 @@\n"))

	assert.EqualText(t, strings.Join(diffSkipped(Options{}, skipped), " "), "/src/proto/foo.pb.go /src/pkg/bar.pb.go")
	assert.EqualText(t, strings.Join(diffSkipped(Options{Diff: &diff, DiffRoot: "/src"}, skipped), " "), "/src/pkg/bar.pb.go")
	assert.EqualText(t, strings.Join(diffSkipped(Options{Diff: &diff, DiffRoot: "src"}, skipped), " "), "")
}

func TestPackageOf(t *testing.T) {
	assert.EqualText(t, packageOf("/src", "/src/p/version.go"), "./p")
	assert.EqualText(t, packageOf("/src", "/src/main.go"), "./.")
}

func TestExplainRunnerKeepsOnlyTheLinesMutantsInTheFile(t *testing.T) {
	base := mutate.Runner{
		Filter: mutate.Filter{Choose: func(path string, ms []mutant.Mutant) ([]int, []int) { return []int{0, 1, 2}, []int{3} }},
	}
	ms := []mutant.Mutant{at(3, "a", ""), at(4, "b", ""), at(4, "c", "")}
	r := explainRunner(base, "/src/p.go", 4)
	assert.EqualText(t, fmt.Sprint(r.Filter.Choose("/src/p.go", ms)), "[1 2] []")
	assert.EqualText(t, fmt.Sprint(r.Filter.Choose("/src/q.go", ms)), "[] []")
}

func TestRunnerConfirmsKills(t *testing.T) {
	r := runner(Options{All: true, NoCache: true, Workers: 2})
	if r.CacheDir != "" {
		t.Fatalf("noCache set, got CacheDir=%q", r.CacheDir)
	}
	if withCache := runner(Options{Workers: 2}); withCache.CacheDir == "" || withCache.Filter.Pick == nil {
		t.Fatal("default runner should set CacheDir and pick one mutant per line")
	}
	if r.Filter.Pick != nil {
		t.Fatal("-all picks no mutant per line")
	}
	m, err := r.Run(t.Context(), "../../pkg/mutate/testdata", "./flaky")
	if err != nil {
		t.Fatal(err)
	}
	for _, mu := range m.Mutants {
		if v := m.Verdicts()[mu.ID]; v == matrix.VerdictKilled {
			t.Errorf("%s:%d %s → %s: %s, but TestPick fails against it only once", mu.File, mu.Line, mu.Original, mu.Mutated, v)
		}
	}
}

func TestPassed(t *testing.T) {
	for _, tc := range []struct {
		name     string
		verdicts []matrix.Status
		want     bool
	}{
		{"empty", nil, true},
		{"killed", []matrix.Status{matrix.Killed}, true},
		{"timeout", []matrix.Status{matrix.Timeout}, true},
		{"survived", []matrix.Status{matrix.Killed, matrix.Survived}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &matrix.Matrix{Tests: []matrix.Test{{ID: 1, Name: "TestA", State: matrix.OK}}}
			for i, status := range tc.verdicts {
				m.Mutants = append(m.Mutants, matrix.Mutant{ID: i + 1, Compiled: true})
				m.Results = append(m.Results, matrix.Result{MutantID: i + 1, TestID: 1, Status: status})
			}
			if got := Passed(m); got != tc.want {
				t.Errorf("Passed = %v, want %v\n%s", got, tc.want, m)
			}
		})
	}
	// A mutant that did not build passes.
	noBuild := &matrix.Matrix{
		Tests:   []matrix.Test{{ID: 1, Name: "TestA", State: matrix.OK}},
		Mutants: []matrix.Mutant{{ID: 1, Compiled: false}},
	}
	if !Passed(noBuild) {
		t.Errorf("Passed fails on a mutant that did not build\n%s", noBuild)
	}
	// A mutant no test ran is not covered: strict fails on it.
	m := &matrix.Matrix{
		Tests:   []matrix.Test{{ID: 1, Name: "TestA", State: matrix.OK}},
		Mutants: []matrix.Mutant{{ID: 1, Compiled: true}},
		Results: []matrix.Result{{MutantID: 1, TestID: 1, Status: matrix.Survived, Skipped: true}},
	}
	if Passed(m) {
		t.Errorf("Passed on a mutant no test ran\n%s", m)
	}
}

func TestRunnerSettings(t *testing.T) {
	r := runner(Options{NoCache: true, Workers: 8})
	assert.EqualText(t, fmt.Sprintf("workers %d, baseline runs %d, timeout 3× baseline + %v, schemata %v, select %v, infect %v, fail fast %v, confirm %v",
		r.Workers, r.BaselineRuns, r.Kill.TimeoutPad, r.Schema != nil, r.Schema.Select, r.Kill.Infect, r.Kill.FailFast, r.Kill.Confirm),
		"workers 8, baseline runs 1, timeout 3× baseline + 100ms, schemata true, select true, infect true, fail fast true, confirm true")
}

func TestRunnerTimeoutBudget(t *testing.T) {
	assert.EqualText(t, runner(Options{NoCache: true, Workers: 2}).TimeoutBudget.String(), "0s")
	assert.EqualText(t, runner(Options{NoCache: true, TimeoutBudget: 30 * time.Second, Workers: 2}).TimeoutBudget.String(), "30s")
}

func TestRunnerCacheDir(t *testing.T) {
	assert.EqualText(t, runner(Options{CacheDir: "/x/y"}).CacheDir, "/x/y")
	assert.EqualText(t, runner(Options{CacheDir: "/x/y", NoCache: true}).CacheDir, "")
	if runner(Options{}).CacheDir == "" {
		t.Error("the default cache is not <UserCacheDir>/alel")
	}
}

func TestRunnerWorkersDefaultToTheCPUs(t *testing.T) {
	assert.EqualText(t, fmt.Sprint(runner(Options{}).Workers == runtime.NumCPU(), runner(Options{Workers: -3}).Workers == runtime.NumCPU(), runner(Options{Workers: 3}).Workers), "true true 3")
}

func TestExplainRunsEveryMutantOfTheLine(t *testing.T) {
	dir, err := filepath.Abs("../../pkg/mutate/testdata")
	if err != nil {
		t.Fatal(err)
	}
	m, err := Explain(t.Context(), dir, filepath.Join(dir, "discount", "discount.go"), 6, Options{NoCache: true, Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Mutants) != 4 {
		t.Fatalf("%d mutants, want the 4 arithmetic ones of line 6\n%s", len(m.Mutants), m)
	}
	for _, mu := range m.Mutants {
		if mu.Line != 6 {
			t.Errorf("M%d is on line %d", mu.ID, mu.Line)
		}
	}
	if len(m.Tests) != 3 {
		t.Errorf("%d tests, want the 3 of the discount package only (the default pattern is the file's package)", len(m.Tests))
	}
	if want := len(m.Mutants) * len(m.Tests); len(m.Results) != want {
		t.Errorf("%d results, want %d: every test runs against every mutant", len(m.Results), want)
	}
}

func TestExplainOfAFileThatIsNotThereNamesNoFlag(t *testing.T) {
	dir, err := filepath.Abs("../../pkg/mutate/testdata")
	if err != nil {
		t.Fatal(err)
	}
	_, err = Explain(t.Context(), dir, filepath.Join(dir, "discount", "nope.go"), 6, Options{NoCache: true})
	if err == nil {
		t.Fatal("a file that is not there was accepted")
	}
	if strings.Contains(err.Error(), "-explain") {
		t.Errorf("error %q names a CLI flag", err)
	}
}

func TestRunMutatesOnlyTheLinesOfTheDiff(t *testing.T) {
	dir, err := filepath.Abs("../../pkg/mutate/testdata")
	if err != nil {
		t.Fatal(err)
	}
	diff := unidiff.Parse([]byte("+++ b/discount/discount.go\n@@ -6 +6 @@\n"))
	m, err := Run(t.Context(), dir, Options{All: true, NoCache: true, Workers: 2, Diff: &diff, DiffRoot: dir}, "./discount")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Mutants) == 0 {
		t.Fatal("no mutant on the diff's line")
	}
	for _, mu := range m.Mutants {
		if mu.Line != 6 {
			t.Errorf("M%d on line %d is outside the diff", mu.ID, mu.Line)
		}
	}
}

func TestRunKeepsVerdictsInTheCacheDirUnlessToldNotTo(t *testing.T) {
	dir, err := filepath.Abs("../../pkg/mutate/testdata")
	if err != nil {
		t.Fatal(err)
	}
	kept, skipped := t.TempDir(), t.TempDir()
	if _, err := Run(t.Context(), dir, Options{CacheDir: kept, Workers: 2}, "./discount"); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(t.Context(), dir, Options{CacheDir: skipped, NoCache: true, Workers: 2}, "./discount"); err != nil {
		t.Fatal(err)
	}
	keptFiles, err := os.ReadDir(kept)
	if err != nil {
		t.Fatal(err)
	}
	skippedFiles, err := os.ReadDir(skipped)
	if err != nil {
		t.Fatal(err)
	}
	if len(keptFiles) != 1 || len(skippedFiles) != 0 {
		t.Errorf("cache files: %d with CacheDir, %d with NoCache; want 1 and 0", len(keptFiles), len(skippedFiles))
	}
}

// The first candidate is an untaken branch too: it is the pick.
func TestPickTakesAnUntakenBranchThatComesFirst(t *testing.T) {
	cs := []mutate.Candidate{
		{Path: "/src/p.go", Line: 7, Operator: "COR", Original: "ok", Mutated: "true", Reached: 3, Infected: 0},
		{Path: "/src/p.go", Line: 7, Operator: "ROR", Original: "n > 0", Mutated: "n < 0", Reached: 3, Infected: 1},
	}
	assert.EqualText(t, fmt.Sprint(pick(cs)), "0")
}

func TestRunFailsOnAPackageThatIsNotThere(t *testing.T) {
	dir, err := filepath.Abs("../../pkg/mutate/testdata")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Run(t.Context(), dir, Options{NoCache: true}, "./nope"); err == nil {
		t.Fatal("a package that is not there was accepted")
	}
}

func TestRunListsTheGeneratedFilesOfTheDiffOnly(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":    "module example.com/gen\n\ngo 1.21\n",
		"gen.go":    "// Code generated by hand. DO NOT EDIT.\n\npackage gen\n\nfunc G(a, b int) bool { return a > b }\n",
		"p.go":      "package gen\n\nfunc P(a, b int) bool { return a > b }\n",
		"p_test.go": "package gen\n\nimport \"testing\"\n\nfunc TestP(t *testing.T) {\n\tif !P(2, 1) || P(1, 2) || P(1, 1) {\n\t\tt.Fatal()\n\t}\n}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	touchesGen := unidiff.Parse([]byte("+++ b/gen.go\n@@ -5 +5 @@\n"))
	m, err := Run(t.Context(), dir, Options{NoCache: true, Diff: &touchesGen, DiffRoot: dir})
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, fmt.Sprint(len(m.Skipped)), "1")
	touchesP := unidiff.Parse([]byte("+++ b/p.go\n@@ -3 +3 @@\n"))
	m, err = Run(t.Context(), dir, Options{NoCache: true, Diff: &touchesP, DiffRoot: dir})
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, fmt.Sprint(len(m.Skipped)), "0")
}

// The packages given are the ones built: the file's own package is not added.
func TestExplainTakesThePackagesItIsGiven(t *testing.T) {
	dir, err := filepath.Abs("../../pkg/mutate/testdata")
	if err != nil {
		t.Fatal(err)
	}
	m, err := Explain(t.Context(), dir, filepath.Join(dir, "discount", "discount.go"), 6, Options{NoCache: true, Workers: 2}, "./loop")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Mutants) != 0 {
		t.Errorf("%d mutants of a file that ./loop does not hold", len(m.Mutants))
	}
}

func TestExplainTakesARelativeOrUncleanedFile(t *testing.T) {
	dir, err := filepath.Abs("../../pkg/mutate/testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"discount/discount.go", dir + "//discount/./discount.go"} {
		m, err := Explain(t.Context(), dir, file, 6, Options{NoCache: true, Workers: 2})
		if err != nil {
			t.Fatal(err)
		}
		if len(m.Mutants) != 4 {
			t.Errorf("file %q: %d mutants, want 4", file, len(m.Mutants))
		}
	}
}
