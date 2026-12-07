package mutate_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/tools/go/packages"

	"github.com/ibrhmkoz/alel/internal/mutate"
	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kill"
	"github.com/ibrhmkoz/alel/pkg/matrix"
	"github.com/ibrhmkoz/alel/pkg/mutant"
	"github.com/ibrhmkoz/alel/pkg/schemata"
)

const discountGo = `package disc

func Discount(price int, vip bool) int {
	if price > 100 && vip {
		return price - 20
	}
	return price
}
`

const discountTestGo = `package disc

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

// module writes files under a new directory with a go.mod and returns it.
func module(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = "module example.com/disc\n\ngo 1.21\n"
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// load keeps the package of dir loaded the way Run wants it.
func load(t *testing.T, dir string) *packages.Package {
	t.Helper()
	pkgs, err := packages.Load(&packages.Config{
		Dir:  dir,
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedModule,
	}, ".")
	if err != nil {
		t.Fatal(err)
	}
	return pkgs[0]
}

var fast = mutate.Runner{
	BaselineRuns: 1,
	Schema:       &mutate.Schema{Select: true},
	Kill:         kill.Policy{FailFast: true, TimeoutPad: 500 * time.Millisecond},
	Workers:      2,
}

func TestRunOfOnePackageGivesItsMatrix(t *testing.T) {
	dir := module(t, map[string]string{"discount.go": discountGo, "discount_test.go": discountTestGo})
	pending, err := fast.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	m, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Mutants) == 0 || !m.Mutants[0].Schema {
		t.Errorf("expected schema mutants, got %+v", m.Mutants)
	}
	assert.Prints(t, m, `
	example.com/disc
	  T1 TestVIPOver100
	  T2 TestRegularOver100
	  T3 TestVIPUnder100

	      T1 T2 T3
	  M1  .  K      discount.go:4:5 COR price > 100 && vip → true
	  M2  K         discount.go:4:5 COR price > 100 && vip → false
	  M3  K         discount.go:4:11 ROR price > 100 → price < 100
	  M4  K         discount.go:4:11 ROR price > 100 → price <= 100
	  M5  .  .  .   discount.go:4:11 ROR price > 100 → price >= 100
	  M6  K         discount.go:4:11 ROR price > 100 → price == 100
	  M7  .  .  K   discount.go:4:11 ROR price > 100 → price != 100
	  M8  .  K      discount.go:4:17 COR price > 100 && vip → price > 100 || vip
	  M9  K         discount.go:5:16 AOR price - 20 → price + 20
	  M10 K         discount.go:5:16 AOR price - 20 → price * 20
	  M11 K         discount.go:5:16 AOR price - 20 → price / 20
	  M12 K         discount.go:5:16 AOR price - 20 → price % 20
