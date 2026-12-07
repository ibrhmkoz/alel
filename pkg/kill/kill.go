// Package kill finds which tests kill one mutant in one test binary.
//
// A Runner runs the top-level tests of a binary against a mutant. The binary
// is a schema binary with the mutant switched on by id, or a build of the
// mutant alone. Each leaf test killed it, survived it, timed out, or failed
// in a way that did not repeat.
//
// Confirm runs a failing test again before it counts as a kill, because
// timing tests fail under load. A kill that Confirm cannot tell from load
// stays open until Settle runs it with nothing else running.
package kill

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
	"sync/atomic"
	"time"

	"github.com/ibrhmkoz/alel/pkg/gotest"
	"github.com/ibrhmkoz/alel/pkg/matrix"
	"github.com/ibrhmkoz/alel/pkg/schemata"
)

// recheck marks a kill that Settle must still decide. It never leaves this
// package.
const recheck matrix.Status = "recheck"

// Policy is how a Runner treats a mutant's tests.
type Policy struct {
	// FailFast runs the fastest tests first, in batches, and stops at the
	// first kill.
	FailFast bool
	// Infect, with FailFast, skips a test that ran the mutant's site without
	// ever seeing a changed value there.
	Infect bool
	// Confirm runs a failing test again, and the original once, before a kill
	// counts.
	Confirm bool
	// A run's limit is the test's baseline time times TimeoutFactor, plus
	// TimeoutPad.
	TimeoutFactor float64
	TimeoutPad    time.Duration
}

// Runner runs the tests of one binary against mutants.
type Runner struct {
	// Run runs top-level test top against mutant id (0 for the original code).
	// A limit of 0 means no limit. The caller decides how many runs go at once.
	Run func(ctx context.Context, top string, limit time.Duration, id int) gotest.Report
	// RunBatch runs several top-level tests in one process, in order. With
	// more than one, tests after a failure are skipped.
	RunBatch func(ctx context.Context, tops []string, limit time.Duration, id int) gotest.Report

	Policy
	// Budget caps the time spent on rerunning timeouts. Nil is no cap.
	Budget *Budget
	// Log receives a line per mutant. Nil is silent.
	Log io.Writer
}

// Target is one mutant and the tests to run against it.
type Target struct {
	// Set Mutant.Schema for a schema binary so Confirm checks the original.
	Mutant matrix.Mutant
	Tests  []matrix.Test
	// Reached holds the top-level tests that ran Mutant's function in the
	// baseline. Nil is no filter. Empty means no test reached it. Every
	// leaf then survives.
	Reached map[string]bool
	// Site is each top-level test's baseline reach, for Policy.Infect. Nil is
	// no filter.
	Site map[string]schemata.Reach
}

// Outcome is what the tests did to one mutant.
type Outcome struct {
	runner  Runner
	tests   []matrix.Test
	results []matrix.Result
}

func (o *Outcome) Settled() bool {
	if o == nil {
		return true
	}
	return !slices.ContainsFunc(o.results, func(res matrix.Result) bool { return res.Status == recheck })
}

// Settle decides the kills that Confirm left open. It runs them one at a
// time. The original must pass and then the mutant must fail, once per
// top-level test. Settling a settled outcome runs nothing. If ctx ends
// midway, decided results stay decided and the next call runs only the rest.
func (o *Outcome) Settle(ctx context.Context) ([]matrix.Result, error) {
	if o == nil {
		return nil, nil
	}
	byID := map[int]matrix.Test{}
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
		res.Status = matrix.FlakyKill
		if statusOf(p.original, t.Name) == matrix.Survived && statusOf(p.mutant, t.Name) == matrix.Killed { //alel:ignore statusOf gives three values, "killed" sorts first
			res.Status = matrix.Killed
		}
	}
	return slices.Clone(o.results), nil
}

