package main

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"path"
	"slices"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/adequacy"
	"github.com/ibrhmkoz/alel/pkg/matrix"
	"github.com/ibrhmkoz/alel/pkg/themetric"
)

// Weights of verdict errors by what each costs a developer. A hidden gap is a
// test never written. A false gap is an afternoon spent on a mutant some test
// already kills. A kill read as a timeout is only a noisy report.
const (
	wHidden  = 5
	wFalse   = 2
	wTimeout = 0.5
	wBuild   = 2
)

type verdict struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Col      int    `json:"col"`
	Operator string `json:"operator"`
	Original string `json:"original"`
	Mutated  string `json:"mutated"`
	Verdict  string `json:"verdict"`
}

func key(dir, file string, line, col int, op, original, mutated string) string {
	return fmt.Sprintf("%s %s:%d:%d %s %q→%q", path.Join("/", dir), file, line, col, op, original, mutated)
}

// reference is one repository's exhaustive kill matrix, the ground truth for
// scoring.
type reference struct {
	keys        map[string]int // key → index into compiled
	stable      map[int]bool   // compiled index → two exhaustive runs agree
	verdict     []matrix.Verdict
	sites       []site
	stableLines int
	gapLines    map[site]bool
	matrix      *adequacy.Matrix
}

func newReference(module string, m, rerun *matrix.Matrix) *reference {
	ref := &reference{
		keys:     map[string]int{},
		stable:   map[int]bool{},
		gapLines: map[site]bool{},
	}
	refKey := func(mu matrix.Mutant) string {
		return key(strings.TrimPrefix(mu.Pkg, module), mu.File, mu.Line, mu.Col, mu.Operator, mu.Original, mu.Mutated)
	}
	vs := m.Verdicts()
	again := map[string]matrix.Verdict{}
	if rerun != nil {
		rv := rerun.Verdicts()
		for _, mu := range rerun.Mutants {
			again[refKey(mu)] = rv[mu.ID]
		}
	}
	// Tests out of the matrix have no results. Their columns stay empty.
	testIndex := map[int]int{}
	for i, t := range m.Tests {
		testIndex[t.ID] = i
	}
	index := map[int]int{}
	var compiledKeys []string
	nonGapSite := map[site]bool{}
	for _, mu := range m.Mutants {
		if !mu.Compiled {
			continue
		}
		i := len(ref.verdict)
		index[mu.ID] = i
		k := refKey(mu)
		compiledKeys = append(compiledKeys, k)
		if _, dup := ref.keys[k]; dup {
			ref.keys[k] = -1 // ambiguous: score neither
		} else {
			ref.keys[k] = i
		}
		ref.verdict = append(ref.verdict, vs[mu.ID])
		dir := strings.TrimPrefix(mu.Pkg, module)
		st := site{path.Join("/", dir, mu.File)[1:], mu.Line}
		ref.sites = append(ref.sites, st)
		if class(vs[mu.ID]) != gap {
			nonGapSite[st] = true
		}
		v, ok := again[k]
		ref.stable[i] = rerun == nil || ok && class(v) == class(vs[mu.ID])
	}
	stableSites := map[site]bool{}
	for i, k := range compiledKeys {
		if !ref.stable[i] || ref.keys[k] < 0 {
			continue
		}
		st := ref.sites[i]
		stableSites[st] = true
		if !nonGapSite[st] {
			ref.gapLines[st] = true
		}
	}
	ref.stableLines = len(stableSites)
	kills := make([]adequacy.Set, len(ref.verdict))
	// A matrix holds results only for built mutants and tests in it.
	for _, r := range m.Results {
		if r.Status == matrix.Killed {
			kills[index[r.MutantID]] = kills[index[r.MutantID]].With(testIndex[r.TestID])
		}
	}
	ref.matrix = adequacy.New(len(testIndex), kills)
	return ref
}

// toolKey is a reported mutant's key. mutant -json gives files relative to the
// module root.
func toolKey(v verdict) string {
	return key(path.Dir(v.File), path.Base(v.File), v.Line, v.Col, v.Operator, v.Original, v.Mutated)
}

type kind int

const (
	unknown kind = iota
	noBuild
	dead // killed
	hung // timed out: no gap, but no kill either
	gap  // survived or not covered: write a test
)

func class(v matrix.Verdict) kind {
	return map[matrix.Verdict]kind{
		matrix.VerdictSurvived:   gap,
		matrix.VerdictNotCovered: gap,
		matrix.VerdictKilled:     dead,
		matrix.VerdictTimeout:    hung,
		matrix.VerdictNoBuild:    noBuild,
	}[v]
}

type score struct {
	Bin       string  `json:"bin"`
	Repo      string  `json:"repo"`
	Reported  int     `json:"reported"`
	Unknown   int     `json:"unknown"` // reported mutants the reference lacks
	D         float64 `json:"d"`
	Stable    int     `json:"stable"`
	RefStable int     `json:"ref_stable"`
	RefGaps   int     `json:"ref_gaps"`
	FoundGaps int     `json:"found_gaps"`
	Hidden    int     `json:"hidden"`
	False     int     `json:"false"`
	Timeout   int     `json:"timeout"`
	Build     int     `json:"build"`
	// Contract lists the contracts the run broke (contract.go).
	Contract    []string `json:"contract,omitempty"`
	unknownKeys []string
	wall        float64
	baseWall    float64
}

