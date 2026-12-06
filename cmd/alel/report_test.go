package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/token"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/internal/mutant"
	"github.com/ibrhmkoz/alel/pkg/assert"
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
	assert.EqualText(t, show(choose(options{}, "/src/p.go", ms)), "a b c e g")
	assert.EqualText(t, show(choose(options{arid: true}, "/src/p.go", ms)), "a b c e g h")
	diff := unidiff.Parse([]byte("+++ b/p.go\n@@ -4 +4 @@\n@@ -9 +9 @@\n"))
	assert.EqualText(t, show(choose(options{all: true, diff: &diff, diffRoot: "/src"}, "/src/p.go", ms)), "e g")
	assert.EqualText(t, show(choose(options{all: true, diff: &diff, diffRoot: "/src"}, "/src/q.go", ms)), "")
}

func TestReport(t *testing.T) {
	src := map[string]string{
		"/src/p/version.go": "package p\n\nfunc tooLong(v string) bool {\n\tif len(v) > 128 {\n\t\treturn true\n\t}\n\treturn false\n}\n",
	}
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p/version.go", File: "version.go", Line: 4, Col: 12, Operator: mutant.ROR, Original: "len(v) > 128", Mutated: "len(v) >= 128", Compiled: true},
			{ID: 2, Path: "/src/p/version.go", File: "version.go", Line: 4, Col: 12, Operator: mutant.ROR, Original: "len(v) > 128", Mutated: "len(v) < 128", Compiled: true},
			{ID: 3, Path: "/src/p/version.go", File: "version.go", Line: 5, Col: 3, Operator: mutant.SDL, Original: "return true", Mutated: "", Compiled: true},
			{ID: 4, Path: "/src/p/version.go", File: "version.go", Line: 7, Col: 9, Operator: mutant.COR, Original: "false", Mutated: "true", Compiled: false},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 2, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 3, Status: killmatrix.Survived, Skipped: true},
			{MutantID: 2, TestID: 1, Status: killmatrix.Killed},
			{MutantID: 3, TestID: 1, Status: killmatrix.Survived, Skipped: true},
		},
	}
	read := func(path string) ([]byte, error) { return []byte(src[path]), nil }
	got := report(m, "/src", read)
	assert.EqualText(t, got, `
		survived  p/version.go:4  ROR  (2 tests pass with it)
		  -	if len(v) > 128 {
		  +	if len(v) >= 128 {

		not covered  p/version.go:5  SDL  (no test runs this function)
		  -		return true
		  +		(deleted)

		4 mutants: 1 killed, 1 survived, 1 not covered, 0 timed out, 1 did not build
	`)
}

func TestReportSaysHowManyCandidatesDefaultModeLeftOut(t *testing.T) {
	m := &killmatrix.Matrix{
		Candidates: 94,
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p.go", Line: 4, Operator: mutant.ROR, Compiled: true},
		},
		Results: []killmatrix.Result{{MutantID: 1, TestID: 1, Status: killmatrix.Killed}},
	}
	read := func(path string) ([]byte, error) { return nil, nil }
	assert.EqualText(t, report(m, "/src", read), `
		1 mutants (of 94 candidates; use -all for all): 1 killed, 0 survived, 0 not covered, 0 timed out, 0 did not build
	`)

	m.Candidates = 1
	assert.EqualText(t, report(m, "/src", read), `
		1 mutants: 1 killed, 0 survived, 0 not covered, 0 timed out, 0 did not build
	`)
}

func TestReportShowsRepairedMutantsPlainly(t *testing.T) {
	src := "package p\n\nfunc f() error {\n\tderr := g()\n\tif derr != nil {\n\t\treturn derr\n\t}\n\treturn nil\n}\n"
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p.go", Line: 5, Col: 5, Operator: mutant.COR, Original: "derr != nil", Mutated: "func() bool { _ = derr; return false }()", Repaired: true, Compiled: true},
			{ID: 2, Path: "/src/p.go", Line: 6, Col: 3, Operator: mutant.ERR, Original: "return derr", Mutated: "return func() error { _ = derr; return nil }()", Repaired: true, Compiled: true},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 2, TestID: 1, Status: killmatrix.Survived},
		},
	}
	read := func(path string) ([]byte, error) { return []byte(src), nil }
	assert.EqualText(t, report(m, "/src", read), `
		survived  p.go:5  COR  (1 test passes with it)
		  -	if derr != nil {
		  +	if false {

		survived  p.go:6  ERR  (1 test passes with it)
		  -		return derr
		  +		return nil

		2 mutants: 0 killed, 2 survived, 0 not covered, 0 timed out, 0 did not build
	`)
	assert.EqualText(t, reportGitHub(m, "/src"), `
		::warning file=p.go,line=5,col=5,title=survived (COR)::derr != nil -> false
		::warning file=p.go,line=6,col=3,title=survived (ERR)::return derr -> return nil
	`)
	// -json keeps the source alel compiled.
	assert.EqualText(t, reportJSON(m, "/src"), `
		{"file":"p.go","line":5,"col":5,"operator":"COR","original":"derr != nil","mutated":"func() bool { _ = derr; return false }()","verdict":"survived"}
		{"file":"p.go","line":6,"col":3,"operator":"ERR","original":"return derr","mutated":"return func() error { _ = derr; return nil }()","verdict":"survived"}
	`)
}

