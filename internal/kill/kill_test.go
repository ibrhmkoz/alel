package kill_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/internal/kill"
	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/internal/schemata"
	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/gotest"
)

// The fixture is one test binary whose tests do what a plan file in their
// working directory says: each line is "TestName mutantID action", and the
// mutant that is switched on is the one named in the ALEL environment
// variable, 0 for the original code. An action is fail, sleep (past any
// limit), crash, failfirst (fail the first time in this directory),
// failtwice, sleepfirst (sleep the first time), sleepthenfail (sleep the
// first time, fail after) or crashfirst.
const fixture = `package khelper

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func init() {
	id, _ := strconv.Atoi(os.Getenv("ALEL"))
	plan, _ := os.ReadFile("plan.txt")
	if strings.Contains(string(plan), "INIT "+strconv.Itoa(id)+" crash") {
		os.Exit(3)
	}
}

func act(t *testing.T, name string) {
	id, _ := strconv.Atoi(os.Getenv("ALEL"))
	plan, _ := os.ReadFile("plan.txt")
	for _, line := range strings.Split(string(plan), "\n") {
		f := strings.Fields(line)
		if len(f) != 3 || f[0] != name || f[1] != strconv.Itoa(id) {
			continue
		}
		switch f[2] {
		case "fail":
			t.Fatal("planned failure")
		case "sleep":
			time.Sleep(10 * time.Second)
		case "crash":
			os.Exit(3)
		case "sleepfirst":
			marker := fmt.Sprintf("seen-%s-%d", name, id)
			if _, err := os.Stat(marker); err != nil {
				_ = os.WriteFile(marker, nil, 0o600)
				time.Sleep(10 * time.Second)
			}
		case "sleepthenfail":
			marker := fmt.Sprintf("seen-%s-%d", name, id)
			if _, err := os.Stat(marker); err != nil {
				_ = os.WriteFile(marker, nil, 0o600)
				time.Sleep(10 * time.Second)
			}
			t.Fatal("planned failure after the first time")
		case "crashfirst":
			marker := fmt.Sprintf("seen-%s-%d", name, id)
			if _, err := os.Stat(marker); err != nil {
				_ = os.WriteFile(marker, nil, 0o600)
				os.Exit(3)
			}
		case "failtwice":
			count, _ := os.ReadFile(fmt.Sprintf("count-%s-%d", name, id))
			_ = os.WriteFile(fmt.Sprintf("count-%s-%d", name, id), append(count, 'x'), 0o600)
			if len(count) < 2 {
				t.Fatal("first or second time")
			}
		case "failfirst":
			marker := fmt.Sprintf("seen-%s-%d", name, id)
			if _, err := os.Stat(marker); err != nil {
				_ = os.WriteFile(marker, nil, 0o600)
				t.Fatal("first time")
			}
		}
	}
}

func TestA(t *testing.T) { act(t, "TestA") }
func TestB(t *testing.T) { act(t, "TestB") }
func TestC(t *testing.T) { act(t, "TestC") }
func TestD(t *testing.T) { act(t, "TestD") }
func TestP1(t *testing.T) { t.Parallel(); act(t, "TestP1") }
func TestP2(t *testing.T) { t.Parallel(); act(t, "TestP2") }
func TestS(t *testing.T) {
	t.Run("one", func(t *testing.T) { act(t, "TestS/one") })
	t.Run("two", func(t *testing.T) { act(t, "TestS/two") })
}
`

// fixtureDir holds the built fixture until the tests end.
var (
	fixtureMu  sync.Mutex
	fixtureDir string
)

func TestMain(m *testing.M) {
	code := m.Run()
	fixtureMu.Lock()
	if fixtureDir != "" {
		_ = os.RemoveAll(fixtureDir)
	}
	fixtureMu.Unlock()
	os.Exit(code)
}

