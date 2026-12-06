package mutate

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/pkg/assert"
)

// Each verdict, stored and replayed as a cache hit replays it, keeps its
// verdict and pass count: a survivor whose only test failed once (flaky)
// has none.
func TestCacheEntryReplaysVerdictAndPasses(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{{ID: 1, Compiled: true}, {ID: 2, Compiled: true}, {ID: 3, Compiled: true}, {ID: 4, Compiled: true}, {ID: 5, Compiled: true}, {ID: 6}},
		Tests:   []killmatrix.Test{{ID: 1, Name: "TestA"}, {ID: 2, Name: "TestB"}, {ID: 3, Name: "TestC"}},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 2, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 3, Status: killmatrix.Survived, Skipped: true},
			{MutantID: 2, TestID: 1, Status: killmatrix.FlakyKill},
			{MutantID: 3, TestID: 1, Status: killmatrix.Killed},
			{MutantID: 4, TestID: 1, Status: killmatrix.Timeout},
		},
	}
	entry := buildCacheEntry(pkgSnapshot{}, m, nil)
	// Only a kill names its killer: a flaky kill replayed as a kill would hide a survivor.
	if got := entry.Mutants[1].KillerTop; got != "" {
		t.Errorf("flaky kill has killer %q, want none", got)
	}
	if got := entry.Mutants[2].KillerTop; got != "TestA" {
		t.Errorf("kill has killer %q, want TestA", got)
	}
	replayed := &killmatrix.Matrix{}
	for i, cm := range entry.Mutants {
		compiled, rs := cachedResult(m.Mutants[i].ID, cm.Verdict)
		replayed.Mutants = append(replayed.Mutants, killmatrix.Mutant{ID: m.Mutants[i].ID, Compiled: compiled, Passed: cm.Passed, PassedBy: cm.PassedBy})
		replayed.Results = append(replayed.Results, rs...)
	}
	show := func(m *killmatrix.Matrix) string {
		v, p, by := m.Verdicts(), m.Passed(), m.PassedBy()
		var b strings.Builder
		for _, mu := range m.Mutants {
			fmt.Fprintf(&b, "M%d %s, %d pass %v\n", mu.ID, v[mu.ID], p[mu.ID], by[mu.ID])
		}
		return b.String()
	}
	want := `
		M1 survived, 2 pass [TestA TestB]
		M2 survived, 0 pass []
		M3 killed, 0 pass []
		M4 timeout, 0 pass []
		M5 not covered, 0 pass []
		M6 build error, 0 pass []
	`
	assert.EqualText(t, show(m), want)
	assert.EqualText(t, show(replayed), want)
}
