package main

import (
	"cmp"
	"math"

	"github.com/ibrhmkoz/alel/pkg/score"
)

const (
	// Verdict error weights reflect what each error costs a developer.
	// A hidden gap leaves a missing test unwritten.
	// A false gap, build failure, or unknown mutant wastes investigation time.
	// A kill reported as a timeout only adds report noise.
	wHidden   = 5.0
	wUnknown  = 2.0
	wFalse    = 2.0
	wBuild    = 2.0
	wTimeout  = 0.5
	wFidelity = wHidden + wUnknown + wFalse + wBuild + wTimeout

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
	M         score.Key = "M"
	Rigor     score.Key = "Rigor"
	Diagnosis score.Key = "Diagnosis"
	Detection score.Key = "Detection"
	Coverage  score.Key = "Coverage"
	Fidelity  score.Key = "Fidelity"
	Hidden    score.Key = "Hidden"
	Unknown   score.Key = "Unknown"
	False     score.Key = "False"
	Build     score.Key = "Build"
	Timeout   score.Key = "Timeout"
	Speed     score.Key = "Speed"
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
func Evaluate(run Run) score.Node {
	return score.WeightedGeometric(
		M,
		score.Weight(
			score.Geometric(
				Rigor,
				score.Harmonic(
					Diagnosis,
					detection(run),
					score.WeightedGeometric(
						Fidelity,
						score.Weight(hiddenGaps(run), wHidden),
						score.Weight(unknownMutants(run), wUnknown),
						score.Weight(falseGaps(run), wFalse),
						score.Weight(buildErrors(run), wBuild),
						score.Weight(timeouts(run), wTimeout),
					),
				),
				coverage(run),
			),
			weightRigor,
		),
		score.Weight(speed(run), weightSpeed),
	)
}

func detection(run Run) score.Node {
	if len(run.Crowded) > 0 {
		return score.Leaf(Detection, 0)
	}
	return score.Leaf(Detection, run.D)
}

func hiddenGaps(run Run) score.Node {
	return verdictError(Hidden, run.Hidden, run.RefStable, hiddenFloor, maxHiddenPct)
}

func unknownMutants(run Run) score.Node {
	return verdictError(Unknown, run.Unknown, run.RefStable, unknownFloor, maxUnknownPct)
}

func falseGaps(run Run) score.Node {
	return verdictError(False, run.False, run.RefStable, falseFloor, maxFalsePct)
}

func buildErrors(run Run) score.Node {
	return verdictError(Build, run.Build, run.RefStable, buildFloor, maxBuildPct)
}

func timeouts(run Run) score.Node {
	return verdictError(Timeout, run.Timeout, run.RefStable, timeoutFloor, maxTimeoutPct)
}

func verdictError(key score.Key, count, stable, floor, maxPct int) score.Node {
	if stable <= 0 { //alel:ignore stable == 0 also scores 0 via NaN and -Inf
		return score.Leaf(key, 0)
	}
	if count > floor && count*100 > stable*maxPct {
		return score.Leaf(key, 0)
	}
	return score.Leaf(key, math.Exp(-wFidelity*float64(max(count, 0))/float64(stable)))
}

func coverage(run Run) score.Node {
	if len(run.OutsideAll) > 0 {
		return score.Leaf(Coverage, 0)
	}
	if run.RefGaps <= 0 {
		return score.Leaf(Coverage, 1)
	}
	if run.FoundGaps <= 0 {
		return score.Leaf(Coverage, 0)
	}
	found := min(run.FoundGaps, run.RefGaps)
	missed := run.RefGaps - found
	if missed > gapFloor && missed*100 > run.RefGaps*maxMissGapPct {
		return score.Leaf(Coverage, 0)
	}
	return score.Leaf(
		Coverage,
		float64(found+gapFloor)/float64(run.RefGaps+gapFloor),
	)
}

func speed(run Run) score.Node {
	if invalidSeconds(run.WallSeconds) || invalidSeconds(run.BaseWallSeconds) {
		return score.Leaf(Speed, 0)
	}
	if run.BaseWallSeconds >= slowdownFloorSeconds && run.WallSeconds > maxSlowdown*run.BaseWallSeconds {
		return score.Leaf(Speed, 0)
	}
	midpoint := cmp.Or(run.BaseWallSeconds, speedMidSeconds)
	return score.Leaf(Speed, 1/(1+run.WallSeconds/midpoint))
}

func invalidSeconds(seconds float64) bool {
	return math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0
}