// binary builds the fixture once.
var binary = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "kill-fixture")
	if err != nil {
		return "", err
	}
	fixtureMu.Lock()
	fixtureDir = dir
	fixtureMu.Unlock()
	for name, text := range map[string]string{"go.mod": "module khelper\n\ngo 1.21\n", "k_test.go": fixture} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			return "", err
		}
	}
	bin := filepath.Join(dir, "khelper.test")
	if out, err := gotest.Build(context.Background(), dir, bin, ""); err != nil {
		return "", fmt.Errorf("%w\n%s", err, out)
	}
	// Run it once so the first timed run does not pay for a cold start.
	if _, err := gotest.List(context.Background(), dir, bin); err != nil {
		return "", err
	}
	return bin, nil
})

// runner returns a Runner that runs the fixture in dir, whose plan.txt holds
// plan.
func runner(t *testing.T, plan string) kill.Runner {
	t.Helper()
	bin, err := binary()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "plan.txt"), []byte(plan), 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(id int) []string { return []string{fmt.Sprintf("%s=%d", schemata.EnvVar, id)} }
	return kill.Runner{
		Run: func(ctx context.Context, top string, limit time.Duration, id int) gotest.Report {
			return gotest.Run(ctx, bin, gotest.Options{Dir: dir, Tests: []string{top}, Limit: limit, Env: env(id)})
		},
		RunBatch: func(ctx context.Context, tops []string, limit time.Duration, id int) gotest.Report {
			return gotest.Run(ctx, bin, gotest.Options{Dir: dir, Tests: tops, Limit: limit, Env: env(id), FailFast: len(tops) > 1})
		},
		TimeoutFactor: 1,
		TimeoutPad:    time.Second,
	}
}

func tests(names ...string) []killmatrix.Test {
	var out []killmatrix.Test
	for i, name := range names {
		out = append(out, killmatrix.Test{ID: i + 1, Name: name, BaselineMS: 1, State: killmatrix.OK})
	}
	return out
}

type results string

func (r results) String() string { return string(r) }

func show(rs []killmatrix.Result) results {
	var b strings.Builder
	for _, r := range rs {
		fmt.Fprintf(&b, "M%d T%d %s", r.MutantID, r.TestID, r.Status)
		if r.Skipped {
			b.WriteString(" (skipped)")
		}
		b.WriteString("\n")
	}
	return results(b.String())
}

func TestEveryTestRunsAgainstTheMutant(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 fail\nTestC 1 fail\n")
	var log strings.Builder
	r.Log = &log
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA", "TestB", "TestC"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 killed
		M1 T2 survived
		M1 T3 killed
	`)
	if log.String() != "M1 done\n" {
		t.Errorf("log = %q, want %q", log.String(), "M1 done\n")
	}
}

func TestSubtestsAreLeavesOfOneRun(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestS/one 1 fail\n")
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestS/one", "TestS/two"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 killed
		M1 T2 survived
	`)
}

func TestFlakyAndFailingTestsDoNotRun(t *testing.T) {
	t.Parallel()
	for _, failFast := range []bool{false, true} {
		r := runner(t, "TestA 1 fail\nTestB 1 fail\n")
		r.FailFast = failFast
		ts := tests("TestA", "TestB", "TestC")
		ts[0].State = killmatrix.Flaky
		ts[1].State = killmatrix.Failing
		got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, ts, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		assert.Prints(t, show(got), `
			M1 T3 survived
		`)
	}
}

// A test that never reached the function of the mutant cannot fail on it.
func TestATestThatNeverReachedTheMutantsFunctionIsSkipped(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 fail\nTestB 1 fail\n")
	reached := map[string]map[int]bool{"TestA": {7: true}, "TestB": {8: true}}
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA", "TestB"), reached, nil, map[int]int{1: 7})
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 killed
		M1 T2 survived (skipped)
	`)
}

// A mutant outside any function (a package variable) is reached by every test.
func TestAMutantOutsideAnyFunctionIsReachedByEveryTest(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestB 1 fail\n")
	reached := map[string]map[int]bool{"TestA": {}, "TestB": {}}
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA", "TestB"), reached, nil, map[int]int{1: -1})
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 killed
	`)
}

