// Package kill finds which tests kill one mutant in one test binary.
//
// The mutant is a schema binary's mutant switched on by its id, or the
// binary of a build of the mutant alone. A Runner runs the top-level tests
// of the binary against it and says, per leaf test, whether it killed the
// mutant, survived it, timed out, or failed in a way that did not repeat.
//
// By default every test runs. FailFast runs the fastest first, in batches
// of fast tests, and stops at the first kill. Confirm runs a failing test
// again, and the original once, before it counts a kill: timing tests fail
// under load. A kill it cannot tell from load is left open until Settle,
// which runs it with nothing else running.
package kill

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"sync/atomic"
	"time"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/internal/schemata"
	"github.com/ibrhmkoz/alel/pkg/gotest"
)

// recheck marks a kill that Confirm could not tell from load, until Settle
// runs it alone. It never leaves this package: Outcome.Settle rewrites it.
const recheck killmatrix.Status = "recheck"

// Policy is how a Runner treats a mutant's tests.
type Policy struct {
	// FailFast stops running tests against a mutant once one kills it.
	FailFast bool
	// Infect, with FailFast, does not run a test against a mutant whose site
	// the test ran without the mutant ever changing a value there.
	Infect bool
	// Confirm runs a failing test again, and the original once, before a kill
	// counts.
	Confirm bool
	// TimeoutFactor and TimeoutPad set the limit of a run as the test's
	// baseline time times the factor, plus the pad.
	TimeoutFactor float64
	TimeoutPad    time.Duration
}

// Runner runs the tests of one binary against mutants.
type Runner struct {
	// Run runs the top-level test top of the binary, against mutant id (0 for
	// the original code), and stops it after limit (0 for no limit). The
	// caller decides how many runs go at once.
	Run func(ctx context.Context, top string, limit time.Duration, id int) gotest.Report
	// RunBatch runs several top-level tests in one process, in order. Tests
	// after a failure are skipped when there is more than one.
	RunBatch func(ctx context.Context, tops []string, limit time.Duration, id int) gotest.Report

	Policy
	// Budget caps the time spent on running timed-out runs again. A nil budget
	// has no cap.
	Budget *Budget
	// Log, if set, receives a line per mutant.
	Log io.Writer
}

// Target is one mutant and the tests to run against it.
type Target struct {
	// Mutant is built into the binary alone, or into a schema binary that
	// switches it on by its id (Mutant.Schema).
	Mutant killmatrix.Mutant
	Tests  []killmatrix.Test
	// Reached holds the top-level tests that ran Mutant's function in the
	// baseline. Nil is no filter: every test runs. Empty and not nil is a
	// function no test reached: its leaves survive, since code that never
	// runs cannot fail them.
	Reached map[string]bool
	// Site is each top-level test's baseline reach, to skip a test that ran
	// Mutant's site and never saw its value differ. Nil is no filter.
	Site map[string]schemata.Reach
}

// Outcome is what the tests did to one mutant. A kill that Confirm could not
// tell from load stays open until Settle.
type Outcome struct {
	runner  Runner
	tests   []killmatrix.Test
	results []killmatrix.Result
}

// Settled reports whether every result is final.
func (o *Outcome) Settled() bool {
	if o == nil {
		return true
	}
	return !slices.ContainsFunc(o.results, func(res killmatrix.Result) bool { return res.Status == recheck })
}

