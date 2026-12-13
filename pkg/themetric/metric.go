// Package themetric scores alel benchmark runs with a pure Metric Tree.
// Every leaf maps raw measurements and red-line cliffs to [0, 1] at its boundary.
// Parent nodes compose [0, 1] children with zero-preserving operators.
package themetric

import (
	"fmt"
	"math"
	"strings"
)

const (
	// Error weights reflect developer cost per stable reference line.
	weightHidden  = 5.0
	weightFalse   = 2.0
	weightTimeout = 0.5
	weightBuild   = 2.0
	weightUnknown = 2.0

	// Red-line ceilings use integer percentages on raw counts.
	maxGlobalHiddenPct    = 1
	maxRepoHiddenPct      = 3
	maxRepoUnknownPct     = 5
	maxGlobalMissGapPct   = 20
	maxRepoMissGapPct     = 25
	maxRepoErrorBudgetPct = 20
	minGapFloorLines      = 2
	minUnknownFloor       = 1

	maxRepoSlowdown      = 2.5
	slowdownFloorSeconds = 1.0

	// Standalone runs use 30s as the 0.50 midpoint when BaseWallSeconds is 0.
	speedMidSeconds = 30.0

	// Branch exponents set paired elasticities at r=1 to e_Rigor=0.80 and e_T=-0.10.
	weightRigor    = 0.80
	weightSpeed    = 0.20
	weightCoverage = 0.30
)

