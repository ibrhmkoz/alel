package schemata

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Reach is what a test run recorded when a built program was asked to write
// a reach file (ReachEnvVar): which mutants' sites ran, and which of those
// mutants would have changed a value there. The zero value is a run that
// reached nothing.
type Reach struct {
	reached, infected map[int]bool
}

// ParseReach reads a reach file: one mark per line, the id of a mutant whose
// site ran, or minus its id when it would have changed a value. Lines that
// are not a mark, and 0, are skipped.
func ParseReach(data []byte) Reach {
	r := Reach{reached: map[int]bool{}, infected: map[int]bool{}}
	for field := range strings.FieldsSeq(string(data)) {
		id, err := strconv.Atoi(field)
		switch {
		case err != nil || id == 0:
		case id > 0: //alel:ignore >= is the same: the case above takes 0
			r.reached[id] = true
		default:
			r.infected[-id] = true
		}
	}
	return r
}

// Reached reports whether the site of mutant id ran.
func (r Reach) Reached(id int) bool { return r.reached[id] }

// Infected reports whether the mutant would have changed a value at its site.
func (r Reach) Infected(id int) bool { return r.infected[id] }

// Sites returns the ids of the mutants whose sites ran, in order.
func (r Reach) Sites() []int { return slices.Sorted(maps.Keys(r.reached)) }

// Tally counts, per mutant id, how many of the runs reached its site and how
// many infected it.
func Tally(runs []Reach) (reached, infected map[int]int) {
	reached, infected = map[int]int{}, map[int]int{}
	for _, run := range runs {
		for id := range run.reached {
			reached[id]++
		}
		for id := range run.infected {
			infected[id]++
		}
	}
	return reached, infected
}
