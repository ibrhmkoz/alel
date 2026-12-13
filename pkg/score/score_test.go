package score_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/score"
)

func TestLeafAndZeroValue(t *testing.T) {
	var zero score.Node
	if zero.Score() != 0 || zero.Name() != "" || zero.String() != "" || zero.At("Speed").Score() != 0 {
		t.Fatalf("zero Node must return empty values, got score=%v name=%q str=%q", zero.Score(), zero.Name(), zero.String())
	}

	const speedKey score.Key = "Speed"
	if speedKey.String() != "Speed" {
		t.Fatalf("Key.String() = %q, want Speed", speedKey.String())
	}

	cases := []struct {
		raw  float64
		want float64
	}{
		{math.NaN(), 0},
		{math.Inf(-1), 0},
		{-0.25, 0},
		{math.Copysign(0, -1), 0},
		{0, 0},
		{0.625, 0.625},
		{1, 1},
		{1.4, 1},
		{math.Inf(1), 1},
	}
	for _, tc := range cases {
		leaf := score.Leaf(speedKey, tc.raw)
		if leaf.Score() != tc.want || math.Signbit(leaf.Score()) {
			t.Errorf("Leaf(%v).Score() = %v (signbit=%v), want %v", tc.raw, leaf.Score(), math.Signbit(leaf.Score()), tc.want)
		}
	}

	speed := score.Leaf(speedKey, 0.5)
	if speed.Name() != "Speed" || speed.At(speedKey).Score() != 0.5 || speed.At("Missing").Score() != 0 {
		t.Fatalf("unexpected leaf lookup on %v", speed)
	}
	assert.Prints(t, speed, `
		Speed: 0.5000
	`)
}

