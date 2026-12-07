// Package pipeline runs the whole mutation pipeline for one loaded Go
// package: find its mutants, choose, reuse cached verdicts, build, measure
// the baseline, pick and kill. It returns the package's kill matrix once
// the kills that need a quiet machine are settled.
//
// It decides the order of the pipeline and nothing about many packages:
// loading them, sharing one throttle and one timeout budget, and merging
// the matrices belong to the caller.
package pipeline

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/version"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/tools/go/packages"

	"github.com/ibrhmkoz/alel/internal/mutant"
	"github.com/ibrhmkoz/alel/internal/mutate/baseline"
	"github.com/ibrhmkoz/alel/internal/mutate/cache"
	"github.com/ibrhmkoz/alel/internal/mutate/kill"
	"github.com/ibrhmkoz/alel/internal/schemata"
	"github.com/ibrhmkoz/alel/internal/schemata/build"
	"github.com/ibrhmkoz/alel/pkg/fingerprint"
	"github.com/ibrhmkoz/alel/pkg/gotest"
	"github.com/ibrhmkoz/alel/pkg/matrix"
	"github.com/ibrhmkoz/alel/pkg/overlay"
)

// Candidate is a mutant on offer to Options.Pick with what the baseline
// saw of it: how many top-level tests reached its site and how many
// infected it. Both are -1 when the baseline did not record reach: no
// schema, or the mutant builds on its own.
type Candidate struct {
	matrix.Mutant
	Reached, Infected int
}

// Options are the choices of one run. The zero value is the reference
// run: every mutant builds on its own and every test runs against it.
type Options struct {
	// BaselineRuns is how often each test runs on the unmutated package to
	// find flaky tests. Default 3.
	BaselineRuns int
	// Schemata builds the package once with every mutant it can embed
	// (schemata.Embed) and picks one per run; the rest build on their own.
	Schemata bool
	// Select, with Schemata, runs a top-level test against a mutant only
	// if, in the baseline, the test reached a site in the function that
	// holds the mutant. A function, not the site itself: a branch that
	// runs only when two calls share a clock tick may run in one run and
	// not in the next, and the function around it reaches some site
	// every time it runs.
	Select bool
	// Kill is how the tests run against each mutant. A TimeoutFactor of 0
	// defaults to 3 and a TimeoutPad of 0 to 1s: the per-run timeout is
	// baseline*TimeoutFactor + TimeoutPad.
	Kill kill.Policy
	// Choose, if set, picks by index which of a file's mutants to run;
	// path is the file's absolute path. The rest are left out entirely.
	// It also returns the indices of mutants left out because their line
	// holds Ignore (they have it as Arid), which the matrix lists in Ignored. It must be safe for concurrent
	// use: files of different packages are chosen at the same time.
	Choose func(path string, ms []mutant.Mutant) (keep, ignored []int)
	// Ignore, if set, is the comment directive that marks a line: its
	// mutants reach Choose with Arid set to it and IgnoreReason set to the
	// text after it (mutant.MarkIgnored).
	Ignore string
	// Pick, if set, keeps one mutant of each line among those Choose
	// returned, once the baseline has run: it is given the line's
	// candidates, in source order, and returns the index of the one to
	// keep. The rest never run and are left out of the matrix. Choosing
	// after the baseline lets it prefer a mutant no test exercises, which
	// is where faults hide (measurements §21).
	Pick func(cs []Candidate) int
	// Cache, with Kill.FailFast, keeps the package's verdicts between runs.
	// Exact hits skip building and running; test-only additions reuse kills
	// from unchanged test functions and re-run only survivors. The zero
	// Store caches nothing.
	Cache cache.Store
	// Print is the package's fingerprint, the cache's key. Needed only with
	// a Cache.
	Print fingerprint.Print
	// Workers is how many mutants build and run at once. Default 1, which
	// keeps the times in the matrix free of contention.
	Workers int
	// Gate takes a slot before each build or test process and returns the
	// call that gives it back. Nil is a semaphore of Workers of its own.
	// A caller running several packages passes one Gate to all.
	Gate func() (release func())
	// Budget caps the time spent on running timed-out runs again. Nil has
	// no cap.
	Budget *kill.Budget
	// Work is the directory for builds. Empty makes a directory of its own,
	// removed once nothing needs it: at the end of Run when every kill is
	// settled, else at the end of Settle, or when Run fails.
	Work string
	// Log, if set, receives a line per package and per mutant. Run writes
	// to it one line at a time, so it need not be safe for concurrent use.
	Log io.Writer
}

