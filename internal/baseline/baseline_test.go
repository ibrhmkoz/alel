package baseline_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/internal/baseline"
	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/gotest"
)

func out(names ...string) []byte {
	var b strings.Builder
	for _, n := range names {
		verdict := "PASS"
		if after, ok := strings.CutPrefix(n, "!"); ok {
			n, verdict = after, "FAIL"
		}
		fmt.Fprintf(&b, "\x16--- %s: %s (0.00s)\n", verdict, n)
	}
	return []byte(b.String())
}

func showStates(tests []killmatrix.Test) string {
	var b strings.Builder
	for _, t := range tests {
		fmt.Fprintf(&b, "%s %s\n", t.Name, t.State)
	}
	return b.String()
}

func TestStates(t *testing.T) {
	steady := gotest.Parse(out("TestA/x", "TestA/y", "TestA"), true, false)
	shaky := gotest.Parse(out("TestA/x", "!TestA/y", "!TestA"), false, false)
	assert.EqualText(t, showStates(baseline.States("TestA", []gotest.Report{steady, steady})), "TestA/x ok\nTestA/y ok\n")
	assert.EqualText(t, showStates(baseline.States("TestA", []gotest.Report{steady, shaky})), "TestA/x ok\nTestA/y flaky\n")
	assert.EqualText(t, showStates(baseline.States("TestA", []gotest.Report{shaky, shaky})), "TestA/x ok\nTestA/y failing\n")
	// A run that reported nothing stands for the top-level test: passed if
	// it exited 0, failed if not.
	silent, crashed := gotest.Parse(nil, true, false), gotest.Parse(nil, false, false)
	assert.EqualText(t, showStates(baseline.States("TestA", []gotest.Report{silent, silent})), "TestA ok\n")
	assert.EqualText(t, showStates(baseline.States("TestA", []gotest.Report{silent, crashed})), "TestA flaky\n")
	// A leaf one run missed did not pass in it.
	assert.EqualText(t, showStates(baseline.States("TestA", []gotest.Report{steady, silent})), "TestA/x flaky\nTestA/y flaky\n")
}

func report(elapsed time.Duration, names ...string) gotest.Report {
	r := gotest.Parse(out(names...), true, false)
	r.Elapsed = elapsed
	return r
}

func TestMeasureTakesTheMedianTimeOfTheRuns(t *testing.T) {
	t.Parallel()
	times := []time.Duration{30 * time.Millisecond, 10 * time.Millisecond, 20 * time.Millisecond}
	calls := 0
	run := func(_ context.Context, _, _ string) gotest.Report {
		calls++
		return report(times[calls-1], "TestA")
	}
	tests, _ := baseline.Measure(t.Context(), run, "p", "TestA", 3, "")
	if calls != 3 {
		t.Errorf("ran %d times, want 3", calls)
	}
	assert.EqualText(t, showTimes(tests), "p TestA ok 20\n")
}

func TestMeasureOfTwoRunsTakesTheSlowerOne(t *testing.T) {
	t.Parallel()
	times := []time.Duration{10 * time.Millisecond, 40 * time.Millisecond}
	calls := 0
	run := func(_ context.Context, _, _ string) gotest.Report {
		calls++
		return report(times[calls-1], "TestA")
	}
	tests, _ := baseline.Measure(t.Context(), run, "p", "TestA", 2, "")
	assert.EqualText(t, showTimes(tests), "p TestA ok 40\n")
}

func TestMeasureGivesEachLeafThePackageAndTheTime(t *testing.T) {
	t.Parallel()
	run := func(_ context.Context, _, _ string) gotest.Report {
		return report(5*time.Millisecond, "TestA/x", "TestA/y", "TestA")
	}
	tests, _ := baseline.Measure(t.Context(), run, "example.com/p", "TestA", 1, "")
	assert.EqualText(t, showTimes(tests), "example.com/p TestA/x ok 5\nexample.com/p TestA/y ok 5\n")
}