func TestPowerMeanSpectrum(t *testing.T) {
	high := score.Leaf("High", 0.90)
	low := score.Leaf("Low", 0.40)

	minNode := score.Min("Min", high, low)
	harmNode := score.Harmonic("Harmonic", high, low)
	geomNode := score.Geometric("Geometric", high, low)
	arithNode := score.Arithmetic("Arithmetic", high, low)
	quadNode := score.Power(2)("Quadratic", high, low)
	maxNode := score.Max("Max", high, low)

	if math.Abs(minNode.Score()-0.40) > 1e-12 {
		t.Errorf("Min = %.6f, want 0.40", minNode.Score())
	}
	if math.Abs(harmNode.Score()-2*0.90*0.40/1.30) > 1e-12 {
		t.Errorf("Harmonic = %.6f, want %.6f", harmNode.Score(), 2*0.90*0.40/1.30)
	}
	if math.Abs(geomNode.Score()-0.60) > 1e-12 {
		t.Errorf("Geometric = %.6f, want 0.60", geomNode.Score())
	}
	if math.Abs(arithNode.Score()-0.65) > 1e-12 {
		t.Errorf("Arithmetic = %.6f, want 0.65", arithNode.Score())
	}
	if math.Abs(quadNode.Score()-math.Sqrt((0.81+0.16)/2)) > 1e-12 {
		t.Errorf("Power(2) = %.6f, want %.6f", quadNode.Score(), math.Sqrt((0.81+0.16)/2))
	}
	if math.Abs(maxNode.Score()-0.90) > 1e-12 {
		t.Errorf("Max = %.6f, want 0.90", maxNode.Score())
	}

	// Zero-veto on p <= 0 vs compensation on p > 0.
	failed := score.Leaf("Failed", 0.00)
	if score.Min("M", high, failed).Score() != 0 {
		t.Error("Min must zero when a child is 0")
	}
	if score.Harmonic("M", high, failed).Score() != 0 {
		t.Error("Harmonic must zero when a child is 0")
	}
	if score.Geometric("M", high, failed).Score() != 0 {
		t.Error("Geometric must zero when a child is 0")
	}
	if score.Power(-0.5)("M", high, failed).Score() != 0 {
		t.Error("Power(-0.5) must zero when a child is 0")
	}
	if got := score.Power(0.5)("M", high, failed).Score(); math.Abs(got-0.225) > 1e-12 {
		t.Errorf("Power(0.5) on (0.90, 0.00) = %.6f, want 0.225", got)
	}
	if got := score.Arithmetic("M", high, failed).Score(); math.Abs(got-0.45) > 1e-12 {
		t.Errorf("Arithmetic on (0.90, 0.00) = %.6f, want 0.45", got)
	}
	if got := score.Max("M", high, failed).Score(); math.Abs(got-0.90) > 1e-12 {
		t.Errorf("Max on (0.90, 0.00) = %.6f, want 0.90", got)
	}
	if got := score.Power(2)("M", failed, failed).Score(); got != 0 {
		t.Errorf("Power(2) on (0, 0) = %.6f, want 0", got)
	}

	// Power anchors and extreme exponents must match named limits without overflow.
	if math.Abs(score.Power(math.Inf(-1))("P", high, low).Score()-minNode.Score()) > 1e-12 {
		t.Error("Power(-Inf) must equal Min")
	}
	if math.Abs(score.Power(-1)("P", high, low).Score()-harmNode.Score()) > 1e-12 {
		t.Error("Power(-1) must equal Harmonic")
	}
	if math.Abs(score.Power(0)("P", high, low).Score()-geomNode.Score()) > 1e-12 {
		t.Error("Power(0) must equal Geometric")
	}
	if math.Abs(score.Power(1e-12)("P", high, low).Score()-geomNode.Score()) > 1e-9 {
		t.Error("Power(1e-12) must converge to Geometric")
	}
	if math.Abs(score.Power(-1e-12)("P", high, low).Score()-geomNode.Score()) > 1e-9 {
		t.Error("Power(-1e-12) must converge to Geometric")
	}
	if math.Abs(score.Power(1)("P", high, low).Score()-arithNode.Score()) > 1e-12 {
		t.Error("Power(1) must equal Arithmetic")
	}
	if math.Abs(score.Power(math.Inf(1))("P", high, low).Score()-maxNode.Score()) > 1e-12 {
		t.Error("Power(+Inf) must equal Max")
	}
	if score.Power(math.NaN())("P", high, low).Score() != 0 {
		t.Error("Power(NaN) must fail closed to 0")
	}
	if got := score.Power(-10000)("P", high, low).Score(); math.IsNaN(got) || math.Abs(got-0.40) > 1e-3 {
		t.Errorf("Power(-10000) = %v, want ~0.40 without overflow", got)
	}
	if got := score.Power(10000)("P", high, low).Score(); math.IsNaN(got) || math.Abs(got-0.90) > 1e-3 {
		t.Errorf("Power(10000) = %v, want ~0.90 without underflow", got)
	}
}

