package verdictcache_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/internal/verdictcache"
	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/fingerprint"
)

type printer string

func (p printer) String() string { return string(p) }

func show(m *killmatrix.Matrix) printer {
	verdicts, passed, passedBy := m.Verdicts(), m.Passed(), m.PassedBy()
	var b strings.Builder
	for _, mu := range m.Mutants {
		fmt.Fprintf(&b, "M%d %s, %d pass %v\n", mu.ID, verdicts[mu.ID], passed[mu.ID], passedBy[mu.ID])
	}
	return printer(b.String())
}

func mutants() []killmatrix.Mutant {
	return []killmatrix.Mutant{
		{ID: 1, File: "p.go", Line: 3, Col: 5, Operator: "ROR", Original: "a > b", Mutated: "a >= b", Compiled: true},
		{ID: 2, File: "p.go", Line: 4, Col: 5, Operator: "ROR", Original: "a > c", Mutated: "a >= c", Compiled: true},
		{ID: 3, File: "p.go", Line: 5, Col: 5, Operator: "ROR", Original: "a > d", Mutated: "a >= d", Compiled: true},
		{ID: 4, File: "p.go", Line: 6, Col: 5, Operator: "ROR", Original: "a > e", Mutated: "a >= e", Compiled: true},
		{ID: 5, File: "p.go", Line: 7, Col: 5, Operator: "ROR", Original: "a > f", Mutated: "a >= f", Compiled: true},
		{ID: 6, File: "p.go", Line: 8, Col: 5, Operator: "ROR", Original: "a > g", Mutated: "a >= g"},
	}
}

