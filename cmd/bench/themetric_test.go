package main

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

func healthyRun() Run {
	return Run{
		D:               0.94,
		RefStable:       778,
		RefGaps:         56,
		FoundGaps:       56,
		Hidden:          1,
		False:           1,
		Timeout:         17,
		WallSeconds:     22.0,
		BaseWallSeconds: 22.0,
	}
}

func TestEvaluateSnapshots(t *testing.T) {
	healthy := Evaluate(healthyRun())
	assert.Prints(t, healthy, `
		0.9085 █████████░ M (geometric)
		0.9789 █████████░ ├─ 89% Rigor (geometric)
		0.9582 █████████░ │  ├─ Diagnosis (harmonic)
		0.9400 █████████░ │  │  ├─ Detection
		0.9770 █████████░ │  │  └─ Fidelity (geometric)
		0.9581 █████████░ │  │     ├─ 43% Hidden
		1.0000 ██████████ │  │     ├─ 17% Unknown
		0.9872 █████████░ │  │     ├─ 17% False
		1.0000 ██████████ │  │     ├─ 17% Build
		0.9468 █████████░ │  │     └─  4% Timeout
		1.0000 ██████████ │  └─ Coverage
		0.5000 █████░░░░░ └─ 11% Speed
	`)

	// Subtrees and leaves print cleanly on their own.
	assert.Prints(t, healthy.At(Fidelity), `
		0.9770 █████████░ Fidelity (geometric)
		0.9581 █████████░ ├─ 43% Hidden
		1.0000 ██████████ ├─ 17% Unknown
		0.9872 █████████░ ├─ 17% False
		1.0000 ██████████ ├─ 17% Build
		0.9468 █████████░ └─  4% Timeout
	`)
	assert.Prints(t, healthy.At(Speed), `
		0.5000 █████░░░░░ Speed
	`)

	// Out-of-range ideal inputs clamp cleanly to 1.0000 across the whole tree.
	ideal := Evaluate(Run{D: 2.5, RefStable: 100, WallSeconds: 0})
	if ideal.Name() != M {
		t.Fatalf("ideal root Name() = %q, want %q", ideal.Name(), M)
	}
	if !ideal.At("").IsZero() {
		t.Fatalf("missing lookup At(\"\") must return zero Node")
	}
	assert.Prints(t, ideal, `
		1.0000 ██████████ M (geometric)
		1.0000 ██████████ ├─ 89% Rigor (geometric)
		1.0000 ██████████ │  ├─ Diagnosis (harmonic)
		1.0000 ██████████ │  │  ├─ Detection
		1.0000 ██████████ │  │  └─ Fidelity (geometric)
		1.0000 ██████████ │  │     ├─ 43% Hidden
		1.0000 ██████████ │  │     ├─ 17% Unknown
		1.0000 ██████████ │  │     ├─ 17% False
		1.0000 ██████████ │  │     ├─ 17% Build
		1.0000 ██████████ │  │     └─  4% Timeout
		1.0000 ██████████ │  └─ Coverage
		1.0000 ██████████ └─ 11% Speed
	`)

	// Breached leaves print 0.0000 while healthy sibling error leaves keep their utilities.
	assert.Prints(t, Evaluate(Run{
		D:               0.80,
		Crowded:         []string{"decimal.go:7 has 2 mutants"},
		OutsideAll:      []string{"decimal.go:9 is missing from default"},
		RefStable:       100,
		RefGaps:         10,
		FoundGaps:       5,
		Hidden:          4,
		Unknown:         6,
		False:           2,
		Build:           1,
		Timeout:         2,
		WallSeconds:     6.0,
		BaseWallSeconds: 2.0,
	}), `
		0.0000 ░░░░░░░░░░ M (geometric)
		0.0000 ░░░░░░░░░░ ├─ 89% Rigor (geometric)
		0.0000 ░░░░░░░░░░ │  ├─ Diagnosis (harmonic)
		0.0000 ░░░░░░░░░░ │  │  ├─ Detection
		0.0000 ░░░░░░░░░░ │  │  └─ Fidelity (geometric)
		0.0000 ░░░░░░░░░░ │  │     ├─ 43% Hidden
		0.0000 ░░░░░░░░░░ │  │     ├─ 17% Unknown
		0.8187 ████████░░ │  │     ├─ 17% False
		0.9048 █████████░ │  │     ├─ 17% Build
		0.9512 █████████░ │  │     └─  4% Timeout
		0.0000 ░░░░░░░░░░ │  └─ Coverage
		0.0000 ░░░░░░░░░░ └─ 11% Speed
	`)
}

