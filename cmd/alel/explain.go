package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/internal/mutant"
	"github.com/ibrhmkoz/alel/internal/mutate"
)

// parseExplainTarget splits "file:line" into the file's absolute path, relative
// paths taken from dir, and the line.
func parseExplainTarget(dir, s string) (file string, line int, err error) {
	i := strings.LastIndex(s, ":")
	if i <= 0 {
		return "", 0, fmt.Errorf("-explain wants file:line, got %q", s)
	}
	line, err = strconv.Atoi(s[i+1:])
	if err != nil || line < 1 {
		return "", 0, fmt.Errorf("-explain wants file:line, got %q", s)
	}
	file = filepath.FromSlash(s[:i])
	if !filepath.IsAbs(file) {
		file = filepath.Join(dir, file)
	}
	return filepath.Clean(file), line, nil
}

// explainRunner narrows r to the mutants of one line that r would run,
// every one of them and every test against each, so the matrix shows who
// reaches the line and how each test fares. Without FailFast nothing is
// cached, which suits: a cached verdict holds no per-test results.
func explainRunner(r mutate.Runner, file string, line int) mutate.Runner {
	r.Kill.FailFast = false
	r.Pick = nil
	chosen := r.Choose
	r.Choose = func(path string, ms []mutant.Mutant) ([]int, []int) {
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

// explain lists the tests that reach file:line in the baseline and how
// each fared against every mutant on the line. A mutant built on its own
// (not Schema) runs every test whether it reaches the line or not, so
// only schema mutants say who reaches it.
func explain(m *killmatrix.Matrix, root string, read func(path string) ([]byte, error), file string, line int) string {
	rel, err := filepath.Rel(root, file)
	if err != nil { //alel:ignore root and file are both absolute
		rel = file //alel:ignore
	}
	var on []killmatrix.Mutant
	for _, mu := range m.Mutants {
		if mu.Path == file && mu.Line == line {
			on = append(on, mu)
		}
	}
	if len(on) == 0 {
		return fmt.Sprintf("%s:%d  no mutants\n", rel, line)
	}
	ran := map[[2]int]killmatrix.Status{}
	for _, r := range m.Results {
		if !r.Skipped {
			ran[[2]int{r.MutantID, r.TestID}] = r.Status
		}
	}
	reached := map[int]bool{}
	schema := false
	for _, mu := range on {
		schema = schema || mu.Schema
		for _, t := range m.Tests {
			if _, ok := ran[[2]int{mu.ID, t.ID}]; ok && mu.Schema {
				reached[t.ID] = true
			}
		}
	}
	var names []string
	for _, t := range m.Tests {
		if reached[t.ID] {
			names = append(names, t.Name)
		}
	}
	var lines []string
	if src, err := read(file); err == nil {
		lines = strings.Split(string(src), "\n")
	}
	verdicts := m.Verdicts()
	var b strings.Builder
	switch {
	case !schema:
		fmt.Fprintf(&b, "%s:%d  reach unknown: the mutants were built on their own, so every test ran\n", rel, line)
	case len(names) == 0:
		fmt.Fprintf(&b, "%s:%d  reached by no test\n", rel, line)
	default:
		fmt.Fprintf(&b, "%s:%d  reached by %d %s: %s\n", rel, line, len(names), plural(len(names), "test", "tests"), strings.Join(names, ", "))
	}
	for _, mu := range on {
		before, after := lineChange(lines, mu)
		fmt.Fprintf(&b, "\n%s  %s\n  -%s\n  +%s\n", verdicts[mu.ID], mu.Operator, before, after)
		width := 0
		for _, t := range m.Tests {
			if _, ok := ran[[2]int{mu.ID, t.ID}]; ok {
				width = max(width, len(t.Name))
			}
		}
		for _, t := range m.Tests {
			if st, ok := ran[[2]int{mu.ID, t.ID}]; ok {
				fmt.Fprintf(&b, "  %-*s  %s\n", width, t.Name, st)
			}
		}
	}
	return b.String()
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// packageOf is the pattern of the package holding file, from dir.
func packageOf(dir, file string) string {
	rel, err := filepath.Rel(dir, filepath.Dir(file))
	if err != nil { //alel:ignore dir and file are both absolute
		return "./..." //alel:ignore
	}
	return "./" + filepath.ToSlash(rel)
}

// explainAt runs the tests against the mutants of target's line only, in
// the module at dir, and returns explain's answer. Without packages given
// it builds only the target's own. The working tree is not touched.
func explainAt(ctx context.Context, r mutate.Runner, dir, target string, patterns []string) (string, error) {
	file, line, err := parseExplainTarget(dir, target)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(file); err != nil {
		return "", fmt.Errorf("-explain: %w", err)
	}
	if len(patterns) == 0 {
		patterns = []string{packageOf(dir, file)}
	}
	m, err := explainRunner(r, file, line).Run(ctx, dir, patterns...)
	if err != nil {
		return "", err
	}
	return explain(m, dir, os.ReadFile, file, line), nil
}

func runExplain(ctx context.Context, o options, jobs int, verbose bool, target string, patterns []string) error { //alel:ignore CLI driver wiring; explainAt is tested
	cwd, err := os.Getwd()
	if err != nil { //alel:ignore as above
		return err //alel:ignore as above
	}
	var log io.Writer
	if verbose { //alel:ignore as above
		log = os.Stderr //alel:ignore as above
	}
	out, err := explainAt(ctx, runner(o, jobs, log), cwd, target, patterns)
	if err != nil { //alel:ignore as above
		return err //alel:ignore as above
	}
	fmt.Print(out) //alel:ignore as above
	return nil
}
