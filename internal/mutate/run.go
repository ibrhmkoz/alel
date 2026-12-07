// Package mutate computes the kill matrix of Go packages by mutation testing:
// which test kills which mutant.
//
// Runner.Package runs the whole pipeline for one loaded package: it finds
// its mutants, chooses, reuses cached verdicts, builds, measures the
// baseline, picks and kills, and returns the matrix once the kills that need
// a quiet machine are settled. Runner.Run loads many packages and runs
// Package on each, sharing one throttle, one timeout budget and one work
// directory, then settles all kills and merges the matrices.
//
// By default it is the slow, simple reference that faster mutation testing
// is checked against: each mutant gets its own build, each test runs alone,
// and no mutant or test is skipped. The Runner's settings turn on the
// cheaper strategies, such as one build for all mutants and stopping at the
// first kill.
package mutate

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"golang.org/x/tools/go/packages"

	"github.com/ibrhmkoz/alel/pkg/fingerprint"
	"github.com/ibrhmkoz/alel/pkg/kill"
	"github.com/ibrhmkoz/alel/pkg/matrix"
	"github.com/ibrhmkoz/alel/pkg/mutant"
	"github.com/ibrhmkoz/alel/pkg/schemata"
)

// Schema is how a package's mutants are embedded in one build.
type Schema struct {
	// Select runs a top-level test against a mutant only if, in the
	// baseline, the test reached a site in the function that holds the
	// mutant. A function, not the site itself: a branch that runs only when
	// two calls share a clock tick may run in one run and not in the next,
	// and the function around it reaches some site every time it runs.
	Select bool
	// Env names the variables the schema binary reads (see schemata.Env).
	// The zero Env takes the package's defaults.
	Env schemata.Env
}

// Filter says which mutants of a package to run. The zero Filter runs all.
type Filter struct {
	// Ignore, if set, is the comment directive that marks a line: its
	// mutants reach Choose with Arid set to it and IgnoreReason set to the
	// text after it (mutant.MarkIgnored).
	Ignore string
	// Choose, if set, picks by index which of a file's mutants to run;
	// path is the file's absolute path. The rest are left out entirely.
	// It also returns the indices of mutants left out because their line
	// holds Ignore (they have it as Arid), which Run lists in
	// Matrix.Ignored. It must be safe for concurrent use: files of
	// different packages are chosen at the same time.
	Choose func(path string, ms []mutant.Mutant) (keep, ignored []int)
	// Pick, if set, keeps one mutant of each line among those Choose
	// returned, once the baseline has run: it is given the line's
	// candidates, in source order, and returns the index of the one to
	// keep. The rest never run and are left out of the matrix. Choosing
	// after the baseline lets it prefer a mutant no test exercises, which
	// is where faults hide (measurements §21).
	Pick func(cs []Candidate) int
}

// Runner computes kill matrices. The zero value is ready to use.
type Runner struct {
	// BaselineRuns is how often each test runs on the unmutated package to
	// find flaky tests. Default 3.
	BaselineRuns int
	// Kill is how the tests run against each mutant. A TimeoutFactor of 0
	// defaults to 3 and a TimeoutPad of 0 to 1s: the per-run timeout is
	// baseline*TimeoutFactor + TimeoutPad.
	Kill kill.Policy
	// TimeoutBudget caps the wall time the run spends on timed-out test
	// runs. Once they add up to it, a timeout is not run again at 3x the
	// limit. 0 means no cap.
	TimeoutBudget time.Duration
	// Workers is how many mutants build and run at once. Default 1, which
	// keeps the times in the matrix free of contention.
	Workers int
	// Log, if set, receives a line per package and per mutant. Run writes
	// to it one line at a time, so it need not be safe for concurrent use.
	Log io.Writer
	// Schema, if set, builds each package once with every mutant it can
	// embed (schemata.Embed) and picks one per run; the rest build on their
	// own. Nil builds every mutant on its own.
	Schema *Schema
	// Filter says which mutants of a package to run.
	Filter Filter
	// CacheDir, with Kill.FailFast, persists per-package verdicts keyed by
	// content hashes of production code, dependencies, testdata, and tests.
	// Exact hits skip building and running; test-only additions reuse kills
	// from unchanged test functions and re-run only survivors.
	CacheDir string
}

func (r Runner) withDefaults() Runner {
	r.BaselineRuns = cmp.Or(r.BaselineRuns, 3)
	r.Kill.TimeoutFactor = cmp.Or(r.Kill.TimeoutFactor, 3) //alel:ignore a smaller factor times out a run that the recheck at three times the limit then passes: cost, not verdicts
	r.Kill.TimeoutPad = cmp.Or(r.Kill.TimeoutPad, time.Second)
	r.Workers = cmp.Or(r.Workers, 1)
	if r.Log == nil {
		r.Log = io.Discard
	}
	// Mutants and packages run side by side and each logs.
	r.Log = &lockedWriter{w: r.Log}
	return r
}

// schemaEnv is the variables a schema binary reads.
func (r Runner) schemaEnv() schemata.Env {
	if r.Schema == nil {
		return schemata.Env{}
	}
	return r.Schema.Env
}

// selects reports whether a test runs against a mutant only if the baseline
// saw it reach the mutant's function.
func (r Runner) selects() bool { return r.Schema != nil && r.Schema.Select }

