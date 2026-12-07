package matrix_test

import (
	"reflect"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/matrix"
)

func TestAppendContinuesIds(t *testing.T) {
	t.Parallel()
	first := &matrix.Matrix{
		Mutants: []matrix.Mutant{
			{ID: 1, Pkg: "a", File: "a.go", Line: 3, Col: 5, Operator: "ROR", Original: "x > 1", Mutated: "x >= 1", Compiled: true},
			// Pick left out id 2; the next package must not reuse it.
			{ID: 3, Pkg: "a", File: "a.go", Line: 7, Col: 2, Operator: "SDL", Original: "n++", Compiled: true},
		},
		Tests: []matrix.Test{{ID: 1, Pkg: "a", Name: "TestA", State: matrix.OK}},
		Results: []matrix.Result{
			{MutantID: 1, TestID: 1, Status: matrix.Killed},
			{MutantID: 3, TestID: 1, Status: matrix.Survived},
		},
	}
	second := &matrix.Matrix{
		Mutants: []matrix.Mutant{
			{ID: 1, Pkg: "b", File: "b.go", Line: 4, Col: 9, Operator: "AOR", Original: "a + b", Mutated: "a - b", Compiled: true},
		},
		Tests:   []matrix.Test{{ID: 1, Pkg: "b", Name: "TestB", State: matrix.OK}},
		Results: []matrix.Result{{MutantID: 1, TestID: 1, Status: matrix.Killed}},
	}
	empty := &matrix.Matrix{}

	total := &matrix.Matrix{}
	total.Append(first)
	total.Append(empty)
	total.Append(second)

	assert.Prints(t, total, `
		a
		  T1 TestA

		     T1
		  M1 K   a.go:3:5 ROR x > 1 → x >= 1
		  M3 .   a.go:7:2 SDL n++ → (deleted)

		b
		  T2 TestB

		     T2
		  M4 K   b.go:4:9 AOR a + b → a - b
	`)
}

func TestAppendKeepsOneReasonPerIgnoredLine(t *testing.T) {
	t.Parallel()
	total := &matrix.Matrix{}
	total.Append(&matrix.Matrix{Ignored: []matrix.Ignored{
		{Path: "/p/b.go", Line: 4, Reason: "same line number, other file"},
		{Path: "/p/b.go", Line: 9, Reason: "second file"},
		{Path: "/p/a.go", Line: 4, Reason: "first reason"},
	}})
	total.Append(&matrix.Matrix{Ignored: []matrix.Ignored{
		{Path: "/p/a.go", Line: 4, Reason: "later reason, same line"},
		{Path: "/p/a.go", Line: 2, Reason: "earlier line"},
	}})
	want := []matrix.Ignored{
		{Path: "/p/a.go", Line: 2, Reason: "earlier line"},
		{Path: "/p/a.go", Line: 4, Reason: "first reason"},
		{Path: "/p/b.go", Line: 4, Reason: "same line number, other file"},
		{Path: "/p/b.go", Line: 9, Reason: "second file"},
	}
	if !reflect.DeepEqual(total.Ignored, want) {
		t.Errorf("ignored = %+v, want %+v", total.Ignored, want)
	}
}

func TestAppendSumsCounts(t *testing.T) {
	t.Parallel()
	total := &matrix.Matrix{}
	total.Append(&matrix.Matrix{Candidates: 5, Skipped: []string{"gen_a.go"}})
	total.Append(&matrix.Matrix{Candidates: 2, Skipped: []string{"gen_b.go"}})
	if total.Candidates != 7 {
		t.Errorf("candidates = %d, want 7", total.Candidates)
	}
	if want := []string{"gen_a.go", "gen_b.go"}; !reflect.DeepEqual(total.Skipped, want) {
		t.Errorf("skipped = %v, want %v", total.Skipped, want)
	}
}

func TestAppendNilChangesNothing(t *testing.T) {
	t.Parallel()
	total := &matrix.Matrix{Candidates: 3}
	total.Append(nil)
	if total.Candidates != 3 {
		t.Errorf("candidates = %d, want 3", total.Candidates)
	}
}

func TestStringWithTestsAndNoMutants(t *testing.T) {
	t.Parallel()
	m := &matrix.Matrix{
		Tests: []matrix.Test{{ID: 1, Pkg: "p", Name: "TestA", State: matrix.OK}},
	}
	assert.Prints(t, m, `
		p
		  T1 TestA
	`)
}

// A package whose verdicts came from the cache has no results. Appending it
// after a package that ran tests keeps its counts and names exact.
func TestAppendKeepsAVerdictWithoutResults(t *testing.T) {
	t.Parallel()
	first := &matrix.Matrix{
		Mutants: []matrix.Mutant{{ID: 1, Pkg: "a", File: "a.go", Line: 3, Col: 5, Operator: "ROR", Original: "x > 1", Mutated: "x >= 1", Compiled: true}},
		Tests:   []matrix.Test{{ID: 1, Pkg: "a", Name: "TestA", State: matrix.OK}, {ID: 2, Pkg: "a", Name: "TestA2", State: matrix.OK}},
		Results: []matrix.Result{{MutantID: 1, TestID: 1, Status: matrix.Survived}},
	}
	second := &matrix.Matrix{
		Mutants: []matrix.Mutant{{ID: 1, Pkg: "b", File: "b.go", Line: 4, Col: 9, Operator: "AOR", Original: "a + b", Mutated: "a - b", Compiled: true,
			Verdict: matrix.VerdictSurvived, Passed: 1, PassedBy: []string{"TestB"}}},
	}

	total := &matrix.Matrix{}
	total.Append(first)
	total.Append(second)

	assert.Prints(t, printer(show(total)), `
		M1 survived, 1 pass [TestA]
		M2 survived, 1 pass [TestB]
	`)
}
