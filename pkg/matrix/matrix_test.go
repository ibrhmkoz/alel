package matrix_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/matrix"
)

// show prints each mutant's verdict, pass count and the tests that passed.
func show(m *matrix.Matrix) string {
	verdicts, passed, passedBy := m.Verdicts(), m.Passed(), m.PassedBy()
	var b strings.Builder
	for _, mu := range m.Mutants {
		fmt.Fprintf(&b, "M%d %s, %d pass %v\n", mu.ID, verdicts[mu.ID], passed[mu.ID], passedBy[mu.ID])
	}
	return b.String()
}

type printer string

func (p printer) String() string { return string(p) }

func TestVerdictsFollowFromResults(t *testing.T) {
	t.Parallel()
	m := &matrix.Matrix{
		Mutants: []matrix.Mutant{
			{ID: 1, Compiled: true},  // no result at all
			{ID: 2},                  // did not build
			{ID: 3, Compiled: true},  // every test skipped
			{ID: 4, Compiled: true},  // one test passed
			{ID: 5, Compiled: true},  // timed out
			{ID: 6, Compiled: true},  // killed
			{ID: 7, Compiled: true},  // timed out, then killed by another test
			{ID: 8, Compiled: true},  // killed, then another test timed out
			{ID: 9, Compiled: true},  // only a flaky kill: no test killed it
			{ID: 10, Compiled: true}, // timed out, then another test passed
		},
		Tests: []matrix.Test{{ID: 1, Name: "TestA"}, {ID: 2, Name: "TestB"}},
		Results: []matrix.Result{
			{MutantID: 3, TestID: 1, Status: matrix.Survived, Skipped: true},
			{MutantID: 4, TestID: 1, Status: matrix.Survived},
			{MutantID: 5, TestID: 1, Status: matrix.Timeout},
			{MutantID: 6, TestID: 1, Status: matrix.Killed},
			{MutantID: 7, TestID: 1, Status: matrix.Timeout},
			{MutantID: 7, TestID: 2, Status: matrix.Killed},
			{MutantID: 8, TestID: 1, Status: matrix.Killed},
			{MutantID: 8, TestID: 2, Status: matrix.Timeout},
			{MutantID: 9, TestID: 1, Status: matrix.FlakyKill},
			{MutantID: 10, TestID: 1, Status: matrix.Timeout},
			{MutantID: 10, TestID: 2, Status: matrix.Survived},
		},
	}
	assert.Prints(t, printer(show(m)), `
		M1 not covered, 0 pass []
		M2 build error, 0 pass []
		M3 not covered, 0 pass []
		M4 survived, 1 pass [TestA]
		M5 timeout, 0 pass []
		M6 killed, 0 pass []
		M7 killed, 0 pass []
		M8 killed, 0 pass []
		M9 survived, 0 pass []
		M10 timeout, 1 pass [TestB]
	`)
}

func TestSurvivorAfterASkippedTestIsSurvived(t *testing.T) {
	t.Parallel()
	m := &matrix.Matrix{
		Mutants: []matrix.Mutant{{ID: 1, Compiled: true}},
		Tests:   []matrix.Test{{ID: 1, Name: "TestA"}, {ID: 2, Name: "TestB"}},
		Results: []matrix.Result{
			{MutantID: 1, TestID: 1, Status: matrix.Survived, Skipped: true},
			{MutantID: 1, TestID: 2, Status: matrix.Survived},
		},
	}
	assert.Prints(t, printer(show(m)), `
		M1 survived, 1 pass [TestB]
	`)
}

// A verdict reused from the cache brings its count and names along, as one
// result with test id 0. Names come in test order after them.
func TestPassedAddsToACachedCount(t *testing.T) {
	t.Parallel()
	m := &matrix.Matrix{
		Mutants: []matrix.Mutant{{ID: 1, Compiled: true, Passed: 2, PassedBy: []string{"TestOld1", "TestOld2"}}},
		Tests:   []matrix.Test{{ID: 1, Name: "TestA"}, {ID: 2, Name: "TestB"}, {ID: 3, Name: "TestC"}},
		Results: []matrix.Result{
			{MutantID: 1, TestID: 3, Status: matrix.Survived},
			{MutantID: 1, TestID: 0, Status: matrix.Survived},
			{MutantID: 1, TestID: 1, Status: matrix.Survived},
			{MutantID: 1, TestID: 2, Status: matrix.Killed},
			// Passed counts it; PassedBy names only tests in the matrix.
			{MutantID: 1, TestID: 9, Status: matrix.Survived},
		},
	}
	assert.Prints(t, printer(show(m)), `
		M1 killed, 5 pass [TestOld1 TestOld2 TestA TestC]
	`)
}