// RepoRun holds raw atomic measurements for one repository in a benchmark run.
type RepoRun struct {
	Repo            string
	D               float64  // dominator detection score in [0, 1]
	Crowded         []string // lines with more than one reported mutant
	OutsideAll      []string // lines where default mode diverges from -all
	Stable          int      // reported mutants where reference runs agree
	RefStable       int      // reference stable lines (0 falls back to Stable)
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

// Evaluation holds the [0, 1] utility of every node in the Metric Tree.
type Evaluation struct {
	Score     float64
	Rigor     float64
	Detection float64
	Coverage  float64
	Fidelity  float64
	Hidden    float64
	Unknown   float64
	False     float64
	Build     float64
	Timeout   float64
	Speed     float64
	Reasons   []string // boundary cliffs that returned 0
}

// Evaluate computes the pure Metric Tree across repositories.
func Evaluate(runs []RepoRun) Evaluation {
	if len(runs) == 0 {
		return Evaluation{}
	}

	var (
		logDetection float64
		logCoverage  float64
		logHidden    float64
		logUnknown   float64
		logFalse     float64
		logBuild     float64
		logTimeout   float64
		logSpeed     float64

		totalStable    int
		totalHidden    int
		totalRefGaps   int
		totalFoundGaps int
		budgetZero     bool
		reasons        []string
	)

	addReason := func(reason string) {
		if reason != "" {
			reasons = append(reasons, reason)
		}
	}

	for _, run := range runs {
		uDetection, reason := detectionLeaf(run)
		logDetection += math.Log(uDetection)
		addReason(reason)

		uCoverage, reason := coverageLeaf(run)
		logCoverage += math.Log(uCoverage)
		addReason(reason)
		if run.RefGaps > 0 {
			totalRefGaps += run.RefGaps
			totalFoundGaps += min(max(run.FoundGaps, 0), run.RefGaps)
		}

		denom := stableDenom(run)
		if denom <= 0 {
			logHidden += math.Log(0)
			logUnknown += math.Log(0)
			logFalse += math.Log(0)
			logBuild += math.Log(0)
			logTimeout += math.Log(0)
			addReason(fmt.Sprintf("%s: no stable reference mutants", run.Repo))
		} else {
			hidden := max(run.Hidden, 0)
			unknown := max(run.Unknown, 0)
			falseGaps := max(run.False, 0)
			buildErrs := max(run.Build, 0)
			timeouts := max(run.Timeout, 0)

			totalStable += denom
			totalHidden += hidden

			uHidden, rHidden := hiddenLeaf(run.Repo, hidden, denom)
			uUnknown, rUnknown := unknownLeaf(run.Repo, unknown, denom)
			logHidden += math.Log(uHidden)
			logUnknown += math.Log(uUnknown)
			logFalse += math.Log(errorUtility(falseGaps, denom, weightFalse))
			logBuild += math.Log(errorUtility(buildErrs, denom, weightBuild))
			logTimeout += math.Log(errorUtility(timeouts, denom, weightTimeout))
			addReason(rHidden)
			addReason(rUnknown)

			errs := weightHidden*float64(hidden) +
				weightFalse*float64(falseGaps) +
				weightTimeout*float64(timeouts) +
				weightBuild*float64(buildErrs) +
				weightUnknown*float64(unknown)
			if errs > weightFalse && errs*100 > float64(denom*maxRepoErrorBudgetPct) {
				budgetZero = true
				pct := errs * 100 / float64(denom)
				addReason(fmt.Sprintf("%s: error budget %.2f%% exceeds %d.00%% ceiling", run.Repo, pct, maxRepoErrorBudgetPct))
			}
		}

		uSpeed, reason := speedLeaf(run)
		logSpeed += math.Log(uSpeed)
		addReason(reason)
	}

	count := float64(len(runs))
	detection := math.Exp(logDetection / count)
	coverage := math.Exp(logCoverage / count)
	hidden := math.Exp(logHidden / count)
	unknown := math.Exp(logUnknown / count)
	falseUtility := math.Exp(logFalse / count)
	buildUtility := math.Exp(logBuild / count)
	timeoutUtility := math.Exp(logTimeout / count)
	speed := math.Exp(logSpeed / count)

	if totalHidden*100 > totalStable*maxGlobalHiddenPct {
		hidden = 0
		pct := float64(totalHidden) * 100 / float64(totalStable)
		addReason(fmt.Sprintf("global hidden %.2f%% exceeds %d.00%% ceiling", pct, maxGlobalHiddenPct))
	}
	if (totalRefGaps-totalFoundGaps)*100 > max(totalRefGaps*maxGlobalMissGapPct, minGapFloorLines*100) {
		coverage = 0
		addReason(fmt.Sprintf("global gap coverage %d/%d below %d.00%% floor", totalFoundGaps, totalRefGaps, 100-maxGlobalMissGapPct))
	}

	fidelity := hidden * unknown * falseUtility * buildUtility * timeoutUtility
	if budgetZero {
		fidelity = 0
	}

	rigor := harmonic(detection, fidelity) * math.Pow(coverage, weightCoverage)
	score := math.Pow(rigor, weightRigor) * math.Pow(speed, weightSpeed)

	return Evaluation{
		Score:     score,
		Rigor:     rigor,
		Detection: detection,
		Coverage:  coverage,
		Fidelity:  fidelity,
		Hidden:    hidden,
		Unknown:   unknown,
		False:     falseUtility,
		Build:     buildUtility,
		Timeout:   timeoutUtility,
		Speed:     speed,
		Reasons:   reasons,
	}
}

// String formats the Metric Tree for CLI inspection and snapshot assertions.
func (e Evaluation) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "M: %.4f\n", e.Score)
	fmt.Fprintf(&b, "  Rigor:       %.4f (w=%.2f, harmonic(Detection, Fidelity)*Coverage^%.2f)\n",
		e.Rigor, weightRigor, weightCoverage)
	fmt.Fprintf(&b, "    Detection: %.4f\n", e.Detection)
	fmt.Fprintf(&b, "    Coverage:  %.4f\n", e.Coverage)
	fmt.Fprintf(&b, "    Fidelity:  %.4f\n", e.Fidelity)
	fmt.Fprintf(&b, "      Hidden:  %.4f\n", e.Hidden)
	fmt.Fprintf(&b, "      Unknown: %.4f\n", e.Unknown)
	fmt.Fprintf(&b, "      False:   %.4f\n", e.False)
	fmt.Fprintf(&b, "      Build:   %.4f\n", e.Build)
	fmt.Fprintf(&b, "      Timeout: %.4f\n", e.Timeout)
	fmt.Fprintf(&b, "  Speed:       %.4f (w=%.2f)\n", e.Speed, weightSpeed)
	if len(e.Reasons) > 0 {
		b.WriteString("Zeroed by:\n")
		for _, r := range e.Reasons {
			fmt.Fprintf(&b, "  - %s\n", r)
		}
	}
	return b.String()
}

