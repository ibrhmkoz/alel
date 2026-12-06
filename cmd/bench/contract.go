package main

import (
	"fmt"
	"slices"
)

// The contracts below hold counts that a unit test cannot see in the
// scoring formula. A build that breaks one can raise M without finding
// more test gaps (docs/research/the-metric.md §7). A broken contract
// fails the gate whatever M says.

// crowded names the lines where a default-mode run reports more than one
// mutant, as "file:line has n mutants". Default mode keeps one per line.
// Extra killed mutants lift D and dilute the error rate per stable mutant.
func crowded(vs []verdict) []string {
	type site struct {
		file string
		line int
	}
	count := map[site]int{}
	for _, v := range vs {
		count[site{v.File, v.Line}]++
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

// outsideAll names the mutants of a default-mode run that a -all run of
// the same build lacks, as "file:line is not in -all". The verdict does
// not matter: only whether the mutant exists.
func outsideAll(def, all []verdict) []string {
	inAll := map[string]bool{}
	for _, v := range all {
		inAll[toolKey(v)] = true
	}
	var out []string
	for _, v := range def {
		if !inAll[toolKey(v)] {
			out = append(out, fmt.Sprintf("%s:%d is not in -all", v.File, v.Line))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