func TestStringDrawsEveryStatusAndTag(t *testing.T) {
	t.Parallel()
	m := &matrix.Matrix{
		Mutants: []matrix.Mutant{
			{ID: 1, Pkg: "p", File: "p.go", Line: 3, Col: 5, Operator: "ROR", Original: "x > 1", Mutated: "x >= 1", Compiled: true, Equivalent: "rule", Always: "true", ErrorPath: true, Arid: "logging"},
			{ID: 2, Pkg: "p", File: "p.go", Line: 7, Col: 2, Operator: "SDL", Original: "n++", Compiled: true},
			{ID: 3, Pkg: "p", File: "p.go", Line: 9, Col: 1, Operator: "COR", Original: "if a {\n\tb()\n}", Mutated: "true\nfalse", Compiled: true},
			{ID: 4, Pkg: "p", File: "p.go", Line: 11, Col: 1, Operator: "ERR", Original: "return err", Mutated: "return nil"},
			{ID: 5, Pkg: "q", File: "q.go", Line: 1, Col: 1, Operator: "AOR", Original: "a + b", Mutated: "a - b", Compiled: true},
		},
		Tests: []matrix.Test{
			{ID: 1, Pkg: "p", Name: "TestA", State: matrix.OK},
			{ID: 2, Pkg: "p", Name: "TestB", State: matrix.Flaky},
			{ID: 3, Pkg: "p", Name: "TestC", State: matrix.OK},
			{ID: 4, Pkg: "p", Name: "TestD", State: matrix.Failing},
			{ID: 5, Pkg: "q", Name: "TestE", State: matrix.OK},
		},
		Results: []matrix.Result{
			{MutantID: 1, TestID: 1, Status: matrix.Killed},
			{MutantID: 1, TestID: 3, Status: matrix.Survived},
			{MutantID: 2, TestID: 1, Status: matrix.Timeout},
			{MutantID: 2, TestID: 3, Status: matrix.FlakyKill},
			{MutantID: 5, TestID: 5, Status: matrix.Killed},
		},
	}
	assert.Prints(t, m, `
		p
		  T1 TestA
		  T2 TestB (flaky)
		  T3 TestC
		  T4 TestD (failing)

		     T1 T3
		  M1 K  .   p.go:3:5 ROR x > 1 → x >= 1 [equivalent: rule] [error path] [always true] [arid: logging]
		  M2 T  F   p.go:7:2 SDL n++ → (deleted)
		  M3        p.go:9:1 COR if a { … → true …
		  M4 B  B   p.go:11:1 ERR return err → return nil

		q
		  T5 TestE

		     T5
		  M5 K   q.go:1:1 AOR a + b → a - b
	`)
}

func TestStringSeparatesPackagesWithABlankLine(t *testing.T) {
	t.Parallel()
	m := &matrix.Matrix{Tests: []matrix.Test{
		{ID: 1, Pkg: "p", Name: "TestA", State: matrix.OK},
		{ID: 2, Pkg: "q", Name: "TestB", State: matrix.OK},
	}}
	if got, want := m.String(), "p\n  T1 TestA\n\nq\n  T2 TestB\n"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

// A mutant with a Verdict has its outcome without any result: it comes from
// a run whose tests the matrix does not hold.
func TestVerdictOfAMutantNeedsNoResult(t *testing.T) {
	t.Parallel()
	m := &matrix.Matrix{
		Mutants: []matrix.Mutant{
			{ID: 1, Compiled: true, Verdict: matrix.VerdictKilled},
			{ID: 2, Compiled: true, Verdict: matrix.VerdictSurvived, Passed: 2, PassedBy: []string{"TestA", "TestB"}},
			{ID: 3, Compiled: true, Verdict: matrix.VerdictTimeout},
			{ID: 4, Compiled: true, Verdict: matrix.VerdictNotCovered},
			{ID: 5, Verdict: matrix.VerdictNoBuild},
			{ID: 6, Verdict: matrix.VerdictKilled}, // the Verdict wins over Compiled
		},
	}
	assert.Prints(t, printer(show(m)), `
		M1 killed, 0 pass []
		M2 survived, 2 pass [TestA TestB]
		M3 timeout, 0 pass []
		M4 not covered, 0 pass []
		M5 build error, 0 pass []
		M6 killed, 0 pass []
	`)
}

// Results still fold on top of a Verdict, the way they do on the
// verdict a mutant starts with otherwise.
func TestResultsFoldOnTopOfAVerdict(t *testing.T) {
	t.Parallel()
	m := &matrix.Matrix{
		Mutants: []matrix.Mutant{{ID: 1, Compiled: true, Verdict: matrix.VerdictSurvived, Passed: 1, PassedBy: []string{"TestOld"}}},
		Tests:   []matrix.Test{{ID: 1, Name: "TestA"}},
		Results: []matrix.Result{{MutantID: 1, TestID: 1, Status: matrix.Killed}},
	}
	assert.Prints(t, printer(show(m)), `
		M1 killed, 1 pass [TestOld]
	`)
}
