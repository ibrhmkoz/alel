// Package replay keeps the verdicts of a Go package's mutants between
// runs, and says which of them still hold.
//
// A Store holds one json file per package. A Snapshot is what the package
// looks like now: a key for its production code and settings, and a hash
// for each of its tests. A Plan tells, for the mutants of the package,
// which verdicts can be replayed: all of them when nothing changed, or the
// kills whose test did not change when only tests did.
//
// A replayed mutant carries its verdict (matrix.Mutant.Verdict) and no
// result: the tests that gave it are not in the new run.
//
// A missing, torn or foreign file is a miss, and the next Save replaces it.
// A Store with no directory misses on every Plan and saves nothing. So does
// a Snapshot of an empty fingerprint: it keys nothing, and an entry saved
// under it would hit whatever the code became.
package replay

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"

	"github.com/ibrhmkoz/alel/pkg/filecache"
	"github.com/ibrhmkoz/alel/pkg/fingerprint"
	"github.com/ibrhmkoz/alel/pkg/gotest"
	"github.com/ibrhmkoz/alel/pkg/matrix"
)

// v2 added savedMutant.Passed, v3 savedMutant.PassedBy.
const formatVersion = "v3"

type entry struct {
	FullKey   string            `json:"full_key"`
	ProdKey   string            `json:"prod_key"`
	TestDecls map[string]string `json:"test_decls"`
	Mutants   []savedMutant     `json:"mutants"`
}

type savedMutant struct {
	Key       string         `json:"key"`
	Verdict   matrix.Verdict `json:"verdict"`
	KillerTop string         `json:"killer_top,omitempty"`
	// Passed is how many tests passed against a survivor (Matrix.Passed).
	Passed int `json:"passed,omitempty"`
	// PassedBy names those tests (Matrix.PassedBy).
	PassedBy []string `json:"passed_by,omitempty"`
}

func mutantKey(mu matrix.Mutant) string {
	return fmt.Sprintf("%s:%d:%d:%s:%s->%s", mu.File, mu.Line, mu.Col, mu.Operator, mu.Original, mu.Mutated)
}

// Snapshot is what a package looks like to the cache. The zero Snapshot
// keys nothing.
type Snapshot struct {
	fullKey   string
	prodKey   string
	testDecls map[string]string
}

// NewSnapshot hashes the print of a package, the settings of the run that
// change which verdicts it gets, and the mutants on offer. Settings is any
// string that differs when the run's settings do. A print with no Shared
// hash gives a Snapshot that keys nothing.
func NewSnapshot(settings string, p fingerprint.Print, mutants []matrix.Mutant) Snapshot {
	if p.Shared == "" {
		return Snapshot{}
	}
	prod := sha256.New()
	_, _ = fmt.Fprintf(prod, "%s\x00%s\x00%s\x00", formatVersion, p.Shared, settings)
	prodKey := hex.EncodeToString(prod.Sum(nil))
	full := sha256.New()
	_, _ = full.Write([]byte(prodKey)) //alel:ignore Plan checks the production key first, but entries of the v3 format hold this full key
	for _, name := range slices.Sorted(maps.Keys(p.Tests)) {
		_, _ = fmt.Fprintf(full, "T:%s=%s\x00", name, p.Tests[name])
	}
	for _, mu := range mutants {
		_, _ = fmt.Fprintf(full, "M:%s\x00", mutantKey(mu))
	}
	return Snapshot{fullKey: hex.EncodeToString(full.Sum(nil)), prodKey: prodKey, testDecls: maps.Clone(p.Tests)}
}

// Store is a directory of entries, one per package.
type Store struct {
	Dir string
}

// Plan is what a Store can replay for one package now, and where its
// verdicts go. It does not change once made, so calls on it may overlap
// except Save. The nil Plan is a miss.
type Plan struct {
	files   filecache.Store[entry]
	pkg     string
	entry   entry
	byKey   map[string]savedMutant
	snap    Snapshot
	exact   bool
	partial bool
}