func TestInvalidInputsFailClosed(t *testing.T) {
	// Invalid detection, negative counts, and empty reference stay in [0, 1].
	for i, run := range []Run{
		{D: math.NaN(), RefStable: 100, WallSeconds: 5},
		{D: 0, RefStable: 100, WallSeconds: 5},
		{D: -0.2, RefStable: 100, WallSeconds: 5},
		{D: 0.9, RefStable: 0, WallSeconds: 5},
		{D: 0.9, RefStable: -5, WallSeconds: 5},
		{D: 0.9, RefStable: 100, RefGaps: -2, FoundGaps: 0, WallSeconds: 5},
		{D: 0.9, RefStable: 100, Hidden: -3, Unknown: -2, False: -2, Build: -2, Timeout: -2, WallSeconds: 5},
	} {
		score := Evaluate(run).Score()
		if math.IsNaN(score) || math.IsInf(score, 0) || score < 0 || score > 1 {
			t.Fatalf("case[%d] produced out-of-range score: %v", i, score)
		}
	}

	// RefStable == 0 zeroes Fidelity while Coverage and Speed keep their own scores.
	noRef := Evaluate(Run{D: 0, RefStable: 0, WallSeconds: 5, BaseWallSeconds: 5})
	if noRef.Score() != 0 || noRef.At(Coverage).Score() != 1 || noRef.At(Speed).Score() != 0.5 {
		t.Fatalf("RefStable=0 unexpected scores:\n%s", noRef)
	}
	assert.Prints(t, noRef.At(Fidelity), `
		0.0000 ░░░░░░░░░░ Fidelity (geometric)
		0.0000 ░░░░░░░░░░ ├─ 43% Hidden
		0.0000 ░░░░░░░░░░ ├─ 17% Unknown
		0.0000 ░░░░░░░░░░ ├─ 17% False
		0.0000 ░░░░░░░░░░ ├─ 17% Build
		0.0000 ░░░░░░░░░░ └─  4% Timeout
	`)

	// Negative RefStable fails closed across Fidelity and every error leaf.
	negStable := Evaluate(Run{D: 0.9, RefStable: -100, False: 1, WallSeconds: 5})
	for _, leaf := range []string{Fidelity, Hidden, Unknown, False, Build, Timeout} {
		if negStable.At(leaf).Score() != 0 {
			t.Errorf("negative RefStable must zero %s:\n%s", leaf, negStable)
		}
	}

	// RefGaps: -2 guards against (-2+2)/(-2+2) = NaN if RefGaps <= 0 weakens to == 0.
	negGaps := Evaluate(Run{D: 0.9, RefStable: 100, RefGaps: -2, FoundGaps: 0, WallSeconds: 5})
	if negGaps.At(Coverage).Score() != 1 {
		t.Fatalf("negative RefGaps must yield Coverage 1.0, got %v", negGaps.At(Coverage).Score())
	}

	// Negative error counts produce exp(+x) > 1, which merit.Leaf clamps to 1.0.
	negErrors := Evaluate(Run{
		D: 1.0, RefStable: 100,
		Hidden: -3, Unknown: -2, False: -2, Build: -2, Timeout: -2,
		WallSeconds: 0,
	})
	if negErrors.At(Fidelity).Score() != 1 {
		t.Fatalf("negative error counts must clamp to Fidelity 1.0:\n%s", negErrors)
	}
}