func TestConfirmKeepsAKillThatRepeats(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 fail\n")
	r.Confirm = true
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, tests("TestA"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 killed
	`)
}

func TestConfirmDoesNotCountAKillThatDoesNotRepeat(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 failfirst\n")
	r.Confirm = true
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, tests("TestA"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 flaky
	`)
}

// The original fails too: the machine may be too loaded to tell. Settle
// decides, with nothing else running.
func TestSettleDecidesAKillTheOriginalClouded(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		plan string
		want string
	}{
		"the original passes alone": {"TestA 1 fail\nTestA 0 failfirst\n", "M1 T1 killed\n"},
		"the original fails alone":  {"TestA 1 fail\nTestA 0 fail\n", "M1 T1 flaky\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := runner(t, c.plan)
			r.Confirm = true
			ts := tests("TestA")
			mu := killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}
			got, err := r.Tests(t.Context(), mu, ts, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got[0].Status == killmatrix.Killed {
				t.Fatalf("status %s, want the kill left open", got[0].Status)
			}
			if err := r.Settle(t.Context(), ts, [][]killmatrix.Result{got}); err != nil {
				t.Fatal(err)
			}
			assert.Prints(t, show(got), c.want)
		})
	}
}

func TestSettleLeavesSettledResultsAlone(t *testing.T) {
	t.Parallel()
	r := runner(t, "")
	got := [][]killmatrix.Result{{{MutantID: 1, TestID: 1, Status: killmatrix.Killed}, {MutantID: 1, TestID: 2, Status: killmatrix.Survived}}}
	if err := r.Settle(t.Context(), tests("TestA", "TestB"), got); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got[0]), `
		M1 T1 killed
		M1 T2 survived
	`)
}

func TestFailFastRunsTheFastestFirstAndStopsAtTheKill(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 fail\nTestC 1 fail\n")
	r.FailFast = true
	ts := tests("TestA", "TestB", "TestC", "TestD")
	ts[0].BaselineMS = 200 // slow: runs alone, last
	ts[1].BaselineMS = 1
	ts[2].BaselineMS = 2 // fails, in the batch of the fast ones
	ts[3].BaselineMS = 3
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, ts, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T2 survived
		M1 T3 killed
	`)
}

func TestFailFastRunsASlowTestAloneAfterTheFastOnes(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 fail\n")
	r.FailFast = true
	ts := tests("TestA", "TestB")
	ts[0].BaselineMS = 300
	ts[1].BaselineMS = 60
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, ts, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T2 survived
		M1 T1 killed
	`)
}

func TestFailFastOfTestsThatAllPassRecordsEveryOne(t *testing.T) {
	t.Parallel()
	r := runner(t, "")
	r.FailFast = true
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA", "TestB", "TestC"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 survived
		M1 T3 survived
	`)
}

func TestFailFastLeavesOutATestThatNeverReachedTheFunction(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestB 1 fail\n")
	r.FailFast = true
	reached := map[string]map[int]bool{"TestA": {7: true}, "TestB": {8: true}}
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA", "TestB"), reached, nil, map[int]int{1: 7})
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
	`)
}

func TestFailFastRunsTestsOfAMutantOutsideAnyFunction(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestB 1 fail\n")
	r.FailFast = true
	reached := map[string]map[int]bool{"TestA": {}, "TestB": {}}
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA", "TestB"), reached, nil, map[int]int{1: -1})
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 killed
	`)
}

func TestFailFastRunsAllWhenTheMutantHasNoFunctionEntry(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestB 1 fail\n")
	r.FailFast = true
	reached := map[string]map[int]bool{"TestA": {}, "TestB": {}}
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA", "TestB"), reached, nil, map[int]int{2: 7})
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 killed
	`)
}

// A test that ran the mutant's site and never saw a value differ cannot kill
// it, so it does not run: here it would kill the mutant.
func TestInfectSkipsATestTheMutantNeverInfected(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 fail\nTestB 1 fail\n")
	r.FailFast = true
	r.Infect = true
	site := map[string]schemata.Reach{
		"TestA": schemata.ParseReach([]byte("1\n")),
		"TestB": schemata.ParseReach([]byte("1\n-1\n")),
	}
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA", "TestB"), nil, site, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 killed
	`)
}

func TestInfectIsOffUnlessAsked(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 fail\n")
	r.FailFast = true
	site := map[string]schemata.Reach{"TestA": schemata.ParseReach([]byte("1\n"))}
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA"), nil, site, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 killed
	`)
}