func (o Options) withDefaults() Options {
	o.BaselineRuns = cmp.Or(o.BaselineRuns, 3)
	o.Kill.TimeoutFactor = cmp.Or(o.Kill.TimeoutFactor, 3) //alel:ignore a smaller factor times out a run that the recheck at three times the limit then passes: cost, not verdicts
	o.Kill.TimeoutPad = cmp.Or(o.Kill.TimeoutPad, time.Second)
	o.Workers = cmp.Or(o.Workers, 1)
	if o.Log == nil {
		o.Log = io.Discard
	}
	// Mutants run side by side and each logs.
	o.Log = &lockedWriter{w: o.Log}
	if o.Gate == nil {
		sem := make(chan struct{}, o.Workers)
		o.Gate = func() func() {
			sem <- struct{}{}
			return func() { <-sem }
		}
	}
	return o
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

// Pending is a package's matrix with kills still open. Settle closes them.
// It is not safe for concurrent use.
type Pending struct {
	matrix   *matrix.Matrix
	outcomes []*kill.Outcome
	results  [][]matrix.Result
	save     func()
	cleanup  func()
	done     bool
}

// Settled reports whether Settle has nothing left to run.
func (p *Pending) Settled() bool {
	return !slices.ContainsFunc(p.outcomes, func(out *kill.Outcome) bool { return !out.Settled() })
}

// Settle runs the open kills alone, adds every result to the matrix, saves
// the package's verdicts to the cache and removes the directory Run made.
// A second call returns the same matrix and runs nothing. When ctx ends
// midway, the kills decided stay decided and Settle can be called again.
func (p *Pending) Settle(ctx context.Context) (*matrix.Matrix, error) {
	if p.done {
		return p.matrix, nil
	}
	for i, out := range p.outcomes {
		rs, err := out.Settle(ctx)
		if err != nil {
			return nil, err
		}
		if out != nil {
			p.results[i] = rs
		}
	}
	for _, rs := range p.results {
		p.matrix.Results = append(p.matrix.Results, rs...)
	}
	p.save()
	p.cleanup()
	p.done = true
	return p.matrix, nil
}

// Run runs the whole pipeline for pkg. The returned Pending holds the matrix
// once Settle has run.
func Run(ctx context.Context, pkg *packages.Package, opts Options) (*Pending, error) {
	opts = opts.withDefaults()
	work := opts.Work
	cleanup := func() {}
	if work == "" {
		var err error
		if work, err = os.MkdirTemp("", "pipeline"); err != nil {
			return nil, err
		}
		cleanup = func() { _ = os.RemoveAll(work) }
	}
	p := &Pending{matrix: &matrix.Matrix{}, save: func() {}, cleanup: cleanup}
	if err := (runner{Options: opts}).runPackage(ctx, p, pkg, work); err != nil {
		cleanup()
		return nil, err
	}
	if p.Settled() {
		// Settle runs nothing now, so no binary is needed any more.
		cleanup()
	}
	return p, nil
}

// runner is Options after defaults, with the methods of the pipeline.
type runner struct{ Options }

// cacheSettings names the settings that change which verdicts a run gets.
// Whether Pick runs changes which mutants a run keeps: with it the entry
// holds one per line, without it every candidate.
func (r runner) cacheSettings() string {
	return fmt.Sprintf("%v:%v:%v:%v:%v:%d:%g:%d:%v",
		r.Schemata, r.Select, r.Kill.Infect, r.Kill.FailFast, r.Kill.Confirm, r.BaselineRuns, r.Kill.TimeoutFactor, r.Kill.TimeoutPad, r.Pick != nil) //alel:ignore any boolean that differs keeps the two apart
}

type source struct {
	name    string
	src     []byte
	file    *ast.File
	mutants []int // indices into the package's mutants
	find    []int // for each of Find's mutants, its index among them, -1 if not chosen
}

func (r runner) runPackage(ctx context.Context, p *Pending, pkg *packages.Package, tmp string) error {
	m, fp := p.matrix, r.Print
	if len(pkg.GoFiles) == 0 {
		return nil
	}
	dir := filepath.Dir(pkg.GoFiles[0])

	firstMutant := len(m.Mutants)
	// found holds each row's mutant by the row's id. Rows are dropped in
	// place (keep), so a slice beside them would drift.
	found := map[int]mutant.Mutant{}
	var sources []source
	for _, f := range pkg.Syntax {
		name := pkg.Fset.File(f.Pos()).Name()
		if !slices.Contains(pkg.GoFiles, name) {
			continue
		}
		if ast.IsGenerated(f) {
			m.Skipped = append(m.Skipped, name)
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		s := source{name: name, src: src, file: f}
		all := mutant.Find(pkg.Fset, f, src, pkg.TypesInfo)
		mutant.MarkIgnored(pkg.Fset, f, src, all, r.Ignore)
		s.find = make([]int, len(all))
		chosen := make([]bool, len(all))
		if r.Choose == nil {
			for i := range chosen {
				chosen[i] = true
			}
		} else {
			keep, ignored := r.Choose(name, all)
			for _, i := range keep {
				chosen[i] = true
			}
			for _, i := range ignored {
				m.Ignored = append(m.Ignored, matrix.Ignored{Path: name, Line: all[i].Pos.Line, Reason: all[i].IgnoreReason})
			}
		}
		for i, mu := range all {
			s.find[i] = -1
			if !chosen[i] {
				continue
			}
			s.find[i] = len(m.Mutants) - firstMutant
			s.mutants = append(s.mutants, len(m.Mutants)-firstMutant)
			m.Mutants = append(m.Mutants, matrix.Mutant{
				Path:       name,
				ID:         len(m.Mutants) + 1,
				Pkg:        pkg.PkgPath,
				File:       filepath.Base(name),
				Line:       mu.Pos.Line,
				Col:        mu.Pos.Column,
				Operator:   string(mu.Operator),
				Node:       mu.Node,
				Original:   mu.Original,
				Mutated:    mu.Mutated,
				Equivalent: mu.Equivalent,
				Always:     mu.Always,
				ErrorPath:  mu.ErrorPath,
				Repaired:   mu.Repaired,
				Arid:       mu.Arid,
			})
			found[len(m.Mutants)] = mu
		}
		sources = append(sources, s)
	}
	mutants := m.Mutants[firstMutant:]
	if len(mutants) == 0 {
		// Without mutants its tests could kill nothing; skipping the build and
		// baseline is what makes mutant -diff cheap in packages it misses.
		return nil
	}

	useCache := r.Cache.Dir != "" && r.Kill.FailFast
	store := cache.Store{}
	var plan *cache.Plan
	reused := make([]bool, len(mutants))
	reusedResults := make([][]matrix.Result, len(mutants))
	if useCache { //alel:ignore
		store = r.Cache
		plan = store.Plan(pkg.PkgPath, cache.NewSnapshot(r.cacheSettings(), fp, mutants))
		if plan.Exact() {
			m.Candidates += len(mutants)
			// With Pick the cache holds only the mutants it kept; the
			// other candidates never ran.
			mutants = keep(m, firstMutant, plan.Holds)
			for i := range mutants {
				m.Results = append(m.Results, plan.Replay(&mutants[i])...)
			}
			return nil
		}
		for i := range mutants {
			reusedResults[i], reused[i] = plan.Reuse(&mutants[i])
		}
		if !slices.Contains(reused, false) {
			m.Candidates += len(mutants)
			for _, rs := range reusedResults {
				m.Results = append(m.Results, rs...)
			}
			store.Save(pkg.PkgPath, plan, m)
			return nil
		}
	}

	fn := functions(pkg.Fset, sources, mutants, found)

	bin := filepath.Join(tmp, strings.ReplaceAll(pkg.PkgPath, "/", "_")+".test")
	schema := ""
	if r.Schemata && len(mutants) > 0 {
		var err error
		// buildSchema returns an error only on temp-dir FS errors or ctx cancellation.
		// Pick needs every candidate counted, kills reused from the
		// cache too, or it cannot weigh the line; reused mutants are
		// embedded then, and still not run.
		skip := reused
		if r.Pick != nil {
			skip = make([]bool, len(mutants))
		}
		if schema, err = r.buildSchema(ctx, pkg, dir, tmp, sources, mutants, skip); err != nil { //alel:ignore
			return err
		}
	}
	if schema != "" {
		bin = schema // the baseline runs in it too, with no mutant on
	} else if out, err := r.build(ctx, dir, bin, ""); err != nil {
		return fmt.Errorf("baseline build: %w\n%s", err, out)
	}
	if _, err := os.Stat(bin); errors.Is(err, os.ErrNotExist) {
		m.Mutants = m.Mutants[:firstMutant]
		return nil // no test files
	}

	tops, err := gotest.List(ctx, dir, bin)
	if err != nil {
		return err
	}
	firstTest := len(m.Tests)
	var reached map[string]map[int]bool       // top-level test → functions it reached
	var reachedSite map[string]schemata.Reach // top-level test → what it recorded
	if schema != "" && r.Select {
		reached = map[string]map[int]bool{}
		reachedSite = map[string]schemata.Reach{}
	}
	runOnce := func(ctx context.Context, top, reach string) gotest.Report {
		return r.run(ctx, dir, bin, top, 0, 0, reach)
	}
	baseTests := make([][]matrix.Test, len(tops))
	baseIDs := make([]schemata.Reach, len(tops))
	baseJobs := make(chan int)
	var baseWG sync.WaitGroup
	for range min(r.Workers, max(len(tops), 1)) {
		baseWG.Go(func() {
			for i := range baseJobs {
				reach := ""
				if reached != nil {
					reach = filepath.Join(tmp, fmt.Sprintf("%s.reach%d", strings.ReplaceAll(pkg.PkgPath, "/", "_"), i))
				}
				baseTests[i], baseIDs[i] = baseline.Measure(ctx, runOnce, pkg.PkgPath, tops[i], r.BaselineRuns, reach)
			}
		})
	}
	for i := range tops {
		baseJobs <- i
	}
	close(baseJobs)
	baseWG.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// A latency-sensitive test can fail under parallel baseline load and look
	// flaky; recheck any non-OK top-level test alone before excluding it.
	if r.Workers > 1 {
		for i, top := range tops {
			if slices.ContainsFunc(baseTests[i], func(t matrix.Test) bool { return t.State != matrix.OK }) { //alel:ignore < is the same: no other state sorts at or after "ok"
				reach := ""
				if reached != nil {
					reach = filepath.Join(tmp, fmt.Sprintf("%s.reach%d", strings.ReplaceAll(pkg.PkgPath, "/", "_"), i))
				}
				baseTests[i], baseIDs[i] = baseline.Measure(ctx, runOnce, pkg.PkgPath, top, r.BaselineRuns, reach)
				if ctx.Err() != nil {
					return ctx.Err()
				}
			}
		}
	}
	for i, top := range tops {
		if reached != nil {
			reached[top] = map[int]bool{}
			reachedSite[top] = baseIDs[i]
			for _, id := range baseIDs[i].Sites() {
				reached[top][fn[id]] = true
			}
		}
		for _, t := range baseTests[i] {
			t.ID = len(m.Tests) + 1
			m.Tests = append(m.Tests, t)
		}
	}
	tests := m.Tests[firstTest:]
	m.Candidates += len(mutants)
	if r.Pick != nil {
		// Only tests that pass run against mutants, so only theirs count.
		var passing []schemata.Reach
		for i, ids := range baseIDs {
			if slices.ContainsFunc(baseTests[i], func(t matrix.Test) bool { return t.State == matrix.OK }) { //alel:ignore no other state sorts at or after "ok"
				passing = append(passing, ids)
			}
		}
		kept := picks(r.Pick, mutants, passing, reachedSite != nil)
		var keptReused []bool
		var keptResults [][]matrix.Result
		for i := range mutants {
			if kept[mutants[i].ID] {
				keptReused = append(keptReused, reused[i])
				keptResults = append(keptResults, reusedResults[i])
			}
		}
		mutants = keep(m, firstMutant, func(mu matrix.Mutant) bool { return kept[mu.ID] })
		reused, reusedResults = keptReused, keptResults
	}
	r.logf("%s: %d top-level tests, %d leaves, %d mutants\n", pkg.PkgPath, len(tops), len(tests), len(mutants))

	results := make([][]matrix.Result, len(mutants))
	outcomes := make([]*kill.Outcome, len(mutants))
	errs := make([]error, len(mutants))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range r.Workers {
		wg.Go(func() {
			for i := range jobs {
				if mutants[i].Schema {
					target := kill.Target{Mutant: mutants[i], Tests: tests, Site: reachedSite}
					target.Reached = reachedTops(reached, fn[mutants[i].ID])
					outcomes[i], errs[i] = r.killer(dir, schema).Tests(ctx, target)
					continue
				}
				outcomes[i], errs[i] = r.runMutant(ctx, dir, tmp, &mutants[i], found[mutants[i].ID], tests)
			}
		})
	}
	// Dispatch non-schema mutants first so their individual builds overlap
	// with fast schema runs instead of sitting at the tail.
	for i := range mutants {
		if reused[i] {
			results[i] = reusedResults[i]
			continue
		}
		if !mutants[i].Schema {
			jobs <- i
		}
	}
	for i := range mutants {
		if mutants[i].Schema && !reused[i] {
			jobs <- i
		}
	}
	close(jobs)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return err
	}
	p.outcomes, p.results = outcomes, results
	p.save = func() {
		if useCache {
			store.Save(pkg.PkgPath, plan, m)
		}
	}
	return nil
}

// reachedTops is the set of top-level tests that reached function fnID, for
// kill.Target.Reached. Nil is no filter: Select is off, or the mutant lies
// outside any function (a package variable's initializer runs in every test).
// A function no test reached gives an empty set, not nil.
func reachedTops(reached map[string]map[int]bool, fnID int) map[string]bool {
	if reached == nil || fnID < 0 {
		return nil
	}
	tops := map[string]bool{}
	for top, fns := range reached {
		if fns[fnID] {
			tops[top] = true
		}
	}
	return tops
}

// picks returns the ids of the mutants pick keeps, one per line. ids holds
// each top-level test's baseline reach: which mutants' sites it ran and
// which of them it infected.
func picks(pick func([]Candidate) int, mutants []matrix.Mutant, ids []schemata.Reach, recorded bool) map[int]bool {
	reached, infected := schemata.Tally(ids)
	type line struct {
		path string
		n    int
	}
	var order []line
	byLine := map[line][]Candidate{}
	for _, mu := range mutants {
		c := Candidate{Mutant: mu, Reached: -1, Infected: -1}
		if recorded && mu.Schema {
			c.Reached, c.Infected = reached[mu.ID], infected[mu.ID]
		}
		l := line{mu.Path, mu.Line}
		if _, ok := byLine[l]; !ok {
			order = append(order, l)
		}
		byLine[l] = append(byLine[l], c)
	}
	kept := map[int]bool{}
	for _, l := range order {
		cs := byLine[l]
		kept[cs[pick(cs)].ID] = true
	}
	return kept
}

func keep(m *matrix.Matrix, firstMutant int, ok func(matrix.Mutant) bool) []matrix.Mutant {
	left := slices.DeleteFunc(m.Mutants[firstMutant:], func(mu matrix.Mutant) bool { return !ok(mu) })
	m.Mutants = m.Mutants[:firstMutant+len(left)]
	return left
}

// alelEnv names the variables alel's schema binaries read. It is a stand-in:
// the next step threads it in from Options.
var alelEnv = schemata.Env{Active: "ALEL", Reach: "ALEL_REACH"}

// buildSchema builds pkg's test binary with every mutant it can embed and
// marks those mutants Schema. When the build cannot be made to work, it
// returns "" and every mutant builds on its own.
func (r runner) buildSchema(ctx context.Context, pkg *packages.Package, dir, tmp string, sources []source, mutants []matrix.Mutant, skip []bool) (string, error) {
	in := build.Input{
		Fset:    pkg.Fset,
		Info:    pkg.TypesInfo,
		Package: pkg.Name,
		Dir:     dir,
		Work:    filepath.Join(tmp, strings.ReplaceAll(pkg.PkgPath, "/", "_")+".schema"),
		// Embed's helpers are generic; a file older than Go 1.18 cannot call them.
		// An empty version compares as below any other.
		OldGo: pkg.Module == nil || version.Compare("go"+pkg.Module.GoVersion, "go1.21") < 0, //alel:ignore != is the same in effect: the shim on a newer module changes nothing
		Build: r.build,
		Env:   alelEnv,
	}
	for _, s := range sources {
		in.Files = append(in.Files, build.File{Name: s.name, Src: s.src, AST: s.file, Find: s.find})
	}
	for k, mu := range mutants {
		in.Mutants = append(in.Mutants, build.Mutant{ID: mu.ID, File: mu.File, Line: mu.Line, Skip: skip[k]})
	}
	start := time.Now()
	result, err := build.Schema(ctx, in)
	if err != nil {
		return "", err
	}
	for k := range mutants {
		mutants[k].Schema = result.Embedded[k]
	}
	if result.Bin == "" {
		r.logf("%s: schema build failed, building each mutant on its own:\n%s\n", pkg.PkgPath, result.Output)
		return "", nil
	}
	n := result.Count()
	share := ms(time.Since(start)) / float64(max(n, 1))
	for i := range mutants {
		if mutants[i].Schema {
			mutants[i].Compiled, mutants[i].BuildMS = true, share
		}
	}
	r.logf("%s: schema of %d mutants built in %d attempt(s)\n", pkg.PkgPath, n, result.Attempts)
	return result.Bin, nil
}

// functions maps each mutant's id to the function declaration it lies in,
// numbered across the package, or -1 outside any: a package variable's
// initializer runs in every test.
func functions(fset *token.FileSet, sources []source, mutants []matrix.Mutant, found map[int]mutant.Mutant) map[int]int {
	fn := map[int]int{}
	n := 0
	for _, s := range sources {
		type decl struct{ from, to, id int }
		var decls []decl
		for _, d := range s.file.Decls {
			if f, ok := d.(*ast.FuncDecl); ok {
				decls = append(decls, decl{fset.Position(f.Pos()).Offset, fset.Position(f.End()).Offset, n})
				n++
			}
		}
		for _, k := range s.mutants {
			mu := mutants[k]
			fn[mu.ID] = -1
			for _, d := range decls {
				if off := found[mu.ID].Pos.Offset; off >= d.from && off < d.to {
					fn[mu.ID] = d.id
				}
			}
		}
	}
	return fn
}

func (r runner) runMutant(ctx context.Context, dir, tmp string, mu *matrix.Mutant, found mutant.Mutant, tests []matrix.Test) (*kill.Outcome, error) {
	work, err := os.MkdirTemp(tmp, fmt.Sprintf("m%d-", mu.ID))
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(work) }()

	file := filepath.Join(dir, mu.File)
	src, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	overlayFile, err := overlay.Write(work, map[string][]byte{file: found.Apply(src)})
	if err != nil {
		return nil, err
	}

	bin := filepath.Join(work, "m.test")
	start := time.Now()
	_, buildErr := r.build(ctx, dir, bin, overlayFile)
	mu.BuildMS = ms(time.Since(start))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	mu.Compiled = buildErr == nil
	if !mu.Compiled {
		r.logf("M%d build error\n", mu.ID)
		return nil, nil
	}
	return r.killer(dir, bin).Tests(ctx, kill.Target{Mutant: *mu, Tests: tests})
}