// A matrix of every verdict: M1 survives with two passing tests, M2 only
// had a flaky kill, M3 is killed by TestA, M4 timed out, M5 no test reached,
// M6 did not build.
func matrix() *killmatrix.Matrix {
	return &killmatrix.Matrix{
		Mutants: mutants(),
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
}

func prints(testA string) fingerprint.Print {
	return fingerprint.Print{Shared: "prod", Tests: map[string]string{"TestA": testA, "TestB": "b1", "TestC": "c1"}}
}

func TestExactHitReplaysEachVerdictAndPassCount(t *testing.T) {
	t.Parallel()
	store := verdictcache.Store{Dir: t.TempDir()}
	m := matrix()
	snap := verdictcache.NewSnapshot("fast", prints("a1"), m.Mutants)
	store.Save("p", store.Plan("p", snap), m)

	plan := store.Plan("p", snap)
	if !plan.Exact() {
		t.Fatal("same snapshot is not an exact hit")
	}
	replayed := &killmatrix.Matrix{}
	for _, mu := range mutants() {
		mu.Compiled = false
		if !plan.Holds(mu) {
			t.Fatalf("plan does not hold M%d", mu.ID)
		}
		results := plan.Replay(&mu)
		replayed.Mutants = append(replayed.Mutants, mu)
		replayed.Results = append(replayed.Results, results...)
	}
	want := `
		M1 survived, 2 pass [TestA TestB]
		M2 survived, 0 pass []
		M3 killed, 0 pass []
		M4 timeout, 0 pass []
		M5 not covered, 0 pass []
		M6 build error, 0 pass []
	`
	assert.Prints(t, show(m), want)
	assert.Prints(t, show(replayed), want)
}

func TestReuseKeepsKillsWhoseTestDidNotChange(t *testing.T) {
	t.Parallel()
	store := verdictcache.Store{Dir: t.TempDir()}
	m := matrix()
	store.Save("p", store.Plan("p", verdictcache.NewSnapshot("fast", prints("a1"), m.Mutants)), m)

	// TestA changed, TestB and TestC did not.
	plan := store.Plan("p", verdictcache.NewSnapshot("fast", prints("a2"), m.Mutants))
	if plan.Exact() {
		t.Fatal("a changed test is an exact hit")
	}
	killed := mutants()[2]
	if _, ok := plan.Reuse(&killed); ok {
		t.Error("the kill of a changed test was reused")
	}

	// Only a test that the kill does not name changed.
	plan = store.Plan("p", verdictcache.NewSnapshot("fast", fingerprint.Print{Shared: "prod", Tests: map[string]string{"TestA": "a1", "TestB": "b2", "TestC": "c1"}}, m.Mutants))
	killed = mutants()[2]
	killed.Compiled = false
	results, ok := plan.Reuse(&killed)
	if !ok || !killed.Compiled || len(results) != 1 || results[0].Status != killmatrix.Killed || results[0].MutantID != 3 {
		t.Errorf("Reuse = %+v, %v, compiled %v; want one kill of M3", results, ok, killed.Compiled)
	}
	for _, i := range []int{0, 1, 3, 4, 5} {
		mu := mutants()[i]
		if _, ok := plan.Reuse(&mu); ok {
			t.Errorf("M%d is not a kill and was reused", mu.ID)
		}
	}
}

func TestReusedKillsAreSavedWithTheirKiller(t *testing.T) {
	t.Parallel()
	store := verdictcache.Store{Dir: t.TempDir()}
	m := matrix()
	store.Save("p", store.Plan("p", verdictcache.NewSnapshot("fast", prints("a1"), m.Mutants)), m)

	// The next run takes M3's kill from the cache: its result has no test.
	snap := verdictcache.NewSnapshot("fast", fingerprint.Print{Shared: "prod", Tests: map[string]string{"TestA": "a1", "TestB": "b2", "TestC": "c1"}}, m.Mutants)
	plan := store.Plan("p", snap)
	killed := mutants()[2]
	results, ok := plan.Reuse(&killed)
	if !ok {
		t.Fatal("setup: the kill of an unchanged test was not reused")
	}
	next := &killmatrix.Matrix{Mutants: []killmatrix.Mutant{killed}, Results: results}
	store.Save("p", plan, next)

	// A third run, with the same tests as the second, reuses it again.
	plan = store.Plan("p", snap)
	if !plan.Exact() {
		t.Fatal("the saved snapshot is not an exact hit")
	}
	plan = store.Plan("p", verdictcache.NewSnapshot("fast", fingerprint.Print{Shared: "prod", Tests: map[string]string{"TestA": "a1", "TestB": "b3", "TestC": "c1"}}, m.Mutants))
	again := mutants()[2]
	if _, ok := plan.Reuse(&again); !ok {
		t.Error("a reused kill lost its killer when saved")
	}
}

func TestSettingsAndProductionCodeInvalidate(t *testing.T) {
	t.Parallel()
	store := verdictcache.Store{Dir: t.TempDir()}
	m := matrix()
	store.Save("p", store.Plan("p", verdictcache.NewSnapshot("fast", prints("a1"), m.Mutants)), m)

	other := fingerprint.Print{Shared: "prod2", Tests: prints("a1").Tests}
	for name, snap := range map[string]verdictcache.Snapshot{
		"settings":   verdictcache.NewSnapshot("slow", prints("a1"), m.Mutants),
		"production": verdictcache.NewSnapshot("fast", other, m.Mutants),
	} {
		plan := store.Plan("p", snap)
		killed := mutants()[2]
		if _, ok := plan.Reuse(&killed); plan.Exact() || ok {
			t.Errorf("a change of %s kept the cache: exact %v, reuse %v", name, plan.Exact(), ok)
		}
	}
}

func TestMoreMutantsOnOfferInvalidate(t *testing.T) {
	t.Parallel()
	store := verdictcache.Store{Dir: t.TempDir()}
	m := matrix()
	store.Save("p", store.Plan("p", verdictcache.NewSnapshot("fast", prints("a1"), m.Mutants)), m)

	plan := store.Plan("p", verdictcache.NewSnapshot("fast", prints("a1"), m.Mutants[:5]))
	if plan.Exact() {
		t.Error("a different set of mutants is an exact hit")
	}
	extra := killmatrix.Mutant{ID: 7, File: "p.go", Line: 9, Col: 1, Operator: "SDL", Original: "x++"}
	if plan.Holds(extra) {
		t.Error("the plan holds a mutant the entry never saw")
	}
	if !plan.Holds(m.Mutants[0]) {
		t.Error("the plan lost a mutant the entry saw")
	}
}

func TestPackagesHaveEntriesOfTheirOwn(t *testing.T) {
	t.Parallel()
	store := verdictcache.Store{Dir: t.TempDir()}
	m := matrix()
	snap := verdictcache.NewSnapshot("fast", prints("a1"), m.Mutants)
	store.Save("p", store.Plan("p", snap), m)
	if !store.Plan("p", snap).Exact() {
		t.Error("p misses its own entry")
	}
	if store.Plan("q", snap).Exact() {
		t.Error("q hits the entry of p")
	}
}

func TestATornEntryIsAMissAndTheNextSaveReplacesIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := verdictcache.Store{Dir: dir}
	m := matrix()
	snap := verdictcache.NewSnapshot("fast", prints("a1"), m.Mutants)
	store.Save("p", store.Plan("p", snap), m)
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("entries = %v, %v; want one", files, err)
	}
	if err := os.WriteFile(files[0], []byte(`{"full_key": "`), 0o600); err != nil {
		t.Fatal(err)
	}
	if store.Plan("p", snap).Exact() {
		t.Fatal("a torn entry is a hit")
	}
	store.Save("p", store.Plan("p", snap), m)
	if !store.Plan("p", snap).Exact() {
		t.Error("the entry was not replaced")
	}
}

