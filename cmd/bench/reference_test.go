package main

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/matrix"
)

// refMatrix: module m, package p (at the root) and p/sub. T1 kills M1. T2 kills
// M2 and M3. M4 survives. M5 times out on T1. M6 does not build. M7 and M8
// share a key. M9 and M10 sit in two packages whose directories end alike. In
// the rerun M3 survives. It is not stable.
func refMatrix(rerun bool) *matrix.Matrix {
	mu := func(id int, pkg, file string, line int, compiled bool) matrix.Mutant {
		return matrix.Mutant{ID: id, Pkg: pkg, File: file, Line: line, Col: 1, Operator: "ROR", Original: "a > b", Mutated: "a >= b", Compiled: compiled}
	}
	m := &matrix.Matrix{
		Mutants: []matrix.Mutant{mu(1, "example.com/m", "p.go", 1, true), mu(2, "example.com/m", "p.go", 2, true), mu(3, "example.com/m/sub", "s.go", 3, true), mu(4, "example.com/m/sub", "s.go", 4, true), mu(5, "example.com/m", "p.go", 5, true), mu(6, "example.com/m", "p.go", 6, false), mu(7, "example.com/m", "p.go", 7, true), mu(8, "example.com/m", "p.go", 7, true), mu(9, "example.com/m/a/util", "u.go", 9, true), mu(10, "example.com/m/b/util", "u.go", 9, true)},
		Tests:   []matrix.Test{{ID: 1, Name: "T1", State: matrix.OK}, {ID: 2, Name: "T2", State: matrix.OK}, {ID: 3, Name: "T3", State: matrix.OK}},
	}
	res := func(mid, tid int, s matrix.Status) {
		m.Results = append(m.Results, matrix.Result{MutantID: mid, TestID: tid, Status: s})
	}
	res(1, 1, matrix.Killed)
	res(1, 2, matrix.Survived)
	res(2, 2, matrix.Killed)
	res(3, 2, matrix.Killed)
	res(4, 1, matrix.Survived)
	res(4, 3, matrix.Survived)
	res(5, 1, matrix.Timeout)
	res(9, 1, matrix.Killed)
	res(10, 1, matrix.Survived)
	if rerun {
		m.Results[3].Status = matrix.Survived
	}
	return m
}

func reported(line int, file, v string) verdict {
	return verdict{File: file, Line: line, Col: 1, Operator: "ROR", Original: "a > b", Mutated: "a >= b", Verdict: v}
}

func TestGrade(t *testing.T) {
	ref := newReference("example.com/m", refMatrix(false), refMatrix(true))
	grade := func(vs ...verdict) string {
		s := ref.grade("m", vs, 5)
		return fmt.Sprintf("reported %d unknown %d stable %d ref_stable %d gaps %d/%d hidden %d false %d timeout %d build %d",
			s.Reported, s.Unknown, s.Stable, s.RefStable, s.FoundGaps, s.RefGaps, s.Hidden, s.False, s.Timeout, s.Build)
	}
	assert.EqualText(t, grade(
		reported(1, "p.go", "killed"),
		reported(2, "p.go", "killed"),
		reported(3, "sub/s.go", "survived"), // unstable: not counted
		reported(4, "sub/s.go", "not covered"),
		reported(5, "p.go", "timeout"),
	), "reported 5 unknown 0 stable 4 ref_stable 6 gaps 1/2 hidden 0 false 0 timeout 0 build 0")
	assert.EqualText(t, grade(
		reported(1, "p.go", "survived"),       // false gap
		reported(2, "p.go", "timeout"),        // kill read as a timeout
		reported(4, "sub/s.go", "killed"),     // hidden gap
		reported(5, "p.go", "build error"),    // build regression on timeout
		reported(9, "p.go", "killed"),         // not in the reference
		reported(4, "other/s.go", "survived"), // another package
		reported(6, "p.go", "build error"),    // also failed to build in ref
		reported(7, "p.go", "killed"),         // ambiguous key in ref
	), "reported 8 unknown 4 stable 4 ref_stable 6 gaps 0/2 hidden 1 false 1 timeout 1 build 1")
	// Reporting a reference gap as a build error hides the gap and counts toward Hidden.
	assert.EqualText(t, grade(
		reported(4, "sub/s.go", "build error"),
	), "reported 1 unknown 0 stable 1 ref_stable 6 gaps 0/2 hidden 1 false 0 timeout 0 build 0")
	// Packages are told apart by their whole directory. A mutant reported twice
	// counts once. A verdict the mutant tool does not define hides a gap.
	assert.EqualText(t, grade(
		reported(9, "a/util/u.go", "killed"),
		reported(9, "b/util/u.go", "survived"),
		reported(9, "b/util/u.go", "survived"),
		reported(1, "p.go", "dead"),
	), "reported 4 unknown 1 stable 3 ref_stable 6 gaps 1/2 hidden 1 false 0 timeout 0 build 0")
	// A kill where the reference timed out is no error.
	assert.EqualText(t, grade(reported(5, "p.go", "killed")),
		"reported 1 unknown 0 stable 1 ref_stable 6 gaps 0/2 hidden 0 false 0 timeout 0 build 0")
	// T2 kills M2 while M1 survives on T2, leaving D below 1.
	if got := ref.grade("m", []verdict{reported(2, "p.go", "killed")}, 5).D; got >= 1 {
		t.Errorf("D on M2 alone = %v, want < 1", got)
	}
}

