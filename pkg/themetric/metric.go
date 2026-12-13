// Package themetric scores an alel run with a composable Metric Tree (Run -> Metric).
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
	maxHiddenPct      = 3
	maxUnknownPct     = 5
	maxMissGapPct     = 25
	maxErrorBudgetPct = 20
	minGapFloorLines  = 2
	minUnknownFloor   = 1

	maxSlowdown          = 2.5
	slowdownFloorSeconds = 1.0

	// Standalone runs use 30s as the 0.50 midpoint when BaseWallSeconds is 0.
	speedMidSeconds = 30.0

	// Branch exponents set paired elasticities at r=1 to e_Rigor=0.80 and e_T=-0.10.
	weightRigor    = 0.80
	weightSpeed    = 0.20
	weightCoverage = 0.30
)

// Key identifies a node in the metric tree at compile time.
type Key struct{ name string }

func (k Key) String() string { return k.name }

var (
	M         = Key{"M"}
	Rigor     = Key{"Rigor"}
	Detection = Key{"Detection"}
	Coverage  = Key{"Coverage"}
	Fidelity  = Key{"Fidelity"}
	Hidden    = Key{"Hidden"}
	Unknown   = Key{"Unknown"}
	False     = Key{"False"}
	Build     = Key{"Build"}
	Timeout   = Key{"Timeout"}
	Speed     = Key{"Speed"}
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

// Metric is an evaluated [0, 1] node in the metric tree. The zero value scores 0.
type Metric struct{ n node }

func (m Metric) get() node {
	if m.n == nil {
		return leaf{}
	}
	return m.n
}

func (m Metric) Name() string    { return m.get().key().name }
func (m Metric) Score() float64  { return m.get().score() }
func (m Metric) At(k Key) Metric { return Metric{m.get().find(k)} }

// String formats the metric subtree with two-space indentation per level.
func (m Metric) String() string {
	if m.n == nil {
		return ""
	}
	var b strings.Builder
	m.n.write(&b, "")
	return b.String()
}

type node interface {
	key() Key
	score() float64
	find(Key) node
	write(*strings.Builder, string)
}

type leaf struct {
	k Key
	s float64
}

func (l leaf) key() Key       { return l.k }
func (l leaf) score() float64 { return l.s }

func (l leaf) find(k Key) node {
	if l.k == k {
		return l
	}
	return nil
}

func (l leaf) write(out *strings.Builder, indent string) {
	fmt.Fprintf(out, "%s%s: %.4f\n", indent, l.k.name, l.s)
}

type branch struct {
	k        Key
	s        float64
	children []node
}

func (b branch) key() Key       { return b.k }
func (b branch) score() float64 { return b.s }

func (b branch) find(k Key) node {
	if b.k == k {
		return b
	}
	for _, child := range b.children {
		if found := child.find(k); found != nil {
			return found
		}
	}
	return nil
}

func (b branch) write(out *strings.Builder, indent string) {
	fmt.Fprintf(out, "%s%s: %.4f\n", indent, b.k.name, b.s)
	next := indent + "  "
	for _, child := range b.children {
		child.write(out, next)
	}
}

// Evaluate scores a Run through the Metric Tree.
func Evaluate(run Run) Metric {
	rigorNode := rigor(run)
	speedNode := speed(run)
	return Metric{branch{
		k: M,
		s: geometric(
			weighted{rigorNode.score(), weightRigor},
			weighted{speedNode.score(), weightSpeed},
		),
		children: []node{rigorNode, speedNode},
	}}
}

func rigor(run Run) node {
	detectionNode := detection(run)
	coverageNode := coverage(run)
	fidelityNode := fidelity(run)
	return branch{
		k:        Rigor,
		s:        harmonic(detectionNode.score(), fidelityNode.score()) * math.Pow(coverageNode.score(), weightCoverage),
		children: []node{detectionNode, coverageNode, fidelityNode},
	}
}

func detection(run Run) node {
	if len(run.Crowded) > 0 || math.IsNaN(run.D) {
		return leaf{k: Detection}
	}
	return leaf{k: Detection, s: min(max(run.D, 0), 1)}
}

func coverage(run Run) node {
	if len(run.OutsideAll) > 0 {
		return leaf{k: Coverage}
	}
	if run.RefGaps <= 0 {
		return leaf{k: Coverage, s: 1}
	}
	found := min(max(run.FoundGaps, 0), run.RefGaps)
	missed := run.RefGaps - found
	if found == 0 || missed*100 > max(run.RefGaps*maxMissGapPct, minGapFloorLines*100) {
		return leaf{k: Coverage}
	}
	return leaf{
		k: Coverage,
		s: float64(found+minGapFloorLines) / float64(run.RefGaps+minGapFloorLines),
	}
}

func fidelity(run Run) node {
	if run.RefStable <= 0 {
		return branch{
			k: Fidelity,
			children: []node{
				leaf{k: Hidden},
				leaf{k: Unknown},
				leaf{k: False},
				leaf{k: Build},
				leaf{k: Timeout},
			},
		}
	}
	stable := run.RefStable
	hiddenCount := max(run.Hidden, 0)
	unknownCount := max(run.Unknown, 0)
	falseCount := max(run.False, 0)
	buildCount := max(run.Build, 0)
	timeoutCount := max(run.Timeout, 0)

	hiddenNode := hidden(hiddenCount, stable)
	unknownNode := unknown(unknownCount, stable)
	falseNode := leaf{k: False, s: errorUtility(falseCount, stable, weightFalse)}
	buildNode := leaf{k: Build, s: errorUtility(buildCount, stable, weightBuild)}
	timeoutNode := leaf{k: Timeout, s: errorUtility(timeoutCount, stable, weightTimeout)}

	score := hiddenNode.score() * unknownNode.score() * falseNode.score() * buildNode.score() * timeoutNode.score()
	weightedErrors := weightHidden*float64(hiddenCount) +
		weightFalse*float64(falseCount) +
		weightTimeout*float64(timeoutCount) +
		weightBuild*float64(buildCount) +
		weightUnknown*float64(unknownCount)
	if weightedErrors > weightFalse && weightedErrors*100 > float64(stable*maxErrorBudgetPct) {
		score = 0
	}
	return branch{
		k:        Fidelity,
		s:        score,
		children: []node{hiddenNode, unknownNode, falseNode, buildNode, timeoutNode},
	}
}

func hidden(count, stable int) node {
	if count*100 > stable*maxHiddenPct {
		return leaf{k: Hidden}
	}
	return leaf{k: Hidden, s: errorUtility(count, stable, weightHidden)}
}

func unknown(count, stable int) node {
	if count*100 > max(stable*maxUnknownPct, minUnknownFloor*100) {
		return leaf{k: Unknown}
	}
	return leaf{k: Unknown, s: errorUtility(count, stable, weightUnknown)}
}

func speed(run Run) node {
	if invalidSeconds(run.WallSeconds) || invalidSeconds(run.BaseWallSeconds) {
		return leaf{k: Speed}
	}
	if run.BaseWallSeconds >= slowdownFloorSeconds && run.WallSeconds > maxSlowdown*run.BaseWallSeconds {
		return leaf{k: Speed}
	}
	midpoint := speedMidSeconds
	if run.BaseWallSeconds > 0 {
		midpoint = run.BaseWallSeconds
	}
	return leaf{k: Speed, s: 1 / (1 + run.WallSeconds/midpoint)}
}

func errorUtility(count, stable int, weight float64) float64 {
	return math.Exp(-weight * float64(count) / float64(stable))
}

func invalidSeconds(seconds float64) bool {
	return math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0
}

type weighted struct {
	score  float64
	weight float64
}

func geometric(terms ...weighted) float64 {
	product := 1.0
	for _, term := range terms {
		product *= math.Pow(term.score, term.weight)
	}
	return product
}

func harmonic(a, b float64) float64 {
	sum := a + b
	if sum == 0 {
		return 0
	}
	return 2 * a * b / sum
}
