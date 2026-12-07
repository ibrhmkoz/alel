package baseline_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/baseline"
	"github.com/ibrhmkoz/alel/pkg/gotest"
)

func TestMeasureAllNumbersLeavesInTopLevelOrder(t *testing.T) {
	t.Parallel()
	run := func(_ context.Context, top, _ string) gotest.Report {
		if top == "TestA" {
			return report(4*time.Millisecond, "TestA/x", "TestA/y", "TestA")
		}
		return report(6*time.Millisecond, "TestB")
	}
	res, err := baseline.MeasureAll(t.Context(), run, "example.com/p", []string{"TestA", "TestB"}, baseline.Options{Runs: 1, Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, res, `
		T1 example.com/p TestA/x ok 4ms
		T2 example.com/p TestA/y ok 4ms
		T3 example.com/p TestB ok 6ms
	`)
}

func TestMeasureAllOfNoTestsIsEmpty(t *testing.T) {
	t.Parallel()
	run := func(_ context.Context, _, _ string) gotest.Report {
		t.Error("run was called")
		return gotest.Report{}
	}
	res, err := baseline.MeasureAll(t.Context(), run, "p", nil, baseline.Options{Workers: 4})
	if err != nil {
		t.Fatal(err)
	}
	assert.Prints(t, res, ``)
	if got := res.PassingReach(); len(got) != 0 {
		t.Errorf("PassingReach = %d entries, want none", len(got))
	}
}

func TestMeasureAllRunsEachTestRunsTimes(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	run := func(_ context.Context, _, _ string) gotest.Report {
		calls.Add(1)
		return report(time.Millisecond, "TestA")
	}
	if _, err := baseline.MeasureAll(t.Context(), run, "p", []string{"TestA", "TestB"}, baseline.Options{Runs: 3}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 6 {
		t.Errorf("ran %d times, want 6", calls.Load())
	}
	// Less than one of either means one.
	calls.Store(0)
	if _, err := baseline.MeasureAll(t.Context(), run, "p", []string{"TestA"}, baseline.Options{Runs: -2, Workers: -2}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Errorf("ran %d times, want 1", calls.Load())
	}
}

// Both tests wait for each other, so they pass only if they run side by side.
func TestMeasureAllRunsWorkersTestsAtOnce(t *testing.T) {
	t.Parallel()
	var arrived sync.WaitGroup
	arrived.Add(2)
	run := func(_ context.Context, top, _ string) gotest.Report {
		arrived.Done()
		done := make(chan struct{})
		go func() { arrived.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("the other test never started")
		}
		return report(time.Millisecond, top)
	}
	if _, err := baseline.MeasureAll(t.Context(), run, "p", []string{"TestA", "TestB"}, baseline.Options{Runs: 1, Workers: 2}); err != nil {
		t.Fatal(err)
	}
}

func TestMeasureAllNeverRunsMoreThanWorkersAtOnce(t *testing.T) {
	t.Parallel()
	var now, most atomic.Int32
	run := func(_ context.Context, top, _ string) gotest.Report {
		n := now.Add(1)
		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}
		time.Sleep(5 * time.Millisecond)
		now.Add(-1)
		return report(time.Millisecond, top)
	}
	tops := []string{"TestA", "TestB", "TestC", "TestD", "TestE", "TestF"}
	if _, err := baseline.MeasureAll(t.Context(), run, "p", tops, baseline.Options{Runs: 1, Workers: 2}); err != nil {
		t.Fatal(err)
	}
	if most.Load() > 2 {
		t.Errorf("%d ran at once, want at most 2", most.Load())
	}
}

// A test that fails under the load of parallel runs gets one more
// measurement alone. With one worker there is no load to blame.
func TestMeasureAllRechecksANonOKTestAloneUnderParallelLoad(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		workers int
		want    string
	}{
		{workers: 2, want: "T1 p TestSlow ok 1ms\n"},
		{workers: 1, want: "T1 p TestSlow failing 1ms\n"},
	} {
		var mu sync.Mutex
		var seen int
		run := func(_ context.Context, top, _ string) gotest.Report {
			mu.Lock()
			defer mu.Unlock()
			seen++
			// The first measurement, one run, fails; the next passes.
			if seen == 1 {
				return report(time.Millisecond, "!TestSlow")
			}
			return report(time.Millisecond, "TestSlow")
		}
		res, err := baseline.MeasureAll(t.Context(), run, "p", []string{"TestSlow"}, baseline.Options{Runs: 1, Workers: tt.workers})
		if err != nil {
			t.Fatal(err)
		}
		assert.EqualText(t, res.String(), tt.want)
	}
}

