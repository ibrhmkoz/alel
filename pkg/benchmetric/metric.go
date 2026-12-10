// Package benchmetric evaluates alel benchmark runs with a composable Metric DAG.
// Every branch normalizes raw measurements to [0, 1] before composition.
// Hard guardrails gate the final score.
package benchmetric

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

	// Guardrail ceilings use integer percentages to avoid float rounding drift.
	maxGlobalHiddenPct  = 1
	maxRepoHiddenPct    = 3
	maxRepoUnknownPct   = 5
	maxGlobalMissGapPct = 20
	maxRepoMissGapPct   = 25
	minGapFloorLines    = 2
	minUnknownFloor     = 1

	minRepoFidelity      = 0.80
	maxRepoSlowdown      = 2.5
	slowdownFloorSeconds = 1.0

	// Standalone runs use 30s as the 0.50 midpoint when BaseWallSeconds is 0.
	speedMidSeconds = 30.0

	// Branch weights calibrate paired elasticities at r=1 to e_Q=0.80 and e_T=-0.10.
	weightQuality  = 0.80
	weightSpeed    = 0.20
	weightCoverage = 0.30
)

// RepoRun holds raw atomic signals for one repository in a benchmark run.
type RepoRun struct {
	Repo            string
	D               float64 // dominator detection score in [0, 1]
	Stable          int     // reported mutants where reference runs agree
	RefStable       int     // reference stable lines (0 falls back to Stable)
	RefGaps         int     // reference pure-gap lines
	FoundGaps       int     // reference pure-gap lines reported as gaps
	Hidden          int     // gaps reported as killed, timeout, or build error
	False           int     // kills falsely reported as gaps
	Timeout         int     // kills reported as timeouts
	Build           int     // kills or timeouts that failed to build
	Unknown         int     // reported mutants absent from reference
	WallSeconds     float64 // median wall time in seconds
	BaseWallSeconds float64 // paired base wall time on the same host (0 uses 30s)
	Contracts       []string
}

// Guardrail is a hard constraint that gates the overall score.
type Guardrail struct {
	Name   string
	Factor float64
	Reason string
}

// Divergence records a counter-metric split that hints at metric gaming or masking.
type Divergence struct {
	Pair   string
	Detail string
}

// Evaluation is the full Metric DAG breakdown for one benchmark run.
type Evaluation struct {
	Score             float64
	GuardrailFactor   float64
	UtilityScore      float64
	QualityUtility    float64
	DetectionUtility  float64
	CoverageUtility   float64
	FidelityUtility   float64
	SpeedUtility      float64
	PooledFidelity    float64
	WorstRepoFidelity float64
	UnknownTotal      int
	Guardrails        []Guardrail
	Divergences       []Divergence
}

type guardrailState struct {
	broken            []string
	missingStableRepo string
	totalHidden       int
	totalStable       int
	worstHiddenRepo   string
	worstHiddenCount  int
	worstHiddenDenom  int
	worstUnknownRepo  string
	worstUnknownCount int
	worstUnknownDenom int
	totalRefGaps      int
	totalFoundGaps    int
	worstGapRepo      string
	worstGapFound     int
	worstGapRef       int
	lowFidelityRepo   string
	lowFidelityValue  float64
	slowRepo          string
	slowRepoWall      float64
	slowRepoBase      float64
}

