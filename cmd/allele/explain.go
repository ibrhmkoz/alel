package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ibrhmkoz/allele/internal/killmatrix"
	"github.com/ibrhmkoz/allele/internal/mutant"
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
	return file, line, nil
}

// explainRunner narrows r to the mutants of one line, every one of them
// and every test against each, so the matrix shows who reaches the line
// and how each test fares. Nothing is cached: a cached verdict holds no
// per-test results.
func explainRunner(r killmatrix.Runner, file string, line int) killmatrix.Runner {
	r.FailFast = false
	r.CacheDir = ""
	r.Pick = nil
	r.Choose = func(path string, ms []mutant.Mutant) []int {
		if path != file {
			return nil
		}
		var keep []int
		for i, m := range ms {
			if m.Pos.Line == line && m.Equivalent == "" {
				keep = append(keep, i)
			}
		}
		return keep
	}
	return r
}

// reaching returns the names of the tests that ran against the mutant,
// in test order.
func reaching(m *killmatrix.Matrix, id int) []string {
	names := map[int]string{}
	for _, t := range m.Tests {
		names[t.ID] = t.Name
	}
	var out []string
	for _, r := range m.Results {
		if r.MutantID == id && !r.Skipped && names[r.TestID] != "" {
			out = append(out, names[r.TestID])
		}
	}
	return out
}

// explain lists the tests that reach file:line in the baseline and how
// each fared against every mutant on the line.
func explain(m *killmatrix.Matrix, root string, read func(path string) ([]byte, error), file string, line int) string {
	rel, err := filepath.Rel(root, file)
	if err != nil { //allele:ignore root and file are both absolute
		rel = file //allele:ignore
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
	names := map[int]string{}
	for _, t := range m.Tests {
		names[t.ID] = t.Name
	}
	var all []string
	seen := map[string]bool{}
	for _, mu := range on {
		for _, n := range reaching(m, mu.ID) {
			if !seen[n] {
				seen[n] = true
				all = append(all, n)
			}
		}
	}
	var lines []string
	if src, err := read(file); err == nil {
		lines = strings.Split(string(src), "\n")
	}
	verdicts := m.Verdicts()
	width := 0
	for _, n := range all {
		width = max(width, len(n))
	}
	var b strings.Builder
	if len(all) == 0 {
		fmt.Fprintf(&b, "%s:%d  reached by no test\n", rel, line)
	} else {
		fmt.Fprintf(&b, "%s:%d  reached by %d %s: %s\n", rel, line, len(all), plural(len(all), "test", "tests"), strings.Join(all, ", "))
	}
	for _, mu := range on {
		before, after := lineChange(lines, mu)
		fmt.Fprintf(&b, "\n%s  %s\n  -%s\n  +%s\n", verdicts[mu.ID], mu.Operator, before, after)
		status := map[string]killmatrix.Status{}
		for _, r := range m.Results {
			if r.MutantID == mu.ID && !r.Skipped && names[r.TestID] != "" {
				status[names[r.TestID]] = r.Status
			}
		}
		for _, n := range all {
			if s, ok := status[n]; ok {
				fmt.Fprintf(&b, "  %-*s  %s\n", width, n, s)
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
	if err != nil { //allele:ignore dir and file are both absolute
		return "./..."
	}
	return "./" + filepath.ToSlash(rel)
}

// runExplain runs the tests against the mutants of target's line only and
// prints explain's answer. Without packages given it builds only the
// target's own.
func runExplain(ctx context.Context, o options, jobs int, verbose bool, target string, patterns []string) error { //allele:ignore CLI driver wiring; its parts are tested
	cwd, err := os.Getwd()
	if err != nil { //allele:ignore as above
		return err //allele:ignore as above
	}
	file, line, err := parseExplainTarget(cwd, target)
	if err != nil { //allele:ignore as above
		return err //allele:ignore as above
	}
	if len(patterns) == 0 { //allele:ignore as above
		patterns = []string{packageOf(cwd, file)} //allele:ignore as above
	}
	var log io.Writer
	if verbose { //allele:ignore as above
		log = os.Stderr //allele:ignore as above
	}
	m, err := explainRunner(runner(o, jobs, log), file, line).Run(ctx, cwd, patterns...)
	if err != nil { //allele:ignore as above
		return err //allele:ignore as above
	}
	fmt.Print(explain(m, cwd, os.ReadFile, file, line)) //allele:ignore as above
	return nil
}