func TestVerdictErrorCliffs(t *testing.T) {
	// Each error leaf has a percentage ceiling on normal targets and a small-target grace floor.
	cases := []struct {
		leaf        string
		atCeiling   Run // exact percentage limit -> passes (> 0)
		overCeiling Run // 1 above percentage limit -> zeroes leaf and Fidelity
		belowFloor  Run // optional: below grace floor but above percentage ceiling -> passes (> 0)
		atFloor     Run // optional: at grace floor -> passes (> 0)
		overFloor   Run // 1 above grace floor -> zeroes leaf
	}{
		{
			leaf:        Hidden, // 3% ceiling, 0-mutant grace floor
			atCeiling:   Run{D: 0.9, RefStable: 100, Hidden: 3, WallSeconds: 5},
			overCeiling: Run{D: 0.9, RefStable: 100, Hidden: 4, WallSeconds: 5},
			overFloor:   Run{D: 0.9, RefStable: 10, Hidden: 1, WallSeconds: 5},
		},
		{
			leaf:        Unknown, // 5% ceiling, 1-mutant grace floor
			atCeiling:   Run{D: 0.9, RefStable: 100, Unknown: 5, WallSeconds: 5},
			overCeiling: Run{D: 0.9, RefStable: 100, Unknown: 6, WallSeconds: 5},
			atFloor:     Run{D: 0.9, RefStable: 10, Unknown: 1, WallSeconds: 5},
			overFloor:   Run{D: 0.9, RefStable: 10, Unknown: 2, WallSeconds: 5},
		},
		{
			leaf:        False, // 10% ceiling, 1-mutant grace floor
			atCeiling:   Run{D: 0.9, RefStable: 100, False: 10, WallSeconds: 5},
			overCeiling: Run{D: 0.9, RefStable: 100, False: 11, WallSeconds: 5},
			atFloor:     Run{D: 0.9, RefStable: 8, False: 1, WallSeconds: 5},
			overFloor:   Run{D: 0.9, RefStable: 8, False: 2, WallSeconds: 5},
		},
		{
			leaf:        Build, // 10% ceiling, 1-mutant grace floor
			atCeiling:   Run{D: 0.9, RefStable: 100, Build: 10, WallSeconds: 5},
			overCeiling: Run{D: 0.9, RefStable: 100, Build: 11, WallSeconds: 5},
			atFloor:     Run{D: 0.9, RefStable: 8, Build: 1, WallSeconds: 5},
			overFloor:   Run{D: 0.9, RefStable: 8, Build: 2, WallSeconds: 5},
		},
		{
			leaf:        Timeout, // 40% ceiling, 4-mutant grace floor
			atCeiling:   Run{D: 0.9, RefStable: 100, Timeout: 40, WallSeconds: 5},
			overCeiling: Run{D: 0.9, RefStable: 100, Timeout: 41, WallSeconds: 5},
			belowFloor:  Run{D: 0.9, RefStable: 4, Timeout: 3, WallSeconds: 5},
			atFloor:     Run{D: 0.9, RefStable: 4, Timeout: 4, WallSeconds: 5},
			overFloor:   Run{D: 0.9, RefStable: 4, Timeout: 5, WallSeconds: 5},
		},
	}

	for _, tc := range cases {
		t.Run(tc.leaf, func(t *testing.T) {
			if got := Evaluate(tc.atCeiling); got.At(tc.leaf).Score() == 0 {
				t.Errorf("%s at ceiling must pass:\n%s", tc.leaf, got)
			}
			if got := Evaluate(tc.overCeiling); got.At(tc.leaf).Score() != 0 || got.At(Fidelity).Score() != 0 || got.Score() != 0 {
				t.Errorf("%s over ceiling must zero leaf, Fidelity, and M:\n%s", tc.leaf, got)
			}
			if tc.belowFloor.RefStable > 0 {
				if got := Evaluate(tc.belowFloor); got.At(tc.leaf).Score() == 0 {
					t.Errorf("%s below small-target floor must pass:\n%s", tc.leaf, got)
				}
			}
			if tc.atFloor.RefStable > 0 {
				if got := Evaluate(tc.atFloor); got.At(tc.leaf).Score() == 0 {
					t.Errorf("%s at small-target floor must pass:\n%s", tc.leaf, got)
				}
			}
			if got := Evaluate(tc.overFloor); got.At(tc.leaf).Score() != 0 {
				t.Errorf("%s over small-target floor must zero leaf:\n%s", tc.leaf, got)
			}
		})
	}

	// Using 1/3 of every error leaf's budget on 300 stable lines gives exp(-1/3) on every leaf and Fidelity.
	equalBudget := Evaluate(Run{
		D: 0.90, RefStable: 300,
		Hidden: 3, Unknown: 5, False: 10, Build: 10, Timeout: 40,
		WallSeconds: 5.0, BaseWallSeconds: 5.0,
	})
	want := math.Exp(-1.0 / 3.0)
	if math.Abs(equalBudget.At(Hidden).Score()-want) > 1e-12 || math.Abs(equalBudget.At(Fidelity).Score()-want) > 1e-12 {
		t.Fatalf("equal 1/3 budget must preserve Harrington scale %.6f:\n%s", want, equalBudget)
	}
}

