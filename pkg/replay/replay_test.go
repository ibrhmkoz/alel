package replay_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/fingerprint"
	"github.com/ibrhmkoz/alel/pkg/matrix"
	"github.com/ibrhmkoz/alel/pkg/replay"
)

type printer string

func (p printer) String() string { return string(p) }

func show(m *matrix.Matrix) printer {
	verdicts, passed, passedBy := m.Verdicts(), m.Passed(), m.PassedBy()
	var b strings.Builder
	for _, mu := range m.Mutants {
		fmt.Fprintf(&b, "M%d %s, %d pass %v\n", mu.ID, verdicts[mu.ID], passed[mu.ID], passedBy[mu.ID])
	}
	return printer(b.String())
}

func mutants() []matrix.Mutant {
	return []matrix.Mutant{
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
func sampleMatrix() *matrix.Matrix {
	return &matrix.Matrix{
		Mutants: mutants(),
		Tests:   []matrix.Test{{ID: 1, Name: "TestA"}, {ID: 2, Name: "TestB"}, {ID: 3, Name: "TestC"}},
		Results: []matrix.Result{
			{MutantID: 1, TestID: 2, Status: matrix.Survived},
			{MutantID: 1, TestID: 1, Status: matrix.Survived},
			{MutantID: 1, TestID: 3, Status: matrix.Survived, Skipped: true},
			{MutantID: 2, TestID: 1, Status: matrix.FlakyKill},
			{MutantID: 3, TestID: 1, Status: matrix.Killed},
			{MutantID: 4, TestID: 1, Status: matrix.Timeout},
		},
	}
}

func prints(testA string) fingerprint.Print {
	return fingerprint.Print{Shared: "prod", Tests: map[string]string{"TestA": testA, "TestB": "b1", "TestC": "c1"}}
}

func TestExactHitReplaysEachVerdictAndPassCount(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	snap := replay.NewSnapshot("fast", prints("a1"), m.Mutants)
	store.Plan("p", snap).Save(m)

	plan := store.Plan("p", snap)
	if !plan.Exact() {
		t.Fatal("same snapshot is not an exact hit")
	}
	replayed := &matrix.Matrix{}
	for _, mu := range mutants() {
		mu.Compiled = false
		mu, ok := plan.Replay(mu)
		if !ok {
			t.Fatalf("plan does not hold M%d", mu.ID)
		}
		if mu.Compiled != (mu.Verdict != matrix.VerdictNoBuild) {
			t.Errorf("M%d: verdict %s but compiled %v", mu.ID, mu.Verdict, mu.Compiled)
		}
		replayed.Mutants = append(replayed.Mutants, mu)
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
	if len(replayed.Results) != 0 {
		t.Errorf("a replay made %d results, want none: it has no test to name", len(replayed.Results))
	}
}

// A verdict that was replayed can be appended after a package that ran
// tests, and still counts its own passing tests.
func TestReplayedVerdictsAppendAfterAPackageThatRan(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	snap := replay.NewSnapshot("fast", prints("a1"), m.Mutants)
	store.Plan("p", snap).Save(m)
	plan := store.Plan("p", snap)
	cached := &matrix.Matrix{}
	for _, mu := range mutants() {
		mu, _ := plan.Replay(mu)
		cached.Mutants = append(cached.Mutants, mu)
	}

	ran := &matrix.Matrix{
		Mutants: []matrix.Mutant{{ID: 1, Pkg: "q", File: "q.go", Line: 1, Col: 1, Operator: "SDL", Original: "x++", Compiled: true}},
		Tests:   []matrix.Test{{ID: 1, Pkg: "q", Name: "TestQ"}, {ID: 2, Pkg: "q", Name: "TestQ2"}},
		Results: []matrix.Result{{MutantID: 1, TestID: 1, Status: matrix.Survived}, {MutantID: 1, TestID: 2, Status: matrix.Survived}},
	}
	total := &matrix.Matrix{}
	total.Append(ran)
	total.Append(cached)
	assert.Prints(t, show(total), `
		M1 survived, 2 pass [TestQ TestQ2]
		M2 survived, 2 pass [TestA TestB]
		M3 survived, 0 pass []
		M4 killed, 0 pass []
		M5 timeout, 0 pass []
		M6 not covered, 0 pass []
		M7 build error, 0 pass []
	`)
}

func TestReplayOfAMutantTheEntryNeverHeldIsNotMadeUp(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	snap := replay.NewSnapshot("fast", prints("a1"), m.Mutants[:5])
	store.Plan("p", snap).Save(m)
	plan := store.Plan("p", snap)
	if !plan.Exact() {
		t.Fatal("setup: not an exact hit")
	}
	extra := matrix.Mutant{ID: 7, File: "p.go", Line: 9, Col: 1, Operator: "SDL", Original: "x++"}
	got, ok := plan.Replay(extra)
	if ok || got.Verdict != "" || got.Compiled {
		t.Errorf("Replay = %+v, %v; want the mutant as it was and false", got, ok)
	}
}

func TestReplayIsOnlyForAnExactHit(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	store.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants)).Save(m)
	plan := store.Plan("p", replay.NewSnapshot("fast", prints("a2"), m.Mutants))
	if _, ok := plan.Replay(mutants()[0]); ok {
		t.Error("a changed test replayed a verdict")
	}
}

func TestReuseKeepsKillsWhoseTestDidNotChange(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	store.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants)).Save(m)

	// TestA changed, TestB and TestC did not.
	plan := store.Plan("p", replay.NewSnapshot("fast", prints("a2"), m.Mutants))
	if plan.Exact() {
		t.Fatal("a changed test is an exact hit")
	}
	if _, ok := plan.Reuse(mutants()[2]); ok {
		t.Error("the kill of a changed test was reused")
	}

	// Only a test that the kill does not name changed.
	plan = store.Plan("p", replay.NewSnapshot("fast", fingerprint.Print{Shared: "prod", Tests: map[string]string{"TestA": "a1", "TestB": "b2", "TestC": "c1"}}, m.Mutants))
	killed := mutants()[2]
	killed.Compiled = false
	killed, ok := plan.Reuse(killed)
	if !ok || !killed.Compiled || killed.Verdict != matrix.VerdictKilled {
		t.Errorf("Reuse = %+v, %v; want M3 compiled and killed", killed, ok)
	}
	for _, i := range []int{0, 1, 3, 4, 5} {
		if got, ok := plan.Reuse(mutants()[i]); ok || got.Verdict != "" {
			t.Errorf("M%d is not a kill and was reused", i+1)
		}
	}
}

