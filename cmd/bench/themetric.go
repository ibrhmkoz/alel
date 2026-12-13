package main

import (
	"cmp"
	"math"

	"github.com/ibrhmkoz/alel/pkg/score"
)

const (
	wUnknown  = 2.0
	wFidelity = wHidden + wUnknown + wFalse + wBuild + wTimeout

	// Red-line ceilings use integer percentages on raw counts.
	maxHiddenPct      = 3
	maxUnknownPct     = 5
	maxMissGapPct     = 25
	maxErrorBudgetPct = 20
	minGapFloorLines  = 2
	minUnknownBreach  = 2

	maxSlowdown          = 2.5
	slowdownFloorSeconds = 1.0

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
	diagnosisNode := score.Harmonic(
		Diagnosis,
		detectionMetric(run),
		fidelityMetric(run),
	)

	rigorNode := score.Geometric(
		Rigor,
		diagnosisNode,
		coverageMetric(run),
	)

	return score.WeightedGeometric(
		M,
		score.Weight(rigorNode, weightRigor),
		score.Weight(speedMetric(run), weightSpeed),
	)
}

func detectionMetric(run Run) score.Node {
	if len(run.Crowded) > 0 {
		return score.Leaf(Detection, 0)
	}
	return score.Leaf(Detection, run.D)
}

func coverageMetric(run Run) score.Node {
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
	if missed > minGapFloorLines && missed*100 > run.RefGaps*maxMissGapPct {
		return score.Leaf(Coverage, 0)
	}
	return score.Leaf(
		Coverage,
		float64(found+minGapFloorLines)/float64(run.RefGaps+minGapFloorLines),
	)
}

func fidelityMetric(run Run) score.Node {
	var hiddenNode, unknownNode, falseNode, buildNode, timeoutNode score.Node
	if run.RefStable > 0 { //alel:ignore RefStable == 0 also scores 0 via NaN and -Inf
		hiddenNode = hiddenMetric(run.Hidden, run.RefStable)
		unknownNode = unknownMetric(run.Unknown, run.RefStable)
		falseNode = errorMetric(False, run.False, run.RefStable, wFalse)
		buildNode = errorMetric(Build, run.Build, run.RefStable, wBuild)
		timeoutNode = errorMetric(Timeout, run.Timeout, run.RefStable, wTimeout)
	} else {
		hiddenNode = score.Leaf(Hidden, 0)
		unknownNode = score.Leaf(Unknown, 0)
		falseNode = score.Leaf(False, 0)
		buildNode = score.Leaf(Build, 0)
		timeoutNode = score.Leaf(Timeout, 0)
	}
	return score.WeightedGeometric(
		Fidelity,
		score.Weight(hiddenNode, wHidden),
		score.Weight(unknownNode, wUnknown),
		score.Weight(falseNode, wFalse),
		score.Weight(buildNode, wBuild),
		score.Weight(timeoutNode, wTimeout),
	)
}

func hiddenMetric(count, stable int) score.Node {
	if count*100 > stable*maxHiddenPct {
		return score.Leaf(Hidden, 0)
	}
	return score.Leaf(Hidden, errorUtility(count, stable))
}

func unknownMetric(count, stable int) score.Node {
	if count >= minUnknownBreach && count*100 > stable*maxUnknownPct {
		return score.Leaf(Unknown, 0)
	}
	return score.Leaf(Unknown, errorUtility(count, stable))
}

func errorMetric(key score.Key, count, stable int, weight float64) score.Node {
	weighted := weight * float64(count)
	if weighted > wFalse && weighted*100 > float64(stable*maxErrorBudgetPct) {
		return score.Leaf(key, 0)
	}
	return score.Leaf(key, errorUtility(count, stable))
}

func errorUtility(count, stable int) float64 {
	return math.Exp(-wFidelity * float64(max(count, 0)) / float64(stable))
}

func speedMetric(run Run) score.Node {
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
