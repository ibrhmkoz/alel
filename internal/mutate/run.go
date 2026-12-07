// Package mutate computes the kill matrix of Go packages by mutation testing:
// which test kills which mutant.
//
// It loads the packages and runs package pipeline on each, sharing one
// throttle, one timeout budget and one work directory, then settles the kills
// that need a quiet machine and merges the matrices.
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
	"slices"
	"sync"
	"time"

	"golang.org/x/tools/go/packages"

	"github.com/ibrhmkoz/alel/internal/mutant"
	"github.com/ibrhmkoz/alel/internal/mutate/cache"
	"github.com/ibrhmkoz/alel/internal/mutate/kill"
	"github.com/ibrhmkoz/alel/internal/mutate/pipeline"
	"github.com/ibrhmkoz/alel/internal/schemata"
	"github.com/ibrhmkoz/alel/pkg/fingerprint"
	"github.com/ibrhmkoz/alel/pkg/matrix"
)

// Candidate is a mutant on offer to Runner.Pick with what the baseline
// saw of it.
type Candidate = pipeline.Candidate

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
	// Schemata builds each package once with every mutant it can embed
	// (schemata.Embed) and picks one per run; the rest build on their own.
	Schemata bool
	// Select, with Schemata, runs a top-level test against a mutant only
	// if, in the baseline, the test reached a site in the function that
	// holds the mutant. A function, not the site itself: a branch that
	// runs only when two calls share a clock tick may run in one run and
	// not in the next, and the function around it reaches some site
	// every time it runs.
	Select bool
	// Choose, if set, picks by index which of a file's mutants to run;
	// path is the file's absolute path. The rest are left out entirely.
	// It also returns the indices of mutants left out because their line
	// holds Ignore (they have it as Arid), which Run lists in Matrix.Ignored. It must be safe for concurrent
	// use: files of different packages are chosen at the same time.
	Choose func(path string, ms []mutant.Mutant) (keep, ignored []int)
	// Ignore, if set, is the comment directive that marks a line: its
	// mutants reach Choose with Arid set to it and IgnoreReason set to the
	// text after it (mutant.MarkIgnored).
	Ignore string
	// Env names the variables the schema binary reads (see schemata.Env). The
	// zero Env takes the package's defaults.
	Env schemata.Env
	// Pick, if set, keeps one mutant of each line among those Choose
	// returned, once the baseline has run: it is given the line's
	// candidates, in source order, and returns the index of the one to
	// keep. The rest never run and are left out of the matrix. Choosing
	// after the baseline lets it prefer a mutant no test exercises, which
	// is where faults hide (measurements §21).
	Pick func(cs []Candidate) int
	// CacheDir, with Kill.FailFast, persists per-package verdicts keyed by
	// content hashes of production code, dependencies, testdata, and tests.
	// Exact hits skip building and running; test-only additions reuse kills
	// from unchanged test functions and re-run only survivors.
	CacheDir string
}

func (r Runner) Run(ctx context.Context, dir string, patterns ...string) (*matrix.Matrix, error) {
	r.Workers = cmp.Or(r.Workers, 1)
	if r.Log == nil {
		r.Log = io.Discard
	}
	// Packages run side by side and each logs.
	r.Log = &lockedWriter{w: r.Log}
	// Cost-only skip when CacheDir is empty (an empty Store misses and saves nothing).
	useCache := r.CacheDir != "" && r.Kill.FailFast //alel:ignore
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
	if useCache { //alel:ignore loading prints the cache does not use costs time, not verdicts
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

	// Throttle total concurrent build/test subprocesses across packages.
	sem := make(chan struct{}, r.Workers) //alel:ignore
	gate := func() func() {
		sem <- struct{}{}
		return func() { <-sem }
	}
	budget := kill.NewBudget(r.TimeoutBudget)
	pkgWorkers := min(len(pkgs), r.Workers) //alel:ignore
	pending := make([]*pipeline.Pending, len(pkgs))
	errs := make([]error, len(pkgs))
	pkgJobs := make(chan int)
	var wg sync.WaitGroup
	for range max(pkgWorkers, 1) {
		wg.Go(func() {
			for i := range pkgJobs {
				pending[i], errs[i] = pipeline.Run(ctx, pkgs[i], pipeline.Options{
					BaselineRuns: r.BaselineRuns,
					Schemata:     r.Schemata,
					Select:       r.Select,
					Kill:         r.Kill,
					Choose:       r.Choose,
					Ignore:       r.Ignore,
					Env:          r.Env,
					Pick:         r.Pick,
					Cache:        cache.Store{Dir: r.CacheDir},
					Print:        prints[pkgs[i].PkgPath],
					Workers:      r.Workers,
					Gate:         gate,
					Budget:       budget,
					Work:         work,
					Log:          r.Log,
				})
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
	m.Unrechecked = budget.Unrechecked()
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
