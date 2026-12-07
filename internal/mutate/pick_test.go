package mutate_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/internal/mutate"
	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kill"
	"github.com/ibrhmkoz/alel/pkg/matrix"
)

func TestPick(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var seen []string
	r := mutate.Runner{Workers: min(4, runtime.NumCPU()), BaselineRuns: 1, Schema: &mutate.Schema{Select: true}, CacheDir: t.TempDir(), Kill: kill.Policy{TimeoutPad: 500 * time.Millisecond, FailFast: true, Infect: true}}
	r.Filter.Pick = func(cs []mutate.Candidate) int {
		var b strings.Builder
		for _, c := range cs {
			fmt.Fprintf(&b, "  %d %s %q→%q reached %d infected %d\n", c.Line, c.Operator, c.Original, c.Mutated, c.Reached, c.Infected)
		}
		mu.Lock()
		seen = append(seen, b.String())
		mu.Unlock()
		return len(cs) - 1
	}
	dir := copyDiscount(t)
	m := run(t, r, dir, ".")
	slices.Sort(seen)
	assert.EqualText(t, strings.Join(seen, "--\n"), `
		  4 COR "price > 100 && vip"→"true" reached 3 infected 2
		  4 COR "price > 100 && vip"→"false" reached 3 infected 1
		  4 ROR "price > 100"→"price < 100" reached 3 infected 3
		  4 ROR "price > 100"→"price <= 100" reached 3 infected 3
		  4 ROR "price > 100"→"price >= 100" reached 3 infected 0
		  4 ROR "price > 100"→"price == 100" reached 3 infected 2
		  4 ROR "price > 100"→"price != 100" reached 3 infected 1
		  4 COR "price > 100 && vip"→"price > 100 || vip" reached 3 infected 2
		--
		  5 AOR "price - 20"→"price + 20" reached 1 infected 1
		  5 AOR "price - 20"→"price * 20" reached 1 infected 1
		  5 AOR "price - 20"→"price / 20" reached 1 infected 1
		  5 AOR "price - 20"→"price % 20" reached 1 infected 1
	`)
	assert.EqualText(t, listMutants(m), `
		4 COR "price > 100 && vip"→"price > 100 || vip" killed
		5 AOR "price - 20"→"price % 20" killed
	`)
	if m.Candidates != 12 {
		t.Errorf("Candidates = %d, want 12 offered to Pick", m.Candidates)
	}
	seen = nil
	again := run(t, r, dir, ".")
	assert.EqualText(t, listMutants(again), listMutants(m))
	if again.Candidates != 12 {
		t.Errorf("exact cache hit: Candidates = %d, want 12", again.Candidates)
	}
	if len(seen) != 0 {
		t.Errorf("a cache hit picked again: %v", seen)
	}
	// A new test reruns the baseline and Pick; the kills of unchanged
	// tests are reused, so neither kept mutant runs again.
	testPath := filepath.Join(dir, "discount_test.go")
	orig, err := os.ReadFile(testPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(testPath, append(orig, "\nfunc TestMore(t *testing.T) { _ = Discount(1, false) }\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	seen = nil
	third := run(t, r, dir, ".")
	if strings.Contains(strings.Join(seen, ""), "reached -1") {
		t.Errorf("a reused kill left a candidate uncounted:\n%s", strings.Join(seen, "--\n"))
	}
	assert.EqualText(t, listMutants(third), listMutants(m))
	if third.Candidates != 12 {
		t.Errorf("all-reused cache hit: Candidates = %d, want 12", third.Candidates)
	}
	for _, res := range third.Results {
		if res.MS > 0 {
			t.Errorf("M%d ran again against test %d", res.MutantID, res.TestID)
		}
	}

	// -all shares the cache directory and gets every mutant, not the
	// ones Pick kept.
	all := r
	all.Filter.Pick = nil
	allM := run(t, all, dir, ".")
	if len(allM.Mutants) != 12 || allM.Candidates != 12 {
		t.Errorf("-all after Pick: %d mutants of %d candidates, want 12 of 12", len(allM.Mutants), allM.Candidates)
	}

	seen = nil
	own := r
	own.Schema, own.CacheDir = nil, ""
	run(t, own, copyDiscount(t), ".")
	for line := range strings.Lines(strings.Join(seen, "")) {
		if !strings.HasSuffix(line, "reached -1 infected -1\n") {
			t.Errorf("counts without a schema: %s", line)
		}
	}
	if len(seen) != 2 {
		t.Errorf("Pick ran on %d lines without a schema, want 2", len(seen))
	}
}

func listMutants(m *matrix.Matrix) string {
	v := m.Verdicts()
	var b strings.Builder
	for _, mu := range m.Mutants {
		fmt.Fprintf(&b, "%d %s %q→%q %s\n", mu.Line, mu.Operator, mu.Original, mu.Mutated, v[mu.ID])
	}
	return b.String()
}

// TestPickPackages checks that mutant ids stay unique across packages when
// Pick leaves candidates out.
func TestPickPackages(t *testing.T) {
	t.Parallel()
	r := mutate.Runner{Workers: min(4, runtime.NumCPU()), BaselineRuns: 1, Schema: &mutate.Schema{Select: true}, Kill: kill.Policy{TimeoutPad: 500 * time.Millisecond, FailFast: true, Infect: true}}
	r.Filter.Pick = func(cs []mutate.Candidate) int { return 0 }
	all := r
	all.Filter.Pick = nil
	patterns := []string{"./discount", "./loop", "./table"}
	got, every := run(t, r, "testdata", patterns...), run(t, all, "testdata", patterns...)
	if got.Candidates != len(every.Mutants) {
		t.Errorf("Candidates = %d across packages, want %d", got.Candidates, len(every.Mutants))
	}
	want := map[string]matrix.Verdict{}
	v := every.Verdicts()
	for _, mu := range every.Mutants {
		want[fmt.Sprintf("%s:%d:%d %s", mu.Pkg, mu.Line, mu.Col, mu.Mutated)] = v[mu.ID]
	}
	v = got.Verdicts()
	for _, mu := range got.Mutants {
		if k := fmt.Sprintf("%s:%d:%d %s", mu.Pkg, mu.Line, mu.Col, mu.Mutated); v[mu.ID] != want[k] {
			t.Errorf("%s: %s, alone %s", k, v[mu.ID], want[k])
		}
	}
}

// TestPickCountsPassingTests checks that a failing baseline test does not
// affect Pick's reach or infection counts.
func TestPickCountsPassingTests(t *testing.T) {
	t.Parallel()
	dir := copyDiscount(t)
	testPath := filepath.Join(dir, "discount_test.go")
	orig, err := os.ReadFile(testPath)
	if err != nil {
		t.Fatal(err)
	}
	broken := "\nfunc TestBroken(t *testing.T) { _ = Discount(100, true); t.Fatal(\"broken\") }\n"
	if err := os.WriteFile(testPath, append(orig, broken...), 0o600); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var seen []string
	r := mutate.Runner{Workers: 2, BaselineRuns: 1, Schema: &mutate.Schema{Select: true}, Kill: kill.Policy{TimeoutPad: 500 * time.Millisecond, FailFast: true, Infect: true}}
	r.Filter.Pick = func(cs []mutate.Candidate) int {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range cs {
			seen = append(seen, fmt.Sprintf("%s reached %d infected %d", c.Mutated, c.Reached, c.Infected))
		}
		return 0
	}
	run(t, r, dir, ".")
	if !slices.Contains(seen, "price >= 100 reached 3 infected 0") {
		t.Errorf("the failing test at the boundary counted:\n%s", strings.Join(seen, "\n"))
	}
}