// Evaluate computes the composable Metric DAG (M v3) across repositories.
func Evaluate(runs []RepoRun) Evaluation {
	if len(runs) == 0 {
		return Evaluation{}
	}

	var (
		logD, logC, logF, logS float64
		totalErrors            float64
		worstFidelity          = 2.0
		worstFidelityRepo      string
		unknownTotal           int
		state                  guardrailState
	)
	state.lowFidelityValue = 2.0

	for _, run := range runs {
		logD += math.Log(clamp01(run.D))
		logC += math.Log(repoCoverage(run))

		denom := stableDenom(run)
		utilityF := repoFidelity(run, denom)
		if utilityF < worstFidelity {
			worstFidelity = utilityF
			worstFidelityRepo = run.Repo
		}
		logF += math.Log(utilityF)
		logS += math.Log(speedUtility(run.WallSeconds, run.BaseWallSeconds))

		hidden := max(run.Hidden, 0)
		unknown := max(run.Unknown, 0)
		unknownTotal += unknown

		if denom <= 0 {
			if state.missingStableRepo == "" {
				state.missingStableRepo = run.Repo
			}
		} else {
			state.totalStable += denom
			state.totalHidden += hidden
			errs := weightedErrors(run)
			totalErrors += errs
			if hidden*100 > denom*maxRepoHiddenPct &&
				hidden*max(state.worstHiddenDenom, 1) > state.worstHiddenCount*denom {
				state.worstHiddenRepo = run.Repo
				state.worstHiddenCount = hidden
				state.worstHiddenDenom = denom
			}
			if unknown*100 > max(denom*maxRepoUnknownPct, minUnknownFloor*100) &&
				unknown*max(state.worstUnknownDenom, 1) > state.worstUnknownCount*denom {
				state.worstUnknownRepo = run.Repo
				state.worstUnknownCount = unknown
				state.worstUnknownDenom = denom
			}
			if errs > weightFalse && utilityF < minRepoFidelity && utilityF < state.lowFidelityValue {
				state.lowFidelityRepo = run.Repo
				state.lowFidelityValue = utilityF
			}
		}

		if run.RefGaps > 0 {
			found := min(max(run.FoundGaps, 0), run.RefGaps)
			missed := run.RefGaps - found
			state.totalRefGaps += run.RefGaps
			state.totalFoundGaps += found
			if (found == 0 || missed*100 > max(run.RefGaps*maxRepoMissGapPct, minGapFloorLines*100)) &&
				state.worstGapRef == 0 {
				state.worstGapRepo = run.Repo
				state.worstGapFound = found
				state.worstGapRef = run.RefGaps
			}
		}

		if run.BaseWallSeconds >= slowdownFloorSeconds &&
			run.WallSeconds > maxRepoSlowdown*run.BaseWallSeconds &&
			state.slowRepo == "" {
			state.slowRepo = run.Repo
			state.slowRepoWall = run.WallSeconds
			state.slowRepoBase = run.BaseWallSeconds
		}

		for _, contract := range run.Contracts {
			state.broken = append(state.broken, run.Repo+": "+contract)
		}
	}

	count := float64(len(runs))
	detectionUtility := math.Exp(logD / count)
	coverageUtility := math.Exp(logC / count)
	fidelityUtility := math.Exp(logF / count)
	speedUtilityVal := math.Exp(logS / count)
	qualityUtility := harmonic(detectionUtility, fidelityUtility) * math.Pow(coverageUtility, weightCoverage)

	pooledFidelity := 0.0
	if state.totalStable > 0 {
		pooledFidelity = max(0.0, 1-totalErrors/float64(state.totalStable))
	}

	guardrails := evalGuardrails(state)
	guardFactor := 1.0
	for _, g := range guardrails {
		guardFactor *= g.Factor
	}

	utilityScore := math.Pow(qualityUtility, weightQuality) * math.Pow(speedUtilityVal, weightSpeed)
	divergences := detectDivergences(
		qualityUtility,
		speedUtilityVal,
		pooledFidelity,
		worstFidelity,
		worstFidelityRepo,
		unknownTotal,
	)

	return Evaluation{
		Score:             guardFactor * utilityScore,
		GuardrailFactor:   guardFactor,
		UtilityScore:      utilityScore,
		QualityUtility:    qualityUtility,
		DetectionUtility:  detectionUtility,
		CoverageUtility:   coverageUtility,
		FidelityUtility:   fidelityUtility,
		SpeedUtility:      speedUtilityVal,
		PooledFidelity:    pooledFidelity,
		WorstRepoFidelity: worstFidelity,
		UnknownTotal:      unknownTotal,
		Guardrails:        guardrails,
		Divergences:       divergences,
	}
}

