package mutate_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/internal/mutate"
	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kill"
	"github.com/ibrhmkoz/alel/pkg/matrix"
	"github.com/ibrhmkoz/alel/pkg/mutant"
)

func copyDiscount(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/disc\n\ngo 1.21\n")
	write("discount.go", `package disc

func Discount(price int, vip bool) int {
	if price > 100 && vip {
		return price - 20
	}
	return price
}
`)
	write("discount_test.go", `package disc

import "testing"

func TestVIPOver100(t *testing.T) {
	if got := Discount(120, true); got != 100 {
		t.Fatalf("got %d, want 100", got)
	}
}

func TestRegularOver100(t *testing.T) {
	if got := Discount(120, false); got != 120 {
		t.Fatalf("got %d, want 120", got)
	}
}

func TestVIPUnder100(t *testing.T) {
	if got := Discount(80, true); got != 80 {
		t.Fatalf("got %d, want 80", got)
	}
}
`)
	return dir
}

func formatVerdicts(m *matrix.Matrix) string {
	v := m.Verdicts()
	var b strings.Builder
	for _, mu := range m.Mutants {
		fmt.Fprintf(&b, "M%d %s\n", mu.ID, v[mu.ID])
	}
	return b.String()
}

func TestCacheReusesAndInvalidates(t *testing.T) {
	t.Parallel()
	dir := copyDiscount(t)
	cacheDir := t.TempDir()
	r := mutate.Runner{
		Workers:      min(4, runtime.NumCPU()),
		BaselineRuns: 1,
		Schema:       &mutate.Schema{Select: true},
		CacheDir:     cacheDir,
		Kill:         kill.Policy{TimeoutPad: 500 * time.Millisecond, FailFast: true},
	}

	m1 := run(t, r, dir, ".")
	wantInitial := `
		M1 killed
		M2 killed
		M3 killed
		M4 killed
		M5 survived
		M6 killed
		M7 killed
		M8 killed
		M9 killed
		M10 killed
		M11 killed
		M12 killed
	`
	assert.EqualText(t, formatVerdicts(m1), wantInitial)

	m2 := run(t, r, dir, ".")
	assert.EqualText(t, formatVerdicts(m2), wantInitial)
	for _, mu := range m2.Mutants {
		if mu.BuildMS != 0 {
			t.Fatalf("M%d: BuildMS = %v on exact cache hit, want 0", mu.ID, mu.BuildMS)
		}
	}

	testPath := filepath.Join(dir, "discount_test.go")
	origTest, err := os.ReadFile(testPath)
	if err != nil {
		t.Fatal(err)
	}
	added := string(origTest) + `
func TestVIPAt100(t *testing.T) {
	if got := Discount(100, true); got != 100 {
		t.Fatalf("got %d, want 100", got)
	}
}
`
	if err := os.WriteFile(testPath, []byte(added), 0o600); err != nil {
		t.Fatal(err)
	}
	m3 := run(t, r, dir, ".")
	for _, mu := range m3.Mutants {
		if !mu.Compiled {
			t.Errorf("M%d: Compiled = false, want true", mu.ID)
		}
		if v := m3.Verdicts()[mu.ID]; v != matrix.VerdictKilled {
			t.Errorf("M%d: got %s after adding TestVIPAt100, want killed", mu.ID, v)
		}
		if mu.ID != 5 && mu.BuildMS != 0 {
			t.Errorf("M%d: BuildMS = %v, want 0 (should stay cached)", mu.ID, mu.BuildMS)
		}
		if mu.ID == 5 && mu.BuildMS == 0 {
			t.Errorf("M5: BuildMS = 0, want > 0 (former survivor must be re-tested)")
		}
	}

	withExtra := added + "\nfunc TestExtra(t *testing.T) {}\n"
	if err := os.WriteFile(testPath, []byte(withExtra), 0o600); err != nil {
		t.Fatal(err)
	}
	m3b := run(t, r, dir, ".")
	if m3b.Candidates != 12 {
		t.Errorf("all-reused L2 hit: Candidates = %d, want 12", m3b.Candidates)
	}
	for _, mu := range m3b.Mutants {
		if v := m3b.Verdicts()[mu.ID]; v != matrix.VerdictKilled {
			t.Errorf("M%d: got %s on all-reused L2 hit, want killed", mu.ID, v)
		}
		if mu.BuildMS != 0 {
			t.Errorf("M%d: BuildMS = %v on all-reused L2 hit, want 0", mu.ID, mu.BuildMS)
		}
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("cacheDir entries = %d, err = %v; want 1", len(entries), err)
	}
	raw, err := os.ReadFile(filepath.Join(cacheDir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "TestExtra") {
		t.Fatal("all-reused L2 hit did not update cached snapshot with TestExtra")
	}

	weakened := strings.Replace(withExtra, `if got := Discount(120, true); got != 100`, `if got := Discount(120, true); got != got`, 1)
	if err := os.WriteFile(testPath, []byte(weakened), 0o600); err != nil {
		t.Fatal(err)
	}
	m4 := run(t, r, dir, ".")
	if v := m4.Verdicts()[9]; v != matrix.VerdictSurvived {
		t.Fatalf("M9 (price - 20 → price + 20): got %s after weakening TestVIPOver100, want survived", v)
	}
	if m4.Mutants[0].BuildMS != 0 {
		t.Fatalf("M1 (killed by unchanged TestRegularOver100): BuildMS = %v, want 0", m4.Mutants[0].BuildMS)
	}

	prodPath := filepath.Join(dir, "discount.go")
	prod, err := os.ReadFile(prodPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prodPath, []byte(strings.Replace(string(prod), "100", "200", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	m5 := run(t, r, dir, ".")
	for _, mu := range m5.Mutants {
		if mu.BuildMS == 0 {
			t.Fatalf("M%d: BuildMS = 0 after production edit, want > 0", mu.ID)
		}
	}

	full := r
	full.Kill.FailFast = false
	full.CacheDir = t.TempDir()
	run(t, full, dir, ".")
	if entries, _ := os.ReadDir(full.CacheDir); len(entries) != 0 {
		t.Fatalf("FailFast=false wrote %d cache files, want 0", len(entries))
	}
	m6 := run(t, full, dir, ".")
	if len(m6.Tests) == 0 || m6.Mutants[0].BuildMS == 0 {
		t.Fatalf("FailFast=false should bypass cache: tests=%d buildMS=%v", len(m6.Tests), m6.Mutants[0].BuildMS)
	}
}

func TestCacheInvalidatesOnRunner(t *testing.T) {
	t.Parallel()
	dir := copyDiscount(t)
	r := mutate.Runner{
		Workers:      2,
		BaselineRuns: 1,
		Schema:       &mutate.Schema{Select: true},
		CacheDir:     t.TempDir(),
		Kill:         kill.Policy{TimeoutPad: 500 * time.Millisecond, FailFast: true},
	}
	mustMiss := func(label string, rr mutate.Runner) {
		t.Helper()
		m := run(t, rr, dir, ".")
		if m.Mutants[0].BuildMS == 0 {
			t.Fatalf("%s: cache hit", label)
		}
	}
	mustMiss("cold", r)

	confirm := r
	confirm.Kill.Confirm = true
	mustMiss("runner option change", confirm)
	infect := confirm
	infect.Kill.Infect = true
	mustMiss("infection filter", infect)

	entries, err := os.ReadDir(r.CacheDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("cache entries = %d, err = %v", len(entries), err)
	}
	if err := os.WriteFile(filepath.Join(r.CacheDir, entries[0].Name()), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustMiss("corrupt cache", infect)
}

func TestCacheChoosesMore(t *testing.T) {
	t.Parallel()
	dir := copyDiscount(t)
	r := mutate.Runner{
		Workers:      2,
		BaselineRuns: 1,
		Schema:       &mutate.Schema{Select: true},
		Kill:         kill.Policy{TimeoutPad: 500 * time.Millisecond, FailFast: true},
	}
	fresh := run(t, r, dir, ".")
	r.CacheDir = t.TempDir()
	few := r
	few.Filter.Choose = func(_ string, _ []mutant.Mutant) ([]int, []int) { return []int{0}, nil }
	run(t, few, dir, ".")
	all := run(t, r, dir, ".")
	assert.EqualText(t, formatVerdicts(all), formatVerdicts(fresh))
}

func TestCacheKeepsVerdicts(t *testing.T) {
	t.Parallel()
	r := mutate.Runner{Workers: min(4, runtime.NumCPU()), BaselineRuns: 1, Schema: &mutate.Schema{Select: true}, CacheDir: t.TempDir(), Kill: kill.Policy{TimeoutPad: 500 * time.Millisecond, FailFast: true}}
	cold := run(t, r, "testdata", "./discount", "./loop", "./table")
	warm := run(t, r, "testdata", "./discount", "./loop", "./table")
	assert.EqualText(t, formatVerdicts(warm), formatVerdicts(cold))
	for _, mu := range warm.Mutants {
		if mu.BuildMS != 0 {
			t.Errorf("M%d built on an exact hit", mu.ID)
		}
	}
}

func formatPassed(m *matrix.Matrix) string {
	v, passed, by := m.Verdicts(), m.Passed(), m.PassedBy()
	var b strings.Builder
	for _, mu := range m.Mutants {
		if v[mu.ID] == matrix.VerdictSurvived {
			fmt.Fprintf(&b, "M%d survived, %d pass %v\n", mu.ID, passed[mu.ID], by[mu.ID])
		}
	}
	return b.String()
}

// A report says how many tests pass with a survivor; an exact cache hit
// must say the same as the run it replays.
func TestCacheKeepsPassCounts(t *testing.T) {
	t.Parallel()
	dir := copyDiscount(t)
	r := mutate.Runner{Workers: 2, BaselineRuns: 1, Schema: &mutate.Schema{Select: true}, CacheDir: t.TempDir(), Kill: kill.Policy{TimeoutPad: 500 * time.Millisecond, FailFast: true}}
	cold := run(t, r, dir, ".")
	assert.EqualText(t, formatPassed(cold), `
		M5 survived, 3 pass [TestVIPOver100 TestRegularOver100 TestVIPUnder100]
	`)
	warm := run(t, r, dir, ".")
	for _, mu := range warm.Mutants {
		if mu.BuildMS != 0 {
			t.Fatalf("M%d built on an exact hit", mu.ID)
		}
	}
	assert.EqualText(t, formatPassed(warm), formatPassed(cold))
}

// Package a runs its tests again and package b is replayed from the cache.
// The survivor of b must still say how many of its own tests pass, and the
// matrix must stay consistent (no result may name a test of package a).
func TestACachedPackageAfterOneThatRanKeepsItsPassCounts(t *testing.T) {
	t.Parallel()
	discount := func(pkg string) string {
		return "package " + pkg + `

func Discount(price int, vip bool) int {
	if price > 100 && vip {
		return price - 20
	}
	return price
}
`
	}
	discountTest := func(pkg string) string {
		return "package " + pkg + `

import "testing"

func TestVIPOver100(t *testing.T) {
	if got := Discount(120, true); got != 100 {
		t.Fatalf("got %d, want 100", got)
	}
}

func TestRegularOver100(t *testing.T) {
	if got := Discount(120, false); got != 120 {
		t.Fatalf("got %d, want 120", got)
	}
}

func TestVIPUnder100(t *testing.T) {
	if got := Discount(80, true); got != 80 {
		t.Fatalf("got %d, want 80", got)
	}
}
`
	}
	dir := writeModule(t, map[string]string{
		"go.mod":      "module example.com/two\n\ngo 1.21\n",
		"a/a.go":      discount("a"),
		"a/a_test.go": discountTest("a"),
		"b/b.go":      discount("b"),
		"b/b_test.go": discountTest("b"),
	})
	r := mutate.Runner{Workers: 2, BaselineRuns: 1, Schema: &mutate.Schema{Select: true}, CacheDir: t.TempDir(), Kill: kill.Policy{TimeoutPad: 500 * time.Millisecond, FailFast: true}}
	cold := run(t, r, dir, "./a", "./b")
	assert.EqualText(t, formatPassed(cold), `
		M5 survived, 3 pass [TestVIPOver100 TestRegularOver100 TestVIPUnder100]
		M17 survived, 3 pass [TestVIPOver100 TestRegularOver100 TestVIPUnder100]
	`)

	// A change to a's code makes a run again. b is the same.
	if err := os.WriteFile(filepath.Join(dir, "a", "a.go"), []byte(discount("a")+"\n// changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	warm := run(t, r, dir, "./a", "./b")
	for _, mu := range warm.Mutants {
		if mu.Pkg == "example.com/two/b" && mu.BuildMS != 0 {
			t.Errorf("M%d of b built, want a replay", mu.ID)
		}
	}
	assert.EqualText(t, formatPassed(warm), formatPassed(cold))
}