// cacheOn reports whether verdicts are kept between runs. Without FailFast
// a run has no verdicts to keep, only the full matrix.
func (r Runner) cacheOn() bool { return r.CacheDir != "" && r.Kill.FailFast }

// runner is a Runner after defaults, with what the packages of one run share:
// the throttle on build and test processes, the timeout budget, the
// directory for builds and the fingerprints for the cache. It has the
// methods of the pipeline.
type runner struct {
	Runner
	gate   func() (release func())
	budget *kill.Budget
	work   string
	prints map[string]fingerprint.Print
}

func newRunner(r Runner, work string, prints map[string]fingerprint.Print) *runner {
	sem := make(chan struct{}, r.Workers)
	return &runner{
		Runner: r,
		gate: func() func() {
			sem <- struct{}{}
			return func() { <-sem }
		},
		budget: kill.NewBudget(r.TimeoutBudget),
		work:   work,
		prints: prints,
	}
}

// pending runs the pipeline for pkg. Cleanup runs when nothing needs the
// work directory any more: at once if every kill is settled, else at the
// end of Settle, or when the run fails.
func (r *runner) pending(ctx context.Context, pkg *packages.Package, cleanup func()) (*Pending, error) {
	p := &Pending{matrix: &matrix.Matrix{}, save: func() {}, cleanup: cleanup, budget: r.budget, timeoutBudget: r.TimeoutBudget}
	if err := r.runPackage(ctx, p, pkg, r.work); err != nil {
		cleanup()
		return nil, err
	}
	if p.Settled() {
		// Settle runs nothing now, so no binary is needed any more.
		cleanup()
	}
	return p, nil
}

// Package runs the whole pipeline for one loaded package, with the
// settings of r. Workers, the timeout budget and the work directory are
// its own. The returned Pending holds the matrix once Settle has run.
//
// With a cache it also loads the package's fingerprint.
func (r Runner) Package(ctx context.Context, pkg *packages.Package) (*Pending, error) {
	r = r.withDefaults()
	work, err := os.MkdirTemp("", "killmatrix")
	if err != nil {
		return nil, err
	}
	cleanup := func() { _ = os.RemoveAll(work) }
	var prints map[string]fingerprint.Print
	if r.cacheOn() && len(pkg.GoFiles) > 0 {
		if prints, err = fingerprint.Load(ctx, filepath.Dir(pkg.GoFiles[0]), pkg.PkgPath); err != nil {
			cleanup()
			return nil, err
		}
	}
	return newRunner(r, work, prints).pending(ctx, pkg, cleanup)
}

// Run loads the packages that patterns match in dir and runs Package on
// each, up to Workers at a time. Their build and test processes share one
// throttle and one timeout budget. Run settles the kills that need a quiet
// machine once all packages are done, and returns the merged matrix.
func (r Runner) Run(ctx context.Context, dir string, patterns ...string) (*matrix.Matrix, error) {
	r = r.withDefaults()
	cfg := &packages.Config{
		Context: ctx,
		Dir:     dir,
		Mode:    packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedModule,
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil { //alel:ignore Load reports failures on the packages, which the check below returns
		return nil, err //alel:ignore as above
	}
	slices.SortFunc(pkgs, func(a, b *packages.Package) int { return cmp.Compare(a.PkgPath, b.PkgPath) })

	var prints map[string]fingerprint.Print
	if r.cacheOn() { //alel:ignore loading prints the cache does not use costs time, not verdicts
		// The packages loaded above already failed on what fails here.
		if prints, err = fingerprint.Load(ctx, dir, patterns...); err != nil { //alel:ignore
			return nil, err //alel:ignore
		}
	}

	work, err := os.MkdirTemp("", "killmatrix")
	if err != nil { //alel:ignore MkdirTemp fails only when TMPDIR is unusable, and the load above fails first
		return nil, err //alel:ignore as above
	}
	defer func() { _ = os.RemoveAll(work) }()

	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			return nil, fmt.Errorf("%s: %w", pkg.PkgPath, pkg.Errors[0])
		}
	}

	shared := newRunner(r, work, prints)
	pkgWorkers := min(len(pkgs), r.Workers) //alel:ignore
	pending := make([]*Pending, len(pkgs))
	errs := make([]error, len(pkgs))
	pkgJobs := make(chan int)
	var wg sync.WaitGroup
	for range max(pkgWorkers, 1) {
		wg.Go(func() {
			for i := range pkgJobs {
				pending[i], errs[i] = shared.pending(ctx, pkgs[i], func() {})
				if errs[i] != nil {
					errs[i] = fmt.Errorf("%s: %w", pkgs[i].PkgPath, errs[i])
				}
			}
		})
	}
	for i := range pkgs {
		pkgJobs <- i
	}
	close(pkgJobs)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	// Settling runs after all packages finish so nothing else competes for CPU.
	m := &matrix.Matrix{TimeoutBudget: r.TimeoutBudget}
	for _, p := range pending {
		sub, err := p.Settle(ctx)
		if err != nil {
			return nil, err
		}
		m.Append(sub)
	}
	m.Unrechecked = shared.budget.Unrechecked()
	return m, nil
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}
