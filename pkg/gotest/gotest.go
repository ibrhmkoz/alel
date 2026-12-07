// Package gotest builds Go test binaries and runs their tests. It reports
// every test, subtests included, and stops a run at a time limit.
// It leaves no process behind, even one a test leaked.
package gotest

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Build compiles the test binary of the package in dir into bin. A non-empty
// overlay is a go build -overlay file. Vet is off. It rejects code that
// compiles, such as c != 'a' || c != 'b'. The output is go's, for a failed build.
func Build(ctx context.Context, dir, bin, overlay string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", buildArgs(bin, overlay)...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

// buildArgs is separate so a test can check it without a build. A build test
// is too slow to kill a mutant reliably under load.
func buildArgs(bin, overlay string) []string {
	args := []string{"test", "-c", "-vet=off", "-ldflags=-s -w", "-o", bin}
	if overlay != "" {
		args = append(args, "-overlay", overlay)
	}
	return args
}

// List returns the tests, examples and fuzz targets of a test binary.
// It leaves out benchmarks. Run does not run them.
func List(ctx context.Context, dir, bin string) ([]string, error) {
	cmd := exec.CommandContext(ctx, bin, "-test.list", ".")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("list tests: %w", err)
	}
	var names []string
	for name := range strings.FieldsSeq(string(out)) {
		if !strings.HasPrefix(name, "Benchmark") {
			names = append(names, name)
		}
	}
	return names, nil
}

type Options struct {
	Dir string
	// Tests run in one process.
	Tests []string
	// Skip, if set, is a -test.skip pattern.
	Skip string
	// Limit stops the run after this long. 0 means no limit.
	Limit    time.Duration
	Env      []string
	FailFast bool
}

func Run(ctx context.Context, bin string, o Options) Report {
	if o.Limit > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.Limit)
		defer cancel()
	}
	args := runArgs(o)
	cmd := command(ctx, bin, args...)
	cmd.Dir = o.Dir
	cmd.Env = append(os.Environ(), o.Env...)
	start := time.Now()
	out, err := output(cmd)
	// Only Run's own limit counts as a timeout, not a deadline ctx brought.
	r := Parse(out, err == nil, o.Limit > 0 && errors.Is(ctx.Err(), context.DeadlineExceeded))
	r.Elapsed = time.Since(start)
	return r
}

// runArgs gives the binary its own deadline: twice o.Limit, or 10 minutes
// with no limit. A binary orphaned with its runner then still stops.
func runArgs(o Options) []string {
	quoted := make([]string, len(o.Tests))
	for i, t := range o.Tests {
		quoted[i] = regexp.QuoteMeta(t)
	}
	deadline := 10 * time.Minute
	if o.Limit > 0 {
		deadline = 2*o.Limit + time.Second
	}
	args := []string{"-test.run", "^(" + strings.Join(quoted, "|") + ")$", "-test.count=1", "-test.v=test2json", "-test.timeout=" + deadline.String()}
	if o.Skip != "" {
		args = append(args, "-test.skip", o.Skip)
	}
	if o.FailFast {
		args = append(args, "-test.failfast")
	}
	return args
}

type Report struct {
	OK       bool
	TimedOut bool
	Elapsed  time.Duration
	// passed holds every reported test, at any depth. A skipped test passed.
	passed  map[string]bool
	started map[string]bool
	order   []string
}

// Passed reports whether the run reported name, and whether it passed.
func (r Report) Passed(name string) (passed, reported bool) {
	passed, reported = r.passed[name]
	return passed, reported
}

func (r Report) Started(name string) bool { return r.started[name] }

func (r Report) Reported() []string { return slices.Clone(r.order) }

type Outcome int

const (
	Pass Outcome = iota
	Fail
	// Timeout means the run hit its limit before the test reported.
	Timeout
)

func (o Outcome) String() string { return [...]string{"pass", "fail", "timeout"}[o] }

// Outcome is how leaf did. An unreported leaf takes the outcome of the run.
// A panic in one subtest ends the binary before its siblings report.
func (r Report) Outcome(leaf string) Outcome {
	if passed, ok := r.passed[leaf]; ok {
		if passed {
			return Pass
		}
		return Fail
	}
	switch {
	case r.TimedOut:
		return Timeout
	case r.OK:
		return Pass
	default:
		return Fail
	}
}

// Parse reads -test.v=test2json output. ok means the binary exited 0.
// Only lines that start with ^V count. A test cannot fake them by printing
// "--- FAIL".
func Parse(out []byte, ok, timedOut bool) Report {
	r := Report{OK: ok, TimedOut: timedOut, passed: map[string]bool{}, started: map[string]bool{}}
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if name, ok := strings.CutPrefix(line, "\x16=== RUN   "); ok {
			if name = strings.TrimSpace(name); name != "" { //alel:ignore go test prints no RUN line without a name
				r.started[name] = true
			}
			continue
		}
		line, ok := strings.CutPrefix(line, "\x16--- ")
		if !ok {
			continue
		}
		verdict, rest, ok := strings.Cut(line, ": ")
		name, _, _ := strings.Cut(rest, " (")
		if !ok || name == "" { //alel:ignore go test prints no result line without a name
			continue
		}
		if verdict != "PASS" && verdict != "SKIP" && verdict != "FAIL" { //alel:ignore BENCH needs benchmarks, which Run skips
			continue
		}
		if _, seen := r.passed[name]; !seen { //alel:ignore with -test.count=1 a test reports once
			r.order = append(r.order, name)
		}
		r.passed[name] = verdict != "FAIL"
	}
	return r
}

// Leaves returns the names that have no subtest, in the order given.
func Leaves(names []string) []string {
	var leaves []string
	for _, n := range names {
		parent := false
		for _, o := range names {
			if strings.HasPrefix(o, n+"/") {
				parent = true
				break
			}
		}
		if !parent {
			leaves = append(leaves, n)
		}
	}
	return leaves
}

func Top(name string) string {
	top, _, _ := strings.Cut(name, "/")
	return top
}