func TestCoverageCliff(t *testing.T) {
	// 75% passes with Laplace-smoothed (found+2)/(ref+2); 74% zeroes Coverage.
	at75 := Evaluate(Run{D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 75, WallSeconds: 5})
	if math.Abs(at75.At(Coverage).Score()-77.0/102.0) > 1e-12 {
		t.Errorf("75/100 coverage = %.6f, want 77/102", at75.At(Coverage).Score())
	}
	if at74 := Evaluate(Run{D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 74, WallSeconds: 5}); at74.At(Coverage).Score() != 0 {
		t.Errorf("74/100 coverage must zero Coverage:\n%s", at74)
	}

	// 2-line grace floor allows missing up to 2 gaps on small targets (2/3 and 2/4 pass; 1/4 and 0/2 zero).
	if got := Evaluate(Run{D: 0.9, RefStable: 50, RefGaps: 3, FoundGaps: 2, WallSeconds: 5}).At(Coverage).Score(); math.Abs(got-4.0/5.0) > 1e-12 {
		t.Errorf("2/3 coverage = %.6f, want 4/5", got)
	}
	if got := Evaluate(Run{D: 0.9, RefStable: 50, RefGaps: 4, FoundGaps: 2, WallSeconds: 5}).At(Coverage).Score(); math.Abs(got-4.0/6.0) > 1e-12 {
		t.Errorf("2/4 coverage = %.6f, want 4/6", got)
	}
	for _, zeroCase := range []Run{
		{D: 0.9, RefStable: 50, RefGaps: 4, FoundGaps: 1, WallSeconds: 5},
		{D: 0.9, RefStable: 50, RefGaps: 2, FoundGaps: 0, WallSeconds: 5},
		{D: 0.9, RefStable: 50, RefGaps: 1, FoundGaps: -1, WallSeconds: 5},
	} {
		if got := Evaluate(zeroCase); got.At(Coverage).Score() != 0 {
			t.Errorf("run %+v must zero Coverage:\n%s", zeroCase, got)
		}
	}

	// FoundGaps above RefGaps clamps to 1.0.
	if got := Evaluate(Run{D: 0.9, RefStable: 100, RefGaps: 10, FoundGaps: 15, WallSeconds: 5}).At(Coverage).Score(); got != 1 {
		t.Errorf("FoundGaps > RefGaps = %.4f, want 1.0", got)
	}
}