`)
}

// Every kill is decided at once, so nothing is left to Settle and Run
// removes the directory it made.
func TestRunRemovesItsOwnDirectoryWhenNothingIsOpen(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	dir := module(t, map[string]string{"discount.go": discountGo, "discount_test.go": discountTestGo})
	pending, err := fast.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if !pending.Settled() {
		t.Error("Settled() = false, want true")
	}
	left, err := filepath.Glob(filepath.Join(tmp, "killmatrix[0-9]*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("directories left after Run: %v", left)
	}
}

func TestSettleTwiceGivesTheSameMatrixAndAddsNothing(t *testing.T) {
	dir := module(t, map[string]string{"discount.go": discountGo, "discount_test.go": discountTestGo})
	pending, err := fast.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	first, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	results := len(first.Results)
	second, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if second != first {
		t.Error("second Settle returned another matrix")
	}
	if len(second.Results) != results || results == 0 {
		t.Errorf("results: %d then %d, want the same and not zero", results, len(second.Results))
	}
}

// The verdicts are saved by Settle, not before, and the next Run replays them.
func TestTheCacheIsSavedBySettleAndReplayed(t *testing.T) {
	dir := module(t, map[string]string{"discount.go": discountGo, "discount_test.go": discountTestGo})
	cacheDir := t.TempDir()
	opts := fast
	opts.CacheDir = cacheDir
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("%d cache files before Settle, want 0", len(files))
	}
	first, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	files, err = os.ReadDir(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("%d cache files after Settle, want 1", len(files))
	}
	again, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	second, err := again.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, fmt.Sprint(second.Verdicts()), fmt.Sprint(first.Verdicts()))
	for _, mu := range second.Mutants {
		if mu.BuildMS != 0 {
			t.Fatalf("M%d: BuildMS = %v on a replay, want 0", mu.ID, mu.BuildMS)
		}
	}
}

func TestAGeneratedFileIsSkipped(t *testing.T) {
	dir := module(t, map[string]string{
		"discount.go":      discountGo,
		"discount_test.go": discountTestGo,
		"gen.go":           "// Code generated by hand. DO NOT EDIT.\n\npackage disc\n\nfunc Gen(a, b int) bool { return a > b }\n",
	})
	pending, err := fast.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	m, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Skipped) != 1 || filepath.Base(m.Skipped[0]) != "gen.go" {
		t.Errorf("Skipped = %v, want gen.go", m.Skipped)
	}
	for _, mu := range m.Mutants {
		if mu.File == "gen.go" {
			t.Errorf("M%d is in the generated file", mu.ID)
		}
	}
}

func TestAPackageWithoutTestsHasAnEmptyMatrix(t *testing.T) {
	dir := module(t, map[string]string{"discount.go": discountGo})
	pending, err := fast.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	m, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Mutants) != 0 || len(m.Tests) != 0 || len(m.Results) != 0 {
		t.Errorf("mutants=%d tests=%d results=%d, want an empty matrix", len(m.Mutants), len(m.Tests), len(m.Results))
	}
}

// A kill that fails alongside the original stays open. The binary stays on
// disk until Settle, which decides it and removes the directory.
func TestAnOpenKillKeepsTheDirectoryUntilSettle(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	loadGo, err := os.ReadFile("testdata/load/load.go")
	if err != nil {
		t.Fatal(err)
	}
	loadTestGo, err := os.ReadFile("testdata/load/load_test.go")
	if err != nil {
		t.Fatal(err)
	}
	dir := module(t, map[string]string{"load.go": string(loadGo), "load_test.go": string(loadTestGo)})
	opts := fast
	opts.Schema = &mutate.Schema{Env: schemata.Env{Active: "ALEL"}} // the fixture reads ALEL
	opts.Workers = 1
	opts.Kill = kill.Policy{Confirm: true, TimeoutPad: 500 * time.Millisecond}
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		markers, _ := filepath.Glob(filepath.Join(tmp, "killmatrix-load-*"))
		for _, m := range markers {
			_ = os.Remove(m)
		}
	}()
	if pending.Settled() {
		t.Fatal("Settled() = true, want a kill left open")
	}
	left, err := filepath.Glob(filepath.Join(tmp, "killmatrix[0-9]*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 {
		t.Fatalf("directories before Settle: %v, want 1", left)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := pending.Settle(cancelled); err == nil {
		t.Fatal("Settle succeeded with its context ended")
	}
	if pending.Settled() {
		t.Fatal("Settled() = true after a Settle that failed")
	}
	m, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !pending.Settled() {
		t.Error("Settled() = false after Settle")
	}
	left, err = filepath.Glob(filepath.Join(tmp, "killmatrix[0-9]*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("directories after Settle: %v, want none", left)
	}
	assert.Prints(t, m, `
	example.com/disc
	  T1 TestPick

	     T1
	  M1 .   load.go:8:5 COR n > 0 → true
	  M2 K   load.go:8:5 COR n > 0 → false
	  M3 K   load.go:8:7 ROR n > 0 → n < 0
	  M4 K   load.go:8:7 ROR n > 0 → n <= 0
	  M5 .   load.go:8:7 ROR n > 0 → n >= 0
	  M6 K   load.go:8:7 ROR n > 0 → n == 0
	  M7 .   load.go:8:7 ROR n > 0 → n != 0
`)
}

// The zero Options are the defaults: three baseline runs find a test that
// fails once as flaky, and a pad of one second leaves a slow mutant run time.
func TestZeroOptionsUseTheDefaults(t *testing.T) {
	dir := module(t, map[string]string{
		"p.go": `package disc
func F(x int) bool { return x > 0 }
`,
		"p_test.go": `package disc