// A verdict from the cache comes back as one result with no test, and
// keeps the count of the run that found it.
func TestReportCountsCachedSurvivor(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/a.go", Line: 1, Col: 4, Operator: mutant.ROR, Original: "b > 0", Mutated: "b >= 0", Compiled: true, Passed: 17},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 0, Status: killmatrix.Survived},
		},
	}
	read := func(path string) ([]byte, error) { return []byte("if b > 0 {\n}\n"), nil }
	assert.EqualText(t, report(m, "/src", read), `
		survived  a.go:1  ROR  (17 tests pass with it)
		  -if b > 0 {
		  +if b >= 0 {

		1 mutants: 0 killed, 1 survived, 0 not covered, 0 timed out, 0 did not build
	`)
}

// A test that failed against the mutant only once (flaky) is no pass: the
// mutant survives with no test passing.
func TestReportCountsOnlyPassingTests(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/a.go", Line: 1, Col: 4, Operator: mutant.ROR, Original: "b > 0", Mutated: "b >= 0", Compiled: true},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.FlakyKill},
		},
	}
	read := func(path string) ([]byte, error) { return []byte("if b > 0 {\n}\n"), nil }
	assert.EqualText(t, report(m, "/src", read), `
		survived  a.go:1  ROR  (0 tests pass with it)
		  -if b > 0 {
		  +if b >= 0 {

		1 mutants: 0 killed, 1 survived, 0 not covered, 0 timed out, 0 did not build
	`)
}

func TestReportJSON(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p/version.go", Line: 4, Col: 12, Operator: mutant.ROR, Original: "len(v) > 128", Mutated: "len(v) >= 128", Compiled: true},
			{ID: 2, Path: "/src/p/version.go", Line: 4, Col: 12, Operator: mutant.ROR, Original: "len(v) > 128", Mutated: "len(v) < 128", Compiled: true},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 2, TestID: 1, Status: killmatrix.Killed},
		},
	}
	assert.EqualText(t, reportJSON(m, "/src"), `
		{"file":"p/version.go","line":4,"col":12,"operator":"ROR","original":"len(v) > 128","mutated":"len(v) >= 128","verdict":"survived"}
		{"file":"p/version.go","line":4,"col":12,"operator":"ROR","original":"len(v) > 128","mutated":"len(v) < 128","verdict":"killed"}
	`)
}

func TestReportGitHub(t *testing.T) {
	// Deliberately unsorted: annotations follow report's order.
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/b.go", Line: 1, Col: 6, Operator: mutant.ROR, Original: "c > 0", Mutated: "c >= 0", Compiled: true},
			{ID: 2, Path: "/src/a.go", Line: 4, Col: 6, Operator: mutant.ROR, Original: "b > 0", Mutated: "b >= 0", Compiled: true},
			{ID: 3, Path: "/src/p/version.go", Line: 5, Col: 3, Operator: mutant.SDL, Original: "return true", Mutated: "", Compiled: true},
			{ID: 4, Path: "/src/a.go", Line: 2, Col: 2, Operator: mutant.SDL, Original: "return 1", Mutated: "", Compiled: true},
			{ID: 5, Path: "/src/a.go", Line: 7, Col: 9, Operator: mutant.COR, Original: "false", Mutated: "true", Compiled: false},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Timeout},
			{MutantID: 2, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 3, TestID: 1, Status: killmatrix.Survived, Skipped: true},
			{MutantID: 4, TestID: 1, Status: killmatrix.Killed},
		},
	}
	assert.EqualText(t, reportGitHub(m, "/src"), `
		::warning file=a.go,line=4,col=6,title=survived (ROR)::b > 0 -> b >= 0
		::warning file=p/version.go,line=5,col=3,title=not covered (SDL)::return true -> (deleted) (no test runs this function)
		::warning file=b.go,line=1,col=6,title=timeout (ROR)::c > 0 -> c >= 0 (no test failed in time; -strict passes it)
	`)
}

func TestReportGitHubEscapes(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/a,b:c%d.go", Line: 3, Col: 2, Operator: mutant.AOR, Original: "x % 100\r\n+ y", Mutated: "x * 100\n+ y", Compiled: true},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
		},
	}
	assert.EqualText(t, reportGitHub(m, "/src"), `
		::warning file=a%2Cb%3Ac%25d.go,line=3,col=2,title=survived (AOR)::x %25 100%0D%0A+ y -> x * 100%0A+ y
	`)
}

