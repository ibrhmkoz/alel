package schemata

import (
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Reach is what a test run wrote to its reach file (Env.Reach). It holds
// which mutants' sites ran, and which would have changed a value there.
// The zero value is a run that reached nothing.
type Reach struct {
	reached, infected map[int]bool
}

// ParseReach reads a reach file. A positive id marks a reached site.
// A negative id marks a mutant that would have changed a value.
// Invalid tokens and 0 are skipped.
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

func (r Reach) Reached(id int) bool { return r.reached[id] }

func (r Reach) Infected(id int) bool { return r.infected[id] }

// Sites returns the reached mutant ids in ascending order.
func (r Reach) Sites() []int { return slices.Sorted(maps.Keys(r.reached)) }

// Tally counts, per mutant id, how many runs reached and infected it.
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
