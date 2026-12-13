// Package themetric scores alel runs with a pure Metric Tree.
// Evaluate scores a single Run (Run -> Evaluation) without loops.
// Combine aggregates multiple Runs via geometric mean and suite-wide ceilings.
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
	maxTotalHiddenPct    = 1
	maxRunHiddenPct      = 3
	maxRunUnknownPct     = 5
	maxTotalMissGapPct   = 20
	maxRunMissGapPct     = 25
	maxRunErrorBudgetPct = 20
	minGapFloorLines     = 2
	minUnknownFloor      = 1

	maxRunSlowdown       = 2.5
	slowdownFloorSeconds = 1.0

	// Standalone runs use 30s as the 0.50 midpoint when BaseWallSeconds is 0.
	speedMidSeconds = 30.0

	// Branch exponents set paired elasticities at r=1 to e_Rigor=0.80 and e_T=-0.10.
	weightRigor    = 0.80
	weightSpeed    = 0.20
	weightCoverage = 0.30
)

// Run holds raw atomic measurements for one target (test suite, package, or repo).
type Run struct {
	Name            string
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

type rigorResult struct {
	score     float64
	detection float64
	coverage  float64
	fidelity  fidelityResult
	reasons   []string
}

type fidelityResult struct {
	score     float64
	hidden    float64
	unknown   float64
	falseGaps float64
	build     float64
	timeout   float64
	reasons   []string
}

// Evaluate scores a single Run through the Metric Tree.
func Evaluate(run Run) Evaluation {
	rigorNode := rigor(run)
	speedScore, speedReason := speed(run)
	reasons := addReason(rigorNode.reasons, speedReason)
	return Evaluation{
		Score:     math.Pow(rigorNode.score, weightRigor) * math.Pow(speedScore, weightSpeed),
		Rigor:     rigorNode.score,
		Detection: rigorNode.detection,
		Coverage:  rigorNode.coverage,
		Fidelity:  rigorNode.fidelity.score,
		Hidden:    rigorNode.fidelity.hidden,
		Unknown:   rigorNode.fidelity.unknown,
		False:     rigorNode.fidelity.falseGaps,
		Build:     rigorNode.fidelity.build,
		Timeout:   rigorNode.fidelity.timeout,
		Speed:     speedScore,
		Reasons:   reasons,
	}
}

// Combine evaluates each Run and aggregates the suite via geometric mean.
func Combine(runs ...Run) Evaluation {
	if len(runs) == 0 {
		return Evaluation{}
	}

	var (
		logRigor     float64
		logDetection float64
		logCoverage  float64
		logFidelity  float64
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
		reasons        []string
	)

	for _, run := range runs {
		ev := Evaluate(run)
		logRigor += math.Log(ev.Rigor)
		logDetection += math.Log(ev.Detection)
		logCoverage += math.Log(ev.Coverage)
		logFidelity += math.Log(ev.Fidelity)
		logHidden += math.Log(ev.Hidden)
		logUnknown += math.Log(ev.Unknown)
		logFalse += math.Log(ev.False)
		logBuild += math.Log(ev.Build)
		logTimeout += math.Log(ev.Timeout)
		logSpeed += math.Log(ev.Speed)
		reasons = append(reasons, ev.Reasons...)

		if run.RefStable > 0 {
			totalStable += run.RefStable
			totalHidden += max(run.Hidden, 0)
		}
		if run.RefGaps > 0 {
			totalRefGaps += run.RefGaps
			totalFoundGaps += min(max(run.FoundGaps, 0), run.RefGaps)
		}
	}

	count := float64(len(runs))
	rigorScore := math.Exp(logRigor / count)
	detectionScore := math.Exp(logDetection / count)
	coverageScore := math.Exp(logCoverage / count)
	fidelityScore := math.Exp(logFidelity / count)
	hiddenScore := math.Exp(logHidden / count)
	unknownScore := math.Exp(logUnknown / count)
	falseScore := math.Exp(logFalse / count)
	buildScore := math.Exp(logBuild / count)
	timeoutScore := math.Exp(logTimeout / count)
	speedScore := math.Exp(logSpeed / count)

	if totalHidden*100 > totalStable*maxTotalHiddenPct {
		hiddenScore = 0
		fidelityScore = 0
		rigorScore = 0
		pct := float64(totalHidden) * 100 / float64(totalStable)
		reasons = addReason(reasons, fmt.Sprintf("total hidden %.2f%% exceeds %d.00%% ceiling", pct, maxTotalHiddenPct))
	}
	if (totalRefGaps-totalFoundGaps)*100 > max(totalRefGaps*maxTotalMissGapPct, minGapFloorLines*100) {
		coverageScore = 0
		rigorScore = 0
		reasons = addReason(reasons, fmt.Sprintf("total gap coverage %d/%d below %d.00%% floor",
			totalFoundGaps, totalRefGaps, 100-maxTotalMissGapPct))
	}

	return Evaluation{
		Score:     math.Pow(rigorScore, weightRigor) * math.Pow(speedScore, weightSpeed),
		Rigor:     rigorScore,
		Detection: detectionScore,
		Coverage:  coverageScore,
		Fidelity:  fidelityScore,
		Hidden:    hiddenScore,
		Unknown:   unknownScore,
		False:     falseScore,
		Build:     buildScore,
		Timeout:   timeoutScore,
		Speed:     speedScore,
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

func rigor(run Run) rigorResult {
	detectionScore, detectionReason := detection(run)
	coverageScore, coverageReason := coverage(run)
	fidelityNode := fidelity(run)
	var reasons []string
	reasons = addReason(reasons, detectionReason)
	reasons = addReason(reasons, coverageReason)
	reasons = append(reasons, fidelityNode.reasons...)
	return rigorResult{
		score:     harmonic(detectionScore, fidelityNode.score) * math.Pow(coverageScore, weightCoverage),
		detection: detectionScore,
		coverage:  coverageScore,
		fidelity:  fidelityNode,
		reasons:   reasons,
	}
}

func detection(run Run) (float64, string) {
	if len(run.Crowded) > 0 {
		return 0, fmt.Sprintf("%s: crowded (%s)", run.Name, run.Crowded[0])
	}
	if math.IsNaN(run.D) || run.D <= 0 {
		return 0, fmt.Sprintf("%s: zero detection", run.Name)
	}
	return min(run.D, 1), ""
}

func coverage(run Run) (float64, string) {
	if len(run.OutsideAll) > 0 {
		return 0, fmt.Sprintf("%s: outside -all (%s)", run.Name, run.OutsideAll[0])
	}
	if run.RefGaps <= 0 {
		return 1, ""
	}
	found := min(max(run.FoundGaps, 0), run.RefGaps)
	missed := run.RefGaps - found
	if found == 0 || missed*100 > max(run.RefGaps*maxRunMissGapPct, minGapFloorLines*100) {
		return 0, fmt.Sprintf("%s: covered %d/%d gap lines", run.Name, found, run.RefGaps)
	}
	return float64(found+minGapFloorLines) / float64(run.RefGaps+minGapFloorLines), ""
}

func fidelity(run Run) fidelityResult {
	if run.RefStable <= 0 {
		return fidelityResult{
			reasons: []string{fmt.Sprintf("%s: no stable reference mutants", run.Name)},
		}
	}
	denom := run.RefStable
	hiddenCount := max(run.Hidden, 0)
	unknownCount := max(run.Unknown, 0)
	falseCount := max(run.False, 0)
	buildCount := max(run.Build, 0)
	timeoutCount := max(run.Timeout, 0)

	hiddenScore, hiddenReason := hidden(run.Name, hiddenCount, denom)
	unknownScore, unknownReason := unknown(run.Name, unknownCount, denom)
	falseScore := errorUtility(falseCount, denom, weightFalse)
	buildScore := errorUtility(buildCount, denom, weightBuild)
	timeoutScore := errorUtility(timeoutCount, denom, weightTimeout)

	var reasons []string
	reasons = addReason(reasons, hiddenReason)
	reasons = addReason(reasons, unknownReason)

	score := hiddenScore * unknownScore * falseScore * buildScore * timeoutScore
	errs := weightHidden*float64(hiddenCount) +
		weightFalse*float64(falseCount) +
		weightTimeout*float64(timeoutCount) +
		weightBuild*float64(buildCount) +
		weightUnknown*float64(unknownCount)
	if errs > weightFalse && errs*100 > float64(denom*maxRunErrorBudgetPct) {
		score = 0
		pct := errs * 100 / float64(denom)
		reasons = addReason(reasons, fmt.Sprintf("%s: error budget %.2f%% exceeds %d.00%% ceiling", run.Name, pct, maxRunErrorBudgetPct))
	}

	return fidelityResult{
		score:     score,
		hidden:    hiddenScore,
		unknown:   unknownScore,
		falseGaps: falseScore,
		build:     buildScore,
		timeout:   timeoutScore,
		reasons:   reasons,
	}
}

func hidden(name string, count, denom int) (float64, string) {
	if count*100 > denom*maxRunHiddenPct {
		pct := float64(count) * 100 / float64(denom)
		return 0, fmt.Sprintf("%s: hidden %.2f%% exceeds %d.00%% ceiling", name, pct, maxRunHiddenPct)
	}
	return errorUtility(count, denom, weightHidden), ""
}

func unknown(name string, count, denom int) (float64, string) {
	if count*100 > max(denom*maxRunUnknownPct, minUnknownFloor*100) {
		pct := float64(count) * 100 / float64(denom)
		return 0, fmt.Sprintf("%s: unknown %.2f%% exceeds %d.00%% ceiling", name, pct, maxRunUnknownPct)
	}
	return errorUtility(count, denom, weightUnknown), ""
}

func speed(run Run) (float64, string) {
	if invalidSeconds(run.WallSeconds) || invalidSeconds(run.BaseWallSeconds) {
		return 0, fmt.Sprintf("%s: invalid wall time", run.Name)
	}
	if run.BaseWallSeconds >= slowdownFloorSeconds && run.WallSeconds > maxRunSlowdown*run.BaseWallSeconds {
		return 0, fmt.Sprintf("%s: slowed %.2fs vs %.2fs base", run.Name, run.WallSeconds, run.BaseWallSeconds)
	}
	ref := speedMidSeconds
	if run.BaseWallSeconds > 0 {
		ref = run.BaseWallSeconds
	}
	return 1 / (1 + run.WallSeconds/ref), ""
}

func errorUtility(count, denom int, weight float64) float64 {
	return math.Exp(-weight * float64(count) / float64(denom))
}

func invalidSeconds(seconds float64) bool {
	return math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0
}

func harmonic(a, b float64) float64 {
	sum := a + b
	if sum == 0 {
		return 0
	}
	return 2 * a * b / sum
}

func addReason(reasons []string, reason string) []string {
	if reason != "" {
		return append(reasons, reason)
	}
	return reasons
}