func TestReportGitHubEmpty(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/a.go", Line: 4, Col: 6, Operator: mutant.ROR, Original: "b > 0", Mutated: "b >= 0", Compiled: true},
			{ID: 2, Path: "/src/a.go", Line: 7, Col: 9, Operator: mutant.COR, Original: "false", Mutated: "true", Compiled: false},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Killed},
		},
	}
	if got := reportGitHub(m, "/src"); got != "" {
		t.Errorf("reportGitHub = %q, want empty", got)
	}
}

func TestPick(t *testing.T) {
	c := func(op mutant.Operator, original, mutated string, reached, infected int) killmatrix.Candidate {
		return killmatrix.Candidate{Path: "/src/p.go", Line: 7, Operator: op, Original: original, Mutated: mutated, Reached: reached, Infected: infected}
	}
	show := func(cs []killmatrix.Candidate) string {
		k := cs[pick(cs)]
		return fmt.Sprintf("%s %s→%s", k.Operator, k.Original, k.Mutated)
	}
	// Every test that reaches the line infects every mutant: the fewest win.
	cs := []killmatrix.Candidate{
		c(mutant.ROR, "n > 0", "n >= 0", 4, 3),
		c(mutant.ROR, "n > 0", "n < 0", 4, 1),
		c(mutant.COR, "n > 0 && ok", "true", 4, 2),
		c(mutant.COR, "ok", "false", 4, 4),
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
	cs[3].Operator = mutant.ROR
	assert.EqualText(t, show(cs), "COR n > 0 && ok→true")
	cs[3].Operator = mutant.COR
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
			var cs []killmatrix.Candidate
			for range 4 {
				cs = append(cs, killmatrix.Candidate{Path: path, Line: line, Reached: -1, Infected: -1})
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

func TestReportOrderingAndFallbacks(t *testing.T) {
	src := map[string]string{
		"/src/a.go": "if a > 0 {\n\treturn 1\n}\nif b > 0 {\n\treturn 2\n}",
		"/src/b.go": "if c > 0 {\n\treturn 3\n}",
	}
	// Deliberately unsorted by verdict rank, path, and line.
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/b.go", Line: 1, Col: 6, Operator: mutant.ROR, Original: "c > 0", Mutated: "c >= 0", Compiled: true},
			{ID: 2, Path: "/src/a.go", Line: 4, Col: 6, Operator: mutant.ROR, Original: "b > 0", Mutated: "b >= 0", Compiled: true},
			{ID: 3, Path: "/src/a.go", Line: 1, Col: 6, Operator: mutant.ROR, Original: "a > 0", Mutated: "a >= 0", Compiled: true},
			{ID: 4, Path: "/src/missing.go", Line: 1, Col: 1, Operator: mutant.SDL, Original: "x++", Mutated: "", Compiled: true},
			{ID: 5, Path: "/src/b.go", Line: 2, Col: 2, Operator: mutant.SDL, Original: "return 3", Mutated: "", Compiled: true},
			{ID: 6, Path: "/src/a.go", Line: 2, Col: 2, Operator: mutant.SDL, Original: "return 1", Mutated: "", Compiled: false},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Timeout},
			{MutantID: 2, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 3, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 4, TestID: 1, Status: killmatrix.Survived, Skipped: true},
			{MutantID: 5, TestID: 1, Status: killmatrix.Killed},
		},
	}
	reads := map[string]int{}
	read := func(path string) ([]byte, error) {
		reads[path]++
		if s, ok := src[path]; ok {
			return []byte(s), nil
		}
		return []byte("  x++ // stale"), errors.New("not found")
	}
	got := report(m, "/src", read)
	assert.EqualText(t, got, `
		survived  a.go:1  ROR  (1 test passes with it)
		  -if a > 0 {
		  +if a >= 0 {

		survived  a.go:4  ROR  (1 test passes with it)
		  -if b > 0 {
		  +if b >= 0 {

		not covered  missing.go:1  SDL  (no test runs this function)
		  -x++
		  +(deleted)

		timeout  b.go:1  ROR  (no test failed in time; -strict passes it)
		  -if c > 0 {
		  +if c >= 0 {

		6 mutants: 1 killed, 2 survived, 1 not covered, 1 timed out, 1 did not build
	`)
	if reads["/src/a.go"] != 1 {
		t.Errorf("a.go read %d times, want 1", reads["/src/a.go"])
	}
	// Relative root with absolute path makes filepath.Rel fail and fall back to mu.Path.
	if relFallback := report(m, "relative", read); !strings.Contains(relFallback, "survived  /src/a.go:1") {
		t.Errorf("report did not fall back to full path on Rel error:\n%s", relFallback)
	}
	rawJSON := reportJSON(m, "relative")
	lines := strings.Split(strings.TrimSpace(rawJSON), "\n")
	if len(lines) != len(m.Mutants) {
		t.Fatalf("reportJSON emitted %d lines, want %d", len(lines), len(m.Mutants))
	}
	verdicts := m.Verdicts()
	for i, line := range lines {
		var jm jsonMutant
		if err := json.Unmarshal([]byte(line), &jm); err != nil {
			t.Fatalf("line %d invalid JSON: %v", i, err)
		}
		if jm.File != m.Mutants[i].Path || jm.Verdict != verdicts[m.Mutants[i].ID] {
			t.Errorf("line %d = %+v, want path=%q verdict=%q", i, jm, m.Mutants[i].Path, verdicts[m.Mutants[i].ID])
		}
	}
	if strings.Contains(rawJSON, `\u003e`) {
		t.Error("reportJSON escaped '>'")
	}
}