// killer runs the tests of bin against mutants, in the settings of the run.
func (r runner) killer(dir, bin string) kill.Runner {
	return kill.Runner{
		Run: func(ctx context.Context, top string, limit time.Duration, id int) gotest.Report {
			return r.run(ctx, dir, bin, top, limit, id, "")
		},
		RunBatch: func(ctx context.Context, tops []string, limit time.Duration, id int) gotest.Report {
			return r.runBatch(ctx, dir, bin, tops, limit, id)
		},
		Policy: r.Kill,
		Budget: r.Budget,
		Log:    r.Log,
	}
}

func (r runner) build(ctx context.Context, dir, bin, overlay string) ([]byte, error) {
	defer r.Gate()()
	return gotest.Build(ctx, dir, bin, overlay)
}

func (r runner) run(ctx context.Context, dir, bin, top string, limit time.Duration, id int, reach string) gotest.Report {
	defer r.Gate()()
	return run(ctx, dir, bin, top, limit, id, reach)
}

func (r runner) runBatch(ctx context.Context, dir, bin string, tops []string, limit time.Duration, id int) gotest.Report {
	defer r.Gate()()
	env := alelEnv.Vars(id, "")
	// With one test, failfast would only skip the subtests after a failure,
	// once the mutant is killed.
	return gotest.Run(ctx, bin, gotest.Options{Dir: dir, Tests: tops, Limit: limit, Env: env, FailFast: len(tops) > 1}) //alel:ignore as above
}

func run(ctx context.Context, dir, bin, top string, limit time.Duration, id int, reach string) gotest.Report {
	env := alelEnv.Vars(id, reach)
	return gotest.Run(ctx, bin, gotest.Options{Dir: dir, Tests: []string{top}, Limit: limit, Env: env})
}

// Log is progress only; a failed write must not stop a run.
func (r runner) logf(format string, args ...any) { _, _ = fmt.Fprintf(r.Log, format, args...) }

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