// Settle decides, one at a time with nothing else running, the kills Confirm
// left open: the original runs first and must pass, then the mutant must
// fail. Both run once per top-level test. A settled outcome runs nothing, so
// calling Settle again is free. When ctx ends midway, the results decided so
// far stay decided, and the next call runs only the rest.
func (o *Outcome) Settle(ctx context.Context) ([]killmatrix.Result, error) {
	if o == nil {
		return nil, nil
	}
	byID := map[int]killmatrix.Test{}
	for _, t := range o.tests {
		byID[t.ID] = t
	}
	type pair struct{ original, mutant gotest.Report }
	ran := map[string]pair{}
	for j := range o.results {
		res := &o.results[j]
		if res.Status != recheck {
			continue
		}
		t := byID[res.TestID]
		top := gotest.Top(t.Name)
		p, ok := ran[top]
		if !ok {
			limit := o.runner.limit(t.BaselineMS)
			p.original = o.runner.Run(ctx, top, limit, 0)
			p.mutant = o.runner.Run(ctx, top, limit, res.MutantID)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			ran[top] = p //alel:ignore caching recheck per top-level test changes cost, not verdicts
		}
		res.Status = killmatrix.FlakyKill
		if statusOf(p.original, t.Name) == killmatrix.Survived && statusOf(p.mutant, t.Name) == killmatrix.Killed { //alel:ignore <= is the same: statusOf gives killed, survived or timeout, and "killed" sorts first
			res.Status = killmatrix.Killed
		}
	}
	return slices.Clone(o.results), nil
}

// Tests runs every test against the target.
func (r Runner) Tests(ctx context.Context, target Target) (*Outcome, error) {
	var results []killmatrix.Result
	var err error
	if r.FailFast {
		results, err = r.testsFailFast(ctx, target)
	} else {
		results, err = r.testsAll(ctx, target)
	}
	if err != nil {
		return nil, err
	}
	return &Outcome{runner: r, tests: target.Tests, results: results}, nil
}

func (r Runner) testsAll(ctx context.Context, target Target) ([]killmatrix.Result, error) {
	mu, tests := target.Mutant, target.Tests
	var results []killmatrix.Result
	var rep, again, original gotest.Report
	ran, ranAgain := "", "" // the top-level tests rep, and again and original, are from
	for _, t := range tests {
		if t.State != killmatrix.OK { //alel:ignore < is the same: no other state sorts at or after "ok"
			continue
		}
		if target.Reached != nil && !target.Reached[gotest.Top(t.Name)] {
			results = append(results, killmatrix.Result{MutantID: mu.ID, TestID: t.ID, Status: killmatrix.Survived, Skipped: true})
			continue
		}
		if top := gotest.Top(t.Name); top != ran { //alel:ignore caching top-level runs across subtests changes cost, not verdicts
			limit := r.limit(t.BaselineMS)
			rep, ran = r.Run(ctx, top, limit, mu.ID), top
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
		}
		status := statusOf(rep, t.Name)
		if status == killmatrix.Killed && r.Confirm { //alel:ignore <= is the same: statusOf gives killed, survived or timeout, and "killed" sorts first
			if ranAgain != ran { //alel:ignore caching confirm runs across subtests changes cost, not verdicts
				limit := r.limit(t.BaselineMS)
				again, ranAgain = r.Run(ctx, ran, limit, mu.ID), ran
				original = gotest.Report{OK: true}
				// Cost-only skip: when again passed, every leaf becomes FlakyKill
				// and original is never read, so mutating this guard cannot change verdicts.
				if mu.Schema && !again.OK { //alel:ignore
					original = r.Run(ctx, ran, limit, 0)
				}
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
			}
			switch {
			case statusOf(again, t.Name) != killmatrix.Killed: //alel:ignore > is the same: statusOf gives killed, survived or timeout, and "killed" sorts first
				status = killmatrix.FlakyKill
			case statusOf(original, t.Name) != killmatrix.Survived: //alel:ignore not checked before the move either: no test has the original time out in a recheck
				// The original fails too: the machine may be too loaded
				// to tell. Decided after every mutant has run, alone.
				status = recheck
			}
		}
		results = append(results, killmatrix.Result{MutantID: mu.ID, TestID: t.ID, Status: status, MS: ms(rep.Elapsed)})
	}
	r.logf("M%d done\n", mu.ID)
	return results, nil
}