import ("os"; "testing"; "time")
func TestF(t *testing.T) {
	if id := os.Getenv("SCHEMATA_ACTIVE"); id != "" && id != "0" {
		time.Sleep(80 * time.Millisecond)
	}
	if !F(2) { t.Fatal() }
}
func TestTransient(t *testing.T) {
	if _, err := os.Stat("once"); err != nil {
		_ = os.WriteFile("once", nil, 0o600)
		t.Fatal("once")
	}
	if !F(2) { t.Fatal() }
}
`,
	})
	pending, err := mutate.Runner{
		Schema: &mutate.Schema{},
		Filter: mutate.Filter{Choose: func(_ string, ms []mutant.Mutant) ([]int, []int) {
			for i, m := range ms {
				if m.Mutated == "x >= 0" {
					return []int{i}, nil
				}
			}
			return nil, nil
		}},
	}.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	m, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Verdicts()[1]; got != matrix.VerdictSurvived {
		t.Errorf("verdict = %s, want survived: the 80 ms run fits the default pad", got)
	}
	if m.Tests[1].State != matrix.Flaky {
		t.Errorf("TestTransient state = %s, want flaky: three baseline runs, one fails", m.Tests[1].State)
	}
}

// The tests see the mutant that Env.Active names.
func TestEnvNamesTheVariableThatSwitchesAMutantOn(t *testing.T) {
	dir := module(t, map[string]string{
		"p.go": `package disc
func F(x int) bool { return x > 0 }
`,
		"p_test.go": `package disc
import ("os"; "testing")
func TestF(t *testing.T) {
	if os.Getenv("TOOL_MUTANT") == "1" { t.Fatal("mutant 1 is on") }
	if !F(2) { t.Fatal("F(2) is false") }
}
`,
	})
	opts := fast
	opts.Schema = &mutate.Schema{Select: true, Env: schemata.Env{Active: "TOOL_MUTANT", Reach: "TOOL_REACH"}}
	opts.Filter.Choose = func(_ string, mutants []mutant.Mutant) ([]int, []int) {
		for i, m := range mutants {
			if m.Mutated == "x >= 0" {
				return []int{i}, nil
			}
		}
		return nil, nil
	}
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	m, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Verdicts()[1]; got != matrix.VerdictKilled {
		t.Errorf("verdict = %s, want killed: TOOL_MUTANT=1 did not switch the mutant on", got)
	}
}

func TestRunLogsALinePerPackage(t *testing.T) {
	dir := module(t, map[string]string{"discount.go": discountGo, "discount_test.go": discountTestGo})
	var log bytes.Buffer
	opts := fast
	opts.Log = &log
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pending.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "example.com/disc: 3 top-level tests, 3 leaves, 12 mutants") {
		t.Errorf("log = %q", log.String())
	}
}

func TestRunFailsWhenItCannotMakeADirectory(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	dir := module(t, map[string]string{"discount.go": discountGo, "discount_test.go": discountTestGo})
	if _, err := fast.Package(t.Context(), load(t, dir)); err == nil {
		t.Fatal("Run succeeded without a place to build in")
	}
}

type cancelOnLog struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	substr string
	cancel context.CancelFunc
}

func (w *cancelOnLog) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	if strings.Contains(w.buf.String(), w.substr) {
		w.cancel()
	}
	return len(p), nil
}

// The run is cancelled once the baseline is done: Run fails and takes its
// directory with it.
func TestARunThatFailsRemovesItsDirectory(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	dir := module(t, map[string]string{"discount.go": discountGo, "discount_test.go": discountTestGo})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	opts := fast
	opts.Log = &cancelOnLog{substr: "3 top-level tests", cancel: cancel}
	if _, err := opts.Package(ctx, load(t, dir)); err == nil {
		t.Fatal("Run succeeded after its context ended")
	}
	left, err := filepath.Glob(filepath.Join(tmp, "killmatrix[0-9]*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("directories left after a failed Run: %v", left)
	}
}

func TestLogWritesDoNotOverlap(t *testing.T) {
	dir := module(t, map[string]string{"discount.go": discountGo, "discount_test.go": discountTestGo})
	var log overlapWriter
	opts := fast
	opts.Workers = 4
	opts.Log = &log
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pending.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if log.overlapped.Load() {
		t.Error("two writes to Log were inside it at once")
	}
}

func TestRunKeepsPickedMutantsAndIgnoredLines(t *testing.T) {
	dir := module(t, map[string]string{
		"discount.go":      strings.Replace(discountGo, "return price - 20", "return price - 20 //tool:ignore math", 1),
		"discount_test.go": discountTestGo,
	})
	opts := fast
	opts.Filter.Ignore = "tool:ignore"
	opts.Filter.Choose = func(_ string, ms []mutant.Mutant) (keep, ignored []int) {
		for i, mu := range ms {
			if mu.Arid == "tool:ignore" {
				ignored = append(ignored, i)
				continue
			}
			keep = append(keep, i)
		}
		return keep, ignored
	}
	opts.Filter.Pick = func(cs []mutate.Candidate) int { return 0 }
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	m, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Mutants) != 1 || !m.Mutants[0].Schema {
		t.Errorf("got %d mutants (%+v) after Pick, want 1 schema mutant", len(m.Mutants), m.Mutants)
	}
	if len(m.Ignored) == 0 || m.Ignored[0].Reason != "math" {
		t.Errorf("Ignored = %+v, want reason %q", m.Ignored, "math")
	}
}

func TestRunWithoutAnIgnoreDirectiveIgnoresNothing(t *testing.T) {
	dir := module(t, map[string]string{
		"discount.go":      strings.Replace(discountGo, "return price - 20", "return price - 20 //tool:ignore math", 1),
		"discount_test.go": discountTestGo,
	})
	opts := fast
	opts.Filter.Choose = func(_ string, mutants []mutant.Mutant) (keep, ignored []int) {
		for i, mu := range mutants {
			if mu.Arid == "tool:ignore" {
				ignored = append(ignored, i)
				continue
			}
			keep = append(keep, i)
		}
		return keep, ignored
	}
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	m, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Ignored) != 0 {
		t.Errorf("Ignored = %+v, want none: the comment is not a directive", m.Ignored)
	}
}

const twoFunctionsGo = `package two