func TestFailFastTimeoutStopsTheMutant(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 sleep\n")
	r.FailFast = true
	r.TimeoutPad = 200 * time.Millisecond
	ts := tests("TestA", "TestB")
	ts[0].BaselineMS = 100
	ts[1].BaselineMS = 200
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, ts, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 timeout
	`)
}

func TestAPlainRunReportsATimeout(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 sleep\n")
	r.TimeoutPad = 200 * time.Millisecond
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA", "TestB"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 timeout
		M1 T2 survived
	`)
}

// With Confirm, a timeout runs again at three times the limit. The fixture
// sleeps every time, so the second run times out too, and the budget is not
// spent.
func TestConfirmRunsATimeoutAgainAtALongerLimit(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 sleep\n")
	r.FailFast = true
	r.Confirm = true
	r.TimeoutPad = 100 * time.Millisecond
	budget := kill.NewBudget(time.Hour)
	r.Budget = budget
	inner := r.Run
	var limits []time.Duration
	r.Run = func(ctx context.Context, top string, limit time.Duration, id int) gotest.Report {
		limits = append(limits, limit)
		return inner(ctx, top, limit, id)
	}
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, tests("TestA"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 timeout
	`)
	if want := []time.Duration{303 * time.Millisecond}; fmt.Sprint(limits) != fmt.Sprint(want) {
		t.Errorf("limits of single runs = %v, want %v (one run, at three times the 101ms of the batch)", limits, want)
	}
	if budget.Unrechecked() != 0 {
		t.Errorf("Unrechecked() = %d, want 0: the budget was not spent", budget.Unrechecked())
	}
}

// Once the budget is spent a timeout is taken as final, and counted.
func TestASpentBudgetTakesATimeoutAsFinal(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 sleep\n")
	r.FailFast = true
	r.Confirm = true
	r.TimeoutPad = 100 * time.Millisecond
	budget := kill.NewBudget(time.Nanosecond)
	r.Budget = budget
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, tests("TestA"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 timeout
	`)
	if budget.Unrechecked() != 1 {
		t.Errorf("Unrechecked() = %d, want 1", budget.Unrechecked())
	}
}

// One test of a batch crashes the process: the tests before it passed, the
// crash is the kill, and nothing after it is blamed.
func TestACrashInABatchIsAttributedToItsTest(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestB 1 crash\n")
	r.FailFast = true
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA", "TestB", "TestC"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 killed
	`)
}

func TestFailFastConfirmsAKillInABatch(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestB 1 failfirst\n")
	r.FailFast = true
	r.Confirm = true
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, tests("TestA", "TestB", "TestC"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 flaky
		M1 T3 survived
	`)
}

