// Package score composes [0, 1] desirability utilities into an inspectable tree.
// Leaf clamps raw utilities into [0, 1]. Combinators aggregate child signals
// without assuming domain rules, leaving veto versus compensation to the caller.
package score

import (
	"fmt"
	"math"
	"strings"
)

type Key string

func (k Key) String() string { return string(k) }

type Operator func(key Key, children ...Node) Node

// Weighted pairs a child node with its relative weight at a weighted combinator.
type Weighted struct {
	Node   Node
	Weight float64
}

type WeightedOperator func(key Key, children ...Weighted) Node

// Weight pairs a node with a relative weight for weighted mean combinators.
func Weight(node Node, weight float64) Weighted {
	return Weighted{Node: node, Weight: weight}
}

// Node is an evaluated [0, 1] utility node in a score tree. The zero value scores 0.
type Node struct {
	e *entry
}

type entry struct {
	key      Key
	score    float64
	children []entry
}

func (n Node) Name() string {
	if n.e == nil {
		return ""
	}
	return string(n.e.key)
}

func (n Node) Score() float64 {
	if n.e == nil {
		return 0
	}
	return n.e.score
}

func (n Node) At(key Key) Node {
	if n.e == nil {
		return Node{}
	}
	return Node{e: n.e.find(key)}
}

// String formats the score subtree with two-space indentation per level.
func (n Node) String() string {
	if n.e == nil {
		return ""
	}
	var b strings.Builder
	n.e.write(&b, "")
	return b.String()
}

// Leaf constructs an atomic [0, 1] node, clamping out-of-range scores and mapping NaN to 0.
func Leaf(key Key, score float64) Node {
	return Node{e: &entry{key: key, score: clamp01(score)}}
}

// Product multiplies child utilities for cumulative survival where 1 is neutral and 0 absorbs.
func Product(key Key, children ...Node) Node {
	if len(children) == 0 {
		return branch(key, 0, nil)
	}
	product := 1.0
	for _, child := range children {
		product *= child.Score()
	}
	return branch(key, clamp01(product), children)
}

// ProbOr combines independent channels as 1 - prod(1 - x), the De Morgan dual of Product.
func ProbOr(key Key, children ...Node) Node {
	return Dual(Product)(key, children...)
}

// Min selects the weakest child with zero compensation.
func Min(key Key, children ...Node) Node {
	return Power(math.Inf(-1))(key, children...)
}

// Max selects the strongest child, the De Morgan dual of Min.
func Max(key Key, children ...Node) Node {
	return Dual(Min)(key, children...)
}

// Harmonic computes the equal-weight harmonic mean (p = -1) for bottleneck pairs.
func Harmonic(key Key, children ...Node) Node {
	return Power(-1)(key, children...)
}

// CoHarmonic computes 1 - Harmonic(1 - x), the De Morgan dual of Harmonic.
func CoHarmonic(key Key, children ...Node) Node {
	return Dual(Harmonic)(key, children...)
}

// Geometric computes the equal-weight geometric mean (p = 0) for proportional trade-offs.
func Geometric(key Key, children ...Node) Node {
	return Power(0)(key, children...)
}

// CoGeometric computes 1 - Geometric(1 - x), the De Morgan dual of Geometric.
func CoGeometric(key Key, children ...Node) Node {
	return Dual(Geometric)(key, children...)
}

// Arithmetic computes the equal-weight arithmetic mean (p = 1) for additive substitution.
func Arithmetic(key Key, children ...Node) Node {
	return Power(1)(key, children...)
}

// Power returns the equal-weight generalized mean combinator of order p across [-Inf, +Inf].
// Orders p <= 0 propagate 0 as a veto. Orders p > 0 allow positive siblings to compensate 0.
func Power(p float64) Operator {
	weighted := WeightedPower(p)
	return func(key Key, children ...Node) Node {
		return weighted(key, uniform(children)...)
	}
}

// Dual returns the De Morgan dual operator 1 - operator(1 - x), keeping original child nodes in the tree.
func Dual(operator Operator) Operator {
	return func(key Key, children ...Node) Node {
		if len(children) == 0 {
			return branch(key, 0, nil)
		}
		defects := make([]Node, len(children))
		for i, child := range children {
			defects[i] = Leaf(Key(child.Name()), 1-child.Score())
		}
		score := clamp01(1 - operator(key, defects...).Score())
		return branch(key, score, children)
	}
}

// WeightedHarmonic computes the weighted harmonic mean (p = -1) with positive weights normalized to 1.
func WeightedHarmonic(key Key, children ...Weighted) Node {
	return WeightedPower(-1)(key, children...)
}

// WeightedCoHarmonic computes the De Morgan dual of WeightedHarmonic.
func WeightedCoHarmonic(key Key, children ...Weighted) Node {
	return WeightedDual(WeightedHarmonic)(key, children...)
}