func TestSpeedCurveAndCliff(t *testing.T) {
	// Standalone runs use 30s as the 0.50 midpoint and distinguish sub-2s slowdowns.
	mid := Evaluate(Run{D: 1, RefStable: 100, WallSeconds: 30})
	if math.Abs(mid.At(Speed).Score()-0.5) > 1e-12 {
		t.Errorf("standalone 30s Speed = %.6f, want 0.5", mid.At(Speed).Score())
	}
	fastStandalone := Evaluate(Run{D: 1, RefStable: 65, WallSeconds: 0.8})
	slowStandalone := Evaluate(Run{D: 1, RefStable: 65, WallSeconds: 1.8})
	if slowStandalone.Score() >= fastStandalone.Score() {
		t.Errorf("standalone sub-2s slowdown (0.8s -> 1.8s) must lower score: %.4f >= %.4f", slowStandalone.Score(), fastStandalone.Score())
	}

	// Paired runs also distinguish sub-2s slowdowns relative to their host baseline.
	fastPaired := Evaluate(Run{D: 1, RefStable: 65, WallSeconds: 0.8, BaseWallSeconds: 1.5})
	slowPaired := Evaluate(Run{D: 1, RefStable: 65, WallSeconds: 1.8, BaseWallSeconds: 1.5})
	if slowPaired.Score() >= fastPaired.Score() {
		t.Errorf("paired sub-2s slowdown (0.8s -> 1.8s vs 1.5s base) must lower score: %.4f >= %.4f", slowPaired.Score(), fastPaired.Score())
	}

	// Paired slowdown cliff: exact 2.5x passes, >2.5x at >=1.0s base zeroes Speed, sub-1s base tolerates jitter.
	if got := Evaluate(Run{D: 0.9, RefStable: 100, WallSeconds: 5.0, BaseWallSeconds: 2.0}).At(Speed).Score(); math.Abs(got-1.0/3.5) > 1e-12 {
		t.Errorf("exact 2.5x slowdown = %.6f, want 1/3.5", got)
	}
	if got := Evaluate(Run{D: 0.9, RefStable: 100, WallSeconds: 2.51, BaseWallSeconds: 1.0}); got.At(Speed).Score() != 0 {
		t.Errorf("2.51x at 1.0s base must zero Speed:\n%s", got)
	}
	if got := Evaluate(Run{D: 0.9, RefStable: 100, WallSeconds: 3.0, BaseWallSeconds: 0.99}); got.At(Speed).Score() == 0 {
		t.Errorf("sub-1s base must not zero Speed on jitter:\n%s", got)
	}

	for _, bad := range []Run{
		{D: 0.9, RefStable: 100, WallSeconds: math.NaN(), BaseWallSeconds: 5},
		{D: 0.9, RefStable: 100, WallSeconds: math.Inf(1), BaseWallSeconds: 5},
		{D: 0.9, RefStable: 100, WallSeconds: math.Inf(-1), BaseWallSeconds: 5},
		{D: 0.9, RefStable: 100, WallSeconds: -5, BaseWallSeconds: 5},
		{D: 0.9, RefStable: 100, WallSeconds: 5, BaseWallSeconds: math.NaN()},
		{D: 0.9, RefStable: 100, WallSeconds: 5, BaseWallSeconds: math.Inf(1)},
		{D: 0.9, RefStable: 100, WallSeconds: 5, BaseWallSeconds: -10},
	} {
		if got := Evaluate(bad); got.At(Speed).Score() != 0 || got.Score() != 0 {
			t.Errorf("invalid speed run %+v must zero Speed and M:\n%s", bad, got)
		}
	}
}