func TestReusedKillsAreSavedWithTheirKiller(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	store.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants)).Save(m)

	// The next run takes M3's kill from the cache: it has no result.
	snap := replay.NewSnapshot("fast", fingerprint.Print{Shared: "prod", Tests: map[string]string{"TestA": "a1", "TestB": "b2", "TestC": "c1"}}, m.Mutants)
	plan := store.Plan("p", snap)
	killed, ok := plan.Reuse(mutants()[2])
	if !ok {
		t.Fatal("setup: the kill of an unchanged test was not reused")
	}
	plan.Save(&matrix.Matrix{Mutants: []matrix.Mutant{killed}})

	// A third run, with the same tests as the second, hits exactly.
	if !store.Plan("p", snap).Exact() {
		t.Fatal("the saved snapshot is not an exact hit")
	}
	// And one that changed another test reuses the kill again.
	plan = store.Plan("p", replay.NewSnapshot("fast", fingerprint.Print{Shared: "prod", Tests: map[string]string{"TestA": "a1", "TestB": "b3", "TestC": "c1"}}, m.Mutants))
	if _, ok := plan.Reuse(mutants()[2]); !ok {
		t.Error("a reused kill lost its killer when saved")
	}
}

func TestSettingsAndProductionCodeInvalidate(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	store.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants)).Save(m)

	other := fingerprint.Print{Shared: "prod2", Tests: prints("a1").Tests}
	for name, snap := range map[string]replay.Snapshot{
		"settings":   replay.NewSnapshot("slow", prints("a1"), m.Mutants),
		"production": replay.NewSnapshot("fast", other, m.Mutants),
	} {
		plan := store.Plan("p", snap)
		if _, ok := plan.Reuse(mutants()[2]); plan.Exact() || ok {
			t.Errorf("a change of %s kept the cache: exact %v, reuse %v", name, plan.Exact(), ok)
		}
	}
}