func Double(n int) int { return n * 2 }

func Triple(n int) int { return n * 3 }
`

const twoFunctionsTestGo = `package two

import "testing"

func TestDouble(t *testing.T) {
	if Double(2) != 4 {
		t.Fatal("double")
	}
}

func TestTriple(t *testing.T) {
	if Triple(2) != 6 {
		t.Fatal("triple")
	}
}
`

// Select runs a test against a mutant only if the baseline saw the test
// reach the function that holds the mutant.
func TestSelectSkipsTestsThatNeverReachedTheMutantsFunction(t *testing.T) {
	dir := module(t, map[string]string{"two.go": twoFunctionsGo, "two_test.go": twoFunctionsTestGo})
	opts := fast
	opts.Kill = kill.Policy{FailFast: true, Infect: false, TimeoutPad: 500 * time.Millisecond}
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	m, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, res := range m.Results {
		name := m.Tests[res.TestID-1].Name
		line := m.Mutants[res.MutantID-1].Line
		if name == "TestDouble" && line == 5 || name == "TestTriple" && line == 3 {
			t.Errorf("%s ran against a mutant on line %d, in the function it never reached", name, line)
		}
	}
	if len(m.Results) == 0 {
		t.Fatal("no results")
	}
}

// Pick sees how many tests reached each candidate and how many infected it.
// Without Select the baseline records no reach, and both are -1.
func TestPickSeesTheReachOfEachCandidate(t *testing.T) {
	for _, tt := range []struct {
		name       string
		withSelect bool
		want       string
	}{
		{"with Select", true, "n * 2 → n / 2: reached 1 infected 1\nn * 3 → n / 3: reached 1 infected 1\n"},
		{"without Select", false, "n * 2 → n / 2: reached -1 infected -1\nn * 3 → n / 3: reached -1 infected -1\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := module(t, map[string]string{"two.go": twoFunctionsGo, "two_test.go": twoFunctionsTestGo})
			opts := fast
			opts.Schema = &mutate.Schema{Select: tt.withSelect}
			var seen []string
			var mu sync.Mutex
			opts.Filter.Pick = func(cs []mutate.Candidate) int {
				mu.Lock()
				defer mu.Unlock()
				for _, c := range cs {
					if c.Mutated == "n / 2" || c.Mutated == "n / 3" {
						seen = append(seen, fmt.Sprintf("%s → %s: reached %d infected %d\n", c.Original, c.Mutated, c.Reached, c.Infected))
					}
				}
				return 0
			}
			pending, err := opts.Package(t.Context(), load(t, dir))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := pending.Settle(t.Context()); err != nil {
				t.Fatal(err)
			}
			slices.Sort(seen)
			assert.EqualText(t, strings.Join(seen, ""), tt.want)
		})
	}
}

// With Pick the cache holds one mutant per line. An exact hit replays those
// and no other, though the run offers every candidate again.
func TestAnExactHitReplaysOnlyTheMutantsPickKept(t *testing.T) {
	dir := module(t, map[string]string{"discount.go": discountGo, "discount_test.go": discountTestGo})
	opts := fast
	opts.CacheDir = t.TempDir()
	opts.Filter.Pick = func(cs []mutate.Candidate) int { return len(cs) - 1 }

	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	first, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	pending, err = opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	second, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Mutants) != 2 {
		t.Fatalf("setup: %d mutants kept, want one per line (2)", len(first.Mutants))
	}
	assert.EqualText(t, fmt.Sprint(second.Verdicts()), fmt.Sprint(first.Verdicts()))
	if second.Candidates != first.Candidates {
		t.Errorf("Candidates = %d on the replay, %d before", second.Candidates, first.Candidates)
	}
	for _, mu := range second.Mutants {
		if mu.BuildMS != 0 || len(mu.Verdict) == 0 {
			t.Errorf("M%d: BuildMS %v, Verdict %q; want a replay", mu.ID, mu.BuildMS, mu.Verdict)
		}
	}
}

// Only tests changed: the kills of tests that did not change are taken from
// the cache, and the survivors run again. Pick leaves out some candidates,
// and the ones taken from the cache must still line up with the ones kept.
func TestPartialReuseLinesUpWithTheMutantsPickKept(t *testing.T) {
	dir := module(t, map[string]string{"discount.go": discountGo, "discount_test.go": discountTestGo})
	opts := fast
	opts.CacheDir = t.TempDir()
	// The survivor of line 4, and the first mutant of line 5, a kill.
	opts.Filter.Pick = func(cs []mutate.Candidate) int {
		for i, c := range cs {
			if c.Mutated == "price >= 100" {
				return i
			}
		}
		return 0
	}
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pending.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	added := discountTestGo + `
func TestVIPAt100(t *testing.T) {
	if got := Discount(100, true); got != 100 {
		t.Fatalf("got %d, want 100", got)
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "discount_test.go"), []byte(added), 0o600); err != nil {
		t.Fatal(err)
	}
	pending, err = opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	reused, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	fresh := opts
	fresh.CacheDir = ""
	pending, err = fresh.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	want, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, fmt.Sprint(reused.Verdicts()), fmt.Sprint(want.Verdicts()))
	for _, res := range reused.Results {
		if mu := reused.Mutants[slices.IndexFunc(reused.Mutants, func(mu matrix.Mutant) bool { return mu.ID == res.MutantID })]; mu.Verdict != "" {
			t.Errorf("M%d came from the cache and ran again", mu.ID)
		}
	}
	var got []string
	for _, mu := range reused.Mutants {
		got = append(got, fmt.Sprintf("%s: from the cache %v, now %s", mu.Mutated, mu.Verdict != "", reused.Verdicts()[mu.ID]))
	}
	assert.EqualText(t, strings.Join(got, "\n")+"\n", `
		price >= 100: from the cache false, now killed
		price + 20: from the cache true, now killed
	`)
}