func TestLineChange(t *testing.T) {
	lines := []string{
		"a > 0; a > 0 // first",
		"if a > 0 && a > 0 {",
		"\treturn x",
	}
	tests := []struct {
		name      string
		mu        killmatrix.Mutant
		wantBef   string
		wantAfter string
	}{
		{
			name:      "first line at col 1",
			mu:        killmatrix.Mutant{Line: 1, Col: 5, Original: "a > 0", Mutated: "a >= 0"},
			wantBef:   "a > 0; a > 0 // first",
			wantAfter: "a >= 0; a > 0 // first",
		},
		{
			name:      "second occurrence on same line",
			mu:        killmatrix.Mutant{Line: 2, Col: 15, Original: "a > 0", Mutated: "a >= 0"},
			wantBef:   "if a > 0 && a > 0 {",
			wantAfter: "if a > 0 && a >= 0 {",
		},
		{
			name:      "last line",
			mu:        killmatrix.Mutant{Line: 3, Col: 2, Original: "return x", Mutated: ""},
			wantBef:   "\treturn x",
			wantAfter: "\t(deleted)",
		},
		{
			name:      "line 0 falls back",
			mu:        killmatrix.Mutant{Line: 0, Col: 1, Original: "a > 0", Mutated: "a >= 0"},
			wantBef:   "a > 0",
			wantAfter: "a >= 0",
		},
		{
			name:      "line past EOF falls back",
			mu:        killmatrix.Mutant{Line: 4, Col: 1, Original: "a > 0", Mutated: "a >= 0"},
			wantBef:   "a > 0",
			wantAfter: "a >= 0",
		},
		{
			name:      "multiline original falls back",
			mu:        killmatrix.Mutant{Line: 2, Col: 1, Original: "a\nb", Mutated: "c"},
			wantBef:   "a\nb",
			wantAfter: "c",
		},
		{
			name:      "original missing from line falls back",
			mu:        killmatrix.Mutant{Line: 3, Col: 1, Original: "absent", Mutated: "other"},
			wantBef:   "absent",
			wantAfter: "other",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			bef, aft := lineChange(lines, tc.mu)
			if bef != tc.wantBef || aft != tc.wantAfter {
				t.Errorf("got (%q, %q), want (%q, %q)", bef, aft, tc.wantBef, tc.wantAfter)
			}
		})
	}
}

func TestReportGitHubPathOutsideRoot(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/a.go", Line: 4, Col: 6, Operator: mutant.ROR, Original: "b > 0", Mutated: "b >= 0", Compiled: true},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
		},
	}
	// A relative root cannot hold an absolute path: the path shows whole.
	assert.EqualText(t, reportGitHub(m, "src"), `
		::warning file=/src/a.go,line=4,col=6,title=survived (ROR)::b > 0 -> b >= 0
	`)
}

func TestRender(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/a.go", Line: 1, Col: 4, Operator: mutant.ROR, Original: "b > 0", Mutated: "b >= 0", Compiled: true},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
		},
	}
	read := func(path string) ([]byte, error) { return []byte("if b > 0 {\n}\n"), nil }
	took := 1340 * time.Millisecond

	assert.EqualText(t, render(outputReport, m, "/src", read, took, false), `
		survived  a.go:1  ROR  (1 test passes with it)
		  -if b > 0 {
		  +if b >= 0 {

		1 mutants: 0 killed, 1 survived, 0 not covered, 0 timed out, 0 did not build
		in 1.3s
	`)

	assert.EqualText(t, render(outputJSON, m, "/src", read, took, false), `
		{"file":"a.go","line":1,"col":4,"operator":"ROR","original":"b > 0","mutated":"b >= 0","verdict":"survived"}
	`)

	assert.EqualText(t, render(outputGitHub, m, "/src", read, took, false), `
		::warning file=a.go,line=1,col=4,title=survived (ROR)::b > 0 -> b >= 0
		survived  a.go:1  ROR  (1 test passes with it)
		  -if b > 0 {
		  +if b >= 0 {

		1 mutants: 0 killed, 1 survived, 0 not covered, 0 timed out, 0 did not build
		in 1.3s
	`)
}

