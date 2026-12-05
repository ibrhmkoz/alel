// Command alel runs mutation testing on Go packages and lists the
// mutants no test kills, each as the line before and after:
//
//	alel ./...               every package, one mutant per line
//	alel -diff main ./...    only lines changed since main
//	alel -json ./...         one JSON object per mutant, for tools
//	alel -github ./...       GitHub Actions warnings on the mutants' lines
//
// It builds each package once with its mutants embedded (schemata), runs
// only the tests that reach a mutant's function, and stops at a mutant's
// first kill. Equivalent mutants it can recognize never run, nor, without
// -arid, mutants in code no one writes a test for: logging, metrics,
// capacity hints, and lines marked //alel:ignore.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/internal/mutant"
	"github.com/ibrhmkoz/alel/pkg/unidiff"
)

func main() {
	var o options
	flag.BoolVar(&o.all, "all", false, "run every mutant on a line, not the one default mode picks")                          //alel:ignore flag wiring; the help text is not tested
	flag.BoolVar(&o.arid, "arid", false, "also run mutants in logging, metrics, capacity hints and lines marked alel:ignore") //alel:ignore flag wiring
	base := flag.String("diff", "", "only mutate lines changed since this git revision, working tree included")
	jobs := flag.Int("j", runtime.NumCPU(), "mutants to run at once")
	strict := flag.Bool("strict", false, "exit 1 when a mutant survives or is not covered (timeouts pass)")
	// CLI flag wiring in main() is not exercised by package unit tests.
	flag.BoolVar(&o.noCache, "no-cache", false, "ignore and do not update the verdict cache") //alel:ignore
	verbose := flag.Bool("v", false, "log progress to stderr and print each file's killed/total mutants")
	asJSON := flag.Bool("json", false, "print one JSON object per mutant, every verdict included, instead of the report")
	asGitHub := flag.Bool("github", false, "also print a GitHub Actions warning for each mutant the report lists")
	applyTo := flag.String("apply", "", "write mutant `file:line[:n]` (nth on the line, default 1) into the working tree to debug it, and print the undo command")
	force := flag.Bool("force", false, "with -apply, accept a file with uncommitted changes")
	explainAt := flag.String("explain", "", "list the tests that reach file:line and how each fares against every mutant on it")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Usage = func() { usage(flag.CommandLine.Output(), flag.CommandLine) } //alel:ignore flag wiring; usage is tested
	flag.Parse()
	if *showVersion { //alel:ignore flag wiring; versionOf is tested
		info, ok := debug.ReadBuildInfo()
		fmt.Println(versionOf(version, info, ok)) //alel:ignore flag wiring
		return                                    //alel:ignore flag wiring
	}
	if *applyTo != "" { //alel:ignore flag wiring; applyCommand is tested
		cwd, err := os.Getwd()                                                //alel:ignore
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt) //alel:ignore
		if err != nil {                                                       //alel:ignore
			fmt.Fprintln(os.Stderr, "alel:", err) //alel:ignore
			os.Exit(2)                            //alel:ignore
		}
		code := applyCommand(ctx, cwd, *applyTo, *force, os.Stdout, os.Stderr) //alel:ignore
		stop()                                                                 //alel:ignore
		os.Exit(code)                                                          //alel:ignore
	}
	patterns := flag.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	out, err := outputOf(*asJSON, *asGitHub)
	if err != nil { //alel:ignore flag wiring; outputOf is tested
		fmt.Fprintln(os.Stderr, "alel:", err) //alel:ignore flag wiring
		os.Exit(2)                            //alel:ignore flag wiring
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *explainAt != "" { //alel:ignore flag wiring; explain is tested
		if err := runExplain(ctx, o, *jobs, *verbose, *explainAt, flag.Args()); err != nil { //alel:ignore flag wiring
			fmt.Fprintln(os.Stderr, "alel:", err) //alel:ignore flag wiring
			os.Exit(2)                            //alel:ignore flag wiring
		}
		return //alel:ignore flag wiring
	}
	ok, err := run(ctx, o, *base, *jobs, *verbose, out, patterns)
	if err != nil {
		fmt.Fprintln(os.Stderr, "alel:", err)
		os.Exit(2)
	}
	if *strict && !ok {
		os.Exit(1)
	}
}

func usage(w io.Writer, fs *flag.FlagSet) {
	_, _ = fmt.Fprint(w, "usage: alel [flags] [packages]   (packages default to ./...)\n\n")
	fs.SetOutput(w)
	fs.PrintDefaults()
	_, _ = fmt.Fprint(w, `
Default mode keeps one mutant per line, the one a test is least likely to
catch, so it can pass while -all still finds survivors on the same line.
The summary says how many candidates the default left out.

Operators:
  ROR  relational: > becomes <, <=, >=, == or !=
  COR  conditions: && and || swap, an if condition becomes true or false
  AOR  arithmetic: - becomes +, *, / or %
  SDL  deletes a statement
  ERR  errors: err != nil flips, a returned error becomes nil

Not mutated: _test.go files, generated files (// Code generated ... DO NOT EDIT.),
equivalent mutants alel recognizes, and, without -arid, logging, metrics,
tracing, capacity hints and lines marked //alel:ignore.

Ignoring a line: write //alel:ignore <reason> at the end of the mutant's line,
or alone on the line right above it. It covers that one line. The reason is
free text for reviewers; alel does not parse it. -arid runs ignored lines again.
  if d <= 0 { //alel:ignore fast path: time.NewTimer(0) does the same

Timeouts: a test run that exceeds 3x its normal time + 100 ms is run again
with 3x that limit. A mutant that times out both times is reported as
timeout. It is not a kill, and -strict does not fail on it.
`)
}