func TestFailFastWithASubtestKillRecordsEveryLeaf(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestS/two 1 fail\n")
	r.FailFast = true
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestS/one", "TestS/two"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 killed
	`)
}

func TestACancelledContextEndsTheRun(t *testing.T) {
	t.Parallel()
	r := runner(t, "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, failFast := range []bool{false, true} {
		r.FailFast = failFast
		if _, err := r.Tests(ctx, killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA"), nil, nil, nil); err == nil {
			t.Errorf("FailFast=%v: no error with a cancelled context", failFast)
		}
	}
	got := [][]killmatrix.Result{{{MutantID: 1, TestID: 1, Status: kill.Unsettled}}}
	if err := r.Settle(ctx, tests("TestA"), got); err == nil {
		t.Error("Settle: no error with a cancelled context")
	}
}

func TestFailFastLogsEachMutantOnce(t *testing.T) {
	t.Parallel()
	r := runner(t, "")
	r.FailFast = true
	var log strings.Builder
	r.Log = &log
	if _, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 4, Compiled: true}, tests("TestA"), nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if log.String() != "M4 done\n" {
		t.Errorf("log = %q, want %q", log.String(), "M4 done\n")
	}
}

// A batch has the limit of the sum of its tests' baselines.
func TestABatchHasTheSumOfItsBaselinesAsItsLimit(t *testing.T) {
	t.Parallel()
	r := runner(t, "")
	r.FailFast = true
	r.TimeoutFactor = 2
	r.TimeoutPad = 500 * time.Millisecond
	inner := r.RunBatch
	var limits []time.Duration
	r.RunBatch = func(ctx context.Context, tops []string, limit time.Duration, id int) gotest.Report {
		limits = append(limits, limit)
		return inner(ctx, tops, limit, id)
	}
	ts := tests("TestA", "TestB", "TestC")
	ts[0].BaselineMS, ts[1].BaselineMS, ts[2].BaselineMS = 3, 5, 7
	if _, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, ts, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if want := []time.Duration{530 * time.Millisecond}; fmt.Sprint(limits) != fmt.Sprint(want) {
		t.Errorf("limits = %v, want %v", limits, want)
	}
}

// The last test of a batch fails and does not repeat: nothing is left over.
func TestAFlakyKillOfTheLastTestOfABatchLeavesNothingToRun(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestC 1 failfirst\n")
	r.FailFast = true
	r.Confirm = true
	inner := r.RunBatch
	var batches []string
	r.RunBatch = func(ctx context.Context, tops []string, limit time.Duration, id int) gotest.Report {
		batches = append(batches, strings.Join(tops, "+"))
		return inner(ctx, tops, limit, id)
	}
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, tests("TestA", "TestB", "TestC"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 survived
		M1 T3 flaky
	`)
	if want := "TestA+TestB+TestC"; fmt.Sprint(batches) != fmt.Sprint([]string{want}) {
		t.Errorf("batches = %v, want one of %s", batches, want)
	}
}

// The tests after a failed one in a batch did not run, so they run again.
func TestTheTestsAfterAFlakyKillInABatchRunAgain(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 failfirst\n")
	r.FailFast = true
	r.Confirm = true
	inner := r.RunBatch
	var batches []string
	r.RunBatch = func(ctx context.Context, tops []string, limit time.Duration, id int) gotest.Report {
		batches = append(batches, strings.Join(tops, "+"))
		return inner(ctx, tops, limit, id)
	}
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, tests("TestA", "TestB", "TestC"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 flaky
		M1 T2 survived
		M1 T3 survived
	`)
	if want := []string{"TestA+TestB+TestC", "TestB+TestC"}; fmt.Sprint(batches) != fmt.Sprint(want) {
		t.Errorf("batches = %v, want %v", batches, want)
	}
}

// A batch times out in its second test. The first passed, the third never
// started. The second runs again alone, at a longer limit, and passes.
func TestATimeoutInABatchIsRunAloneAndTheRestFollows(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestB 1 sleepfirst\n")
	r.FailFast = true
	r.Confirm = true
	r.TimeoutPad = 300 * time.Millisecond
	r.Budget = kill.NewBudget(time.Hour)
	inner := r.RunBatch
	var batches []string
	r.RunBatch = func(ctx context.Context, tops []string, limit time.Duration, id int) gotest.Report {
		batches = append(batches, strings.Join(tops, "+"))
		return inner(ctx, tops, limit, id)
	}
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, tests("TestA", "TestB", "TestC"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 survived
		M1 T3 survived
	`)
	if want := []string{"TestA+TestB+TestC", "TestC"}; fmt.Sprint(batches) != fmt.Sprint(want) {
		t.Errorf("batches = %v, want %v", batches, want)
	}
}

