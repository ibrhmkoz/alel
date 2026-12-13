package main

import (
	"cmp"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/score"
)

type metric struct {
	Bin   string  `json:"bin"`
	Rigor float64 `json:"rigor"`
	D     float64 `json:"d"`
	C     float64 `json:"c"`
	// R is R_5 over the real faults, or -1 when none were run. A
	// diagnostic. It rewards reporting fewer survivors whatever they are
	// (measurements §21). M does not use it.
	R float64 `json:"r"`
	F float64 `json:"f"`
	S float64 `json:"s"`
	T float64 `json:"t"`
	M float64 `json:"m"`
	// Unknown sums the repositories' Unknown. Mutants the reference lacks leave
	// D and F. A build could hide a gap by renaming it.
	Unknown int `json:"unknown"`
	// UnknownIn is Unknown by repository. A build must not trade unknown
	// mutants in one repository for new ones in another.
	UnknownIn map[string]int `json:"unknown_in"`
	// Contract lists the broken contracts as "repo: what". Any entry fails
	// the build, whatever its M.
	Contract    []string `json:"contract,omitempty"`
	unknownKeys map[string]bool
}

const (
	corpusHiddenScale   = 100
	maxCorpusMissGapPct = 20
	minCorpusGapFloor   = 2
)

// combine evaluates each repository with Evaluate and aggregates the
// corpus with geometric means and pooled hidden-gap and gap-coverage limits.
func combine(bin string, scores []grade, seconds float64) metric {
	unknown := 0
	unknownIn := map[string]int{}
	unknownKeys := map[string]bool{}
	var (
		broken         []string
		rigorNodes     = make([]score.Node, 0, len(scores))
		detectNodes    = make([]score.Node, 0, len(scores))
		coverageNodes  = make([]score.Node, 0, len(scores))
		fidelityNodes  = make([]score.Node, 0, len(scores))
		speedNodes     = make([]score.Node, 0, len(scores))
		totalNodes     = make([]score.Node, 0, len(scores))
		totalStable    int
		totalHidden    int
		totalRefGaps   int
		totalFoundGaps int
	)
	for _, s := range scores {
		for _, c := range s.Contract {
			broken = append(broken, s.Repo+": "+c)
		}
		unknown += s.Unknown
		unknownIn[s.Repo] = s.Unknown
		for _, uk := range s.unknownKeys {
			unknownKeys[uk] = true
		}
		crowdedLines, outsideAll := splitContracts(s.Contract)
		stable := cmp.Or(s.RefStable, s.Stable)
		evaluated := Evaluate(Run{
			D:               s.D,
			Crowded:         crowdedLines,
			OutsideAll:      outsideAll,
			RefStable:       stable,
			RefGaps:         s.RefGaps,
			FoundGaps:       s.FoundGaps,
			Hidden:          s.Hidden,
			False:           s.False,
			Timeout:         s.Timeout,
			Build:           s.Build,
			Unknown:         s.Unknown,
			WallSeconds:     s.wall,
			BaseWallSeconds: s.baseWall,
		})
		rigorNodes = append(rigorNodes, evaluated.At(Rigor))
		detectNodes = append(detectNodes, evaluated.At(Detection))
		coverageNodes = append(coverageNodes, evaluated.At(Coverage))
		fidelityNodes = append(fidelityNodes, evaluated.At(Fidelity))
		speedNodes = append(speedNodes, evaluated.At(Speed))
		totalNodes = append(totalNodes, evaluated)

		totalStable += max(stable, 0)
		totalHidden += max(s.Hidden, 0)
		refGaps := max(s.RefGaps, 0)
		totalRefGaps += refGaps
		totalFoundGaps += min(max(s.FoundGaps, 0), refGaps)
	}
	rigorScore := score.Geometric(Rigor, rigorNodes...).Score()
	coverageScore := score.Geometric(Coverage, coverageNodes...).Score()
	fidelityScore := score.Geometric(Fidelity, fidelityNodes...).Score()
	totalScore := score.Geometric(M, totalNodes...).Score()
	if len(scores) >= 2 {
		if totalHidden*corpusHiddenScale > totalStable {
			fidelityScore = 0
			rigorScore = 0
			totalScore = 0
		}
		if (totalRefGaps-totalFoundGaps)*100 > max(totalRefGaps*maxCorpusMissGapPct, minCorpusGapFloor*100) {
			coverageScore = 0
			rigorScore = 0
			totalScore = 0
		}
	}
	return metric{
		Bin:         bin,
		Rigor:       rigorScore,
		D:           score.Geometric(Detection, detectNodes...).Score(),
		C:           coverageScore,
		R:           -1,
		F:           fidelityScore,
		S:           score.Geometric(Speed, speedNodes...).Score(),
		T:           seconds,
		M:           totalScore,
		Unknown:     unknown,
		UnknownIn:   unknownIn,
		Contract:    broken,
		unknownKeys: unknownKeys,
	}
}

func splitContracts(contracts []string) (crowded, outsideAll []string) {
	for _, c := range contracts {
		if strings.HasSuffix(c, " mutants") {
			crowded = append(crowded, c)
		} else {
			outsideAll = append(outsideAll, c)
		}
	}
	return crowded, outsideAll
}
