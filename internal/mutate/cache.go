package mutate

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
const cacheFormatVersion = "v3"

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

type pkgSnapshot struct {
	fullKey   string
	prodKey   string
	testDecls map[string]string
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
	if err := json.Unmarshal(data, &e); err != nil {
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

func (r Runner) snapshot(p fingerprint.Print, mutants []killmatrix.Mutant) pkgSnapshot {
	prod := sha256.New()
	// Whether Pick runs changes which mutants a run keeps: with it the
	// entry holds one per line, without it every candidate.
	_, _ = fmt.Fprintf(prod, "%s\x00%s\x00%v:%v:%v:%v:%v:%d:%g:%d:%v\x00",
		cacheFormatVersion, p.Shared,
		r.Schemata, r.Select, r.Infect, r.FailFast, r.Confirm, r.BaselineRuns, r.TimeoutFactor, r.TimeoutPad, r.Pick != nil) //alel:ignore any boolean that differs keeps the two apart
	prodKey := hex.EncodeToString(prod.Sum(nil))
	full := sha256.New()
	_, _ = full.Write([]byte(prodKey))
	for _, name := range slices.Sorted(maps.Keys(p.Tests)) {
		_, _ = fmt.Fprintf(full, "T:%s=%s\x00", name, p.Tests[name])
	}
	for _, mu := range mutants {
		_, _ = fmt.Fprintf(full, "M:%s\x00", mutantKey(mu))
	}
	return pkgSnapshot{fullKey: hex.EncodeToString(full.Sum(nil)), prodKey: prodKey, testDecls: p.Tests}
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

func buildCacheEntry(snap pkgSnapshot, m *killmatrix.Matrix, reusedKillers map[int]string) cacheEntry {
	byTestID := map[int]string{}
	for _, t := range m.Tests {
		byTestID[t.ID] = gotest.Top(t.Name)
	}
	killerOf := map[int]string{}
	maps.Copy(killerOf, reusedKillers)
	for _, res := range m.Results {
		if res.Status == killmatrix.Killed && res.TestID > 0 { //alel:ignore != 0 is the same: test ids are never negative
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