// Tests runs the target's tests against its mutant.
func (r Runner) Tests(ctx context.Context, target Target) (*Outcome, error) {
	var results []matrix.Result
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

func (r Runner) testsAll(ctx context.Context, target Target) ([]matrix.Result, error) {
	mu, tests := target.Mutant, target.Tests
	var results []matrix.Result
	var rep, again, original gotest.Report
	ran, ranAgain := "", "" // top-level tests that rep, and again and original, come from
	for _, t := range tests {
		if t.State != matrix.OK { //alel:ignore no other state sorts at or after "ok"
			continue
		}
		if target.Reached != nil && !target.Reached[gotest.Top(t.Name)] {
			results = append(results, matrix.Result{MutantID: mu.ID, TestID: t.ID, Status: matrix.Survived, Skipped: true})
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
		if status == matrix.Killed && r.Confirm { //alel:ignore statusOf gives three values, "killed" sorts first
			if ranAgain != ran { //alel:ignore caching confirm runs across subtests changes cost, not verdicts
				limit := r.limit(t.BaselineMS)
				again, ranAgain = r.Run(ctx, ran, limit, mu.ID), ran
				original = gotest.Report{OK: true}
				// When again passed, every leaf is FlakyKill and original is never
				// read. Skipping the run changes cost, not verdicts.
				if mu.Schema && !again.OK { //alel:ignore
					original = r.Run(ctx, ran, limit, 0)
				}
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
			}
			switch {
			case statusOf(again, t.Name) != matrix.Killed: //alel:ignore statusOf gives three values, "killed" sorts first
				status = matrix.FlakyKill
			case statusOf(original, t.Name) != matrix.Survived: //alel:ignore no test has the original time out here
				// The original fails too. Load may be the cause. Settle decides
				// it later, alone.
				status = recheck
			}
		}
		results = append(results, matrix.Result{MutantID: mu.ID, TestID: t.ID, Status: status, MS: ms(rep.Elapsed)})
	}
	r.logf("M%d done\n", mu.ID)
	return results, nil
}

// Tests below fastTestMS share one process, up to maxBatchLen at a time, to
// amortize process startup.
const (
	fastTestMS  = 50.0
	maxBatchLen = 32
)

type topGroup struct {
	name   string
	baseMS float64
	leaves []matrix.Test
}

func (r Runner) testsFailFast(ctx context.Context, target Target) ([]matrix.Result, error) {
	mu, tests, reachedSite := target.Mutant, target.Tests, target.Site
	byTop := map[string]int{}
	var groups []topGroup
	var uninfected []matrix.Result
	for _, t := range tests {
		if t.State != matrix.OK { //alel:ignore no other state sorts at or after "ok"
			continue
		}
		top := gotest.Top(t.Name)
		if target.Reached != nil && !target.Reached[top] {
			continue
		}
		// A test that never saw the site's value differ cannot kill the mutant.
		if r.Infect && reachedSite != nil && reachedSite[top].Reached(mu.ID) && !reachedSite[top].Infected(mu.ID) {
			uninfected = append(uninfected, matrix.Result{MutantID: mu.ID, TestID: t.ID, Status: matrix.Survived})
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
	// Fastest first. The order changes how many tests run, not verdicts.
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
		// Tests run one after another. Each baseline counts a process start
		// the batch pays once, which only loosens the limit.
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

		if rep.OK { //alel:ignore the failed-batch path records the same survivors
			for _, g := range batch {
				for _, t := range g.leaves {
					results = append(results, matrix.Result{MutantID: mu.ID, TestID: t.ID, Status: matrix.Survived, MS: ms(rep.Elapsed)})
				}
			}
			continue
		}

		// Separate finished tests from unfinished ones. Tests that never ran
		// must not take the blame.
		var failedIdx = -1
		var unfinished []topGroup
		for i, g := range batch {
			if topFailed(g, rep) { //alel:ignore changes cost, not verdicts
				if failedIdx < 0 {
					failedIdx = i
				}
				continue
			}
			if passed, done := rep.Passed(g.name); done && passed {
				for _, t := range g.leaves {
					results = append(results, matrix.Result{MutantID: mu.ID, TestID: t.ID, Status: matrix.Survived, MS: ms(rep.Elapsed)})
				}
				continue
			}
			unfinished = append(unfinished, g)
		}

		if failedIdx >= 0 {
			killed, err := r.recordSingle(ctx, mu, batch[failedIdx], rep, &results)
			if err != nil { //alel:ignore the next run sees the cancelled context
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
			if rep.TimedOut { //alel:ignore recordSingle reads the same timeout
				if r.Confirm && r.Budget.allowRecheck(rep.Elapsed) { //alel:ignore changes cost, not verdicts
					// Under load a fast test can hit its deadline. Recheck alone
					// before an unconfirmed timeout stops FailFast.
					limit := r.recheckLimit(g.baseMS)
					again := r.Run(ctx, g.name, limit, mu.ID)
					if ctx.Err() != nil { //alel:ignore the next run sees the cancelled context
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
					results = append(results, matrix.Result{MutantID: mu.ID, TestID: t.ID, Status: matrix.Timeout, MS: ms(rep.Elapsed)})
				}
				// A timed-out mutant cannot survive. Stop rather than wait out
				// repeated timeouts on the same loop.
				break
			}
			stop, err := r.recordSingle(ctx, mu, g, rep, &results)
			if err != nil { //alel:ignore the next run sees the cancelled context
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

		// Unclear whose fault it was, for example parallel tests that crash
		// together. Run the unfinished tests alone.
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

// recheckLimit is three times the first limit. A stall on a busy machine
// must not time out again and hide a mutant that survives.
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

func (r Runner) recordSingle(ctx context.Context, mu matrix.Mutant, g topGroup, rep gotest.Report, results *[]matrix.Result) (bool, error) {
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
		if status == matrix.Killed && r.Confirm { //alel:ignore statusOf gives three values, "killed" sorts first
			if !confirmed { //alel:ignore caching confirm runs across subtests changes cost, not verdicts
				limit := r.limit(g.baseMS)
				again = r.Run(ctx, g.name, limit, mu.ID)
				original = gotest.Report{OK: true}
				// When again passed, every leaf is FlakyKill and original is never
				// read. Skipping the run changes cost, not verdicts.
				if mu.Schema && !again.OK { //alel:ignore
					original = r.Run(ctx, g.name, limit, 0)
				}
				if ctx.Err() != nil {
					return false, ctx.Err()
				}
				confirmed = true //alel:ignore caching confirm runs across subtests changes cost, not verdicts
			}
			switch {
			case statusOf(again, t.Name) != matrix.Killed: //alel:ignore statusOf gives three values, "killed" sorts first
				status = matrix.FlakyKill
			case statusOf(original, t.Name) != matrix.Survived: //alel:ignore no test has the original time out here
				status = recheck
			}
		}
		if status == matrix.Killed {
			killed = true
		}
		if status == matrix.Timeout { //alel:ignore "timeout" sorts last of the three statusOf values
			timedOut = true
		}
		*results = append(*results, matrix.Result{MutantID: mu.ID, TestID: t.ID, Status: status, MS: ms(rep.Elapsed)})
	}
	return killed || timedOut, nil
}

func statusOf(rep gotest.Report, leaf string) matrix.Status {
	switch rep.Outcome(leaf) {
	case gotest.Pass:
		return matrix.Survived
	case gotest.Timeout:
		return matrix.Timeout
	}
	return matrix.Killed
}

// Budget adds up the wall time of timed-out runs across workers.
// A nil budget, or a limit of 0 or less, never runs out.
type Budget struct {
	limit       time.Duration
	spent       atomic.Int64
	unrechecked atomic.Int64
}

func NewBudget(limit time.Duration) *Budget { return &Budget{limit: limit} }

// Unrechecked counts timeouts taken as final because the budget was spent.
func (b *Budget) Unrechecked() int {
	if b == nil {
		return 0
	}
	return int(b.unrechecked.Load())
}

// allowRecheck books a timed-out run and reports whether it may run again.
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

// logf ignores write errors. Progress must not stop a run.
func (r Runner) logf(format string, args ...any) {
	if r.Log != nil {
		_, _ = fmt.Fprintf(r.Log, format, args...)
	}
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
