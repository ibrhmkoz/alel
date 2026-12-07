package main

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// A broken contract fails the gate whatever M says. A build can raise M that way
// without finding more test gaps (docs/research/the-metric.md §7).

// site is a line of a file. The file is spelled as the reference reads it:
// "./p.go" and "x/../p.go" are p.go, as in toolKey. A raw name would let a build spell one file two ways.
type site struct {
	file string
	line int
}

func siteOf(v verdict) site {
	return site{path.Join("/", path.Dir(v.File), path.Base(v.File))[1:], v.Line}
}

// crowded names the lines where a default-mode run reports more than one mutant,
// as "file:line has n mutants". Extra killed mutants lift D and dilute the error rate.
func crowded(vs []verdict) []string {
	count := map[site]int{}
	for _, v := range vs {
		count[siteOf(v)]++
	}
	var out []string
	for s, n := range count {
		if n > 1 {
			out = append(out, fmt.Sprintf("%s:%d has %d mutants", s.file, s.line, n))
		}
	}
	slices.Sort(out)
	return out
}

// outsideAll names where a default-mode run and a -all run of one build part.
// "file:line is not in -all" is a mutant only default mode shows.
// "file:line is missing from default" is a line only -all has.
// Only whether the mutant exists counts, not its verdict.
func outsideAll(def, all []verdict) []string {
	inAll := map[string]bool{}
	linesOfAll := map[site]bool{}
	for _, v := range all {
		inAll[toolKey(v)] = true
		linesOfAll[siteOf(v)] = true
	}
	linesOfDefault := map[site]bool{}
	var out []string
	for _, v := range def {
		linesOfDefault[siteOf(v)] = true
		if !inAll[toolKey(v)] {
			s := siteOf(v)
			out = append(out, fmt.Sprintf("%s:%d is not in -all", s.file, s.line))
		}
	}
	for s := range linesOfAll {
		if !linesOfDefault[s] {
			out = append(out, fmt.Sprintf("%s:%d is missing from default", s.file, s.line))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// contractChecked returns the repositories of a run that flag asks to check against -all.
// "all" asks for each. A name the run does not have is skipped.
func contractChecked(flag string, run []string) []string {
	if flag == "all" {
		return run
	}
	var out []string
	for _, repo := range run {
		if slices.Contains(strings.Split(flag, ","), repo) {
			out = append(out, repo)
		}
	}
	return out
}

func merged(a, b []string) []string {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}