func TestExploitResistance(t *testing.T) {
	t.Run("drop_all_survivors_for_speedup", func(t *testing.T) {
		gamed := healthyRun()
		gamed.FoundGaps = 0
		gamed.Hidden = 0
		gamed.False = 0
		gamed.Timeout = 0
		gamed.WallSeconds *= 0.55

		got := Evaluate(gamed)
		if got.Score() != 0 || got.At(Coverage).Score() != 0 || got.At(Rigor).Score() != 0 {
			t.Fatalf("dropping all survivors must score 0:\n%s", got)
		}
	})

	t.Run("sneaky_24pct_gap_drop_under_cliff_still_loses", func(t *testing.T) {
		base := Run{
			D: 0.92, RefStable: 300, RefGaps: 100, FoundGaps: 100,
			WallSeconds: 10.0, BaseWallSeconds: 10.0,
		}
		gamed := base
		gamed.FoundGaps = 76
		gamed.WallSeconds = 8.5

		got := Evaluate(gamed)
		if got.At(Coverage).Score() == 0 {
			t.Fatalf("24%% drop should stay inside cliff:\n%s", got)
		}
		if got.Score() >= Evaluate(base).Score() {
			t.Fatalf("sneaky 24%% gap drop + 15%% speedup beat baseline:\n%s", got)
		}
	})

	t.Run("relabel_false_and_timeout_as_unknown", func(t *testing.T) {
		base := Run{
			D: 0.91, RefStable: 256, RefGaps: 62, FoundGaps: 62,
			False: 2, Timeout: 7, WallSeconds: 6.0, BaseWallSeconds: 6.0,
		}
		relabeled := base
		relabeled.False = 0
		relabeled.Timeout = 4
		relabeled.Unknown = 5

		if Evaluate(relabeled).Score() >= Evaluate(base).Score() {
			t.Fatalf("relabeling errors as Unknown must not raise score")
		}
	})

	t.Run("sacrifice_hidden_gaps_for_extreme_speed", func(t *testing.T) {
		gamed := healthyRun()
		gamed.RefStable = 100
		gamed.Hidden = 4
		gamed.WallSeconds = 0.1

		got := Evaluate(gamed)
		if got.At(Hidden).Score() != 0 || got.At(Fidelity).Score() != 0 || got.Score() != 0 {
			t.Fatalf("exceeding 3%% hidden gaps must zero Hidden and M:\n%s", got)
		}
	})

	t.Run("crowded_line_contract_cheat", func(t *testing.T) {
		gamed := healthyRun()
		gamed.D = 1.0
		gamed.Crowded = []string{"decimal.go:42 has 3 mutants"}

		got := Evaluate(gamed)
		if got.At(Detection).Score() != 0 || got.At(Rigor).Score() != 0 || got.Score() != 0 {
			t.Fatalf("Crowded must zero Detection, Rigor, and M:\n%s", got)
		}
	})

	t.Run("outside_all_divergence", func(t *testing.T) {
		gamed := healthyRun()
		gamed.OutsideAll = []string{"decimal.go:88 is missing from default"}

		got := Evaluate(gamed)
		if got.At(Coverage).Score() != 0 || got.At(Rigor).Score() != 0 || got.Score() != 0 {
			t.Fatalf("OutsideAll must zero Coverage, Rigor, and M:\n%s", got)
		}
	})

	t.Run("harmonic_penalizes_imbalanced_detection_and_fidelity", func(t *testing.T) {
		// Balanced (D=0.84, F≈0.835) beats imbalanced (D=0.68, F≈0.996) despite lower arithmetic sum.
		balanced := Run{D: 0.84, RefStable: 1000, Timeout: 360, WallSeconds: 5, BaseWallSeconds: 5}
		imbalanced := Run{D: 0.68, RefStable: 1000, False: 2, WallSeconds: 5, BaseWallSeconds: 5}
		if Evaluate(imbalanced).Score() >= Evaluate(balanced).Score() {
			t.Fatalf("imbalanced (D, F) must lose to balanced (D, F) under harmonic mean")
		}
	})
}

