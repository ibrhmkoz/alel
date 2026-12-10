// Package benchmetric evaluates alel benchmark runs with a composable Metric DAG.
// Every branch normalizes raw measurements to [0, 1] before composition, and hard
// guardrails gate the final score.
package benchmetric

import (
	"fmt"
	"math"
	"strings"
)

const (
	// Error weights match cmd/bench/score.go by developer cost.
	weightHidden  = 5.0
	weightFalse   = 2.0
	weightTimeout = 0.5
	weightBuild   = 2.0

	// Guardrail ceilings expressed as integer percentages to avoid float rounding drift.
	maxGlobalHiddenPct = 1
	maxRepoHiddenPct   = 3
	maxRepoUnknownPct  = 5

	// Speed curve parameters: 2s is the go command floor, 30s is the exact 0.50 midpoint.
	speedFloorSeconds = 2.0
	speedMidSeconds   = 30.0

	// Branch weights preserve alel's 0.18 speed price against 0.82 quality.
	weightQuality = 0.82
	weightSpeed   = 0.18
)

// RepoRun holds raw atomic signals for one repository in a benchmark run.
type RepoRun struct {
	Repo        string
	D           float64 // dominator detection score in [0, 1]
	Stable      int     // mutants where reference runs agree
	Hidden      int     // gaps falsely reported as killed
	False       int     // kills falsely reported as gaps
	Timeout     int     // kills reported as timeouts
	Build       int     // mutants that failed to build
	Unknown     int     // reported mutants absent from reference
	WallSeconds float64 // median wall time in seconds
	Contracts   []string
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
	FidelityUtility   float64
	SpeedUtility      float64
	PooledFidelity    float64
	WorstRepoFidelity float64
	UnknownTotal      int
	Guardrails        []Guardrail
	Divergences       []Divergence
}

// Evaluate computes the composable Metric DAG (M v3) across repositories.
func Evaluate(runs []RepoRun) Evaluation {
	if len(runs) == 0 {
		return Evaluation{}
	}

	var (
		logD, logF, logS    float64
		zeroD, zeroF, zeroS bool
		totalStable         int
		totalHidden         int
		totalErrors         float64
		worstHiddenRepo     string
		worstHiddenCount    int
		worstHiddenStable   int
		worstUnknownRepo    string
		worstUnknownCount   int
		worstUnknownStable  int
		missingStableRepo   string
		worstFidel          = 1.0
		worstFidelRepo      string
		unknownTotal        int
		brokenContracts     []string
	)

	for _, run := range runs {
		uD := clamp01(run.D)
		if uD == 0 {
			zeroD = true
		} else {
			logD += math.Log(uD)
		}

		uF := repoFidelity(run)
		if uF < worstFidel {
			worstFidel = uF
			worstFidelRepo = run.Repo
		}
		if uF == 0 {
			zeroF = true
		} else {
			logF += math.Log(uF)
		}

		uS := speedUtility(run.WallSeconds)
		if uS == 0 {
			zeroS = true
		} else {
			logS += math.Log(uS)
		}

		hidden := max(run.Hidden, 0)
		unknown := max(run.Unknown, 0)
		unknownTotal += unknown

		if run.Stable <= 0 {
			if missingStableRepo == "" {
				missingStableRepo = run.Repo
			}
		} else {
			totalStable += run.Stable
			totalHidden += hidden
			totalErrors += weightedErrors(run)
			if hidden*100 > run.Stable*maxRepoHiddenPct &&
				(worstHiddenStable == 0 || hidden*worstHiddenStable > worstHiddenCount*run.Stable) {
				worstHiddenRepo = run.Repo
				worstHiddenCount = hidden
				worstHiddenStable = run.Stable
			}
			if unknown*100 > run.Stable*maxRepoUnknownPct &&
				(worstUnknownStable == 0 || unknown*worstUnknownStable > worstUnknownCount*run.Stable) {
				worstUnknownRepo = run.Repo
				worstUnknownCount = unknown
				worstUnknownStable = run.Stable
			}
		}
		for _, c := range run.Contracts {
			brokenContracts = append(brokenContracts, run.Repo+": "+c)
		}
	}

	n := float64(len(runs))
	detUtil := 0.0
	if !zeroD {
		detUtil = clamp01(math.Exp(logD / n))
	}
	fidelUtil := 0.0
	if !zeroF {
		fidelUtil = clamp01(math.Exp(logF / n))
	}
	speedUtil := 0.0
	if !zeroS {
		speedUtil = clamp01(math.Exp(logS / n))
	}
	qualityUtil := harmonic(detUtil, fidelUtil)

	pooledFidel := 0.0
	if totalStable > 0 {
		pooledFidel = clamp01(1 - totalErrors/float64(totalStable))
	}

	guardrails := evalGuardrails(
		brokenContracts,
		missingStableRepo,
		totalHidden, totalStable,
		worstHiddenRepo, worstHiddenCount, worstHiddenStable,
		worstUnknownRepo, worstUnknownCount, worstUnknownStable,
	)
	guardFactor := 1.0
	for _, g := range guardrails {
		guardFactor *= clamp01(g.Factor)
	}

	utilScore := 0.0
	if qualityUtil > 0 && speedUtil > 0 {
		utilScore = clamp01(math.Pow(qualityUtil, weightQuality) * math.Pow(speedUtil, weightSpeed))
	}

	divergences := detectDivergences(qualityUtil, speedUtil, pooledFidel, worstFidel, worstFidelRepo, unknownTotal)

	return Evaluation{
		Score:             clamp01(guardFactor * utilScore),
		GuardrailFactor:   guardFactor,
		UtilityScore:      utilScore,
		QualityUtility:    qualityUtil,
		DetectionUtility:  detUtil,
		FidelityUtility:   fidelUtil,
		SpeedUtility:      speedUtil,
		PooledFidelity:    pooledFidel,
		WorstRepoFidelity: worstFidel,
		UnknownTotal:      unknownTotal,
		Guardrails:        guardrails,
		Divergences:       divergences,
	}
}

