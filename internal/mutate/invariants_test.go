package mutate_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/ibrhmkoz/alel/internal/matrix"
	"github.com/ibrhmkoz/alel/internal/mutate"
)

// checkMatrix fails t where m breaks a rule every matrix keeps, however
// the runner computed it: rows refer to rows that exist, only built mutants
// and tests in the matrix have results, a skipped run never kills, and
// each verdict follows from the results alone.
func checkMatrix(t *testing.T, m *matrix.Matrix) {
	t.Helper()
	for _, err := range matrixErrors(m) {
		t.Error(err)
	}
}

func matrixErrors(m *matrix.Matrix) []error {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	mutants := map[int]matrix.Mutant{}
	// Ids increase; with Pick they skip the candidates left out.
	for i, mu := range m.Mutants {
		if mu.ID < 1 || i > 0 && mu.ID <= m.Mutants[i-1].ID {
			fail("mutant %d has id %d", i+1, mu.ID)
		}
		if mu.Schema && !mu.Compiled {
			fail("M%d ran in a schema binary but did not build", mu.ID)
		}
		if mu.BuildMS < 0 {
			fail("M%d: build_ms %v", mu.ID, mu.BuildMS)
		}
		mutants[mu.ID] = mu
	}
	tests := map[int]matrix.Test{}
	for i, tt := range m.Tests {
		if tt.ID != i+1 {
			fail("test %d has id %d", i+1, tt.ID)
		}
		tests[tt.ID] = tt
	}
	type pair struct{ mutant, test int }
	seen := map[pair]bool{}
	cached, ran := map[int]bool{}, map[int]bool{}
	want := map[int]matrix.Verdict{}
	for _, mu := range m.Mutants {
		want[mu.ID] = matrix.VerdictNotCovered
		if !mu.Compiled {
			want[mu.ID] = matrix.VerdictNoBuild
		}
	}
	rank := map[matrix.Verdict]int{matrix.VerdictNotCovered: 0, matrix.VerdictSurvived: 1, matrix.VerdictTimeout: 2, matrix.VerdictKilled: 3}
	raise := func(id int, v matrix.Verdict) {
		if rank[v] > rank[want[id]] {
			want[id] = v
		}
	}
	for _, res := range m.Results {
		mu, okM := mutants[res.MutantID]
		tt, okT := tests[res.TestID]
		// A verdict reused from the cache comes back as one result with no
		// test: the run that found it is not in this matrix.
		if okM && res.TestID == 0 {
			if res.Skipped || cached[mu.ID] || ran[mu.ID] || !mu.Compiled || verdictOf(res.Status) == "" {
				fail("M%d: cached result %+v: skipped, repeated, beside runs, of no build or of unknown status", mu.ID, res)
			}
			cached[mu.ID] = true
			raise(mu.ID, verdictOf(res.Status))
			continue
		}
		if okM && cached[mu.ID] {
			fail("M%d: runs beside a cached result", mu.ID)
		}
		ran[mu.ID] = true
		if !okM || !okT {
			fail("result for M%d T%d, which do not exist", res.MutantID, res.TestID)
			continue
		}
		at := fmt.Sprintf("M%d T%d", mu.ID, tt.ID)
		switch {
		case !mu.Compiled:
			fail("%s: result for a mutant that did not build", at)
		case tt.State != matrix.OK:
			fail("%s: result for a %s test", at, tt.State)
		case mu.Pkg != tt.Pkg:
			fail("%s: mutant of %s, test of %s", at, mu.Pkg, tt.Pkg)
		case res.Skipped && res.Status != matrix.Survived:
			fail("%s: skipped run is %s", at, res.Status)
		case res.MS < 0:
			fail("%s: ms %v", at, res.MS)
		case seen[pair{mu.ID, tt.ID}]:
			fail("%s: two results", at)
		}
		seen[pair{mu.ID, tt.ID}] = true
		if v := verdictOf(res.Status); v == "" {
			fail("%s: status %q", at, res.Status)
		} else if !res.Skipped {
			raise(mu.ID, v)
		}
	}
	got := m.Verdicts()
	if len(got) != len(m.Mutants) {
		fail("%d verdicts for %d mutants", len(got), len(m.Mutants))
	}
	for _, mu := range m.Mutants {
		if !mu.Compiled {
			want[mu.ID] = matrix.VerdictNoBuild
		}
		if got[mu.ID] != want[mu.ID] {
			fail("M%d: verdict %s, results say %s", mu.ID, got[mu.ID], want[mu.ID])
		}
	}
	return errs
}

func verdictOf(s matrix.Status) matrix.Verdict {
	return map[matrix.Status]matrix.Verdict{
		matrix.Killed:    matrix.VerdictKilled,
		matrix.Timeout:   matrix.VerdictTimeout,
		matrix.Survived:  matrix.VerdictSurvived,
		matrix.FlakyKill: matrix.VerdictSurvived,
	}[s]
}

func TestStoredMatrices(t *testing.T) {
	t.Parallel()
	dirs, err := filepath.Glob("../../docs/data*/*/mutants.ndjson.gz")
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) < 40 {
		t.Fatalf("found %d stored matrices, want at least 40", len(dirs))
	}
	for _, f := range dirs {
		dir := filepath.Dir(f)
		t.Run(filepath.ToSlash(dir[len("../../docs/"):]), func(t *testing.T) {
			t.Parallel()
			m, err := matrix.Read(dir)
			if err != nil {
				t.Fatal(err)
			}
			checkMatrix(t, m)
		})
	}
}

func run(t *testing.T, r mutate.Runner, dir string, patterns ...string) *matrix.Matrix {
	t.Helper()
	m, err := r.Run(t.Context(), dir, patterns...)
	if err != nil {
		t.Fatal(err)
	}
	checkMatrix(t, m)
	return m
}