func TestSkippedLine(t *testing.T) {
	m := &killmatrix.Matrix{}
	assert.EqualText(t, skippedLine(m), "")

	m.Skipped = []string{"/src/a.pb.go"}
	assert.EqualText(t, skippedLine(m), "skipped: 1 generated file")

	m.Skipped = append(m.Skipped, "/src/b.pb.go")
	assert.EqualText(t, skippedLine(m), "skipped: 2 generated files")
}

func TestDiffSkipped(t *testing.T) {
	skipped := []string{"/src/proto/foo.pb.go", "/src/pkg/bar.pb.go"}
	diff := unidiff.Parse([]byte("+++ b/pkg/bar.pb.go\n@@ -4 +4 @@\n"))

	assert.EqualText(t, strings.Join(diffSkipped(options{}, skipped), " "), "/src/proto/foo.pb.go /src/pkg/bar.pb.go")
	assert.EqualText(t, strings.Join(diffSkipped(options{diff: &diff, diffRoot: "/src"}, skipped), " "), "/src/pkg/bar.pb.go")
	assert.EqualText(t, strings.Join(diffSkipped(options{diff: &diff, diffRoot: "src"}, skipped), " "), "")
}

func TestFileLines(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p/b.go", Line: 1, Compiled: true},
			{ID: 2, Path: "/src/p/a.go", Line: 1, Compiled: true},
			{ID: 3, Path: "/src/p/a.go", Line: 2, Compiled: true},
			{ID: 4, Path: "/src/p/a.go", Line: 3, Compiled: true},
			{ID: 5, Path: "/src/p/c.go", Line: 1, Compiled: true},
			{ID: 6, Path: "/src/p/c.go", Line: 2, Compiled: true},
			{ID: 7, Path: "/src/p/c.go", Line: 3},
			{ID: 8, Path: "/src/p/c.go", Line: 4, Compiled: true},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Killed},
			{MutantID: 2, TestID: 1, Status: killmatrix.Killed},
			{MutantID: 3, TestID: 1, Status: killmatrix.Killed},
			{MutantID: 4, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 5, TestID: 1, Status: killmatrix.Timeout},
			{MutantID: 6, TestID: 1, Status: killmatrix.Survived, Skipped: true},
		},
	}
	assert.EqualText(t, fileLines(m, "/src"), `
		p/a.go 2/3
		p/b.go 1/1
		p/c.go 0/4
	`)
}

func TestFileLinesPathOutsideRoot(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{{ID: 1, Path: "/src/a.go", Line: 1, Compiled: true}},
		Results: []killmatrix.Result{{MutantID: 1, TestID: 1, Status: killmatrix.Killed}},
	}
	// A relative root cannot hold an absolute path: the path shows whole.
	assert.EqualText(t, fileLines(m, "src"), "/src/a.go 1/1")
}

func TestRenderSkippedAndPerFile(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/a.go", Line: 1, Compiled: true},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Killed},
		},
		Skipped: []string{"/src/a.pb.go", "/src/b.pb.go"},
	}
	read := func(path string) ([]byte, error) { return nil, nil }
	took := 1340 * time.Millisecond

	assert.EqualText(t, render(outputReport, m, "/src", read, took, false), `
		1 mutants: 1 killed, 0 survived, 0 not covered, 0 timed out, 0 did not build
		skipped: 2 generated files
		in 1.3s
	`)
	assert.EqualText(t, render(outputReport, m, "/src", read, took, true), `
		1 mutants: 1 killed, 0 survived, 0 not covered, 0 timed out, 0 did not build
		a.go 1/1
		skipped: 2 generated files
		in 1.3s
	`)
}

func TestRenderSkippedOtherOutputs(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/a.go", Line: 1, Col: 4, Operator: mutant.ROR, Original: "b > 0", Mutated: "b >= 0", Compiled: true},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Killed},
		},
		Skipped: []string{"/src/a.pb.go"},
	}
	read := func(path string) ([]byte, error) { return nil, nil }
	took := 1340 * time.Millisecond

	assert.EqualText(t, render(outputReport, m, "/src", read, took, true), `
		1 mutants: 1 killed, 0 survived, 0 not covered, 0 timed out, 0 did not build
		a.go 1/1
		skipped: 1 generated file
		in 1.3s
	`)
	assert.EqualText(t, render(outputJSON, m, "/src", read, took, true), `
		{"file":"a.go","line":1,"col":4,"operator":"ROR","original":"b > 0","mutated":"b >= 0","verdict":"killed"}
	`)
	assert.EqualText(t, render(outputGitHub, m, "/src", read, took, true), `
		1 mutants: 1 killed, 0 survived, 0 not covered, 0 timed out, 0 did not build
		a.go 1/1
		skipped: 1 generated file
		in 1.3s
	`)
}