func TestWeightedCombinators(t *testing.T) {
	rigor := score.Leaf("Rigor", 0.90)
	speed := score.Leaf("Speed", 0.50)

	// Unnormalized 4:1 must match normalized 0.80:0.20 across all weighted means.
	weightedOps := []score.WeightedOperator{
		score.WeightedHarmonic,
		score.WeightedGeometric,
		score.WeightedArithmetic,
		score.WeightedCoHarmonic,
		score.WeightedCoGeometric,
		score.WeightedPower(2),
		score.WeightedDual(score.WeightedPower(2)),
	}
	for i, op := range weightedOps {
		a := op("M", score.Weight(rigor, 4), score.Weight(speed, 1)).Score()
		b := op("M", score.Weight(rigor, 0.80), score.Weight(speed, 0.20)).Score()
		if math.Abs(a-b) > 1e-12 {
			t.Errorf("weightedOp[%d] normalization mismatch: %.12f vs %.12f", i, a, b)
		}
	}

	wantGeom := math.Pow(0.90, 0.80) * math.Pow(0.50, 0.20)
	tree := score.WeightedGeometric("M", score.Weight(rigor, 4), score.Weight(speed, 1))
	if math.Abs(tree.Score()-wantGeom) > 1e-12 {
		t.Errorf("WeightedGeometric = %.6f, want %.6f", tree.Score(), wantGeom)
	}

	// Non-positive and non-finite weights drop out cleanly even if their child score is 0.
	dead := score.Leaf("Dead", 0)
	for _, badWeight := range []float64{0, -2, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if got := score.WeightedGeometric("G", score.Weight(rigor, 1), score.Weight(dead, badWeight)).Score(); math.Abs(got-0.90) > 1e-12 {
			t.Errorf("WeightedGeometric with bad weight %v = %.6f, want 0.90", badWeight, got)
		}
		if got := score.WeightedPower(math.Inf(-1))("Min", score.Weight(rigor, 1), score.Weight(dead, badWeight)).Score(); math.Abs(got-0.90) > 1e-12 {
			t.Errorf("WeightedPower(-Inf) with bad weight %v = %.6f, want 0.90", badWeight, got)
		}
		if got := score.WeightedPower(math.Inf(1))("Max", score.Weight(speed, 1), score.Weight(rigor, badWeight)).Score(); math.Abs(got-0.50) > 1e-12 {
			t.Errorf("WeightedPower(+Inf) with bad weight %v = %.6f, want 0.50", badWeight, got)
		}
	}

	// Empty inputs or all-zero weights score 0 across every unweighted and weighted combinator.
	unweightedOps := []score.Operator{
		score.Product,
		score.ProbOr,
		score.Min,
		score.Max,
		score.Harmonic,
		score.CoHarmonic,
		score.Geometric,
		score.CoGeometric,
		score.Arithmetic,
		score.Power(2),
		score.Dual(score.Power(2)),
	}
	for i, op := range unweightedOps {
		if got := op("Empty").Score(); got != 0 {
			t.Errorf("unweightedOp[%d] on empty children = %v, want 0", i, got)
		}
	}
	for i, op := range weightedOps {
		if got := op("Empty").Score(); got != 0 {
			t.Errorf("weightedOp[%d] on empty children = %v, want 0", i, got)
		}
		if got := op("ZeroWeight", score.Weight(rigor, 0), score.Weight(speed, -1)).Score(); got != 0 {
			t.Errorf("weightedOp[%d] on all-zero weights = %v, want 0", i, got)
		}
	}
}

func TestProductAndProbOr(t *testing.T) {
	a := score.Leaf("StaticAnalysis", 0.80)
	b := score.Leaf("Fuzzing", 0.80)
	one := score.Leaf("Clean", 1.00)
	zero := score.Leaf("Broken", 0.00)

	prod := score.Product("Survival", a, b, one)
	if math.Abs(prod.Score()-0.64) > 1e-12 {
		t.Errorf("Product(0.8, 0.8, 1.0) = %.6f, want 0.64", prod.Score())
	}
	if score.Product("Survival", a, zero).Score() != 0 {
		t.Error("Product with 0 must score 0")
	}

	union := score.ProbOr("Defense", a, b, zero)
	if math.Abs(union.Score()-0.96) > 1e-12 {
		t.Errorf("ProbOr(0.8, 0.8, 0.0) = %.6f, want 0.96", union.Score())
	}
	if score.ProbOr("Defense", a, one).Score() != 1 {
		t.Error("ProbOr with 1.0 must saturate to 1.0")
	}
}