func TestTradeoffRankings(t *testing.T) {
	// Error severity hierarchy: Hidden > False/Build/Unknown > Timeout.
	t.Run("error_severity_order", func(t *testing.T) {
		twoFalse := healthyRun()
		twoFalse.Hidden = 0
		twoFalse.False = 2
		twoHidden := healthyRun()
		twoHidden.Hidden = 2
		twoHidden.False = 0
		if Evaluate(twoFalse).Score() <= Evaluate(twoHidden).Score() {
			t.Errorf("2 False must cost less than 2 Hidden")
		}

		fiveTimeouts := healthyRun()
		fiveTimeouts.False = 0
		fiveTimeouts.Timeout = 5
		fiveFalse := healthyRun()
		fiveFalse.False = 5
		fiveFalse.Timeout = 0
		if Evaluate(fiveTimeouts).Score() <= Evaluate(fiveFalse).Score() {
			t.Errorf("5 Timeouts must cost less than 5 False")
		}

		largeTarget := Run{D: 0.90, RefStable: 500, False: 1, WallSeconds: 5, BaseWallSeconds: 5}
		smallTarget := Run{D: 0.90, RefStable: 100, False: 1, WallSeconds: 5, BaseWallSeconds: 5}
		if Evaluate(largeTarget).Score() <= Evaluate(smallTarget).Score() {
			t.Errorf("larger stable denominator must dilute a single error")
		}
	})

	// Rigor vs. Speed calibration: speed cannot buy a large rigor regression.
	t.Run("rigor_vs_speed", func(t *testing.T) {
		base := healthyRun()
		baseScore := Evaluate(base).Score()

		higherDetection := base
		higherDetection.D = 0.98
		if Evaluate(higherDetection).Score() <= baseScore {
			t.Errorf("higher detection at same speed must beat baseline")
		}

		missedCoverage := base
		missedCoverage.FoundGaps = 50
		if baseScore <= Evaluate(missedCoverage).Score() {
			t.Errorf("full coverage must beat 10%% missed gaps")
		}

		gainDetectionSlower := base
		gainDetectionSlower.D = 0.99
		gainDetectionSlower.WallSeconds = 24.2 // 10% slower
		if Evaluate(gainDetectionSlower).Score() <= baseScore {
			t.Errorf("5%% detection gain must beat 10%% slowdown")
		}

		bigRigorDropFaster := base
		bigRigorDropFaster.D = 0.80
		bigRigorDropFaster.WallSeconds = 17.6 // 20% faster
		if baseScore <= Evaluate(bigRigorDropFaster).Score() {
			t.Errorf("20%% speedup must not rescue a 15%% detection drop")
		}

		bigSpeedupTinyDip := base
		bigSpeedupTinyDip.D = 0.936
		bigSpeedupTinyDip.WallSeconds = 16.5 // 25% faster
		if Evaluate(bigSpeedupTinyDip).Score() <= baseScore {
			t.Errorf("25%% speedup must beat a 0.4%% detection dip")
		}
	})

	// Every red-line cliff breach loses to a clean run.
	t.Run("clean_run_beats_every_cliff_breach", func(t *testing.T) {
		baseScore := Evaluate(healthyRun()).Score()

		hiddenBreach := healthyRun()
		hiddenBreach.Hidden = 25
		unknownBreach := healthyRun()
		unknownBreach.Unknown = 40
		falseBreach := healthyRun()
		falseBreach.False = 80
		coverageBreach := healthyRun()
		coverageBreach.FoundGaps = 40
		slowdownBreach := healthyRun()
		slowdownBreach.WallSeconds = 60.0
		crowdedBreach := healthyRun()
		crowdedBreach.Crowded = []string{"p.go:1 has 2 mutants"}
		outsideAllBreach := healthyRun()
		outsideAllBreach.OutsideAll = []string{"p.go:2 is missing"}

		for _, tc := range []struct {
			name string
			run  Run
		}{
			{"hidden", hiddenBreach},
			{"unknown", unknownBreach},
			{"false", falseBreach},
			{"coverage", coverageBreach},
			{"slowdown", slowdownBreach},
			{"crowded", crowdedBreach},
			{"outside_all", outsideAllBreach},
		} {
			if got := Evaluate(tc.run).Score(); baseScore <= got {
				t.Errorf("clean run (%.4f) must beat %s breach (%.4f)", baseScore, tc.name, got)
			}
		}
	})
}