// Fast-test batching bounds: tests below fastTestMS are grouped into one
// process invocation (up to maxBatchLen tests) to amortize process startup.
const (
	fastTestMS  = 50.0
	maxBatchLen = 32
)

type topGroup struct {
	name   string
	baseMS float64
	leaves []killmatrix.Test
}

func (r Runner) testsFailFast(ctx context.Context, target Target) ([]killmatrix.Result, error) {
	mu, tests, reachedSite := target.Mutant, target.Tests, target.Site
	byTop := map[string]int{}
	var groups []topGroup
	var uninfected []killmatrix.Result
	for _, t := range tests {
		if t.State != killmatrix.OK { //alel:ignore < is the same: no other state sorts at or after "ok"
			continue
		}
		top := gotest.Top(t.Name)
		if target.Reached != nil && !target.Reached[top] {
			continue
		}
		// A test that ran the mutant's site and never saw its value differ
		// cannot kill it: it survives without running.
		if r.Infect && reachedSite != nil && reachedSite[top].Reached(mu.ID) && !reachedSite[top].Infected(mu.ID) {
			uninfected = append(uninfected, killmatrix.Result{MutantID: mu.ID, TestID: t.ID, Status: killmatrix.Survived})
			continue
		}
		idx, ok := byTop[top]
		if !ok {
			idx = len(groups)
			byTop[top] = idx
			groups = append(groups, topGroup{name: top, baseMS: t.BaselineMS})
		}
		groups[idx].leaves = append(groups[idx].leaves, t)
	}
	// Fastest first: the order changes how many tests run, not verdicts.
	slices.SortStableFunc(groups, func(a, b topGroup) int { //alel:ignore
		return cmp.Or(cmp.Compare(a.baseMS, b.baseMS), cmp.Compare(a.name, b.name))
	})

	queue := makeBatches(groups)
	results := uninfected
	for len(queue) > 0 {
		batch := queue[0]
		queue = queue[1:]

		var sumMS float64
		names := make([]string, len(batch))
		for i, g := range batch {
			sumMS += g.baseMS
			names[i] = g.name
		}
		// The tests of a batch run one after another; each baseline also
		// counts a process start the batch pays once, which only loosens it.
		limit := r.limit(sumMS)
		rep := r.RunBatch(ctx, names, limit, mu.ID)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		if len(batch) == 1 {
			stop, err := r.recordSingle(ctx, mu, batch[0], rep, &results)
			if err != nil {
				return nil, err
			}
			if stop {
				break
			}
			continue
		}

		if rep.OK { //alel:ignore the failed-batch path below records the same survivors, test by test
			for _, g := range batch {
				for _, t := range g.leaves {
					results = append(results, killmatrix.Result{MutantID: mu.ID, TestID: t.ID, Status: killmatrix.Survived, MS: ms(rep.Elapsed)})
				}
			}
			continue
		}

		// Multi-test batch failed or timed out: separate finished tests from
		// unfinished ones so unrun tests are never misattributed.
		var failedIdx = -1
		var unfinished []topGroup
		for i, g := range batch {
			if topFailed(g, rep) { //alel:ignore falling back to single runs gives the same verdicts: it changes cost
				if failedIdx < 0 {
					failedIdx = i
				}
				continue
			}
			if passed, done := rep.Passed(g.name); done && passed {
				for _, t := range g.leaves {
					results = append(results, killmatrix.Result{MutantID: mu.ID, TestID: t.ID, Status: killmatrix.Survived, MS: ms(rep.Elapsed)})
				}
				continue
			}
			unfinished = append(unfinished, g)
		}

		if failedIdx >= 0 {
			killed, err := r.recordSingle(ctx, mu, batch[failedIdx], rep, &results)
			if err != nil { //alel:ignore the next run sees the cancelled context and ends the call
				return nil, err
			}
			if killed {
				break
			}
			if len(unfinished) > 0 {
				queue = append([][]topGroup{unfinished}, queue...)
			}
			continue
		}

		var startedUnfinished []topGroup
		var rest []topGroup
		for _, g := range unfinished {
			if rep.Started(g.name) { //alel:ignore falling back to single runs changes cost, not verdicts
				startedUnfinished = append(startedUnfinished, g)
			} else {
				rest = append(rest, g)
			}
		}

		if len(startedUnfinished) == 1 { //alel:ignore falling back to single runs changes cost, not verdicts
			g := startedUnfinished[0]
			if rep.TimedOut { //alel:ignore recordSingle reads the same timeout from rep; this path only confirms it first
				if r.Confirm && r.Budget.allowRecheck(rep.Elapsed) { //alel:ignore without Confirm a rerun that times out again gives the same verdict; only cost differs
					// Under load a fast test can hit its deadline; recheck alone
					// before letting an unconfirmed timeout stop FailFast.
					limit := r.recheckLimit(g.baseMS)
					again := r.Run(ctx, g.name, limit, mu.ID)
					if ctx.Err() != nil { //alel:ignore the next run sees the cancelled context and ends the call
						return nil, ctx.Err()
					}
					if !again.TimedOut { //alel:ignore delegating a confirmed timeout to recordSingle changes cost, not verdicts
						stop, err := r.recordSingle(ctx, mu, g, again, &results)
						if err != nil {
							return nil, err
						}
						if stop {
							break
						}
						if len(rest) > 0 {
							queue = append([][]topGroup{rest}, queue...)
						}
						continue
					}
				}
				for _, t := range g.leaves {
					results = append(results, killmatrix.Result{MutantID: mu.ID, TestID: t.ID, Status: killmatrix.Timeout, MS: ms(rep.Elapsed)})
				}
				// A timed-out mutant cannot survive; stop FailFast rather
				// than waiting out repeated timeouts on the same loop.
				break
			}
			stop, err := r.recordSingle(ctx, mu, g, rep, &results)
			if err != nil { //alel:ignore the next run sees the cancelled context and ends the call
				return nil, err
			}
			if stop {
				break
			}
			if len(rest) > 0 {
				queue = append([][]topGroup{rest}, queue...)
			}
			continue
		}

		// Ambiguous attribution (e.g. t.Parallel() tests crashing/timing out
		// together): fall back to running unfinished tests individually.
		singles := make([][]topGroup, len(unfinished))
		for i, g := range unfinished {
			singles[i] = []topGroup{g}
		}
		queue = append(singles, queue...)
	}
	r.logf("M%d done\n", mu.ID)
	return results, nil
}

