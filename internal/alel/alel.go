// Package alel runs mutation testing with alel's choices. Where package
// mutate offers every strategy, this one makes the choices that give alel its
// report: one mutant per line, picked by what the baseline saw of them; no
// equivalent or arid mutants; the fast strategies with confirmed kills; a
// cache in the user's cache directory; and the lines of a diff.
package alel

import (
	"context"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/ibrhmkoz/alel/internal/mutate"
	"github.com/ibrhmkoz/alel/pkg/kill"
	"github.com/ibrhmkoz/alel/pkg/matrix"
	"github.com/ibrhmkoz/alel/pkg/mutant"
	"github.com/ibrhmkoz/alel/pkg/schemata"
	"github.com/ibrhmkoz/alel/pkg/unidiff"
)

// IgnoreDirective is the comment that marks a line for alel to leave out.
const IgnoreDirective = "alel:ignore"

// schemaEnv names the variables alel's schema binaries read.
var schemaEnv = schemata.Env{Active: "ALEL", Reach: "ALEL_REACH"}

// Options are what a caller may choose. The zero value is alel's default run.
type Options struct {
	// All runs every mutant of a line, not the one default mode picks.
	All bool
	// Arid also runs mutants in logging, metrics, capacity hints, the body of
	// func main and lines marked alel:ignore.
	Arid bool
	// Diff, if set, limits mutation to the lines it touches. Its paths are
	// relative to DiffRoot.
	Diff     *unidiff.Diff
	DiffRoot string
	// NoCache ignores and does not update the verdict cache.
	NoCache bool
	// CacheDir is where verdicts are kept. Empty is <UserCacheDir>/alel.
	CacheDir string
	// Workers is how many mutants run at once. 0 or less is one per CPU.
	Workers int
	// TimeoutBudget caps the wall time spent on timed-out runs; 0 is no cap.
	TimeoutBudget time.Duration
	// Log, if set, receives progress lines.
	Log io.Writer
}

// Run runs mutation testing on patterns, in the module at dir.
func Run(ctx context.Context, dir string, opts Options, patterns ...string) (*matrix.Matrix, error) {
	m, err := runner(opts).Run(ctx, dir, patterns...)
	if err != nil {
		return nil, err
	}
	m.Skipped = diffSkipped(opts, m.Skipped)
	return m, nil
}

// Explain runs every mutant of file:line against every test, in the module at
// dir, and returns the matrix of that line. A relative file is taken from dir. Without
// patterns it builds only the package of file. The working tree is not touched.
func Explain(ctx context.Context, dir, file string, line int, opts Options, patterns ...string) (*matrix.Matrix, error) {
	if !filepath.IsAbs(file) {
		file = filepath.Join(dir, file)
	}
	file = filepath.Clean(file)
	if _, err := os.Stat(file); err != nil {
		return nil, err
	}
	if len(patterns) == 0 {
		patterns = []string{packageOf(dir, file)}
	}
	return explainRunner(runner(opts), file, line).Run(ctx, dir, patterns...)
}

// Passed reports whether no mutant survived and none was left uncovered.
// Timeouts and mutants that did not build pass.
func Passed(m *matrix.Matrix) bool {
	for _, v := range m.Verdicts() {
		if v == matrix.VerdictSurvived || v == matrix.VerdictNotCovered {
			return false
		}
	}
	return true
}

func runner(o Options) mutate.Runner {
	cacheDir := ""
	if !o.NoCache {
		cacheDir = o.CacheDir
		if dir, err := os.UserCacheDir(); cacheDir == "" && err == nil { //alel:ignore os.UserCacheDir fails only when the environment lacks a cache dir
			cacheDir = filepath.Join(dir, "alel")
		}
	}
	r := mutate.Runner{
		Workers:      o.Workers,
		BaselineRuns: 1,
		Log:          o.Log,
		Schema:       &mutate.Schema{Select: true, Env: schemaEnv},
		Kill: kill.Policy{
			// A test's baseline time already holds its process start; a 100 ms
			// pad over 3× that times out no run that would finish, on a loaded
			// machine or on flaky services, and halves the corpus' time (§18).
			TimeoutPad: 100 * time.Millisecond,
			FailFast:   true,
			Infect:     true, // §19
			Confirm:    true,
		},
		// Off unless asked: a cap can turn a survivor into a timeout.
		TimeoutBudget: o.TimeoutBudget,
		CacheDir:      cacheDir,
		Filter: mutate.Filter{
			Ignore: IgnoreDirective,
			Choose: func(path string, ms []mutant.Mutant) ([]int, []int) { return choose(o, path, ms) },
		},
	}
	if r.Workers <= 0 {
		r.Workers = runtime.NumCPU()
	}
	if !o.All {
		r.Filter.Pick = pick
	}
	return r
}