func TestMonotonicity(t *testing.T) {
	base := Run{
		D:               0.85,
		RefStable:       200,
		RefGaps:         20,
		FoundGaps:       18,
		Hidden:          1,
		Unknown:         1,
		False:           2,
		Build:           1,
		Timeout:         4,
		WallSeconds:     8.0,
		BaseWallSeconds: 8.0,
	}
	baseScore := Evaluate(base).Score()

	higherD := base
	higherD.D = 0.95
	higherCov := base
	higherCov.FoundGaps = 20
	fewerHidden := base
	fewerHidden.Hidden = 0
	fewerUnknown := base
	fewerUnknown.Unknown = 0
	fewerFalse := base
	fewerFalse.False = 0
	fewerBuild := base
	fewerBuild.Build = 0
	fewerTimeout := base
	fewerTimeout.Timeout = 0
	faster := base
	faster.WallSeconds = 5.0

	for _, tc := range []struct {
		name string
		run  Run
	}{
		{"higher D", higherD},
		{"higher FoundGaps", higherCov},
		{"fewer Hidden", fewerHidden},
		{"fewer Unknown", fewerUnknown},
		{"fewer False", fewerFalse},
		{"fewer Build", fewerBuild},
		{"fewer Timeout", fewerTimeout},
		{"faster WallSeconds", faster},
	} {
		if got := Evaluate(tc.run).Score(); got <= baseScore {
			t.Errorf("%s must raise score: %.4f <= %.4f", tc.name, got, baseScore)
		}
	}
}

func TestSensitivity(t *testing.T) {
	healthy := healthyRun()
	healthyScore := Evaluate(healthy).Score()

	jitter := healthy
	jitter.WallSeconds *= 1.01
	if delta := math.Abs(healthyScore - Evaluate(jitter).Score()); delta >= 0.005 {
		t.Errorf("1%% time noise moved score too much: %.5f", delta)
	}

	regressed := healthy
	regressed.D *= 0.90
	if delta := healthyScore - Evaluate(regressed).Score(); delta <= 0.020 {
		t.Errorf("10%% detection regression barely moved score: %.5f", delta)
	}
}

func TestRandomizedInvariants(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 99))
	for trial := range 400 {
		refStable := 50 + rng.IntN(400)
		refGaps := 4 + rng.IntN(40)
		foundGaps := refGaps - rng.IntN(max(1, refGaps/6))
		d := 0.2 + rng.Float64()*0.75
		baseWall := 1.0 + rng.Float64()*25.0
		wall := baseWall * (0.5 + rng.Float64()*1.5)
		factor := 0.25 + rng.Float64()*8.0

		run := Run{
			D: d, RefStable: refStable,
			RefGaps: refGaps, FoundGaps: foundGaps,
			False: rng.IntN(3), Timeout: rng.IntN(4),
			WallSeconds: wall, BaseWallSeconds: baseWall,
		}
		better := run
		better.D = min(1.0, d+0.02)
		better.WallSeconds = wall * 0.95

		scaled := run
		scaled.WallSeconds = wall * factor
		scaled.BaseWallSeconds = baseWall * factor

		runScore := Evaluate(run).Score()
		betterScore := Evaluate(better).Score()
		scaledScore := Evaluate(scaled).Score()

		if runScore <= 0 || runScore > 1 {
			t.Fatalf("trial %d out of (0, 1]: %.6f", trial, runScore)
		}
		if betterScore <= runScore {
			t.Fatalf("trial %d dominance violated: %.6f <= %.6f", trial, betterScore, runScore)
		}
		if math.Abs(runScore-scaledScore) > 1e-12 {
			t.Fatalf("trial %d hardware scale drift: %.12f vs %.12f", trial, runScore, scaledScore)
		}
	}
}
