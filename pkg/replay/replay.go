// Package replay caches mutant verdicts per package between runs.
// A Plan says which verdicts still hold: all when nothing changed, or kills
// from unchanged tests when only tests changed.
//
// Replayed mutants carry matrix.Mutant.Verdict with no per-test results.
//
// Missing, corrupt or foreign files are misses replaced on the next Save.
// An empty Store.Dir or empty Snapshot fingerprint always misses and saves
// nothing. An unkeyed entry would otherwise match later code.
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

// v2 added savedMutant.Passed. v3 added savedMutant.PassedBy.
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
	Passed    int            `json:"passed,omitempty"`
	PassedBy  []string       `json:"passed_by,omitempty"`
}

func mutantKey(mu matrix.Mutant) string {
	return fmt.Sprintf("%s:%d:%d:%s:%s->%s", mu.File, mu.Line, mu.Col, mu.Operator, mu.Original, mu.Mutated)
}

// Snapshot is what a package looks like to the cache. The zero value keys
// nothing.
type Snapshot struct {
	fullKey   string
	prodKey   string
	testDecls map[string]string
}

// NewSnapshot hashes the print, the settings and the mutants. Settings is any
// string that differs when the run's settings do. A print with no Shared hash
// keys nothing.
func NewSnapshot(settings string, p fingerprint.Print, mutants []matrix.Mutant) Snapshot {
	if p.Shared == "" {
		return Snapshot{}
	}
	prod := sha256.New()
	_, _ = fmt.Fprintf(prod, "%s\x00%s\x00%s\x00", formatVersion, p.Shared, settings)
	prodKey := hex.EncodeToString(prod.Sum(nil))
	full := sha256.New()
	_, _ = full.Write([]byte(prodKey)) //alel:ignore entries of the v3 format hold this full key
	for _, name := range slices.Sorted(maps.Keys(p.Tests)) {
		_, _ = fmt.Fprintf(full, "T:%s=%s\x00", name, p.Tests[name])
	}
	for _, mu := range mutants {
		_, _ = fmt.Fprintf(full, "M:%s\x00", mutantKey(mu))
	}
	return Snapshot{fullKey: hex.EncodeToString(full.Sum(nil)), prodKey: prodKey, testDecls: maps.Clone(p.Tests)}
}

type Store struct {
	Dir string
}

// Plan is what a Store can replay for one package, and where its verdicts go.
// Calls may overlap, except Save. The nil Plan is a miss.
type Plan struct {
	files   filecache.Store[entry]
	pkg     string
	entry   entry
	byKey   map[string]savedMutant
	snap    Snapshot
	exact   bool
	partial bool
}

// Plan loads the entry of pkg and compares it with snap.
// Without a directory or a keyed snap it misses and saves nothing.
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

func (p *Plan) Exact() bool { return p != nil && p.exact }

// Replay returns mu with the entry's verdict on an exact hit, or false and
// mu unchanged. With Pick, the entry holds only kept mutants. A candidate
// may be missing.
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

// Reuse reports whether an unchanged test killed mu when only tests changed.
// If so, it returns mu marked compiled and killed.
func (p *Plan) Reuse(mu matrix.Mutant) (matrix.Mutant, bool) {
	if p == nil || !p.partial {
		return mu, false
	}
	cm := p.byKey[mutantKey(mu)]
	// Only killed mutants record KillerTop. An empty one never matches testDecls.
	h, exists := p.snap.testDecls[cm.KillerTop]
	if !exists || h != p.entry.TestDecls[cm.KillerTop] {
		return mu, false
	}
	mu.Verdict = matrix.VerdictKilled
	mu.Compiled = true
	return mu, true
}

// Save writes the entry of the package from m. A mutant killed by a reused
// verdict has no result. It keeps the killer the entry named.
func (p *Plan) Save(m *matrix.Matrix) {
	if p == nil || p.files.Dir == "" || m == nil { //alel:ignore < is the same: with no directory, Save writes nothing
		return
	}
	p.files.Save(p.pkg, p.entryOf(m))
}

// String prints "miss", "exact, 3 verdicts" or "partial, 3 verdicts".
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