// String renders the Evaluation DAG for CLI inspection and snapshot tests.
func (e Evaluation) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "M_v3: %.4f (Guardrails: %.2f | Utility: %.4f)\n", e.Score, e.GuardrailFactor, e.UtilityScore)
	fmt.Fprintf(&b, "  Quality:   %.4f (w=%.2f, harmonic(D=%.4f, F=%.4f))\n", e.QualityUtility, weightQuality, e.DetectionUtility, e.FidelityUtility)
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

func evalGuardrails(
	broken []string,
	missingStableRepo string,
	totalHidden, totalStable int,
	worstHiddenRepo string, worstHiddenCount, worstHiddenStable int,
	worstUnknownRepo string, worstUnknownCount, worstUnknownStable int,
) []Guardrail {
	contract := Guardrail{Name: "contracts", Factor: 1, Reason: "ok"}
	if len(broken) > 0 {
		contract.Factor = 0
		contract.Reason = fmt.Sprintf("%d broken (%s)", len(broken), broken[0])
	}

	globalHidden := Guardrail{Name: "global_hidden", Factor: 1, Reason: "ok"}
	if totalStable == 0 || missingStableRepo != "" {
		globalHidden.Factor = 0
		globalHidden.Reason = fmt.Sprintf("repo %s has no stable reference mutants", missingStableRepo)
	} else if totalHidden*100 > totalStable*maxGlobalHiddenPct {
		globalHidden.Factor = 0
		globalHidden.Reason = fmt.Sprintf("%.2f%% hidden gaps exceeds %d.00%% ceiling", float64(totalHidden)*100/float64(totalStable), maxGlobalHiddenPct)
	}

	repoHidden := Guardrail{Name: "repo_hidden", Factor: 1, Reason: "ok"}
	if worstHiddenStable > 0 {
		repoHidden.Factor = 0
		repoHidden.Reason = fmt.Sprintf("%s has %.2f%% hidden gaps (ceiling %d.00%%)", worstHiddenRepo, float64(worstHiddenCount)*100/float64(worstHiddenStable), maxRepoHiddenPct)
	}

	repoUnknown := Guardrail{Name: "repo_unknown", Factor: 1, Reason: "ok"}
	if worstUnknownStable > 0 {
		repoUnknown.Factor = 0
		repoUnknown.Reason = fmt.Sprintf("%s has %.2f%% unknown mutants (ceiling %d.00%%)", worstUnknownRepo, float64(worstUnknownCount)*100/float64(worstUnknownStable), maxRepoUnknownPct)
	}

	return []Guardrail{contract, globalHidden, repoHidden, repoUnknown}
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

func repoFidelity(run RepoRun) float64 {
	if run.Stable <= 0 {
		return 0
	}
	return clamp01(1 - weightedErrors(run)/float64(run.Stable))
}

func weightedErrors(run RepoRun) float64 {
	return weightHidden*float64(max(run.Hidden, 0)) +
		weightFalse*float64(max(run.False, 0)) +
		weightTimeout*float64(max(run.Timeout, 0)) +
		weightBuild*float64(max(run.Build, 0))
}

// speedUtility maps wall seconds to [0, 1] with finite slope at the 2s floor
// and exact 0.50 midpoint at 30s. Negative or non-finite values fail closed.
func speedUtility(seconds float64) float64 {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
		return 0
	}
	if seconds <= speedFloorSeconds {
		return 1
	}
	ratio := (seconds - speedFloorSeconds) / (speedMidSeconds - speedFloorSeconds)
	return clamp01(1 / (1 + ratio))
}

func harmonic(a, b float64) float64 {
	if a <= 0 || b <= 0 {
		return 0
	}
	return clamp01(2 * a * b / (a + b))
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
