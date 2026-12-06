// Package verdictcache keeps the verdicts of a Go package's mutants between
// runs, and says which of them still hold.
//
// A Store holds one json file per package. A Snapshot is what the package
// looks like now: a key for its production code and settings, and a hash
// for each of its tests. A Plan tells, for the mutants of the package,
// which verdicts can be replayed: all of them when nothing changed, or the
// kills whose test did not change when only tests did.
//
// A missing, torn or foreign file is a miss, and the next Save replaces it.
// A Store with no directory misses on every Plan and saves nothing.
package verdictcache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/pkg/fingerprint"
	"github.com/ibrhmkoz/alel/pkg/gotest"
)

// v2 added cachedMutant.Passed, v3 cachedMutant.PassedBy.
const formatVersion = "v3"

type cacheEntry struct {
	FullKey   string            `json:"full_key"`
	ProdKey   string            `json:"prod_key"`
	TestDecls map[string]string `json:"test_decls"`
	Mutants   []cachedMutant    `json:"mutants"`
}

type cachedMutant struct {
	Key       string             `json:"key"`
	Verdict   killmatrix.Verdict `json:"verdict"`
	KillerTop string             `json:"killer_top,omitempty"`
	// Passed is how many tests passed against a survivor (Matrix.Passed).
	Passed int `json:"passed,omitempty"`
	// PassedBy names those tests (Matrix.PassedBy).
	PassedBy []string `json:"passed_by,omitempty"`
}

func mutantKey(mu killmatrix.Mutant) string {
	return fmt.Sprintf("%s:%d:%d:%s:%s->%s", mu.File, mu.Line, mu.Col, mu.Operator, mu.Original, mu.Mutated)
}

func cachePath(cacheDir, pkgPath string) string {
	sum := sha256.Sum256([]byte(pkgPath))
	return filepath.Join(cacheDir, hex.EncodeToString(sum[:16])+".json")
}

func loadCache(cacheDir, pkgPath string) (cacheEntry, bool) {
	data, err := os.ReadFile(cachePath(cacheDir, pkgPath))
	if err != nil {
		return cacheEntry{}, false
	}
	var e cacheEntry
	if err := json.Unmarshal(data, &e); err != nil { //alel:ignore Unmarshal leaves e empty on error, and an empty entry misses the same as no entry
		return cacheEntry{}, false
	}
	return e, true
}