// Plan loads the entry of pkg and compares it with snap. Without a
// directory or a keyed snap it is a miss that saves nothing.
func (s Store) Plan(pkg string, snap Snapshot) *Plan {
	p := &Plan{snap: snap}
	if s.Dir == "" || snap.fullKey == "" {
		return p
	}
	p.files, p.pkg = filecache.Store[entry]{Dir: s.Dir}, pkg
	saved, ok := p.files.Load(pkg)
	if !ok {
		return p
	}
	// An entry of other production code or settings holds nothing to reuse.
	if saved.ProdKey != snap.prodKey {
		return p
	}
	p.entry = saved
	p.byKey = make(map[string]savedMutant, len(saved.Mutants))
	for _, cm := range saved.Mutants {
		p.byKey[cm.Key] = cm
	}
	p.exact = saved.FullKey == snap.fullKey
	p.partial = true
	return p
}

// Exact reports whether nothing changed: every verdict can be replayed.
func (p *Plan) Exact() bool { return p != nil && p.exact }

// Replay returns mu with the verdict the entry holds for it: Verdict,
// Compiled, Passed and PassedBy set, and no result. It reports false, and
// returns mu as it was, unless the plan is exact and the entry has mu.
// With Pick, the entry holds only the mutants it kept, so a candidate may
// be missing.
func (p *Plan) Replay(mu matrix.Mutant) (matrix.Mutant, bool) {
	if !p.Exact() {
		return mu, false
	}
	cm, ok := p.byKey[mutantKey(mu)]
	if !ok {
		return mu, false
	}
	mu.Verdict = cm.Verdict
	mu.Compiled = cm.Verdict != matrix.VerdictNoBuild
	mu.Passed = cm.Passed
	mu.PassedBy = slices.Clone(cm.PassedBy)
	return mu, true
}

// Reuse reports whether mu was killed by a test that has not changed since,
// when only tests changed. If so, it returns mu as compiled and killed.
func (p *Plan) Reuse(mu matrix.Mutant) (matrix.Mutant, bool) {
	if p == nil || !p.partial {
		return mu, false
	}
	cm := p.byKey[mutantKey(mu)]
	// Only killed mutants record KillerTop; empty KillerTop never matches testDecls.
	h, exists := p.snap.testDecls[cm.KillerTop]
	if !exists || h != p.entry.TestDecls[cm.KillerTop] {
		return mu, false
	}
	mu.Verdict = matrix.VerdictKilled
	mu.Compiled = true
	return mu, true
}

// Save writes the entry of the package from m, which holds the run's
// mutants and results. A mutant killed by a reused verdict has no result,
// and keeps the killer the entry named for it.
func (p *Plan) Save(m *matrix.Matrix) {
	if p == nil || p.files.Dir == "" || m == nil { //alel:ignore < is the same: with no directory, Save writes nothing
		return
	}
	p.files.Save(p.pkg, p.entryOf(m))
}

// String says what the plan can replay: "miss", "exact, 3 verdicts" or
// "partial, 3 verdicts".
func (p *Plan) String() string {
	switch {
	case p == nil || !p.partial:
		return "miss"
	case p.exact:
		return fmt.Sprintf("exact, %d verdicts", len(p.byKey))
	default:
		return fmt.Sprintf("partial, %d verdicts", len(p.byKey))
	}
}

func (p *Plan) entryOf(m *matrix.Matrix) entry {
	byTestID := map[int]string{}
	for _, t := range m.Tests {
		byTestID[t.ID] = gotest.Top(t.Name)
	}
	killerOf := map[int]string{}
	for _, res := range m.Results {
		if res.Status == matrix.Killed {
			killerOf[res.MutantID] = byTestID[res.TestID]
		}
	}
	verdicts, passed, passedBy := m.Verdicts(), m.Passed(), m.PassedBy()
	out := make([]savedMutant, len(m.Mutants))
	for i, mu := range m.Mutants {
		v := verdicts[mu.ID]
		killer, ran := killerOf[mu.ID]
		if !ran && mu.Verdict == matrix.VerdictKilled {
			killer = p.byKey[mutantKey(mu)].KillerTop
		}
		out[i] = savedMutant{
			Key:       mutantKey(mu),
			Verdict:   v,
			KillerTop: killer,
			Passed:    passed[mu.ID],
			PassedBy:  passedBy[mu.ID],
		}
	}
	return entry{
		FullKey:   p.snap.fullKey,
		ProdKey:   p.snap.prodKey,
		TestDecls: p.snap.testDecls,
		Mutants:   out,
	}
}