func TestReportNamesTestsReachingASurvivor(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p.go", Line: 2, Col: 3, Operator: mutant.ROR, Original: "a > b", Mutated: "a >= b", Compiled: true},
			{ID: 2, Path: "/src/p.go", Line: 3, Col: 3, Operator: mutant.ROR, Original: "a < b", Mutated: "a <= b", Compiled: true},
		},
		Tests: []killmatrix.Test{{ID: 1, Name: "TestA"}, {ID: 2, Name: "TestB"}, {ID: 3, Name: "TestC"}, {ID: 4, Name: "TestD"}},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 2, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 3, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 4, Status: killmatrix.Survived},
			{MutantID: 2, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 2, TestID: 2, Status: killmatrix.Survived, Skipped: true},
		},
	}
	read := func(string) ([]byte, error) { return []byte("package p\nx a > b\ny a < b\n"), nil }
	assert.EqualText(t, report(m, "/src", read), `
		survived  p.go:2  ROR  (4 tests pass with it: TestA, TestB, TestC, +1 more)
		  -x a > b
		  +x a >= b

		survived  p.go:3  ROR  (1 test passes with it: TestA)
		  -y a < b
		  +y a <= b

		2 mutants: 0 killed, 2 survived, 0 not covered, 0 timed out, 0 did not build
	`)
}

func TestReportGroupsSubtestsOfOneTable(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p.go", Line: 2, Col: 3, Operator: mutant.ROR, Original: "a > b", Mutated: "a >= b", Compiled: true},
		},
		Tests: []killmatrix.Test{
			{ID: 1, Name: "TestCommands/up_feat-a"},
			{ID: 2, Name: "TestCommands/run_feat-a_agy"},
			{ID: 3, Name: "TestBadUsageShowsHelp/no_args"},
			{ID: 4, Name: "TestCommands/down"},
			{ID: 5, Name: "TestPlain"},
			{ID: 6, Name: "TestOther/a"},
			{ID: 7, Name: "TestOther/b"},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 2, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 3, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 4, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 5, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 6, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 7, Status: killmatrix.Survived},
		},
	}
	read := func(string) ([]byte, error) { return []byte("package p\nx a > b\n"), nil }
	assert.EqualText(t, report(m, "/src", read), `
		survived  p.go:2  ROR  (7 tests pass with it: TestCommands (3 cases), TestBadUsageShowsHelp (1 case), TestPlain, +1 more)
		  -x a > b
		  +x a >= b

		1 mutants: 0 killed, 1 survived, 0 not covered, 0 timed out, 0 did not build
	`)
}

func TestReportNamesOnlyTestsThatPassed(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p.go", Line: 2, Col: 3, Operator: mutant.ROR, Original: "a > b", Mutated: "a >= b", Compiled: true},
		},
		Tests: []killmatrix.Test{{ID: 1, Name: "TestA"}, {ID: 2, Name: "TestFlaky"}},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 2, Status: killmatrix.FlakyKill},
		},
	}
	read := func(string) ([]byte, error) { return []byte("package p\nx a > b\n"), nil }
	assert.EqualText(t, report(m, "/src", read), `
		survived  p.go:2  ROR  (1 test passes with it: TestA)
		  -x a > b
		  +x a >= b

		1 mutants: 0 killed, 1 survived, 0 not covered, 0 timed out, 0 did not build
	`)
}

func TestChooseReturnsIgnoredLines(t *testing.T) {
	ms := []mutant.Mutant{
		at(3, "a", ""),
		{Pos: token.Position{Line: 7}, Mutated: "b", Arid: "alel:ignore", IgnoreReason: "same result"},
		{Pos: token.Position{Line: 7}, Mutated: "c", Arid: "alel:ignore", IgnoreReason: "same result"},
		arid(10, "h"),
	}
	keep, ignored := choose(options{}, "/src/p.go", ms)
	assert.EqualText(t, fmt.Sprint(keep, ignored), "[0] [1 2]")

	// -arid runs them, so nothing is left out.
	keep, ignored = choose(options{arid: true}, "/src/p.go", ms)
	assert.EqualText(t, fmt.Sprint(keep, ignored), "[0 1 2 3] []")

	// A line outside the diff is not this run's to report.
	diff := unidiff.Parse([]byte("+++ b/p.go\n@@ -3 +3 @@\n"))
	keep, ignored = choose(options{diff: &diff, diffRoot: "/src"}, "/src/p.go", ms)
	assert.EqualText(t, fmt.Sprint(keep, ignored), "[0] []")
}