// String renders the Evaluation DAG for CLI inspection and snapshot tests.
func (e Evaluation) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "M_v3: %.4f (Guardrails: %.2f | Utility: %.4f)\n", e.Score, e.GuardrailFactor, e.UtilityScore)
	fmt.Fprintf(&b, "  Quality:   %.4f (w=%.2f, harmonic(D=%.4f, F=%.4f)*C^%.2f, C=%.4f)\n",
		e.QualityUtility, weightQuality, e.DetectionUtility, e.FidelityUtility, weightCoverage, e.CoverageUtility)
	fmt.Fprintf(&b, "  Speed:     %.4f (w=%.2f, geom per-repo)\n", e.SpeedUtility, weightSpeed)
	if len(e.Guardrails) > 0 {
		b.WriteString("Guardrails:\n")
		for _, g := range e.Guardrails {
			mark := "OK"
			if g.Factor < 1 {
				mark = "TRIP"
			}
			fmt.Fprintf(&b, "  - %-16s [%s %.2f] %s\n", g.Name, mark, g.Factor, g.Reason)
		}
	}
	if len(e.Divergences) > 0 {
		b.WriteString("Counter-Metric Warnings:\n")
		for _, d := range e.Divergences {
			fmt.Fprintf(&b, "  ! %s: %s\n", d.Pair, d.Detail)
		}
	}
	return b.String()
}

func evalGuardrails(state guardrailState) []Guardrail {
	contract := Guardrail{Name: "contracts", Factor: 1, Reason: "ok"}
	if len(state.broken) > 0 {
		contract.Factor = 0
		contract.Reason = fmt.Sprintf("%d broken (%s)", len(state.broken), state.broken[0])
	}

	globalHidden := Guardrail{Name: "global_hidden", Factor: 1, Reason: "ok"}
	if state.missingStableRepo != "" {
		globalHidden.Factor = 0
		globalHidden.Reason = fmt.Sprintf("repo %s has no stable reference mutants", state.missingStableRepo)
	} else if state.totalHidden*100 > state.totalStable*maxGlobalHiddenPct {
		globalHidden.Factor = 0
		pct := float64(state.totalHidden) * 100 / float64(state.totalStable)
		globalHidden.Reason = fmt.Sprintf("%.2f%% hidden gaps exceeds %d.00%% ceiling", pct, maxGlobalHiddenPct)
	}

	repoHidden := Guardrail{Name: "repo_hidden", Factor: 1, Reason: "ok"}
	if state.worstHiddenDenom > 0 {
		repoHidden.Factor = 0
		pct := float64(state.worstHiddenCount) * 100 / float64(state.worstHiddenDenom)
		repoHidden.Reason = fmt.Sprintf("%s has %.2f%% hidden gaps (ceiling %d.00%%)", state.worstHiddenRepo, pct, maxRepoHiddenPct)
	}

	repoUnknown := Guardrail{Name: "repo_unknown", Factor: 1, Reason: "ok"}
	if state.worstUnknownDenom > 0 {
		repoUnknown.Factor = 0
		pct := float64(state.worstUnknownCount) * 100 / float64(state.worstUnknownDenom)
		repoUnknown.Reason = fmt.Sprintf("%s has %.2f%% unknown mutants (ceiling %d.00%%)", state.worstUnknownRepo, pct, maxRepoUnknownPct)
	}

	gapCoverage := Guardrail{Name: "gap_coverage", Factor: 1, Reason: "ok"}
	if state.worstGapRef > 0 {
		gapCoverage.Factor = 0
		gapCoverage.Reason = fmt.Sprintf("%s covered %d/%d gap lines", state.worstGapRepo, state.worstGapFound, state.worstGapRef)
	} else if (state.totalRefGaps-state.totalFoundGaps)*100 > max(state.totalRefGaps*maxGlobalMissGapPct, minGapFloorLines*100) {
		gapCoverage.Factor = 0
		gapCoverage.Reason = fmt.Sprintf("covered %d/%d global gap lines", state.totalFoundGaps, state.totalRefGaps)
	}

	repoFidel := Guardrail{Name: "repo_fidelity", Factor: 1, Reason: "ok"}
	if state.lowFidelityRepo != "" {
		repoFidel.Factor = 0
		repoFidel.Reason = fmt.Sprintf("%s fidelity %.2f below %.2f floor", state.lowFidelityRepo, state.lowFidelityValue, minRepoFidelity)
	}

	repoSlow := Guardrail{Name: "repo_slowdown", Factor: 1, Reason: "ok"}
	if state.slowRepo != "" {
		repoSlow.Factor = 0
		repoSlow.Reason = fmt.Sprintf("%s slowed %.2fs vs %.2fs base", state.slowRepo, state.slowRepoWall, state.slowRepoBase)
	}

	return []Guardrail{contract, globalHidden, repoHidden, repoUnknown, gapCoverage, repoFidel, repoSlow}
}