// choose returns the indices of the mutants to run and of the lines
// IgnoreDirective left out. It writes nowhere, so concurrent calls are safe.
func choose(o Options, path string, ms []mutant.Mutant) (keep, ignored []int) {
	if o.Diff != nil {
		r, err := filepath.Rel(o.DiffRoot, path)
		if err != nil { //alel:ignore diffRoot and path are both absolute paths in the repo
			return nil, nil
		}
		path = filepath.ToSlash(r)
	}
	for i, m := range ms {
		inDiff := o.Diff == nil || o.Diff.Has(path, m.Pos.Line)
		if m.Arid == IgnoreDirective && !o.Arid && inDiff {
			ignored = append(ignored, i)
		}
		if m.Equivalent != "" || m.Arid != "" && !o.Arid || o.Diff != nil && !o.Diff.Has(path, m.Pos.Line) {
			continue
		}
		keep = append(keep, i)
	}
	return keep, ignored
}

// pick keeps one of a line's mutants, by what the baseline saw of them
// (measurements §21, rule R2b). Real faults hide where no test looks:
//  1. a mutant whose site no test reaches, while others on the line are
//     (the right side of a short-circuit);
//  2. an if's condition forced true or false that no test infects: a
//     branch no test takes one way, unless it checks nil, which mostly
//     guards defensive paths;
//  3. the one the fewest tests infect, so a weak test's mutant shows.
//
// On 79 real faults it reports a mutant coupled to the fault on 80% of
// the lines holding one, against a hash pick's 73%, with 2% fewer
// survivors; simulated on the corpus it raises D from 0.887 to 0.920. Without the baseline's counts, and
// to break ties, a hash of the file and line picks, so reruns pick the
// same.
func pick(cs []mutate.Candidate) int {
	h := fnv.New32a()
	_, _ = fmt.Fprintf(h, "%s:%d", filepath.Base(cs[0].Path), cs[0].Line) // a hash never fails to write
	hashed := int(h.Sum32() % uint32(len(cs)))
	if slices.ContainsFunc(cs, func(c mutate.Candidate) bool { return c.Reached < 0 }) {
		return hashed
	}
	if i := slices.IndexFunc(cs, func(c mutate.Candidate) bool { return c.Reached == 0 }); i >= 0 {
		return i
	}
	best := -1
	for i, c := range cs {
		if c.Infected == 0 && untakenBranch(c.Mutant) && (best < 0 || c.Reached < cs[best].Reached) {
			best = i
		}
	}
	if best >= 0 {
		return best
	}
	best = hashed
	for i, c := range cs {
		if c.Infected > 0 && (cs[best].Infected == 0 || c.Infected < cs[best].Infected) {
			best = i
		}
	}
	return best
}

func untakenBranch(mu matrix.Mutant) bool {
	forced := mu.Mutated == "true" || mu.Mutated == "false" || strings.HasSuffix(mu.Mutated, "return true }()") || strings.HasSuffix(mu.Mutated, "return false }()")
	return mu.Operator == string(mutant.COR) && forced && !strings.Contains(mu.Original, "nil")
}

// diffSkipped keeps the skipped files a -diff run touches, so the count
// agrees with what the run could mutate.
func diffSkipped(o Options, skipped []string) []string {
	if o.Diff == nil {
		return skipped
	}
	var keep []string
	for _, path := range skipped {
		rel, err := filepath.Rel(o.DiffRoot, path)
		if err == nil && len(o.Diff.Lines(filepath.ToSlash(rel))) > 0 {
			keep = append(keep, path)
		}
	}
	return keep
}

// explainRunner narrows r to the mutants of one line that r would run,
// every one of them and every test against each, so the matrix shows who
// reaches the line and how each test fares. Without FailFast nothing is
// cached, which suits: a cached verdict holds no per-test results.
func explainRunner(r mutate.Runner, file string, line int) mutate.Runner {
	r.Kill.FailFast = false
	r.Filter.Pick = nil
	chosen := r.Filter.Choose
	r.Filter.Choose = func(path string, ms []mutant.Mutant) ([]int, []int) {
		if path != file {
			return nil, nil
		}
		var keep []int
		chosenKeep, _ := chosen(path, ms)
		for _, i := range chosenKeep {
			if ms[i].Pos.Line == line {
				keep = append(keep, i)
			}
		}
		return keep, nil
	}
	return r
}

// packageOf is the pattern of the package holding file, from dir.
func packageOf(dir, file string) string {
	rel, err := filepath.Rel(dir, filepath.Dir(file))
	if err != nil { //alel:ignore dir and file are both absolute
		return "./..." //alel:ignore
	}
	return "./" + filepath.ToSlash(rel)
}