func TestGradeOrder(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	m := &matrix.Matrix{}
	for id := 1; id <= 8; id++ {
		m.Tests = append(m.Tests, matrix.Test{ID: id, Name: fmt.Sprint("T", id), State: matrix.OK})
	}
	var vs []verdict
	for id := 1; id <= 40; id++ {
		m.Mutants = append(m.Mutants, matrix.Mutant{ID: id, Pkg: "example.com/m", File: "p.go", Line: id, Col: 1, Operator: "ROR", Original: "a > b", Mutated: "a >= b", Compiled: true})
		for test := 1; test <= 8; test++ {
			if r.IntN(4) == 0 {
				m.Results = append(m.Results, matrix.Result{MutantID: id, TestID: test, Status: matrix.Killed})
			}
		}
		if id%2 == 0 {
			vs = append(vs, reported(id, "p.go", "killed"))
		}
	}
	ref := newReference("example.com/m", m, nil)
	forward := ref.grade("m", vs, 3).D
	assert.EqualText(t, fmt.Sprintf("%.4f", forward), "0.9198")
	slices.Reverse(vs)
	if backward := ref.grade("m", vs, 3).D; backward != forward {
		t.Errorf("D %v forward, %v backward", forward, backward)
	}
}

func TestWorse(t *testing.T) {
	a := grade{D: 0.9, FoundGaps: 2, False: 1}
	for _, c := range []struct {
		b    grade
		want bool
	}{
		{grade{D: 0.9, FoundGaps: 1, False: 0}, true},
		{grade{D: 0.9, FoundGaps: 3, False: 5}, false},
		{grade{D: 0.9, FoundGaps: 2, False: 2}, true},
		{grade{D: 0.8, FoundGaps: 2, False: 1}, true},
		{grade{D: 0.9, FoundGaps: 2, False: 1}, false},
		{grade{D: 0.95, FoundGaps: 2, False: 1}, false},
		{grade{D: 0.1, FoundGaps: 2, False: 0}, false},
		{grade{D: 0.9, FoundGaps: 2, Hidden: 1}, true},
		{grade{D: 0.9, FoundGaps: 2, Build: 2}, true},
		{grade{D: 0.9, FoundGaps: 2, Timeout: 5}, true},
		{grade{D: 0.9, FoundGaps: 2, Timeout: 3}, false},
	} {
		if got := c.b.worse(a); got != c.want {
			t.Errorf("%+v worse than %+v: %v", c.b, a, got)
		}
	}
}