func detectDivergences(quality, speed, pooledFidel, worstFidel float64, worstRepo string, unknownTotal int) []Divergence {
	var out []Divergence
	if speed >= 0.75 && quality < 0.75 {
		out = append(out, Divergence{
			Pair:   "speed vs quality",
			Detail: fmt.Sprintf("fast speed (%.3f) while quality dropped (%.3f)", speed, quality),
		})
	}
	if pooledFidel >= 0.98 && worstFidel < 0.90 {
		out = append(out, Divergence{
			Pair:   "pooled_fidelity vs worst_repo_fidelity",
			Detail: fmt.Sprintf("pooled %.3f hides %s at %.3f", pooledFidel, worstRepo, worstFidel),
		})
	}
	if unknownTotal > 0 {
		out = append(out, Divergence{
			Pair:   "unknown_mutants",
			Detail: fmt.Sprintf("%d reported mutants missing from reference", unknownTotal),
		})
	}
	return out
}

func stableDenom(run RepoRun) int {
	if run.RefStable > 0 {
		return run.RefStable
	}
	return run.Stable
}

func repoCoverage(run RepoRun) float64 {
	if run.RefGaps <= 0 {
		return 1
	}
	if run.FoundGaps <= 0 {
		return 0
	}
	if run.FoundGaps >= run.RefGaps {
		return 1
	}
	return float64(run.FoundGaps+minGapFloorLines) / float64(run.RefGaps+minGapFloorLines)
}

func repoFidelity(run RepoRun, denom int) float64 {
	if denom <= 0 {
		return 0
	}
	return max(0.0, 1-weightedErrors(run)/float64(denom))
}

func weightedErrors(run RepoRun) float64 {
	return weightHidden*float64(max(run.Hidden, 0)) +
		weightFalse*float64(max(run.False, 0)) +
		weightTimeout*float64(max(run.Timeout, 0)) +
		weightBuild*float64(max(run.Build, 0)) +
		weightUnknown*float64(max(run.Unknown, 0))
}

// speedUtility maps wall time to (0, 1] without a flat sub-2s ceiling.
// Paired runs normalize by BaseWallSeconds for hardware scale invariance.
// Negative or non-finite inputs fail closed to 0.
func speedUtility(seconds, baseSeconds float64) float64 {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
		return 0
	}
	if math.IsNaN(baseSeconds) || math.IsInf(baseSeconds, 0) || baseSeconds < 0 {
		return 0
	}
	ref := speedMidSeconds
	if baseSeconds > 0 {
		ref = baseSeconds
	}
	return 1 / (1 + seconds/ref)
}

func harmonic(a, b float64) float64 {
	if a <= 0 || b <= 0 {
		return 0
	}
	return 2 * a * b / (a + b)
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}
