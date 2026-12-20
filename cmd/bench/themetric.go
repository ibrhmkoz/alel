package main

import (
	"cmp"
	"math"

	"github.com/ibrhmkoz/merit"
)

const (
	// Verdict error weights reflect what each error costs a developer.
	// A hidden gap leaves a missing test unwritten.
	// A false gap, build failure, or unknown mutant wastes investigation time.
	// A kill reported as a timeout only adds report noise.
	weightHidden  = 5.0
	weightUnknown = 2.0
	weightFalse   = 2.0
	weightBuild   = 2.0
	weightTimeout = 0.5

	// Per-leaf small-target grace floors and integer percentage ceilings.
	hiddenFloor, maxHiddenPct   = 0, 3
	unknownFloor, maxUnknownPct = 1, 5
	falseFloor, maxFalsePct     = 1, 10
	buildFloor, maxBuildPct     = 1, 10
	timeoutFloor, maxTimeoutPct = 4, 40
	gapFloor, maxMissGapPct     = 2, 25

	slowdownFloorSeconds = 1.0
	maxSlowdown          = 2.5

	// Standalone runs use 30s as the 0.50 midpoint when BaseWallSeconds is 0.
	speedMidSeconds = 30.0

	// Geometric weights 8:1 keep leaf elasticities at 4:4:1 across Diagnosis, Coverage, and Speed.
	weightRigor = 8.0
	weightSpeed = 1.0
)

const (
	M         = "M"
	Rigor     = "Rigor"
	Diagnosis = "Diagnosis"
	Detection = "Detection"
	Coverage  = "Coverage"
	Fidelity  = "Fidelity"
	Hidden    = "Hidden"
	Unknown   = "Unknown"
	False     = "False"
	Build     = "Build"
	Timeout   = "Timeout"
	Speed     = "Speed"
)

// Run holds raw atomic measurements for one alel run.
type Run struct {
	D               float64  // dominator detection score in [0, 1]
	Crowded         []string // lines with more than one reported mutant
	OutsideAll      []string // lines where default mode diverges from -all
	RefStable       int      // reference stable lines
	RefGaps         int      // reference pure-gap lines
	FoundGaps       int      // reference pure-gap lines reported as gaps
	Hidden          int      // gaps reported as killed, timeout, or build error
	False           int      // kills falsely reported as gaps
	Timeout         int      // kills reported as timeouts
	Build           int      // kills or timeouts that failed to build
	Unknown         int      // reported mutants absent from reference
	WallSeconds     float64  // median wall time in seconds
	BaseWallSeconds float64  // paired base wall time on the same host (0 uses 30s)
}

// Evaluate maps a Run's raw signals to [0, 1] leaves and composes the M tree.
func Evaluate(run Run) merit.Node {
	return merit.WeightedGeometric(
		M,
		merit.Weight(
			merit.Geometric(
				Rigor,
				merit.Harmonic(
					Diagnosis,
					detection(run),
					merit.WeightedGeometric(
						Fidelity,
						merit.Weight(hiddenGaps(run), weightHidden),
						merit.Weight(unknownMutants(run), weightUnknown),
						merit.Weight(falseGaps(run), weightFalse),
						merit.Weight(buildErrors(run), weightBuild),
						merit.Weight(timeouts(run), weightTimeout),
					),
				),
				coverage(run),
			),
			weightRigor,
		),
		merit.Weight(speed(run), weightSpeed),
	)
}

func detection(run Run) merit.Node {
	if len(run.Crowded) > 0 {
		return merit.Leaf(Detection, 0)
	}
	return merit.Leaf(Detection, run.D)
}

func hiddenGaps(run Run) merit.Node {
	return verdictError(Hidden, run.Hidden, run.RefStable, hiddenFloor, maxHiddenPct)
}

func unknownMutants(run Run) merit.Node {
	return verdictError(Unknown, run.Unknown, run.RefStable, unknownFloor, maxUnknownPct)
}

func falseGaps(run Run) merit.Node {
	return verdictError(False, run.False, run.RefStable, falseFloor, maxFalsePct)
}

func buildErrors(run Run) merit.Node {
	return verdictError(Build, run.Build, run.RefStable, buildFloor, maxBuildPct)
}

func timeouts(run Run) merit.Node {
	return verdictError(Timeout, run.Timeout, run.RefStable, timeoutFloor, maxTimeoutPct)
}

func verdictError(name string, count, stable, floor, maxPct int) merit.Node {
	if stable <= 0 { //alel:ignore stable == 0 also scores 0 via NaN and -Inf
		return merit.Leaf(name, 0)
	}
	if count > floor && count*100 > stable*maxPct {
		return merit.Leaf(name, 0)
	}
	return merit.Leaf(name, math.Exp(-float64(count*100)/float64(stable*maxPct)))
}

func coverage(run Run) merit.Node {
	if len(run.OutsideAll) > 0 {
		return merit.Leaf(Coverage, 0)
	}
	if run.RefGaps <= 0 {
		return merit.Leaf(Coverage, 1)
	}
	if run.FoundGaps <= 0 {
		return merit.Leaf(Coverage, 0)
	}
	found := min(run.FoundGaps, run.RefGaps)
	missed := run.RefGaps - found
	if missed > gapFloor && missed*100 > run.RefGaps*maxMissGapPct {
		return merit.Leaf(Coverage, 0)
	}
	return merit.Leaf(
		Coverage,
		float64(found+gapFloor)/float64(run.RefGaps+gapFloor),
	)
}

func speed(run Run) merit.Node {
	if invalidSeconds(run.WallSeconds) || invalidSeconds(run.BaseWallSeconds) {
		return merit.Leaf(Speed, 0)
	}
	if run.BaseWallSeconds >= slowdownFloorSeconds && run.WallSeconds > maxSlowdown*run.BaseWallSeconds {
		return merit.Leaf(Speed, 0)
	}
	midpoint := cmp.Or(run.BaseWallSeconds, speedMidSeconds)
	return merit.Leaf(Speed, 1/(1+run.WallSeconds/midpoint))
}

func invalidSeconds(seconds float64) bool {
	return math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0
}