func TestCounter(t *testing.T) {
	// Rows are what the reference says. Columns are what the build says.
	names := map[kind]string{unknown: "unknown", noBuild: "build", dead: "killed", hung: "timeout", gap: "gap"}
	var s grade
	counts := map[*int]string{&s.Hidden: "hidden", &s.False: "false", &s.Timeout: "timeout", &s.Build: "build"}
	var b strings.Builder
	fmt.Fprintf(&b, "%-8s", "")
	for _, got := range []kind{unknown, noBuild, dead, hung, gap} {
		fmt.Fprintf(&b, "%-8s", names[got])
	}
	b.WriteString("\n")
	for _, want := range []kind{dead, hung, gap} {
		fmt.Fprintf(&b, "%-8s", names[want])
		for _, got := range []kind{unknown, noBuild, dead, hung, gap} {
			fmt.Fprintf(&b, "%-8s", cmp.Or(counts[s.counter(want, got)], "-"))
		}
		b.WriteString("\n")
	}
	assert.EqualText(t, b.String(), `
		        unknown build   killed  timeout gap
		killed  hidden  build   -       timeout false
		timeout hidden  build   -       -       false
		gap     hidden  hidden  hidden  hidden  -
	`)
}

func TestReferenceCountsOnlyReportedKillsTowardD(t *testing.T) {
	m := &matrix.Matrix{
		Mutants: []matrix.Mutant{
			{ID: 1, Pkg: "example.com/m", File: "p.go", Line: 1, Col: 1, Operator: "ROR", Original: "a > b", Mutated: "a >= b", Compiled: true},
			{ID: 5, Pkg: "example.com/m", File: "p.go", Line: 1, Col: 5, Operator: "ROR", Original: "x > y", Mutated: "x >= y", Compiled: true},
			{ID: 2, Pkg: "example.com/m", File: "p.go", Line: 2, Col: 1, Operator: "ROR", Original: "a > b", Mutated: "a >= b", Compiled: true},
			{ID: 3, Pkg: "example.com/m", File: "p.go", Line: 3, Col: 1, Operator: "ROR", Original: "a > b", Mutated: "a >= b", Compiled: true},
			{ID: 4, Pkg: "example.com/m", File: "p.go", Line: 3, Col: 5, Operator: "ROR", Original: "c > d", Mutated: "c >= d", Compiled: true},
		},
		Tests: []matrix.Test{
			{ID: 1, Name: "T1", State: matrix.OK},
			{ID: 2, Name: "T2", State: matrix.OK},
		},
		Results: []matrix.Result{
			{MutantID: 1, TestID: 1, Status: matrix.Killed},
			{MutantID: 1, TestID: 2, Status: matrix.Survived},
			{MutantID: 2, TestID: 2, Status: matrix.Killed},
			{MutantID: 3, TestID: 1, Status: matrix.Survived},
			{MutantID: 4, TestID: 1, Status: matrix.Survived},
		},
	}
	ref := newReference("example.com/m", m, nil)
	if got := ref.grade("m", []verdict{reported(1, "p.go", "killed")}, 5).D; math.Abs(got-0.5) > 1e-12 {
		t.Errorf("D = %v, want 0.5 (only T1 kills M1, leaving M2 alive)", got)
	}
	// Skipping the slow test and reporting timeout, survived, or build error gets 0 D credit.
	for _, nonKill := range []string{"survived", "not covered", "timeout", "build error"} {
		if got := ref.grade("m", []verdict{reported(1, "p.go", nonKill)}, 5).D; got != 0 {
			t.Errorf("verdict %q earned D = %v, want 0", nonKill, got)
		}
	}
	// Reporting two gap mutants on the same pure-gap line 3 counts FoundGaps once.
	g1 := reported(3, "p.go", "survived")
	g2 := verdict{File: "p.go", Line: 3, Col: 5, Operator: "ROR", Original: "c > d", Mutated: "c >= d", Verdict: "not covered"}
	if s := ref.grade("m", []verdict{g1, g2}, 1); s.RefGaps != 1 || s.FoundGaps != 1 {
		t.Errorf("same-line pure gaps: FoundGaps=%d RefGaps=%d, want 1/1", s.FoundGaps, s.RefGaps)
	}
}