func TestRenderIgnored(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/a.go", Line: 1, Col: 4, Operator: mutant.ROR, Original: "b > 0", Mutated: "b >= 0", Compiled: true},
		},
		Results: []killmatrix.Result{{MutantID: 1, TestID: 1, Status: killmatrix.Killed}},
		Ignored: []killmatrix.Ignored{
			{Path: "/src/a.go", Line: 12},
			{Path: "/src/b.go", Line: 9, Reason: "fast path: same result"},
		},
	}
	read := func(path string) ([]byte, error) { return nil, nil }
	took := time.Second

	assert.EqualText(t, render(outputReport, m, "/src", read, took, false), `
		1 mutants: 1 killed, 0 survived, 0 not covered, 0 timed out, 0 did not build
		2 ignored (-v lists them)
		in 1s
	`)
	assert.EqualText(t, render(outputReport, m, "/src", read, took, true), `
		1 mutants: 1 killed, 0 survived, 0 not covered, 0 timed out, 0 did not build
		a.go 1/1
		ignored  a.go:12  (no reason given)
		ignored  b.go:9  fast path: same result
		2 ignored
		in 1s
	`)
	assert.EqualText(t, render(outputJSON, m, "/src", read, took, true), `
		{"file":"a.go","line":1,"col":4,"operator":"ROR","original":"b > 0","mutated":"b >= 0","verdict":"killed"}
	`)
}

func TestIgnoredLinesPathOutsideRoot(t *testing.T) {
	m := &killmatrix.Matrix{Ignored: []killmatrix.Ignored{{Path: "/src/a.go", Line: 1, Reason: "r"}}}
	assert.EqualText(t, ignoredLines(m, "relative"), "ignored  /src/a.go:1  r\n")
}

// A comparison with the smallest value turns the condition into a constant.
// The line shows >= "" or < 0, which takes a moment to read as always true
// or always false. The note sits before the test names, which can run
// long, and speaks of the comparison: it may be one part of a larger
// condition.
func TestReportSaysWhenASurvivorMakesAComparisonConstant(t *testing.T) {
	src := "package p\n\nfunc label(name string, n uint) string {\n\tif name != \"\" {\n\t\treturn name\n\t}\n\tif n > 0 {\n\t\treturn \"many\"\n\t}\n\treturn \"\"\n}\n"
	m := &killmatrix.Matrix{
		Tests: []killmatrix.Test{{ID: 1, Name: "TestLabel"}},
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p.go", Line: 4, Col: 12, Operator: mutant.ROR, Original: `name != ""`, Mutated: `name >= ""`, Always: "true", Compiled: true},
			{ID: 2, Path: "/src/p.go", Line: 7, Col: 7, Operator: mutant.ROR, Original: "n > 0", Mutated: "n < 0", Always: "false", Compiled: true},
			{ID: 3, Path: "/src/p.go", Line: 7, Col: 7, Operator: mutant.ROR, Original: "n > 0", Mutated: "n <= 0", Compiled: true},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 2, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 3, TestID: 1, Status: killmatrix.Survived},
		},
	}
	read := func(path string) ([]byte, error) { return []byte(src), nil }
	assert.EqualText(t, report(m, "/src", read), `
		survived  p.go:4  ROR  (comparison always true)  (1 test passes with it: TestLabel)
		  -	if name != "" {
		  +	if name >= "" {

		survived  p.go:7  ROR  (comparison always false)  (1 test passes with it: TestLabel)
		  -	if n > 0 {
		  +	if n < 0 {

		survived  p.go:7  ROR  (1 test passes with it: TestLabel)
		  -	if n > 0 {
		  +	if n <= 0 {

		3 mutants: 0 killed, 3 survived, 0 not covered, 0 timed out, 0 did not build
	`)
	assert.EqualText(t, reportGitHub(m, "/src"), `
		::warning file=p.go,line=4,col=12,title=survived (ROR)::name != "" -> name >= "" (comparison always true)
		::warning file=p.go,line=7,col=7,title=survived (ROR)::n > 0 -> n < 0 (comparison always false)
		::warning file=p.go,line=7,col=7,title=survived (ROR)::n > 0 -> n <= 0
	`)
}