func TestAStoreWithoutADirectoryMissesAndSavesNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	store := verdictcache.Store{}
	m := matrix()
	snap := verdictcache.NewSnapshot("fast", prints("a1"), m.Mutants)
	store.Save("p", store.Plan("p", snap), m)
	if store.Plan("p", snap).Exact() {
		t.Error("a store with no directory hit")
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Errorf("working directory = %v, %v; want empty", entries, err)
	}
}

// An empty directory is not the working directory.
func TestAStoreWithoutADirectoryDoesNotReadTheWorkingDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	m := matrix()
	snap := verdictcache.NewSnapshot("fast", prints("a1"), m.Mutants)
	here := verdictcache.Store{Dir: "."}
	here.Save("p", here.Plan("p", snap), m)
	if !here.Plan("p", snap).Exact() {
		t.Fatal("setup: the entry is not in the working directory")
	}
	if (verdictcache.Store{}).Plan("p", snap).Exact() {
		t.Error("a store with no directory read the working directory")
	}
}

// A subtest's kill is filed under its top-level test: that is what changes
// when the test's source does.
func TestAKillBySubtestNamesItsTopLevelTest(t *testing.T) {
	t.Parallel()
	store := verdictcache.Store{Dir: t.TempDir()}
	m := &killmatrix.Matrix{
		Mutants: mutants()[:1],
		Tests:   []killmatrix.Test{{ID: 1, Name: "TestA/case_one"}},
		Results: []killmatrix.Result{{MutantID: 1, TestID: 1, Status: killmatrix.Killed}},
	}
	store.Save("p", store.Plan("p", verdictcache.NewSnapshot("fast", prints("a1"), m.Mutants)), m)

	plan := store.Plan("p", verdictcache.NewSnapshot("fast", prints("a2"), m.Mutants))
	mu := mutants()[0]
	if _, ok := plan.Reuse(&mu); ok {
		t.Error("the kill was reused after TestA changed")
	}
	plan = store.Plan("p", verdictcache.NewSnapshot("fast", fingerprint.Print{Shared: "prod", Tests: map[string]string{"TestA": "a1", "TestB": "b2"}}, m.Mutants))
	if _, ok := plan.Reuse(&mu); !ok {
		t.Error("the kill was not reused when only TestB changed")
	}
}

func TestAKillWhoseTestWasDeletedIsNotReused(t *testing.T) {
	t.Parallel()
	store := verdictcache.Store{Dir: t.TempDir()}
	m := matrix()
	store.Save("p", store.Plan("p", verdictcache.NewSnapshot("fast", prints("a1"), m.Mutants)), m)
	plan := store.Plan("p", verdictcache.NewSnapshot("fast", fingerprint.Print{Shared: "prod", Tests: map[string]string{"TestB": "b1", "TestC": "c1"}}, m.Mutants))
	killed := mutants()[2]
	if _, ok := plan.Reuse(&killed); ok {
		t.Error("the kill of a deleted test was reused")
	}
}