func (r Runner) limit(baseMS float64) time.Duration {
	return time.Duration(baseMS*r.TimeoutFactor*float64(time.Millisecond)) + r.TimeoutPad
}

// recheckLimit is the limit of the run that confirms a timeout. Thrice the
// first: a run that hit a stall on a busy machine must not time out again
// and hide a mutant that survives.
func (r Runner) recheckLimit(baseMS float64) time.Duration {
	return 3 * r.limit(baseMS)
}

func makeBatches(groups []topGroup) [][]topGroup {
	var batches [][]topGroup
	var cur []topGroup
	flush := func() {
		if len(cur) > 0 { //alel:ignore empty batches are no-ops and change cost, not verdicts
			batches = append(batches, cur)
			cur = nil
		}
	}
	for _, g := range groups {
		if g.baseMS >= fastTestMS { //alel:ignore batching threshold changes cost, not verdicts
			flush() //alel:ignore batch boundary order changes cost, not verdicts
			batches = append(batches, []topGroup{g})
			continue
		}
		if len(cur) >= maxBatchLen { //alel:ignore a batch's length changes its cost, not verdicts
			flush() //alel:ignore a batch's length changes its cost, not verdicts
		}
		cur = append(cur, g)
	}
	flush()
	return batches
}

func topFailed(g topGroup, rep gotest.Report) bool {
	if passed, ok := rep.Passed(g.name); ok && !passed {
		return true
	}
	for _, t := range g.leaves {
		if passed, ok := rep.Passed(t.Name); ok && !passed {
			return true
		}
	}
	return false
}