func TestDeMorganDuality(t *testing.T) {
	vector := score.Leaf("Vector", 0.90)
	fullText := score.Leaf("FullText", 0.00)
	perfect := score.Leaf("Exact", 1.00)
	weak := score.Leaf("Fallback", 0.20)

	search := score.CoGeometric("Search", vector, fullText)
	want := 1 - math.Sqrt(0.10*1.00)
	if math.Abs(search.Score()-want) > 1e-12 {
		t.Errorf("CoGeometric(0.90, 0.00) = %.6f, want %.6f", search.Score(), want)
	}
	// Dual nodes must keep the original child utilities in the tree.
	assert.Prints(t, search, `
		Search: 0.6838
		  Vector: 0.9000
		  FullText: 0.0000
	`)

	if got := score.CoGeometric("Hit", perfect, weak).Score(); got != 1 {
		t.Errorf("CoGeometric(1.00, 0.20) = %.6f, want 1.0", got)
	}
	if got := score.CoGeometric("Idem", score.Leaf("A", 0.80), score.Leaf("B", 0.80)).Score(); math.Abs(got-0.80) > 1e-12 {
		t.Errorf("CoGeometric(0.80, 0.80) = %.6f, want 0.80", got)
	}

	coHarm := score.CoHarmonic("CoHarm", vector, fullText)
	wantCoHarm := 1 - (2 * 0.10 * 1.00 / 1.10)
	if math.Abs(coHarm.Score()-wantCoHarm) > 1e-12 {
		t.Errorf("CoHarmonic(0.90, 0.00) = %.6f, want %.6f", coHarm.Score(), wantCoHarm)
	}
	if got := score.CoHarmonic("Hit", perfect, weak).Score(); got != 1 {
		t.Errorf("CoHarmonic(1.00, 0.20) = %.6f, want 1.0", got)
	}
}

func TestTreeLookupAndFormatting(t *testing.T) {
	exact := score.Leaf("Exact", 0.00)
	semantic := score.Leaf("Semantic", 0.90)
	relevance := score.WeightedArithmetic(
		"Relevance",
		score.Weight(exact, 0.30),
		score.Weight(semantic, 0.70),
	)

	primary := score.Leaf("Primary", 0.00)
	replica := score.Leaf("Replica", 0.95)
	uptime := score.Max("Uptime", primary, replica)

	service := score.WeightedGeometric(
		"Service",
		score.Weight(relevance, 0.60),
		score.Weight(uptime, 0.40),
	)
	assert.Prints(t, service, `
		Service: 0.7425
		  Relevance: 0.6300
		    Exact: 0.0000
		    Semantic: 0.9000
		  Uptime: 0.9500
		    Primary: 0.0000
		    Replica: 0.9500
	`)
	assert.Prints(t, service.At("Relevance"), `
		Relevance: 0.6300
		  Exact: 0.0000
		  Semantic: 0.9000
	`)
	assert.Prints(t, service.At("Replica"), `
		Replica: 0.9500
	`)

	// A zero Node passed as a child contributes 0 without printing an unnamed line.
	withZero := score.Arithmetic("Partial", score.Node{}, score.Leaf("Present", 0.80))
	assert.Prints(t, withZero, `
		Partial: 0.4000
		  Present: 0.8000
	`)
}

