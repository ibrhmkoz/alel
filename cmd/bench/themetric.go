package main

import (
	"cmp"
	"math"

	pkgscore "github.com/ibrhmkoz/alel/pkg/score"
)

const (
	wUnknown = 2.0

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

	// Geometric weights set paired elasticities at r=1 to e_Rigor=0.80 and e_T=-0.10.
	weightRigor = 0.80
	weightSpeed = 0.20
)

const (
	M         pkgscore.Key = "M"
	Rigor     pkgscore.Key = "Rigor"
	Diagnosis pkgscore.Key = "Diagnosis"
	Detection pkgscore.Key = "Detection"
	Coverage  pkgscore.Key = "Coverage"
	Fidelity  pkgscore.Key = "Fidelity"
	Hidden    pkgscore.Key = "Hidden"
	Unknown   pkgscore.Key = "Unknown"
	False     pkgscore.Key = "False"
	Build     pkgscore.Key = "Build"
	Timeout   pkgscore.Key = "Timeout"
	Speed     pkgscore.Key = "Speed"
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
func Evaluate(run Run) pkgscore.Node {
	diagnosisNode := pkgscore.Harmonic(
		Diagnosis,
		detectionMetric(run),
		fidelityMetric(run),
	)

	rigorNode := pkgscore.Product(
		Rigor,
		diagnosisNode,
		coverageMetric(run),
	)

	return pkgscore.WeightedGeometric(
		M,
		pkgscore.Weight(rigorNode, weightRigor),
		pkgscore.Weight(speedMetric(run), weightSpeed),
	)
}

func detectionMetric(run Run) pkgscore.Node {
	if len(run.Crowded) > 0 {
		return pkgscore.Leaf(Detection, 0)
	}
	return pkgscore.Leaf(Detection, run.D)
}

func coverageMetric(run Run) pkgscore.Node {
	if len(run.OutsideAll) > 0 {
		return pkgscore.Leaf(Coverage, 0)
	}
	if run.RefGaps <= 0 {
		return pkgscore.Leaf(Coverage, 1)
	}
	if run.FoundGaps <= 0 {
		return pkgscore.Leaf(Coverage, 0)
	}
	found := min(run.FoundGaps, run.RefGaps)
	missed := run.RefGaps - found
	if missed > minGapFloorLines && missed*100 > run.RefGaps*maxMissGapPct {
		return pkgscore.Leaf(Coverage, 0)
	}
	return pkgscore.Leaf(
		Coverage,
		float64(found+minGapFloorLines)/float64(run.RefGaps+minGapFloorLines),
	)
}

func fidelityMetric(run Run) pkgscore.Node {
	var hiddenNode, unknownNode, falseNode, buildNode, timeoutNode pkgscore.Node
	if run.RefStable > 0 { //alel:ignore RefStable == 0 also scores 0 via NaN and -Inf
		hiddenNode = hiddenMetric(run.Hidden, run.RefStable)
		unknownNode = unknownMetric(run.Unknown, run.RefStable)
		falseNode = errorMetric(False, run.False, run.RefStable, wFalse)
		buildNode = errorMetric(Build, run.Build, run.RefStable, wBuild)
		timeoutNode = errorMetric(Timeout, run.Timeout, run.RefStable, wTimeout)
	} else {
		hiddenNode = pkgscore.Leaf(Hidden, 0)
		unknownNode = pkgscore.Leaf(Unknown, 0)
		falseNode = pkgscore.Leaf(False, 0)
		buildNode = pkgscore.Leaf(Build, 0)
		timeoutNode = pkgscore.Leaf(Timeout, 0)
	}
	return pkgscore.Product(Fidelity, hiddenNode, unknownNode, falseNode, buildNode, timeoutNode)
}

func hiddenMetric(count, stable int) pkgscore.Node {
	if count*100 > stable*maxHiddenPct {
		return pkgscore.Leaf(Hidden, 0)
	}
	return pkgscore.Leaf(Hidden, errorUtility(count, stable, wHidden))
}

func unknownMetric(count, stable int) pkgscore.Node {
	if count >= minUnknownBreach && count*100 > stable*maxUnknownPct {
		return pkgscore.Leaf(Unknown, 0)
	}
	return pkgscore.Leaf(Unknown, errorUtility(count, stable, wUnknown))
}

func errorMetric(key pkgscore.Key, count, stable int, weight float64) pkgscore.Node {
	weighted := weight * float64(count)
	if weighted > wFalse && weighted*100 > float64(stable*maxErrorBudgetPct) {
		return pkgscore.Leaf(key, 0)
	}
	return pkgscore.Leaf(key, errorUtility(count, stable, weight))
}

func errorUtility(count, stable int, weight float64) float64 {
	return math.Exp(-weight * float64(max(count, 0)) / float64(stable))
}

func speedMetric(run Run) pkgscore.Node {
	if invalidSeconds(run.WallSeconds) || invalidSeconds(run.BaseWallSeconds) {
		return pkgscore.Leaf(Speed, 0)
	}
	if run.BaseWallSeconds >= slowdownFloorSeconds && run.WallSeconds > maxSlowdown*run.BaseWallSeconds {
		return pkgscore.Leaf(Speed, 0)
	}
	midpoint := cmp.Or(run.BaseWallSeconds, speedMidSeconds)
	return pkgscore.Leaf(Speed, 1/(1+run.WallSeconds/midpoint))
}

func invalidSeconds(seconds float64) bool {
	return math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0
}