func detectionLeaf(run RepoRun) (float64, string) {
	if len(run.Crowded) > 0 {
		return 0, fmt.Sprintf("%s: crowded (%s)", run.Repo, run.Crowded[0])
	}
	if math.IsNaN(run.D) || run.D <= 0 {
		return 0, fmt.Sprintf("%s: zero detection", run.Repo)
	}
	return min(run.D, 1), ""
}

func coverageLeaf(run RepoRun) (float64, string) {
	if len(run.OutsideAll) > 0 {
		return 0, fmt.Sprintf("%s: outside -all (%s)", run.Repo, run.OutsideAll[0])
	}
	if run.RefGaps <= 0 {
		return 1, ""
	}
	found := min(max(run.FoundGaps, 0), run.RefGaps)
	missed := run.RefGaps - found
	if found == 0 || missed*100 > max(run.RefGaps*maxRepoMissGapPct, minGapFloorLines*100) {
		return 0, fmt.Sprintf("%s: covered %d/%d gap lines", run.Repo, found, run.RefGaps)
	}
	return float64(found+minGapFloorLines) / float64(run.RefGaps+minGapFloorLines), ""
}

func hiddenLeaf(repo string, hidden, denom int) (float64, string) {
	if hidden*100 > denom*maxRepoHiddenPct {
		pct := float64(hidden) * 100 / float64(denom)
		return 0, fmt.Sprintf("%s: hidden %.2f%% exceeds %d.00%% ceiling", repo, pct, maxRepoHiddenPct)
	}
	return errorUtility(hidden, denom, weightHidden), ""
}

func unknownLeaf(repo string, unknown, denom int) (float64, string) {
	if unknown*100 > max(denom*maxRepoUnknownPct, minUnknownFloor*100) {
		pct := float64(unknown) * 100 / float64(denom)
		return 0, fmt.Sprintf("%s: unknown %.2f%% exceeds %d.00%% ceiling", repo, pct, maxRepoUnknownPct)
	}
	return errorUtility(unknown, denom, weightUnknown), ""
}

func errorUtility(count, denom int, weight float64) float64 {
	return math.Exp(-weight * float64(count) / float64(denom))
}

func speedLeaf(run RepoRun) (float64, string) {
	if invalidSeconds(run.WallSeconds) || invalidSeconds(run.BaseWallSeconds) {
		return 0, fmt.Sprintf("%s: invalid wall time", run.Repo)
	}
	if run.BaseWallSeconds >= slowdownFloorSeconds && run.WallSeconds > maxRepoSlowdown*run.BaseWallSeconds {
		return 0, fmt.Sprintf("%s: slowed %.2fs vs %.2fs base", run.Repo, run.WallSeconds, run.BaseWallSeconds)
	}
	ref := speedMidSeconds
	if run.BaseWallSeconds > 0 {
		ref = run.BaseWallSeconds
	}
	return 1 / (1 + run.WallSeconds/ref), ""
}

func invalidSeconds(seconds float64) bool {
	return math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0
}

func stableDenom(run RepoRun) int {
	if run.RefStable > 0 {
		return run.RefStable
	}
	return run.Stable
}

func harmonic(a, b float64) float64 {
	sum := a + b
	if sum == 0 {
		return 0
	}
	return 2 * a * b / sum
}