// WeightedGeometric computes the weighted geometric mean (p = 0) with positive weights normalized to 1.
func WeightedGeometric(key Key, children ...Weighted) Node {
	return WeightedPower(0)(key, children...)
}

// WeightedCoGeometric computes the De Morgan dual of WeightedGeometric.
func WeightedCoGeometric(key Key, children ...Weighted) Node {
	return WeightedDual(WeightedGeometric)(key, children...)
}

// WeightedArithmetic computes the weighted arithmetic mean (p = 1) with positive weights normalized to 1.
func WeightedArithmetic(key Key, children ...Weighted) Node {
	return WeightedPower(1)(key, children...)
}

// WeightedPower returns the weighted generalized mean combinator of order p across [-Inf, +Inf].
// Positive finite weights are normalized to sum to 1. Non-positive or non-finite weights become 0.
func WeightedPower(p float64) WeightedOperator {
	return func(key Key, children ...Weighted) Node {
		nodes := unwrapNodes(children)
		terms := activeTerms(children)
		if len(terms) == 0 {
			return branch(key, 0, nodes)
		}
		if math.IsInf(p, -1) {
			return branch(key, minTerm(terms), nodes)
		}
		if math.IsInf(p, 1) {
			return branch(key, maxTerm(terms), nodes)
		}
		if p == 0 {
			return branch(key, geometricTerms(terms), nodes)
		}
		return branch(key, powerTerms(terms, p), nodes)
	}
}

// WeightedDual returns the De Morgan dual of a weighted operator, keeping original child nodes in the tree.
func WeightedDual(operator WeightedOperator) WeightedOperator {
	return func(key Key, children ...Weighted) Node {
		nodes := unwrapNodes(children)
		if len(activeTerms(children)) == 0 {
			return branch(key, 0, nodes)
		}
		defects := make([]Weighted, len(children))
		for i, child := range children {
			defects[i] = Weighted{
				Node:   Leaf(Key(child.Node.Name()), 1-child.Node.Score()),
				Weight: child.Weight,
			}
		}
		score := clamp01(1 - operator(key, defects...).Score())
		return branch(key, score, nodes)
	}
}

type term struct {
	score  float64
	weight float64
}

func uniform(children []Node) []Weighted {
	weighted := make([]Weighted, len(children))
	for i, child := range children {
		weighted[i] = Weighted{Node: child, Weight: 1}
	}
	return weighted
}

func unwrapNodes(children []Weighted) []Node {
	nodes := make([]Node, len(children))
	for i, child := range children {
		nodes[i] = child.Node
	}
	return nodes
}

func activeTerms(children []Weighted) []term {
	var total float64
	var terms []term
	for _, child := range children {
		if child.Weight > 0 && !math.IsInf(child.Weight, 1) {
			total += child.Weight
			terms = append(terms, term{score: child.Node.Score(), weight: child.Weight})
		}
	}
	for i := range terms {
		terms[i].weight /= total
	}
	return terms
}

func minTerm(terms []term) float64 {
	lowest := terms[0].score
	for _, t := range terms[1:] {
		lowest = min(lowest, t.score)
	}
	return lowest
}

func maxTerm(terms []term) float64 {
	highest := terms[0].score
	for _, t := range terms[1:] {
		highest = max(highest, t.score)
	}
	return highest
}

func geometricTerms(terms []term) float64 {
	var logSum float64
	for _, t := range terms {
		logSum += t.weight * math.Log(t.score)
	}
	return clamp01(math.Exp(logSum))
}

func powerTerms(terms []term, p float64) float64 {
	anchor := maxTerm(terms)
	if p < 0 { //alel:ignore p is non-zero after WeightedPower handles p == 0
		anchor = minTerm(terms)
	}
	// Scaling by anchor keeps score/anchor <= 1 for p > 0 and >= 1 for p < 0, preventing overflow.
	var delta float64
	for _, t := range terms {
		delta += t.weight * math.Expm1(p*math.Log(t.score/anchor))
	}
	return clamp01(anchor * math.Exp(math.Log1p(delta)/p))
}

func branch(key Key, score float64, children []Node) Node {
	var entries []entry
	for _, child := range children {
		if child.e != nil {
			entries = append(entries, *child.e)
		}
	}
	return Node{e: &entry{key: key, score: score, children: entries}}
}

func (e *entry) find(key Key) *entry {
	if e.key == key {
		return e
	}
	for i := range e.children {
		if found := e.children[i].find(key); found != nil {
			return found
		}
	}
	return nil
}

func (e *entry) write(out *strings.Builder, indent string) {
	fmt.Fprintf(out, "%s%s: %.4f\n", indent, e.key, e.score)
	next := indent + "  "
	for i := range e.children {
		e.children[i].write(out, next)
	}
}

func clamp01(score float64) float64 {
	if math.IsNaN(score) || score <= 0 {
		return 0
	}
	return min(score, 1)
}