func TestMoreMutantsOnOfferInvalidate(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	store.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants)).Save(m)

	plan := store.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants[:5]))
	if plan.Exact() {
		t.Error("a different set of mutants is an exact hit")
	}
}

func TestPackagesHaveEntriesOfTheirOwn(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	snap := replay.NewSnapshot("fast", prints("a1"), m.Mutants)
	store.Plan("p", snap).Save(m)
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
	store := replay.Store{Dir: dir}
	m := sampleMatrix()
	snap := replay.NewSnapshot("fast", prints("a1"), m.Mutants)
	store.Plan("p", snap).Save(m)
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
	store.Plan("p", snap).Save(m)
	if !store.Plan("p", snap).Exact() {
		t.Error("the entry was not replaced")
	}
}

func TestAStoreWithoutADirectoryMissesAndSavesNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	store := replay.Store{}
	m := sampleMatrix()
	snap := replay.NewSnapshot("fast", prints("a1"), m.Mutants)
	store.Plan("p", snap).Save(m)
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
	m := sampleMatrix()
	snap := replay.NewSnapshot("fast", prints("a1"), m.Mutants)
	here := replay.Store{Dir: "."}
	here.Plan("p", snap).Save(m)
	if !here.Plan("p", snap).Exact() {
		t.Fatal("setup: the entry is not in the working directory")
	}
	if (replay.Store{}).Plan("p", snap).Exact() {
		t.Error("a store with no directory read the working directory")
	}
}

// A subtest's kill is filed under its top-level test: that is what changes
// when the test's source does.
func TestAKillBySubtestNamesItsTopLevelTest(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := &matrix.Matrix{
		Mutants: mutants()[:1],
		Tests:   []matrix.Test{{ID: 1, Name: "TestA/case_one"}},
		Results: []matrix.Result{{MutantID: 1, TestID: 1, Status: matrix.Killed}},
	}
	store.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants)).Save(m)

	plan := store.Plan("p", replay.NewSnapshot("fast", prints("a2"), m.Mutants))
	if _, ok := plan.Reuse(mutants()[0]); ok {
		t.Error("the kill was reused after TestA changed")
	}
	plan = store.Plan("p", replay.NewSnapshot("fast", fingerprint.Print{Shared: "prod", Tests: map[string]string{"TestA": "a1", "TestB": "b2"}}, m.Mutants))
	if _, ok := plan.Reuse(mutants()[0]); !ok {
		t.Error("the kill was not reused when only TestB changed")
	}
}

func TestAKillWhoseTestWasDeletedIsNotReused(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	store.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants)).Save(m)
	plan := store.Plan("p", replay.NewSnapshot("fast", fingerprint.Print{Shared: "prod", Tests: map[string]string{"TestB": "b1", "TestC": "c1"}}, m.Mutants))
	if _, ok := plan.Reuse(mutants()[2]); ok {
		t.Error("the kill of a deleted test was reused")
	}
}

