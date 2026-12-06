package schemata

import (
	"slices"
	"strconv"
	"strings"
)

// Reach is what a test run recorded when a built program was asked to write
// a reach file (ReachEnvVar): the id of every mutant whose site ran, and
// minus the id of every mutant that would have changed a value there.
type Reach map[int]bool

// ParseReach reads a reach file: one mark per line. Lines that are not a
// number are skipped.
func ParseReach(data []byte) Reach {
	reach := Reach{}
	for field := range strings.FieldsSeq(string(data)) {
		if id, err := strconv.Atoi(field); err == nil {
			reach[id] = true
		}
	}
	return reach
}

// Reached reports whether the site of mutant id ran.
func (r Reach) Reached(id int) bool { return r[id] }

// Infected reports whether the mutant would have changed a value at its site.
func (r Reach) Infected(id int) bool { return r[-id] }

// Sites returns the ids of the mutants whose sites ran, in order.
func (r Reach) Sites() []int {
	var ids []int
	for mark := range r {
		if mark > 0 { //alel:ignore no mark is 0
			ids = append(ids, mark)
		}
	}
	slices.Sort(ids)
	return ids
}

// Tally counts, per mutant id, how many of the runs reached its site and how
// many infected it.
func Tally(runs []Reach) (reached, infected map[int]int) {
	reached, infected = map[int]int{}, map[int]int{}
	for _, run := range runs {
		for mark := range run {
			if mark > 0 { //alel:ignore no mark is 0
				reached[mark]++
			} else {
				infected[-mark]++
			}
		}
	}
	return reached, infected
}