func saveCache(cacheDir, pkgPath string, e cacheEntry) {
	// Best-effort persistence: filesystem errors drop the cache write rather
	// than failing the run.
	if err := os.MkdirAll(cacheDir, 0o700); err != nil { //alel:ignore
		return
	}
	data, err := json.Marshal(e)
	if err != nil { //alel:ignore
		return
	}
	tmp, err := os.CreateTemp(cacheDir, "cache-*.tmp")
	if err != nil { //alel:ignore
		return
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil { //alel:ignore
		_ = os.Remove(name) //alel:ignore
		return
	}
	_ = os.Rename(name, cachePath(cacheDir, pkgPath))
}

// Snapshot is what a package looks like to the cache.
type Snapshot struct {
	fullKey   string
	prodKey   string
	testDecls map[string]string
}

// NewSnapshot hashes the print of a package, the settings of the run that
// change which verdicts it gets, and the mutants on offer. Settings is any
// string that differs when the run's settings do.
func NewSnapshot(settings string, p fingerprint.Print, mutants []killmatrix.Mutant) Snapshot {
	prod := sha256.New()
	_, _ = fmt.Fprintf(prod, "%s\x00%s\x00%s\x00", formatVersion, p.Shared, settings)
	prodKey := hex.EncodeToString(prod.Sum(nil))
	full := sha256.New()
	_, _ = full.Write([]byte(prodKey))
	for _, name := range slices.Sorted(maps.Keys(p.Tests)) {
		_, _ = fmt.Fprintf(full, "T:%s=%s\x00", name, p.Tests[name])
	}
	for _, mu := range mutants {
		_, _ = fmt.Fprintf(full, "M:%s\x00", mutantKey(mu))
	}
	return Snapshot{fullKey: hex.EncodeToString(full.Sum(nil)), prodKey: prodKey, testDecls: p.Tests}
}

// Store is a directory of entries, one per package.
type Store struct {
	Dir string
}

// Plan is what a Store can replay for one package now.
type Plan struct {
	entry   cacheEntry
	byKey   map[string]cachedMutant
	snap    Snapshot
	exact   bool
	partial bool
	killers map[int]string
}

// Plan loads the entry of pkg and compares it with snap.
func (s Store) Plan(pkg string, snap Snapshot) *Plan {
	p := &Plan{snap: snap, killers: map[int]string{}}
	if s.Dir == "" {
		return p
	}
	entry, ok := loadCache(s.Dir, pkg)
	if !ok {
		return p
	}
	p.entry = entry
	p.byKey = make(map[string]cachedMutant, len(entry.Mutants))
	for _, cm := range entry.Mutants {
		p.byKey[cm.Key] = cm
	}
	p.exact = entry.FullKey == snap.fullKey
	p.partial = entry.ProdKey == snap.prodKey
	return p
}

// Exact reports whether nothing changed: every verdict can be replayed.
func (p *Plan) Exact() bool { return p.exact }

// Holds reports whether the entry has a verdict for mu. With Pick, the
// entry holds only the mutants it kept, so a candidate may be missing.
func (p *Plan) Holds(mu killmatrix.Mutant) bool {
	_, ok := p.byKey[mutantKey(mu)]
	return ok
}

// Replay fills in mu from the entry (Compiled, Passed, PassedBy) and returns
// the results that give its verdict.
func (p *Plan) Replay(mu *killmatrix.Mutant) []killmatrix.Result {
	cm := p.byKey[mutantKey(*mu)]
	compiled, rs := cachedResult(mu.ID, cm.Verdict)
	mu.Compiled = compiled
	mu.Passed = cm.Passed
	mu.PassedBy = cm.PassedBy
	return rs
}

// Reuse reports whether mu was killed by a test that has not changed since,
// when only tests changed. If so, it sets Compiled and returns the kill.
func (p *Plan) Reuse(mu *killmatrix.Mutant) ([]killmatrix.Result, bool) {
	if !p.partial {
		return nil, false
	}
	cm := p.byKey[mutantKey(*mu)]
	// Only killed mutants record KillerTop; empty KillerTop never matches testDecls.
	h, exists := p.snap.testDecls[cm.KillerTop]
	if !exists || h != p.entry.TestDecls[cm.KillerTop] {
		return nil, false
	}
	p.killers[mu.ID] = cm.KillerTop
	mu.Compiled = true
	return []killmatrix.Result{{MutantID: mu.ID, Status: killmatrix.Killed}}, true
}

// Save writes the entry of pkg from m, which holds the run's mutants and
// results. plan names the kills the run took from the cache, whose results
// carry no test.
func (s Store) Save(pkg string, plan *Plan, m *killmatrix.Matrix) {
	saveCache(s.Dir, pkg, buildCacheEntry(plan.snap, m, plan.killers))
}

func cachedResult(id int, v killmatrix.Verdict) (compiled bool, res []killmatrix.Result) {
	switch v {
	case killmatrix.VerdictNoBuild:
		return false, nil
	case killmatrix.VerdictNotCovered:
		return true, nil
	case killmatrix.VerdictKilled:
		return true, []killmatrix.Result{{MutantID: id, Status: killmatrix.Killed}}
	case killmatrix.VerdictTimeout:
		return true, []killmatrix.Result{{MutantID: id, Status: killmatrix.Timeout}}
	default:
		return true, []killmatrix.Result{{MutantID: id, Status: killmatrix.Survived}}
	}
}

func buildCacheEntry(snap Snapshot, m *killmatrix.Matrix, reusedKillers map[int]string) cacheEntry {
	byTestID := map[int]string{}
	for _, t := range m.Tests {
		byTestID[t.ID] = gotest.Top(t.Name)
	}
	killerOf := map[int]string{}
	maps.Copy(killerOf, reusedKillers)
	for _, res := range m.Results {
		if res.Status == killmatrix.Killed && res.TestID != 0 {
			killerOf[res.MutantID] = byTestID[res.TestID]
		}
	}
	verdicts, passed, passedBy := m.Verdicts(), m.Passed(), m.PassedBy()
	out := make([]cachedMutant, len(m.Mutants))
	for i, mu := range m.Mutants {
		v := verdicts[mu.ID]
		out[i] = cachedMutant{
			Key:       mutantKey(mu),
			Verdict:   v,
			KillerTop: killerOf[mu.ID],
			Passed:    passed[mu.ID],
			PassedBy:  passedBy[mu.ID],
		}
	}
	return cacheEntry{
		FullKey:   snap.fullKey,
		ProdKey:   snap.prodKey,
		TestDecls: snap.testDecls,
		Mutants:   out,
	}
}
