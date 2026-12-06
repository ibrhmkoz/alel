package main

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

// comparison sets one build's M against a base build's, with the noise
// band inside which two runs of the same build can differ.
type comparison struct {
	base, build metric
	noise       float64 // relative: 0.015 is ±1.5% of the base's M
}

func compare(base, build metric, noise float64) comparison {
	return comparison{base, build, noise}
}

// Worse reports a drop beyond the band. Only this fails a gate; a rise
// is for a reviewer to weigh against what the change set out to do.
func (c comparison) Worse() bool {
	return c.broken() || c.moreUnknown() || c.build.M < c.base.M*(1-c.noise)
}

// near reports a change within twice the band, where one lucky run could
// pass or fail it. A rise in unknown mutants is no matter of luck.
func (c comparison) near() bool {
	return !c.broken() && !c.moreUnknown() && math.Abs(c.delta()) <= 2*c.noise
}

// broken reports a contract the build breaks (contract.go). The base's
// own breaks do not excuse the build's.
func (c comparison) broken() bool {
	return len(c.build.Contract) > 0
}

func (c comparison) moreUnknown() bool {
	return c.build.Unknown > c.base.Unknown || len(c.moreUnknownIn()) > 0
}

// moreUnknownIn names the repositories where the build has more unknown
// mutants than the base, as "repo 0 -> 2".
func (c comparison) moreUnknownIn() []string {
	var more []string
	for _, repo := range slices.Sorted(maps.Keys(c.build.UnknownIn)) {
		if c.build.UnknownIn[repo] > c.base.UnknownIn[repo] {
			more = append(more, fmt.Sprintf("%s %d -> %d", repo, c.base.UnknownIn[repo], c.build.UnknownIn[repo]))
		}
	}
	return more
}

func (c comparison) better() bool {
	return c.build.M > c.base.M*(1+c.noise)
}

// delta is relative to the base. A base that scores 0 has nothing to
// fall below, so the delta is 0.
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