// Without Confirm the timeout in a batch is final, and the rest never runs.
func TestATimeoutInABatchWithoutConfirmIsFinal(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestB 1 sleep\n")
	r.FailFast = true
	r.TimeoutPad = 300 * time.Millisecond
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA", "TestB", "TestC"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 timeout
	`)
}

// A timeout in a batch whose recheck times out too is a timeout.
func TestATimeoutInABatchThatRepeatsIsATimeout(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestB 1 sleep\n")
	r.FailFast = true
	r.Confirm = true
	r.TimeoutPad = 300 * time.Millisecond
	r.Budget = kill.NewBudget(time.Hour)
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, tests("TestA", "TestB", "TestC"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 timeout
	`)
}

// Two parallel tests are running when the process dies: nobody can say whose
// fault it was, so each runs alone, and the first alone is the kill.
func TestAmbiguousFailureRunsEachTestAlone(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestP1 1 crash\nTestP2 1 sleep\n")
	r.FailFast = true
	inner := r.RunBatch
	var batches []string
	r.RunBatch = func(ctx context.Context, tops []string, limit time.Duration, id int) gotest.Report {
		batches = append(batches, strings.Join(tops, "+"))
		return inner(ctx, tops, limit, id)
	}
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestP1", "TestP2"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 killed
	`)
	if want := []string{"TestP1+TestP2", "TestP1"}; fmt.Sprint(batches) != fmt.Sprint(want) {
		t.Errorf("batches = %v, want %v", batches, want)
	}
}

func TestAResultHasTheTimeTheRunTookInMilliseconds(t *testing.T) {
	t.Parallel()
	r := runner(t, "")
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ms := got[0].MS; ms <= 0 || ms > 20000 {
		t.Errorf("MS = %v, want the milliseconds of a short run", ms)
	}
}

// A test that takes 60 ms or more runs alone, and its kill is confirmed there.
func TestASlowTestsKillIsConfirmedAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		plan   string
		schema bool
		want   string
	}{
		"it repeats":                          {"TestA 1 fail\n", true, "M1 T1 killed\n"},
		"it does not repeat":                  {"TestA 1 failfirst\n", true, "M1 T1 flaky\n"},
		"the original fails too":              {"TestA 1 fail\nTestA 0 failfirst\n", true, "M1 T1 recheck\n"},
		"the original fails, no schema":       {"TestA 1 fail\nTestA 0 fail\n", false, "M1 T1 killed\n"},
		"the original fails first, no repeat": {"TestA 1 failfirst\nTestA 0 fail\n", true, "M1 T1 flaky\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := runner(t, c.plan)
			r.FailFast = true
			r.Confirm = true
			ts := tests("TestA")
			ts[0].BaselineMS = 60
			got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: c.schema}, ts, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			assert.Prints(t, show(got), c.want)
		})
	}
}

// A slow test times out, runs again at a longer limit and passes: the
// timeout was load, and the mutant survives.
func TestATimeoutThatPassesOnTheSecondRunIsASurvivor(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 sleepfirst\n")
	r.FailFast = true
	r.Confirm = true
	r.TimeoutPad = 300 * time.Millisecond
	r.Budget = kill.NewBudget(time.Hour)
	ts := tests("TestA")
	ts[0].BaselineMS = 60
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, ts, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
	`)
}