const doubleGo = `package dbl

func Double(n int) int { return n * 2 }
`

const doubleTestGo = `package dbl

import "testing"

func TestDouble(t *testing.T) {
	if Double(3) != 6 {
		t.Fatal("double")
	}
}

func TestUnrelated(t *testing.T) {
	_ = %d
}
`

// When every verdict can be taken from the cache, the run builds nothing and
// still saves the entry of the changed tests.
func TestAPackageWhoseKillsAllHoldIsNotBuiltAndIsSaved(t *testing.T) {
	dir := module(t, map[string]string{"double.go": doubleGo, "double_test.go": fmt.Sprintf(doubleTestGo, 1)})
	cacheDir := t.TempDir()
	opts := fast
	opts.CacheDir = cacheDir
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	first, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(cacheDir, "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("cache files = %v, %v; want one", files, err)
	}
	before, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range first.Verdicts() {
		if v != matrix.VerdictKilled {
			t.Fatalf("setup: verdicts %v, want all killed", first.Verdicts())
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "double_test.go"), []byte(fmt.Sprintf(doubleTestGo, 2)), 0o600); err != nil {
		t.Fatal(err)
	}
	pending, err = opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	second, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, fmt.Sprint(second.Verdicts()), fmt.Sprint(first.Verdicts()))
	for _, mu := range second.Mutants {
		if mu.BuildMS != 0 || len(second.Tests) != 0 {
			t.Errorf("M%d: BuildMS %v, %d tests; want nothing built or run", mu.ID, mu.BuildMS, len(second.Tests))
		}
	}
	after, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(after) == string(before) {
		t.Error("the entry of the changed tests was not saved")
	}
}