// counter returns the error count that got adds to when the reference says
// want, or nil if got is right. The reference holds built mutants only. Any
// non-gap verdict on a reference gap hides that gap from the developer.
func (s *score) counter(want, got kind) *int {
	return map[[2]kind]*int{
		{gap, unknown}: &s.Hidden, {gap, noBuild}: &s.Hidden, {gap, dead}: &s.Hidden, {gap, hung}: &s.Hidden,
		{dead, unknown}: &s.Hidden, {dead, noBuild}: &s.Build, {dead, hung}: &s.Timeout, {dead, gap}: &s.False,
		{hung, unknown}: &s.Hidden, {hung, noBuild}: &s.Build, {hung, gap}: &s.False,
	}[[2]kind{want, got}]
}

func (s score) worse(t score) bool {
	if len(s.Contract) != len(t.Contract) {
		return len(s.Contract) > len(t.Contract)
	}
	if s.FoundGaps != t.FoundGaps {
		return s.FoundGaps < t.FoundGaps
	}
	return s.errors() > t.errors() || s.errors() == t.errors() && s.D < t.D
}

func (s score) errors() float64 {
	return wHidden*float64(s.Hidden) + wFalse*float64(s.False) + wTimeout*float64(s.Timeout) + wBuild*float64(s.Build)
}

// grade scores a run's verdicts against ref. Only mutants reported as killed
// enter D (Kurtz et al., FSE 2016). Errors count where two exhaustive runs
// agreed against ref's fixed stable-line denominator.
func (ref *reference) grade(repo string, vs []verdict, seeds int) score {
	s := score{
		Repo:      repo,
		Reported:  len(vs),
		RefStable: ref.stableLines,
		RefGaps:   len(ref.gapLines),
		Contract:  crowded(vs),
	}
	var picks []int
	seen := map[int]bool{}
	seenGap := map[site]bool{}
	for _, v := range vs {
		tk := toolKey(v)
		i, ok := ref.keys[tk]
		if !ok || i < 0 || seen[i] {
			s.Unknown++
			s.unknownKeys = append(s.unknownKeys, repo+" "+tk)
			continue
		}
		seen[i] = true
		got := class(matrix.Verdict(v.Verdict))
		if got == dead {
			picks = append(picks, i)
		}
		if got == gap && ref.gapLines[ref.sites[i]] && !seenGap[ref.sites[i]] {
			seenGap[ref.sites[i]] = true
			s.FoundGaps++
		}
		if !ref.stable[i] {
			continue
		}
		s.Stable++
		if c := s.counter(class(ref.verdict[i]), got); c != nil {
			*c++
		}
	}
	slices.Sort(picks)
	for seed := range uint64(seeds) {
		s.D += ref.matrix.Simulate(picks, 200, rand.New(rand.NewPCG(seed+1, 0))).Score
	}
	s.D /= float64(seeds)
	return s
}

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

// combine evaluates each repository with pkg/themetric and aggregates the
// corpus with geometric means and pooled hidden-gap and gap-coverage limits.
func combine(bin string, scores []score, seconds float64) metric {
	unknown := 0
	unknownIn := map[string]int{}
	unknownKeys := map[string]bool{}
	var (
		broken         []string
		rigorScores    = make([]float64, 0, len(scores))
		detectScores   = make([]float64, 0, len(scores))
		coverageScores = make([]float64, 0, len(scores))
		fidelityScores = make([]float64, 0, len(scores))
		speedScores    = make([]float64, 0, len(scores))
		totalScores    = make([]float64, 0, len(scores))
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
		evaluated := themetric.Evaluate(themetric.Run{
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
		rigorScores = append(rigorScores, evaluated.At(themetric.Rigor).Score())
		detectScores = append(detectScores, evaluated.At(themetric.Detection).Score())
		coverageScores = append(coverageScores, evaluated.At(themetric.Coverage).Score())
		fidelityScores = append(fidelityScores, evaluated.At(themetric.Fidelity).Score())
		speedScores = append(speedScores, evaluated.At(themetric.Speed).Score())
		totalScores = append(totalScores, evaluated.Score())

		totalStable += max(stable, 0)
		totalHidden += max(s.Hidden, 0)
		refGaps := max(s.RefGaps, 0)
		totalRefGaps += refGaps
		totalFoundGaps += min(max(s.FoundGaps, 0), refGaps)
	}
	rigorScore := geomean(rigorScores)
	coverageScore := geomean(coverageScores)
	fidelityScore := geomean(fidelityScores)
	totalScore := geomean(totalScores)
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
		D:           geomean(detectScores),
		C:           coverageScore,
		R:           -1,
		F:           fidelityScore,
		S:           geomean(speedScores),
		T:           seconds,
		M:           totalScore,
		Unknown:     unknown,
		UnknownIn:   unknownIn,
		Contract:    broken,
		unknownKeys: unknownKeys,
	}
}

func geomean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	var logSum float64
	for _, value := range values {
		logSum += math.Log(value)
	}
	return math.Exp(logSum / float64(len(values)))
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