// A snapshot of no fingerprint keys nothing: its entry would hit whatever
// the code becomes.
func TestASnapshotWithoutAFingerprintMissesAndSavesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := replay.Store{Dir: dir}
	m := sampleMatrix()
	unkeyed := replay.NewSnapshot("fast", fingerprint.Print{}, m.Mutants)
	store.Plan("p", unkeyed).Save(m)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("cache dir = %v, %v; want empty", entries, err)
	}
	store.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants)).Save(m)
	if store.Plan("p", unkeyed).Exact() {
		t.Error("a snapshot of no fingerprint hit an entry")
	}
}

func TestANilPlanMisses(t *testing.T) {
	t.Parallel()
	var plan *replay.Plan
	if plan.Exact() {
		t.Error("nil plan is exact")
	}
	if _, ok := plan.Replay(mutants()[0]); ok {
		t.Error("nil plan replayed")
	}
	if _, ok := plan.Reuse(mutants()[2]); ok {
		t.Error("nil plan reused")
	}
	plan.Save(sampleMatrix())
	assert.EqualText(t, plan.String(), "miss")
}

func TestPlanPrintsWhatItCanReplay(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	assert.EqualText(t, store.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants)).String(), "miss")
	store.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants)).Save(m)
	assert.EqualText(t, store.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants)).String(), "exact, 6 verdicts")
	assert.EqualText(t, store.Plan("p", replay.NewSnapshot("fast", prints("a2"), m.Mutants)).String(), "partial, 6 verdicts")
	assert.EqualText(t, store.Plan("p", replay.NewSnapshot("slow", prints("a1"), m.Mutants)).String(), "miss")
}

// The snapshot keeps the tests it was made from, whatever the caller does
// to its map later.
func TestASnapshotDoesNotShareTheTestsOfItsPrint(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	print := prints("a1")
	snap := replay.NewSnapshot("fast", print, m.Mutants)
	print.Tests["TestA"] = "changed"
	store.Plan("p", snap).Save(m)
	plan := store.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants))
	if _, ok := plan.Reuse(mutants()[2]); !ok {
		t.Error("an edit to the print after NewSnapshot reached the entry")
	}
}

// The names a replay hands out are the plan's own.
func TestReplayGivesACopyOfThePassedByNames(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	snap := replay.NewSnapshot("fast", prints("a1"), m.Mutants)
	store.Plan("p", snap).Save(m)
	plan := store.Plan("p", snap)
	first, _ := plan.Replay(mutants()[0])
	first.PassedBy[0] = "changed"
	second, _ := plan.Replay(mutants()[0])
	if second.PassedBy[0] != "TestA" {
		t.Errorf("second replay names %v", second.PassedBy)
	}
}

// Caches written before the entry moved to filecache stay readable: the
// file keeps its name and its fields.
func TestTheEntryKeepsItsV3Fields(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	m := sampleMatrix()
	replay.Store{Dir: dir}.Plan("p", replay.NewSnapshot("fast", prints("a1"), m.Mutants)).Save(m)
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("entries = %v, %v; want one", files, err)
	}
	if want := "148de9c5a7a44d19e56cd9ae1a554bf6.json"; filepath.Base(files[0]) != want {
		t.Errorf("file = %s, want %s: sha256 of the package path, first 16 bytes", filepath.Base(files[0]), want)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	var names []string
	for name := range fields {
		names = append(names, name)
	}
	slices.Sort(names)
	assert.EqualText(t, strings.Join(names, " "), "full_key mutants prod_key test_decls")
}

// A change of any test, in either direction of the hashes, is not an exact hit.
func TestNoChangeOfATestIsAnExactHit(t *testing.T) {
	t.Parallel()
	store := replay.Store{Dir: t.TempDir()}
	m := sampleMatrix()
	store.Plan("p", replay.NewSnapshot("fast", prints("a0"), m.Mutants)).Save(m)
	for _, hash := range []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9", "b", "z", ""} {
		if store.Plan("p", replay.NewSnapshot("fast", prints(hash), m.Mutants)).Exact() {
			t.Errorf("a test changed from a0 to %q and the plan is exact", hash)
		}
	}
}