// A mutant that builds on its own is not built again when its kill is taken
// from the cache.
func TestPartialReuseDoesNotBuildAKillAgainThatBuildsOnItsOwn(t *testing.T) {
	dir := module(t, map[string]string{"discount.go": discountGo, "discount_test.go": discountTestGo})
	opts := fast
	opts.Schema = nil
	opts.CacheDir = t.TempDir()
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	first, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	added := discountTestGo + `
func TestVIPAt100(t *testing.T) {
	if got := Discount(100, true); got != 100 {
		t.Fatalf("got %d, want 100", got)
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "discount_test.go"), []byte(added), 0o600); err != nil {
		t.Fatal(err)
	}
	pending, err = opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	second, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i, mu := range second.Mutants {
		got = append(got, fmt.Sprintf("M%d: was %s, now %s, built again %v", mu.ID, first.Verdicts()[first.Mutants[i].ID], second.Verdicts()[mu.ID], mu.BuildMS != 0))
	}
	if first.Verdicts()[5] != matrix.VerdictSurvived || second.Verdicts()[5] != matrix.VerdictKilled || second.Mutants[4].BuildMS == 0 {
		t.Errorf("M5, the survivor, should be built again and killed by the new test: %s", strings.Join(got, "\n"))
	}
	for _, mu := range second.Mutants {
		if mu.ID != 5 && mu.BuildMS != 0 {
			t.Errorf("M%d was killed before and built again", mu.ID)
		}
	}
}

// Cancelled once the baseline has started, the run fails before it goes on
// to the mutants, and takes its directory with it.
func TestARunCancelledDuringTheBaselineFails(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	marker := filepath.Join(t.TempDir(), "started")
	dir := module(t, map[string]string{"discount.go": discountGo, "discount_test.go": fmt.Sprintf(`package disc

import ("os"; "testing"; "time")

func TestStarted(t *testing.T) {
	if err := os.WriteFile(%q, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if Discount(120, true) != 100 {
		t.Fatal("discount")
	}
}
`, marker)})
	ctx, cancel := cancelOnFile(t, marker)
	defer cancel()
	log := &cancelOnLog{substr: "never", cancel: cancel}
	opts := fast
	opts.Log = log
	if _, err := opts.Package(ctx, load(t, dir)); err == nil {
		t.Fatal("Package succeeded after its context ended")
	}
	if strings.Contains(log.buf.String(), "top-level tests") {
		t.Errorf("the run went on past the baseline: %q", log.buf.String())
	}
	left, err := filepath.Glob(filepath.Join(tmp, "killmatrix[0-9]*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("directories left after a failed Package: %v", left)
	}
}

// Every test marks that it runs by making a file, counts the files that are
// there, and leaves a note of the count.
const concurrencyTestGo = `package conc

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func track(t *testing.T) {
	dir := os.Getenv("TRACK_DIR")
	mark := filepath.Join(dir, fmt.Sprintf("running-%d", os.Getpid()))
	if err := os.WriteFile(mark, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	running, _ := filepath.Glob(filepath.Join(dir, "running-*"))
	note := filepath.Join(dir, fmt.Sprintf("seen-%d-%d", os.Getpid(), len(running)))
	_ = os.WriteFile(note, nil, 0o600)
	time.Sleep(60 * time.Millisecond)
	_ = os.Remove(mark)
}

func TestOne(t *testing.T) { track(t); if Add(1, 1) != 2 { t.Fatal() } }
func TestTwo(t *testing.T) { track(t); if Add(2, 2) != 4 { t.Fatal() } }
func TestThree(t *testing.T) { track(t); if Add(3, 3) != 6 { t.Fatal() } }
func TestFour(t *testing.T) { track(t); if Add(4, 4) != 8 { t.Fatal() } }
`

func mostAtOnce(t *testing.T, trackDir string) int {
	t.Helper()
	notes, err := filepath.Glob(filepath.Join(trackDir, "seen-*"))
	if err != nil {
		t.Fatal(err)
	}
	most := 0
	for _, note := range notes {
		var pid, n int
		if _, err := fmt.Sscanf(filepath.Base(note), "seen-%d-%d", &pid, &n); err != nil {
			t.Fatal(err)
		}
		most = max(most, n)
	}
	return most
}

// Workers is how many build and test processes run at once, in the baseline
// and against mutants. One worker never has two tests running.
func TestOneWorkerRunsOneProcessAtATime(t *testing.T) {
	trackDir := t.TempDir()
	t.Setenv("TRACK_DIR", trackDir)
	dir := module(t, map[string]string{
		"conc.go":      "package conc\n\nfunc Add(a, b int) int { return a + b }\n",
		"conc_test.go": concurrencyTestGo,
	})
	opts := mutate.Runner{BaselineRuns: 1, Workers: 1, Kill: kill.Policy{TimeoutPad: 5 * time.Second}}
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pending.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if most := mostAtOnce(t, trackDir); most != 1 {
		t.Errorf("most tests running at once = %d, want 1 (and some ran)", most)
	}
}

// Without the cap the same tests overlap, so the test above measures the cap.
func TestFourWorkersRunProcessesSideBySide(t *testing.T) {
	trackDir := t.TempDir()
	t.Setenv("TRACK_DIR", trackDir)
	dir := module(t, map[string]string{
		"conc.go":      "package conc\n\nfunc Add(a, b int) int { return a + b }\n",
		"conc_test.go": concurrencyTestGo,
	})
	opts := mutate.Runner{BaselineRuns: 1, Workers: 4, Kill: kill.Policy{TimeoutPad: 5 * time.Second}}
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pending.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if most := mostAtOnce(t, trackDir); most < 2 {
		t.Errorf("most tests running at once = %d, want at least 2 with 4 workers", most)
	}
}

// The budget of a lone Package is its own, and its matrix says so.
func TestSettleOfAPackageReportsItsTimeoutBudget(t *testing.T) {
	pkgs, err := packages.Load(&packages.Config{
		Dir:  "testdata",
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedModule,
	}, "./loop")
	if err != nil {
		t.Fatal(err)
	}
	opts := mutate.Runner{Workers: 2, BaselineRuns: 1, Schema: &mutate.Schema{Select: true}, TimeoutBudget: time.Nanosecond, Kill: kill.Policy{TimeoutPad: 50 * time.Millisecond, FailFast: true, Confirm: true}}
	pending, err := opts.Package(t.Context(), pkgs[0])
	if err != nil {
		t.Fatal(err)
	}
	m, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if m.TimeoutBudget != time.Nanosecond || m.Unrechecked != 1 {
		t.Errorf("TimeoutBudget %v, Unrechecked %d; want 1ns and 1", m.TimeoutBudget, m.Unrechecked)
	}
}

// With a cache, Package loads the fingerprint of its package. When that
// fails, so does Package, and nothing is left behind.
func TestPackageFailsWhenItCannotFingerprintItsPackage(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	// No mutants, so without the error nothing else would stop the run.
	dir := module(t, map[string]string{"x.go": "package disc\n\nvar X = 1\n"})
	pkg := load(t, dir)
	pkg.PkgPath = "example.com/disc/missing" // go list cannot find it
	opts := fast
	opts.CacheDir = t.TempDir()
	if _, err := opts.Package(t.Context(), pkg); err == nil {
		t.Fatal("Package succeeded though go list cannot find its package")
	}
	left, err := filepath.Glob(filepath.Join(tmp, "killmatrix[0-9]*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("directories left after a failed Package: %v", left)
	}
}

// Without a Schema every mutant builds on its own.
func TestWithoutASchemaEveryMutantBuildsOnItsOwn(t *testing.T) {
	dir := module(t, map[string]string{"discount.go": discountGo, "discount_test.go": discountTestGo})
	opts := fast
	opts.Schema = nil
	pending, err := opts.Package(t.Context(), load(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	m, err := pending.Settle(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Mutants) == 0 {
		t.Fatal("no mutants")
	}
	for _, mu := range m.Mutants {
		if mu.Schema {
			t.Errorf("M%d ran in a schema binary though there is no Schema", mu.ID)
		}
	}
}
