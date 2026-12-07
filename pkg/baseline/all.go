package baseline

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/ibrhmkoz/alel/pkg/matrix"
	"github.com/ibrhmkoz/alel/pkg/schemata"
)

// Options say how MeasureAll measures a binary.
type Options struct {
	// Runs is how often each top-level test runs. Less than 1 means 1.
	Runs int
	// Workers is how many top-level tests run at once. Less than 1 means 1.
	// With more than one, a test that is not OK gets one more measurement
	// alone, since the load of the others may have made it fail.
	Workers int
	// ReachDir, if set, is where each test records which mutant sites it
	// reached, one file per test. MeasureAll makes the directory if it is
	// missing. The caller removes it.
	ReachDir string
}

// Result is what MeasureAll saw of a binary.
type Result struct {
	// Tests holds the leaves of every top-level test, in the order of the
	// tops given, with ids 1 to len(Tests).
	Tests []matrix.Test
	// Reach is what each top-level test reached, by name. It is empty for
	// a test when Options.ReachDir was not set.
	Reach map[string]schemata.Reach

	passing []schemata.Reach
}

// PassingReach returns what each top-level test with at least one OK leaf
// reached, in the order of the tops given. Only those tests run against
// mutants.
func (r Result) PassingReach() []schemata.Reach { return slices.Clone(r.passing) }

// String prints each leaf with its id, package, state and time.
func (r Result) String() string {
	var b strings.Builder
	for _, t := range r.Tests {
		fmt.Fprintf(&b, "T%d %s %s %s %gms\n", t.ID, t.Pkg, t.Name, t.State, t.BaselineMS)
	}
	return b.String()
}

// MeasureAll measures every top-level test of tops with run. It returns
// ctx.Err() if ctx ends before the measurements do.
func MeasureAll(ctx context.Context, run Run, pkg string, tops []string, opts Options) (Result, error) {
	if opts.ReachDir != "" {
		if err := os.MkdirAll(opts.ReachDir, 0o700); err != nil {
			return Result{}, err
		}
	}
	reachFile := func(i int) string {
		if opts.ReachDir == "" {
			return ""
		}
		return filepath.Join(opts.ReachDir, fmt.Sprintf("reach%d", i))
	}
	measured := make([][]matrix.Test, len(tops))
	reached := make([]schemata.Reach, len(tops))
	measure := func(i int) {
		measured[i], reached[i] = Measure(ctx, run, pkg, tops[i], opts.Runs, reachFile(i))
	}

	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(max(opts.Workers, 1), max(len(tops), 1)) {
		wg.Go(func() {
			for i := range jobs {
				measure(i)
			}
		})
	}
	for i := range tops {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	// A latency-sensitive test can fail under parallel load and look flaky.
	// Measure any test that is not OK alone before it is left out.
	if opts.Workers > 1 {
		for i := range tops {
			if slices.ContainsFunc(measured[i], func(t matrix.Test) bool { return t.State != matrix.OK }) { //alel:ignore < is the same: no other state sorts at or after "ok"
				measure(i)
				if ctx.Err() != nil {
					return Result{}, ctx.Err()
				}
			}
		}
	}

	res := Result{Reach: map[string]schemata.Reach{}}
	for i, top := range tops {
		res.Reach[top] = reached[i]
		if slices.ContainsFunc(measured[i], func(t matrix.Test) bool { return t.State == matrix.OK }) { //alel:ignore no other state sorts at or after "ok"
			res.passing = append(res.passing, reached[i])
		}
		for _, t := range measured[i] {
			t.ID = len(res.Tests) + 1
			res.Tests = append(res.Tests, t)
		}
	}
	return res, nil
}