// The last test of a batch times out once: nothing follows it.
func TestATimeoutInTheLastTestOfABatchLeavesNothingToRun(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestB 1 sleepfirst\n")
	r.FailFast = true
	r.Confirm = true
	r.TimeoutPad = 300 * time.Millisecond
	r.Budget = kill.NewBudget(time.Hour)
	inner := r.RunBatch
	var batches []string
	r.RunBatch = func(ctx context.Context, tops []string, limit time.Duration, id int) gotest.Report {
		batches = append(batches, strings.Join(tops, "+"))
		return inner(ctx, tops, limit, id)
	}
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, tests("TestA", "TestB"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 survived
	`)
	if want := []string{"TestA+TestB"}; fmt.Sprint(batches) != fmt.Sprint(want) {
		t.Errorf("batches = %v, want %v", batches, want)
	}
}

// A crash that does not repeat is no kill, and the tests after it run again.
func TestACrashThatDoesNotRepeatLetsTheRestRun(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tests   []string
		batches []string
	}{
		"a test follows": {[]string{"TestA", "TestB", "TestC"}, []string{"TestA+TestB+TestC", "TestC"}},
		"it is the last": {[]string{"TestA", "TestB"}, []string{"TestA+TestB"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := runner(t, "TestB 1 crashfirst\n")
			r.FailFast = true
			r.Confirm = true
			inner := r.RunBatch
			var batches []string
			r.RunBatch = func(ctx context.Context, tops []string, limit time.Duration, id int) gotest.Report {
				batches = append(batches, strings.Join(tops, "+"))
				return inner(ctx, tops, limit, id)
			}
			got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, tests(c.tests...), nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got[1].Status != killmatrix.FlakyKill {
				t.Errorf("TestB is %s, want flaky: %v", got[1].Status, show(got))
			}
			if fmt.Sprint(batches) != fmt.Sprint(c.batches) {
				t.Errorf("batches = %v, want %v", batches, c.batches)
			}
		})
	}
}

// The mutant fails twice, the original once: Settle runs them alone, and the
// mutant passes. It was load.
func TestSettleCallsAKillThatDoesNotRepeatAloneFlaky(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestA 1 failtwice\nTestA 0 failfirst\n")
	r.Confirm = true
	ts := tests("TestA")
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true, Schema: true}, ts, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), "M1 T1 recheck\n")
	if err := r.Settle(t.Context(), ts, [][]killmatrix.Result{got}); err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), "M1 T1 flaky\n")
}

// Leaves of one top-level test share the two runs of Settle.
func TestSettleRunsATopLevelTestOnceForAllItsLeaves(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestS/one 1 fail\nTestS/two 1 fail\nTestS/one 0 failfirst\n")
	var runs []string
	inner := r.Run
	r.Run = func(ctx context.Context, top string, limit time.Duration, id int) gotest.Report {
		runs = append(runs, fmt.Sprintf("%s@%d", top, id))
		return inner(ctx, top, limit, id)
	}
	got := [][]killmatrix.Result{{{MutantID: 1, TestID: 1, Status: kill.Unsettled}, {MutantID: 1, TestID: 2, Status: kill.Unsettled}}}
	if err := r.Settle(t.Context(), tests("TestS/one", "TestS/two"), got); err != nil {
		t.Fatal(err)
	}
	if want := []string{"TestS@0", "TestS@1"}; fmt.Sprint(runs) != fmt.Sprint(want) {
		t.Errorf("runs = %v, want %v", runs, want)
	}
	// The one run of the original failed in TestS/one, not in TestS/two.
	assert.Prints(t, show(got[0]), `
		M1 T1 flaky
		M1 T2 killed
	`)
}

// A batch times out in its second test, which on its own fails: that is a kill,
// and the third test never runs.
func TestATimeoutInABatchThatFailsAloneIsAKill(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestB 1 sleepthenfail\n")
	r.FailFast = true
	r.Confirm = true
	r.TimeoutPad = 300 * time.Millisecond
	r.Budget = kill.NewBudget(time.Hour)
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA", "TestB", "TestC"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 survived
		M1 T2 killed
	`)
}

// The binary dies before any test starts: nobody can say whose fault it is,
// and there is one test, so it is the kill.
func TestABinaryThatDiesBeforeAnyTestStartsKillsTheOnlyTestInTheBatch(t *testing.T) {
	t.Parallel()
	r := runner(t, "INIT 1 crash\n")
	r.FailFast = true
	// The wrong path asks for the same batch again and again: a deadline ends it,
	// sooner than the limit alel gives the test, so that it counts as a kill.
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	got, err := r.Tests(ctx, killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestA"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 killed
	`)
}

// Two parallel tests fail in one batch: the first is the kill.
func TestTwoFailuresInOneBatchTheFirstIsTheKill(t *testing.T) {
	t.Parallel()
	r := runner(t, "TestP1 1 fail\nTestP2 1 fail\n")
	r.FailFast = true
	got, err := r.Tests(t.Context(), killmatrix.Mutant{ID: 1, Compiled: true}, tests("TestP1", "TestP2"), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, show(got), `
		M1 T1 killed
	`)
}
