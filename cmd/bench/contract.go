package main

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// The contracts below hold counts that a unit test cannot see in the
// scoring formula. A build that breaks one can raise M without finding
// more test gaps (docs/research/the-metric.md §7). A broken contract
// fails the gate whatever M says.

// site is a line of a file, with the file spelled as the reference reads
// it: "./p.go" and "x/../p.go" are p.go, as in toolKey. A contract that
// read the raw name would let a build spell one file two ways.
type site struct {
	file string
	line int
}

func siteOf(v verdict) site {
	return site{path.Join("/", path.Dir(v.File), path.Base(v.File))[1:], v.Line}
}

// crowded names the lines where a default-mode run reports more than one
// mutant, as "file:line has n mutants". Default mode keeps one per line.
// Extra killed mutants lift D and dilute the error rate per stable mutant.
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

// outsideAll names where a default-mode run and a -all run of the same
// build part: a mutant default mode shows that -all lacks ("file:line is
// not in -all"), and a line -all has that default mode drops ("file:line is
// missing from default"). Default mode shows one mutant of each line -all
// shows. The verdict does not matter: only whether the mutant exists.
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

// contractChecked returns the repositories of a run that the flag value
// asks to check against -all, in the run's order. "all" asks for each; a
// name the run does not have is skipped, so a run of a few repositories
// works.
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

// merged is the sorted union of two lists of broken contracts.
func merged(a, b []string) []string {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}