func TestAlgebraicProperties(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 19))
	dualArithmetic := score.Dual(score.Arithmetic)
	doubleDualGeom := score.Dual(score.Dual(score.Geometric))
	weightedDualArithmetic := score.WeightedDual(score.WeightedArithmetic)
	weightedDoubleDualGeom := score.WeightedDual(score.WeightedDual(score.WeightedGeometric))

	for trial := range 300 {
		x := rng.Float64()
		y := rng.Float64()
		z := rng.Float64()
		w1 := 0.1 + rng.Float64()*5
		w2 := 0.1 + rng.Float64()*5
		w3 := 0.1 + rng.Float64()*5

		a := score.Leaf("A", x)
		b := score.Leaf("B", y)
		c := score.Leaf("C", z)

		// Equal weights preserve the full 9-operator ordering from Product to ProbOr.
		chain := []float64{
			score.Product("N", a, b, c).Score(),
			score.Min("N", a, b, c).Score(),
			score.Harmonic("N", a, b, c).Score(),
			score.Geometric("N", a, b, c).Score(),
			score.Arithmetic("N", a, b, c).Score(),
			score.CoGeometric("N", a, b, c).Score(),
			score.CoHarmonic("N", a, b, c).Score(),
			score.Max("N", a, b, c).Score(),
			score.ProbOr("N", a, b, c).Score(),
		}
		for i, score := range chain {
			if math.IsNaN(score) || score < 0 || score > 1 {
				t.Fatalf("trial %d op %d out of [0, 1]: %v", trial, i, score)
			}
			if i > 0 && chain[i-1] > score+1e-12 {
				t.Fatalf("trial %d ordering broken at %d: %.12f > %.12f", trial, i, chain[i-1], score)
			}
		}

		// Weighted ordering chain across the 7 power means and duals.
		wa := score.Weight(a, w1)
		wb := score.Weight(b, w2)
		wc := score.Weight(c, w3)
		wChain := []float64{
			score.WeightedPower(math.Inf(-1))("N", wa, wb, wc).Score(),
			score.WeightedHarmonic("N", wa, wb, wc).Score(),
			score.WeightedGeometric("N", wa, wb, wc).Score(),
			score.WeightedArithmetic("N", wa, wb, wc).Score(),
			score.WeightedCoGeometric("N", wa, wb, wc).Score(),
			score.WeightedCoHarmonic("N", wa, wb, wc).Score(),
			score.WeightedPower(math.Inf(1))("N", wa, wb, wc).Score(),
		}
		for i := 1; i < len(wChain); i++ {
			if wChain[i-1] > wChain[i]+1e-12 {
				t.Fatalf("trial %d weighted ordering broken at %d: %.12f > %.12f", trial, i, wChain[i-1], wChain[i])
			}
		}

		// Idempotency: f(x, x, x) == x for every mean under arbitrary positive weights.
		same1 := score.Weight(score.Leaf("S1", x), w1)
		same2 := score.Weight(score.Leaf("S2", x), w2)
		same3 := score.Weight(score.Leaf("S3", x), w3)
		for i, score := range []float64{
			score.WeightedPower(math.Inf(-1))("N", same1, same2, same3).Score(),
			score.WeightedHarmonic("N", same1, same2, same3).Score(),
			score.WeightedGeometric("N", same1, same2, same3).Score(),
			score.WeightedArithmetic("N", same1, same2, same3).Score(),
			score.WeightedCoGeometric("N", same1, same2, same3).Score(),
			score.WeightedCoHarmonic("N", same1, same2, same3).Score(),
			score.WeightedPower(math.Inf(1))("N", same1, same2, same3).Score(),
			score.WeightedPower(-2.5)("N", same1, same2, same3).Score(),
			score.WeightedPower(3.5)("N", same1, same2, same3).Score(),
		} {
			if math.Abs(score-x) > 1e-11 {
				t.Fatalf("trial %d idempotency broken at %d: got %.12f, want %.12f", trial, i, score, x)
			}
		}

		// De Morgan laws hold for both unweighted and weighted operators.
		arith := score.Arithmetic("N", a, b, c).Score()
		if got := dualArithmetic("N", a, b, c).Score(); math.Abs(got-arith) > 1e-12 {
			t.Fatalf("trial %d Dual(Arithmetic) = %.12f, want %.12f", trial, got, arith)
		}
		geom := score.Geometric("N", a, b, c).Score()
		if got := doubleDualGeom("N", a, b, c).Score(); math.Abs(got-geom) > 1e-12 {
			t.Fatalf("trial %d Dual(Dual(Geometric)) = %.12f, want %.12f", trial, got, geom)
		}
		wArith := score.WeightedArithmetic("N", wa, wb, wc).Score()
		if got := weightedDualArithmetic("N", wa, wb, wc).Score(); math.Abs(got-wArith) > 1e-12 {
			t.Fatalf("trial %d WeightedDual(WeightedArithmetic) = %.12f, want %.12f", trial, got, wArith)
		}
		wGeom := score.WeightedGeometric("N", wa, wb, wc).Score()
		if got := weightedDoubleDualGeom("N", wa, wb, wc).Score(); math.Abs(got-wGeom) > 1e-12 {
			t.Fatalf("trial %d WeightedDual(WeightedDual(WeightedGeometric)) = %.12f, want %.12f", trial, got, wGeom)
		}
	}
}