func TestMeasureReadsWhatTheRunsReached(t *testing.T) {
	t.Parallel()
	reach := filepath.Join(t.TempDir(), "reach")
	var asked []string
	run := func(_ context.Context, top, file string) gotest.Report {
		asked = append(asked, top+" "+filepath.Base(file))
		if err := os.WriteFile(file, []byte("4\n-4\n9\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return report(time.Millisecond, "TestA")
	}
	_, got := baseline.Measure(t.Context(), run, "p", "TestA", 1, reach)
	if !reflect.DeepEqual(asked, []string{"TestA reach"}) {
		t.Errorf("run was asked %v", asked)
	}
	if !got.Reached(4) || !got.Infected(4) || !got.Reached(9) || got.Infected(9) {
		t.Errorf("reach = sites %v", got.Sites())
	}
}

func TestMeasureWithNoReachFileReachesNothing(t *testing.T) {
	t.Parallel()
	run := func(_ context.Context, _, _ string) gotest.Report { return report(time.Millisecond, "TestA") }
	_, got := baseline.Measure(t.Context(), run, "p", "TestA", 1, filepath.Join(t.TempDir(), "absent"))
	if len(got.Sites()) != 0 {
		t.Errorf("sites = %v, want none", got.Sites())
	}
}

func TestMeasureKeepsTheStatesOfStates(t *testing.T) {
	t.Parallel()
	calls := 0
	run := func(_ context.Context, _, _ string) gotest.Report {
		calls++
		if calls == 1 {
			return report(time.Millisecond, "TestA/x", "TestA/y")
		}
		return report(time.Millisecond, "TestA/x", "!TestA/y")
	}
	tests, _ := baseline.Measure(t.Context(), run, "p", "TestA", 2, "")
	assert.EqualText(t, showTimes(tests), "p TestA/x ok 1\np TestA/y flaky 1\n")
}

func showTimes(tests []killmatrix.Test) string {
	var b strings.Builder
	for _, t := range tests {
		fmt.Fprintf(&b, "%s %s %s %g\n", t.Pkg, t.Name, t.State, t.BaselineMS)
	}
	return b.String()
}

func TestMeasureRunsAtLeastOnce(t *testing.T) {
	t.Parallel()
	for _, runs := range []int{0, -3} {
		calls := 0
		run := func(_ context.Context, _, _ string) gotest.Report {
			calls++
			return report(time.Millisecond, "TestA")
		}
		tests, _ := baseline.Measure(t.Context(), run, "p", "TestA", runs, "")
		if calls != 1 || len(tests) != 1 {
			t.Errorf("runs=%d: ran %d times, %d tests; want 1 and 1", runs, calls, len(tests))
		}
	}
}

func TestMeasureKeepsFractionsOfAMillisecond(t *testing.T) {
	t.Parallel()
	run := func(_ context.Context, _, _ string) gotest.Report { return report(1500*time.Microsecond, "TestA") }
	tests, _ := baseline.Measure(t.Context(), run, "p", "TestA", 1, "")
	assert.EqualText(t, showTimes(tests), "p TestA ok 1.5\n")
}

func TestMeasurePassesTheContextToEachRun(t *testing.T) {
	t.Parallel()
	type key struct{}
	ctx := context.WithValue(t.Context(), key{}, "marker")
	run := func(ctx context.Context, _, _ string) gotest.Report {
		if ctx.Value(key{}) != "marker" {
			t.Error("run got another context")
		}
		return report(time.Millisecond, "TestA")
	}
	baseline.Measure(ctx, run, "p", "TestA", 2, "")
}

// A leaf that one run did not report did not pass in it, even when that run
// reported other tests and exited 0.
func TestAMissingLeafInARunThatReportedOthersIsFlaky(t *testing.T) {
	t.Parallel()
	first := gotest.Parse(out("TestA"), true, false)
	second := gotest.Parse(out("TestB"), true, false)
	assert.EqualText(t, showStates(baseline.States("TestA", []gotest.Report{first, second})), "TestA flaky\nTestB flaky\n")
}
