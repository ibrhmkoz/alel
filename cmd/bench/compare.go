package main

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

type comparison struct {
	base, build metric
	noise       float64 // relative: 0.015 is ±1.5% of the base's M
}

func compare(base, build metric, noise float64) comparison {
	return comparison{base, build, noise}
}

// Worse reports a drop beyond the band. A rise never fails a gate.
func (c comparison) Worse() bool {
	return c.broken() || c.moreUnknown() || c.build.M < c.base.M*(1-c.noise)
}

// near reports a change within twice the band. Luck could decide it.
// A rise in unknown mutants is no luck.
func (c comparison) near() bool {
	return !c.broken() && !c.moreUnknown() && math.Abs(c.delta()) <= 2*c.noise
}

// broken reports a contract the build breaks (contract.go). The base's own
// breaks do not count.
func (c comparison) broken() bool {
	return len(c.build.Contract) > 0
}

func (c comparison) moreUnknown() bool {
	return c.build.Unknown > c.base.Unknown || len(c.moreUnknownIn()) > 0
}

func (c comparison) moreUnknownIn() []string {
	var more []string
	for _, repo := range slices.Sorted(maps.Keys(c.build.UnknownIn)) {
		if c.build.UnknownIn[repo] > c.base.UnknownIn[repo] {
			more = append(more, fmt.Sprintf("%s %d -> %d", repo, c.base.UnknownIn[repo], c.build.UnknownIn[repo]))
		}
	}
	if len(more) == 0 && len(c.base.unknownKeys) > 0 {
		for _, k := range slices.Sorted(maps.Keys(c.build.unknownKeys)) {
			if !c.base.unknownKeys[k] {
				repo, _, _ := strings.Cut(k, " ")
				more = append(more, repo+" new key")
			}
		}
		more = slices.Compact(more)
	}
	return more
}

func (c comparison) better() bool {
	return c.build.M > c.base.M*(1+c.noise)
}

func (c comparison) delta() float64 {
	if c.base.M <= 0 {
		return 0
	}
	return c.build.M/c.base.M - 1
}

func (c comparison) String() string {
	verdict := "within noise"
	switch {
	case c.broken():
		verdict = "contract broken (" + strings.Join(c.build.Contract, ", ") + ")"
	case c.moreUnknown():
		verdict = "more unknown mutants than base"
		if more := c.moreUnknownIn(); len(more) > 0 {
			verdict += " (" + strings.Join(more, ", ") + ")"
		}
	case c.Worse():
		verdict = "worse beyond noise"
	case c.better():
		verdict = "better beyond noise"
	}
	return fmt.Sprintf("%-4s M %.4f  unknown %d\n%-4s M %.4f  unknown %d\ndelta %+.2f%%, noise ±%.2f%%: %s",
		"base", c.base.M, c.base.Unknown, "new", c.build.M, c.build.Unknown, 100*c.delta(), 100*c.noise, verdict)
}