func run(ctx context.Context, o options, base string, jobs int, verbose bool, out output, patterns []string) (bool, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return false, err
	}
	if base != "" {
		d, root, err := changed(ctx, cwd, base)
		if err != nil {
			return false, err
		}
		o.diff = &d       //alel:ignore CLI driver wiring; choose and changed are tested
		o.diffRoot = root //alel:ignore CLI driver wiring; choose is tested
	}
	var log io.Writer
	if verbose {
		log = os.Stderr
	}
	o.ignored = &ignoreLog{} //alel:ignore CLI driver wiring; ignoreLog and render are tested
	r := runner(o, jobs, log)
	start := time.Now()
	m, err := r.Run(ctx, cwd, patterns...)
	if err != nil {
		return false, err
	}
	m.Ignored = o.ignored.lines()         //alel:ignore CLI driver wiring; as above
	m.Skipped = diffSkipped(o, m.Skipped) //alel:ignore CLI driver wiring; diffSkipped is tested
	fmt.Print(render(out, m, cwd, os.ReadFile, time.Since(start), verbose))
	return strictOK(m.Verdicts()), nil
}

func strictOK(verdicts map[int]killmatrix.Verdict) bool {
	for _, v := range verdicts {
		if v == killmatrix.VerdictSurvived || v == killmatrix.VerdictNotCovered {
			return false
		}
	}
	return true
}

func runner(o options, jobs int, log io.Writer) killmatrix.Runner {
	cacheDir := ""
	if !o.noCache {
		// os.UserCacheDir fails only when the environment lacks a cache dir.
		if dir, err := os.UserCacheDir(); err == nil { //alel:ignore
			cacheDir = filepath.Join(dir, "alel")
		}
	}
	r := killmatrix.Runner{
		Workers:      jobs,
		BaselineRuns: 1,
		// A test's baseline time already holds its process start; a 100 ms
		// pad over 3× that times out no run that would finish, on a loaded
		// machine or on flaky services, and halves the corpus' time (§18).
		TimeoutPad: 100 * time.Millisecond,
		Log:        log,
		Schemata:   true,
		Select:     true,
		FailFast:   true,
		Infect:     true, // §19
		Confirm:    true,
		CacheDir:   cacheDir,
		Choose:     func(path string, ms []mutant.Mutant) []int { return choose(o, path, ms) },
	}
	if !o.all {
		r.Pick = pick
	}
	return r
}

// changed returns the lines of .go files changed since base in the
// repository holding dir, and the repository's root, which the diff's paths
// are relative to. A file git does not track yet, and does not ignore,
// counts as changed on every line, as git diff would show it after
// git add -N: a new file is the code most in need of tests, and leaving it
// out would let -strict pass on it untested.
func changed(ctx context.Context, dir, base string) (unidiff.Diff, string, error) {
	top, err := git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return unidiff.Diff{}, "", err
	}
	root := strings.TrimSpace(string(top))
	diff, err := git(ctx, root, "diff", "-U0", "--no-color", "--no-ext-diff", base, "--", "*.go")
	if err != nil {
		return unidiff.Diff{}, "", err
	}
	// -z: names are NUL-separated and never quoted, whatever they hold.
	others, err := git(ctx, root, "ls-files", "-z", "--others", "--exclude-standard", "--", "*.go")
	if err != nil { //alel:ignore git fails here only if the repository vanished after diff succeeded
		return unidiff.Diff{}, "", err //alel:ignore as above
	}
	for name := range strings.FieldsFuncSeq(string(others), func(r rune) bool { return r == 0 }) { //alel:ignore r <= 0 is the same: a rune decoded from a string is never negative
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil { //alel:ignore a file listed a moment ago and removed since is skipped like any deleted file
			continue
		}
		diff = append(diff, addedHunk(name, src)...)
	}
	return unidiff.Parse(diff), root, nil
}

// addedHunk is the diff git prints for name when it is added with content
// src, file header and hunk header only; nothing for an empty file, which
// has no line to mutate.
func addedHunk(name string, src []byte) []byte {
	if len(src) == 0 {
		return nil
	}
	n := bytes.Count(src, []byte("\n"))
	if src[len(src)-1] != '\n' {
		n++
	}
	return fmt.Appendf(nil, "+++ b/%s\n@@ -0,0 +1,%d @@\n", name, n)
}

func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return nil, fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(exit.Stderr)))
	}
	return out, err
}