func TestMeasureAllKeepsWhatEachTestReached(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "not", "made", "yet")
	run := func(_ context.Context, top, reach string) gotest.Report {
		if reach == "" {
			t.Errorf("%s ran with no reach file", top)
			return report(time.Millisecond, top)
		}
		mark := map[string]string{"TestA": "4\n-4\n", "TestB": "9\n"}[top]
		if err := os.WriteFile(reach, []byte(mark), 0o600); err != nil {
			t.Error(err) // not Fatal: run is called from a worker goroutine
		}
		return report(time.Millisecond, top)
	}
	res, err := baseline.MeasureAll(t.Context(), run, "p", []string{"TestA", "TestB"}, baseline.Options{Runs: 1, Workers: 2, ReachDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	a, b := res.Reach["TestA"], res.Reach["TestB"]
	if !a.Reached(4) || !a.Infected(4) || a.Reached(9) {
		t.Errorf("TestA reached %v", a.Sites())
	}
	if !b.Reached(9) || b.Infected(9) || b.Reached(4) {
		t.Errorf("TestB reached %v", b.Sites())
	}
	files, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Errorf("%d reach files under ReachDir, want 2 (one per test)", len(files))
	}
}

func TestMeasureAllWithNoReachDirAsksForNoReach(t *testing.T) {
	t.Parallel()
	run := func(_ context.Context, top, reach string) gotest.Report {
		if reach != "" {
			t.Errorf("%s ran with reach file %q", top, reach)
		}
		return report(time.Millisecond, top)
	}
	res, err := baseline.MeasureAll(t.Context(), run, "p", []string{"TestA"}, baseline.Options{Runs: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Reach["TestA"].Sites(); len(got) != 0 {
		t.Errorf("sites = %v, want none", got)
	}
}

// Only a test with a passing leaf counts, and each keeps its place.
func TestPassingReachSkipsTestsWithNoOKLeaf(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	run := func(_ context.Context, top, reach string) gotest.Report {
		if err := os.WriteFile(reach, []byte(map[string]string{"TestA": "1\n", "TestB": "2\n", "TestC": "3\n"}[top]), 0o600); err != nil {
			t.Error(err) // not Fatal: run is called from a worker goroutine
		}
		if top == "TestB" {
			return report(time.Millisecond, "!TestB")
		}
		return report(time.Millisecond, top)
	}
	res, err := baseline.MeasureAll(t.Context(), run, "p", []string{"TestA", "TestB", "TestC"}, baseline.Options{Runs: 1, ReachDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	var sites [][]int
	for _, r := range res.PassingReach() {
		sites = append(sites, r.Sites())
	}
	if len(sites) != 2 || sites[0][0] != 1 || sites[1][0] != 3 {
		t.Errorf("passing sites = %v, want [[1] [3]]", sites)
	}
}

func TestMeasureAllStopsWhenTheContextEnds(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	run := func(_ context.Context, top, _ string) gotest.Report {
		cancel()
		return report(time.Millisecond, top)
	}
	_, err := baseline.MeasureAll(ctx, run, "p", []string{"TestA", "TestB"}, baseline.Options{Runs: 1, Workers: 2})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestMeasureAllFailsWhenItCannotMakeTheReachDirectory(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(_ context.Context, top, _ string) gotest.Report {
		t.Error("run was called")
		return gotest.Report{}
	}
	_, err := baseline.MeasureAll(t.Context(), run, "p", []string{"TestA"}, baseline.Options{ReachDir: filepath.Join(file, "reach")})
	if err == nil {
		t.Fatal("MeasureAll succeeded, want the error of the directory")
	}
}

// The measurement alone is the second one of the test. Its context can end too.
func TestMeasureAllStopsWhenTheContextEndsDuringARecheck(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	var calls atomic.Int32
	run := func(_ context.Context, top, _ string) gotest.Report {
		if calls.Add(1) == 2 {
			cancel()
		}
		return report(time.Millisecond, "!TestA")
	}
	_, err := baseline.MeasureAll(ctx, run, "p", []string{"TestA"}, baseline.Options{Runs: 1, Workers: 2})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