// A survivor in the body of `if err != nil { return }` is not a sign of
// redundant code. The note tells the reader which test it needs: one that
// makes the call fail.
func TestReportSaysWhenASurvivorIsOnAnErrorPath(t *testing.T) {
	src := "package p\n\nimport \"os\"\n\nfunc load(name string) ([]byte, error) {\n\tdata, err := os.ReadFile(name)\n\tif err != nil {\n\t\treturn nil, err\n\t}\n\treturn data, nil\n}\n"
	m := &killmatrix.Matrix{
		Tests: []killmatrix.Test{{ID: 1, Name: "TestLoad"}},
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p.go", Line: 8, Col: 15, Operator: mutant.ERR, Original: "return nil, err", Mutated: "return nil, nil", ErrorPath: true, Compiled: true},
			{ID: 2, Path: "/src/p.go", Line: 10, Col: 9, Operator: mutant.ERR, Original: "return data, nil", Mutated: "return nil, nil", Compiled: true},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 2, TestID: 1, Status: killmatrix.Survived},
		},
	}
	read := func(path string) ([]byte, error) { return []byte(src), nil }
	assert.EqualText(t, report(m, "/src", read), `
		survived  p.go:8  ERR  (error path: needs a test where the call fails)  (1 test passes with it: TestLoad)
		  -		return nil, err
		  +		return nil, nil

		survived  p.go:10  ERR  (1 test passes with it: TestLoad)
		  -	return data, nil
		  +	return nil, nil

		2 mutants: 0 killed, 2 survived, 0 not covered, 0 timed out, 0 did not build
	`)
	assert.EqualText(t, reportGitHub(m, "/src"), `
		::warning file=p.go,line=8,col=15,title=survived (ERR)::return nil, err -> return nil, nil (error path: needs a test where the call fails)
		::warning file=p.go,line=10,col=9,title=survived (ERR)::return data, nil -> return nil, nil
	`)
}

// Only a survivor gets the note: a mutant no test runs or none failed in
// time says something else.
func TestReportKeepsTheConstantNoteToSurvivors(t *testing.T) {
	src := "package p\n\nfunc f(s string) bool {\n\treturn s != \"\"\n}\n"
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p.go", Line: 4, Col: 11, Operator: mutant.ROR, Original: `s != ""`, Mutated: `s >= ""`, Always: "true", Compiled: true},
			{ID: 2, Path: "/src/p.go", Line: 4, Col: 11, Operator: mutant.ROR, Original: `s != ""`, Mutated: `s < ""`, Always: "false", Compiled: true},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Timeout},
		},
	}
	read := func(path string) ([]byte, error) { return []byte(src), nil }
	assert.EqualText(t, report(m, "/src", read), `
		not covered  p.go:4  ROR  (no test runs this function)
		  -	return s != ""
		  +	return s < ""

		timeout  p.go:4  ROR  (no test failed in time; -strict passes it)
		  -	return s != ""
		  +	return s >= ""

		2 mutants: 0 killed, 0 survived, 1 not covered, 1 timed out, 0 did not build
	`)
}

func TestReportTimeoutBudget(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/a.go", Line: 4, Col: 6, Operator: mutant.ROR, Original: "b > 0", Mutated: "b >= 0", Compiled: true},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Timeout},
		},
		TimeoutBudget: 30 * time.Second,
		Unrechecked:   1,
	}
	lines := "package a\n\nfunc f(b int) bool {\n\treturn b > 0\n}\n"
	got := report(m, "/src", func(string) ([]byte, error) { return []byte(lines), nil })
	assert.EqualText(t, got, `
		timeout  a.go:4  ROR  (no test failed in time; -strict passes it)
		  -b > 0
		  +b >= 0

		1 mutants: 0 killed, 0 survived, 0 not covered, 1 timed out, 0 did not build
		timeout budget 30s spent: 1 timeout was not run again. Raise -timeout-budget to check it.
	`)
}

func TestReportTimeoutBudgetPlural(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/a.go", Line: 4, Col: 6, Operator: mutant.ROR, Original: "b > 0", Mutated: "b >= 0", Compiled: true},
		},
		Results:       []killmatrix.Result{{MutantID: 1, TestID: 1, Status: killmatrix.Killed}},
		TimeoutBudget: 5 * time.Second,
		Unrechecked:   3,
	}
	got := report(m, "/src", func(string) ([]byte, error) { return nil, nil })
	assert.EqualText(t, got, `
		1 mutants: 1 killed, 0 survived, 0 not covered, 0 timed out, 0 did not build
		timeout budget 5s spent: 3 timeouts were not run again. Raise -timeout-budget to check them.
	`)
}

func TestReportNoTimeoutBudgetLine(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/a.go", Line: 4, Col: 6, Operator: mutant.ROR, Original: "b > 0", Mutated: "b >= 0", Compiled: true},
		},
		Results:       []killmatrix.Result{{MutantID: 1, TestID: 1, Status: killmatrix.Killed}},
		TimeoutBudget: 5 * time.Second,
	}
	got := report(m, "/src", func(string) ([]byte, error) { return nil, nil })
	assert.EqualText(t, got, `
		1 mutants: 1 killed, 0 survived, 0 not covered, 0 timed out, 0 did not build
	`)
}