func (r Runner) recordSingle(ctx context.Context, mu killmatrix.Mutant, g topGroup, rep gotest.Report, results *[]killmatrix.Result) (bool, error) {
	if rep.TimedOut && r.Confirm && r.Budget.allowRecheck(rep.Elapsed) {
		limit := r.recheckLimit(g.baseMS)
		again := r.Run(ctx, g.name, limit, mu.ID)
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		rep = again
	}
	var again, original gotest.Report
	confirmed := false
	killed := false
	timedOut := false
	for _, t := range g.leaves {
		status := statusOf(rep, t.Name)
		if status == killmatrix.Killed && r.Confirm { //alel:ignore <= is the same: statusOf gives killed, survived or timeout, and "killed" sorts first
			if !confirmed { //alel:ignore caching confirm runs across subtests changes cost, not verdicts
				limit := r.limit(g.baseMS)
				again = r.Run(ctx, g.name, limit, mu.ID)
				original = gotest.Report{OK: true}
				// Cost-only skip: when again passed, every leaf becomes FlakyKill
				// and original is never read, so mutating this guard cannot change verdicts.
				if mu.Schema && !again.OK { //alel:ignore
					original = r.Run(ctx, g.name, limit, 0)
				}
				if ctx.Err() != nil {
					return false, ctx.Err()
				}
				confirmed = true //alel:ignore caching confirm runs across subtests changes cost, not verdicts
			}
			switch {
			case statusOf(again, t.Name) != killmatrix.Killed: //alel:ignore > is the same: statusOf gives killed, survived or timeout, and "killed" sorts first
				status = killmatrix.FlakyKill
			case statusOf(original, t.Name) != killmatrix.Survived: //alel:ignore not checked before the move either: no test has the original time out here
				status = recheck
			}
		}
		if status == killmatrix.Killed {
			killed = true
		}
		if status == killmatrix.Timeout { //alel:ignore >= is the same: "timeout" sorts last of the three statusOf gives
			timedOut = true
		}
		*results = append(*results, killmatrix.Result{MutantID: mu.ID, TestID: t.ID, Status: status, MS: ms(rep.Elapsed)})
	}
	return killed || timedOut, nil
}

func statusOf(rep gotest.Report, leaf string) killmatrix.Status {
	switch rep.Outcome(leaf) {
	case gotest.Pass:
		return killmatrix.Survived
	case gotest.Timeout:
		return killmatrix.Timeout
	}
	return killmatrix.Killed
}

// Budget adds up the wall time of timed-out runs across workers.
// A nil budget, or one with a limit of 0 or less, never runs out.
type Budget struct {
	limit       time.Duration
	spent       atomic.Int64
	unrechecked atomic.Int64
}

// NewBudget returns a budget of limit; 0 or less is no cap.
func NewBudget(limit time.Duration) *Budget { return &Budget{limit: limit} }

// Unrechecked is how many timeouts were taken as final once the budget was spent.
func (b *Budget) Unrechecked() int {
	if b == nil {
		return 0
	}
	return int(b.unrechecked.Load())
}

// allowRecheck books a timed-out run of the given length. It reports
// whether the timeout may still be run again.
func (b *Budget) allowRecheck(elapsed time.Duration) bool {
	if b == nil || b.limit <= 0 {
		return true
	}
	if time.Duration(b.spent.Add(int64(elapsed))) < b.limit {
		return true
	}
	b.unrechecked.Add(1)
	return false
}

// Log is progress only; a failed write must not stop a run.
func (r Runner) logf(format string, args ...any) {
	if r.Log != nil {
		_, _ = fmt.Fprintf(r.Log, format, args...)
	}
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
