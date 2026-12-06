// Package baseline finds which tests of a test binary are stable, how long
// they take, and which mutant sites they reach, by running each top-level
// test a few times on the unmutated package.
//
// A leaf test that passes in every run is ok. One that fails or goes
// missing in some runs is flaky, and one that never passes is failing. A
// binary that crashes before it reports counts as one failing test, the
// top-level test.
package baseline

import (
	"context"
	"os"
	"slices"
	"time"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/internal/schemata"
	"github.com/ibrhmkoz/alel/pkg/gotest"
)

// Run runs the top-level test top of the unmutated binary once. If reach is
// not empty, a schema binary records into that file which mutant sites ran.
// The caller decides how many runs go at once, and what a run costs.
type Run func(ctx context.Context, top, reach string) gotest.Report

// Measure runs top runs times (at least once) and returns its leaves, each with the median
// time of the runs as BaselineMS. With reach, a file for a schema binary to
// record into, it also returns what the test reached in any run. The file
// is absent when the test reached no site, or when none is recorded.
func Measure(ctx context.Context, run Run, pkg, top string, runs int, reach string) ([]killmatrix.Test, schemata.Reach) {
	var times []time.Duration
	var reports []gotest.Report
	for range max(runs, 1) {
		report := run(ctx, top, reach)
		times = append(times, report.Elapsed)
		reports = append(reports, report)
	}
	slices.Sort(times)
	var tests []killmatrix.Test
	for _, t := range States(top, reports) {
		t.Pkg, t.BaselineMS = pkg, float64(times[len(times)/2])/float64(time.Millisecond)
		tests = append(tests, t)
	}
	data, _ := os.ReadFile(reach)
	return tests, schemata.ParseReach(data)
}

// States returns the leaves of top that the reports saw, each with the state
// the reports give it. Reports are the runs of one top-level test.
func States(top string, reports []gotest.Report) []killmatrix.Test {
	var names []string
	for _, report := range reports {
		for _, name := range report.Reported() {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	leaves := gotest.Leaves(names)
	if len(leaves) == 0 {
		leaves = []string{top} // the binary crashed before reporting
	}
	var tests []killmatrix.Test
	for _, leaf := range leaves {
		passed := 0
		for _, report := range reports {
			// Unlike against a mutant, a leaf a baseline run did not
			// report did not pass: its name may change from run to run.
			// The exception is the top-level test standing in for a run
			// that reported nothing.
			ok, seen := report.Passed(leaf)
			if seen && ok || !seen && leaf == top && len(report.Reported()) == 0 && report.OK {
				passed++
			}
		}
		state := killmatrix.OK
		switch passed {
		case 0:
			state = killmatrix.Failing
		case len(reports):
		default:
			state = killmatrix.Flaky
		}
		tests = append(tests, killmatrix.Test{Name: leaf, State: state})
	}
	return tests
}
