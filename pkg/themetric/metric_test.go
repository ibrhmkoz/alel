package themetric_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/themetric"
)

func healthyRuns() []themetric.Run {
	return []themetric.Run{
		{Name: "glob", D: 0.80, RefStable: 395, RefGaps: 126, FoundGaps: 126, Timeout: 2, WallSeconds: 4.8, BaseWallSeconds: 4.8},
		{Name: "go-humanize", D: 0.89, RefStable: 258, RefGaps: 4, FoundGaps: 4, WallSeconds: 3.3, BaseWallSeconds: 3.3},
		{Name: "go-version", D: 0.84, RefStable: 140, RefGaps: 11, FoundGaps: 11, WallSeconds: 1.8, BaseWallSeconds: 1.8},
		{Name: "semver", D: 0.94, RefStable: 381, RefGaps: 63, FoundGaps: 63, WallSeconds: 5.5, BaseWallSeconds: 5.5},
		{Name: "shlex", D: 1.00, RefStable: 65, RefGaps: 24, FoundGaps: 24, WallSeconds: 1.2, BaseWallSeconds: 1.2},
		{Name: "uuid", D: 0.91, RefStable: 256, RefGaps: 62, FoundGaps: 62, False: 2, Timeout: 7, WallSeconds: 6.0, BaseWallSeconds: 6.0},
		{Name: "bloom", D: 0.82, RefStable: 164, RefGaps: 11, FoundGaps: 11, WallSeconds: 2.4, BaseWallSeconds: 2.4},
		{Name: "sjson", D: 1.00, RefStable: 274, RefGaps: 69, FoundGaps: 69, Timeout: 1, WallSeconds: 24.0, BaseWallSeconds: 24.0},
		{Name: "decimal", D: 0.94, RefStable: 778, RefGaps: 56, FoundGaps: 56, Hidden: 1, False: 1, Timeout: 17, WallSeconds: 22.0, BaseWallSeconds: 22.0},
		{Name: "xstrings", D: 0.95, RefStable: 510, RefGaps: 22, FoundGaps: 22, False: 3, WallSeconds: 7.5, BaseWallSeconds: 7.5},
	}
}

func cloneRuns(runs []themetric.Run) []themetric.Run {
	out := make([]themetric.Run, len(runs))
	copy(out, runs)
	return out
}

func TestLayer1BoundaryMonotonicityAndScaleInvariance(t *testing.T) {
	if e := themetric.Combine(); e.Score != 0 {
		t.Fatalf("empty Combine must score 0, got %.4f", e.Score)
	}

	extremes := []themetric.Run{
		{Name: "nan_d", D: math.NaN(), RefStable: 100, WallSeconds: 5},
		{Name: "zero_d", D: 0, RefStable: 100, WallSeconds: 5},
		{Name: "neg_d", D: -0.2, RefStable: 100, WallSeconds: 5},
		{Name: "inf_t", D: 0.9, RefStable: 100, WallSeconds: math.Inf(1)},
		{Name: "neg_inf_t", D: 0.9, RefStable: 100, WallSeconds: math.Inf(-1)},
		{Name: "nan_t", D: 0.9, RefStable: 100, WallSeconds: math.NaN()},
		{Name: "neg_t", D: 0.9, RefStable: 100, WallSeconds: -5},
		{Name: "nan_base_t", D: 0.9, RefStable: 100, WallSeconds: 5, BaseWallSeconds: math.NaN()},
		{Name: "inf_base_t", D: 0.9, RefStable: 100, WallSeconds: 5, BaseWallSeconds: math.Inf(1)},
		{Name: "neg_base_t", D: 0.9, RefStable: 100, WallSeconds: 5, BaseWallSeconds: -1},
		{Name: "zero_stable", D: 0.9, RefStable: 0, WallSeconds: 5},
		{Name: "neg_stable", D: 0.9, RefStable: -5, WallSeconds: 5},
		{Name: "over_d", D: 2.5, RefStable: 100, WallSeconds: 0},
	}
	for _, run := range extremes {
		e := themetric.Evaluate(run)
		if math.IsNaN(e.Score) || math.IsInf(e.Score, 0) || e.Score < 0 || e.Score > 1 {
			t.Fatalf("%s Evaluate produced invalid score: %v", run.Name, e.Score)
		}
		c := themetric.Combine(run)
		if math.IsNaN(c.Score) || math.IsInf(c.Score, 0) || c.Score < 0 || c.Score > 1 {
			t.Fatalf("%s Combine produced invalid score: %v", run.Name, c.Score)
		}
	}

	assert.Prints(t, themetric.Evaluate(themetric.Run{Name: "over_d", D: 2.5, RefStable: 100, WallSeconds: 0}), `
		M: 1.0000
		  Rigor:       1.0000 (w=0.80, harmonic(Detection, Fidelity)*Coverage^0.30)
		    Detection: 1.0000
		    Coverage:  1.0000
		    Fidelity:  1.0000
		      Hidden:  1.0000
		      Unknown: 1.0000
		      False:   1.0000
		      Build:   1.0000
		      Timeout: 1.0000
		  Speed:       1.0000 (w=0.20)
	`)

	assert.Prints(t, themetric.Evaluate(themetric.Run{Name: "zero_d", D: 0, RefStable: 0, WallSeconds: 5, BaseWallSeconds: 5}), `
		M: 0.0000
		  Rigor:       0.0000 (w=0.80, harmonic(Detection, Fidelity)*Coverage^0.30)
		    Detection: 0.0000
		    Coverage:  1.0000
		    Fidelity:  0.0000
		      Hidden:  0.0000
		      Unknown: 0.0000
		      False:   0.0000
		      Build:   0.0000
		      Timeout: 0.0000
		  Speed:       0.5000 (w=0.20)
		Zeroed by:
		  - zero_d: zero detection
		  - zero_d: no stable reference mutants
	`)

	assert.Prints(t, themetric.Evaluate(themetric.Run{
		Name: "neg_counts", D: 1, RefStable: 100,
		Hidden: -2, Unknown: -3, False: -4, Build: -5, Timeout: -6,
		WallSeconds: 0,
	}), `
		M: 1.0000
		  Rigor:       1.0000 (w=0.80, harmonic(Detection, Fidelity)*Coverage^0.30)
		    Detection: 1.0000
		    Coverage:  1.0000
		    Fidelity:  1.0000
		      Hidden:  1.0000
		      Unknown: 1.0000
		      False:   1.0000
		      Build:   1.0000
		      Timeout: 1.0000
		  Speed:       1.0000 (w=0.20)
	`)

	// Two-run Combine checks geometric mean across every single node of the tree.
	r1 := themetric.Run{
		Name: "r1", D: 0.80, RefStable: 200, RefGaps: 10, FoundGaps: 9,
		Hidden: 1, Unknown: 2, False: 1, Build: 1, Timeout: 2,
		WallSeconds: 4, BaseWallSeconds: 5,
	}
	r2 := themetric.Run{
		Name: "r2", D: 0.90, RefStable: 200, RefGaps: 10, FoundGaps: 8,
		Hidden: 1, Unknown: 4, False: 3, Build: 2, Timeout: 4,
		WallSeconds: 6, BaseWallSeconds: 5,
	}
	e1 := themetric.Evaluate(r1)
	e2 := themetric.Evaluate(r2)
	both := themetric.Combine(r1, r2)
	for _, pair := range [][2]float64{
		{both.Score, math.Sqrt(e1.Score * e2.Score)},
		{both.Rigor, math.Sqrt(e1.Rigor * e2.Rigor)},
		{both.Detection, math.Sqrt(e1.Detection * e2.Detection)},
		{both.Coverage, math.Sqrt(e1.Coverage * e2.Coverage)},
		{both.Fidelity, math.Sqrt(e1.Fidelity * e2.Fidelity)},
		{both.Hidden, math.Sqrt(e1.Hidden * e2.Hidden)},
		{both.Unknown, math.Sqrt(e1.Unknown * e2.Unknown)},
		{both.False, math.Sqrt(e1.False * e2.False)},
		{both.Build, math.Sqrt(e1.Build * e2.Build)},
		{both.Timeout, math.Sqrt(e1.Timeout * e2.Timeout)},
		{both.Speed, math.Sqrt(e1.Speed * e2.Speed)},
	} {
		if math.Abs(pair[0]-pair[1]) > 1e-12 {
			t.Fatalf("Combine != geometric mean of Evaluate: %.12f != %.12f", pair[0], pair[1])
		}
	}

	base := healthyRuns()
	baseEval := themetric.Combine(base...)

	wantFidelity := baseEval.Hidden * baseEval.Unknown * baseEval.False * baseEval.Build * baseEval.Timeout
	if math.Abs(baseEval.Fidelity-wantFidelity) > 1e-12 {
		t.Fatalf("Fidelity %.12f != leaf product %.12f", baseEval.Fidelity, wantFidelity)
	}

	betterD := cloneRuns(base)
	betterD[0].D = 0.95
	if got := themetric.Combine(betterD...).Score; got <= baseEval.Score {
		t.Errorf("higher D must raise score: %.4f <= %.4f", got, baseEval.Score)
	}

	betterF := cloneRuns(base)
	betterF[8].Hidden = 0
	betterF[8].Timeout = 0
	if got := themetric.Combine(betterF...).Score; got <= baseEval.Score {
		t.Errorf("fewer errors must raise score: %.4f <= %.4f", got, baseEval.Score)
	}

	faster := cloneRuns(base)
	faster[7].WallSeconds = 12.0
	if got := themetric.Combine(faster...).Score; got <= baseEval.Score {
		t.Errorf("faster wall time must raise score: %.4f <= %.4f", got, baseEval.Score)
	}

	fastSub2 := themetric.Run{Name: "shlex", D: 1, RefStable: 65, WallSeconds: 0.8}
	slowSub2 := themetric.Run{Name: "shlex", D: 1, RefStable: 65, WallSeconds: 1.8}
	if themetric.Evaluate(slowSub2).Score >= themetric.Evaluate(fastSub2).Score {
		t.Errorf("sub-2s slowdown (0.8s -> 1.8s) must strictly lower standalone score")
	}
	slowerShlex := cloneRuns(base)
	slowerShlex[4].WallSeconds = 1.8
	if themetric.Combine(slowerShlex...).Score >= baseEval.Score {
		t.Errorf("sub-2s slowdown on shlex (1.2s -> 1.8s) must strictly lower paired score")
	}

	// Scaling WallSeconds and BaseWallSeconds by 3.5x simulates a slower CI host.
	prMac := cloneRuns(base)
	for i := range prMac {
		prMac[i].WallSeconds *= 0.85
		prMac[i].D *= 0.985
	}
	baseCI := cloneRuns(base)
	prCI := cloneRuns(prMac)
	for i := range baseCI {
		baseCI[i].WallSeconds *= 3.5
		baseCI[i].BaseWallSeconds *= 3.5
		prCI[i].WallSeconds *= 3.5
		prCI[i].BaseWallSeconds *= 3.5
	}
	deltaMac := themetric.Combine(prMac...).Score - baseEval.Score
	deltaCI := themetric.Combine(prCI...).Score - themetric.Combine(baseCI...).Score
	if math.Abs(deltaMac-deltaCI) > 1e-12 {
		t.Fatalf("paired score drifted across hardware scale: mac=%.12f ci=%.12f", deltaMac, deltaCI)
	}
}

func TestLayer2ExploitSimulations(t *testing.T) {
	t.Run("drop_all_survivors_collapses_coverage_and_score_to_zero", func(t *testing.T) {
		gamed := healthyRuns()
		for i := range gamed {
			gamed[i].FoundGaps = 0
			gamed[i].Hidden = 0
			gamed[i].False = 0
			gamed[i].Timeout = 0
			gamed[i].WallSeconds *= 0.55
		}
		e := themetric.Combine(gamed...)
		if e.Score != 0 || e.Coverage != 0 || e.Rigor != 0 {
			t.Fatalf("dropping all survivors must score 0, got %+v", e)
		}
	})

	t.Run("sneaky_19pct_survivor_drop_under_cliff_still_loses", func(t *testing.T) {
		base := healthyRuns()
		gamed := cloneRuns(base)
		for i := range gamed {
			keep := int(math.Ceil(float64(gamed[i].RefGaps) * 0.81))
			gamed[i].FoundGaps = keep
			gamed[i].WallSeconds *= 0.85
		}
		eb := themetric.Combine(base...)
		eg := themetric.Combine(gamed...)
		if len(eg.Reasons) != 0 {
			t.Fatalf("expected 19%% drop to stay inside cliff, got %v", eg.Reasons)
		}
		if eg.Score >= eb.Score {
			t.Fatalf("sneaky 19%% gap drop + 15%% speedup beat baseline: gamed=%.4f >= base=%.4f", eg.Score, eb.Score)
		}
	})

	t.Run("renaming_false_or_timeout_to_unknown_never_raises_score", func(t *testing.T) {
		base := healthyRuns()
		renamed := cloneRuns(base)
		renamed[5].False = 0
		renamed[5].Timeout = 4
		renamed[5].Unknown = 5
		if themetric.Combine(renamed...).Score >= themetric.Combine(base...).Score {
			t.Fatalf("renaming errors to Unknown must not raise score")
		}
	})

	t.Run("small_target_hidden_gap_sacrifice_zeroes_hidden", func(t *testing.T) {
		runs := healthyRuns()
		runs[4].Hidden = 5
		e := themetric.Combine(runs...)
		if e.Hidden != 0 || e.Fidelity != 0 || e.Score != 0 {
			t.Fatalf("sacrificing small target must zero Hidden and Score, got %+v", e)
		}
	})

	t.Run("big_target_speedup_masking_small_target_slowdowns", func(t *testing.T) {
		base := healthyRuns()
		gamed := cloneRuns(base)
		gamed[7].WallSeconds = 19.0
		gamed[8].WallSeconds = 17.0
		for _, idx := range []int{0, 1, 2, 3, 4, 6} {
			gamed[idx].WallSeconds += 1.5
		}
		if themetric.Combine(gamed...).Score >= themetric.Combine(base...).Score {
			t.Fatalf("slowing 6 small targets to shave 2 big targets must lower M")
		}
	})

	t.Run("total_hidden_ceiling_cannot_be_bought_with_speed", func(t *testing.T) {
		runs := healthyRuns()
		for i := range runs {
			runs[i].WallSeconds = 0.5
			runs[i].Hidden = int(math.Ceil(float64(runs[i].RefStable) * 0.015))
		}
		e := themetric.Combine(runs...)
		if e.Hidden != 0 || e.Fidelity != 0 || e.Rigor != 0 || e.Score != 0 {
			t.Fatalf(">1%% total hidden must zero Hidden, Fidelity, Rigor, and Score, got %+v", e)
		}
	})

	t.Run("crowded_line_zeroes_detection_at_boundary", func(t *testing.T) {
		e := themetric.Evaluate(themetric.Run{
			Name: "glob", D: 1.0, RefStable: 100, WallSeconds: 5,
			Crowded: []string{"glob.go:12 has 3 mutants"},
		})
		if e.Detection != 0 || e.Rigor != 0 || e.Score != 0 {
			t.Fatalf("crowded line must zero Detection at boundary, got %+v", e)
		}
	})

	t.Run("outside_all_zeroes_coverage_at_boundary", func(t *testing.T) {
		e := themetric.Evaluate(themetric.Run{
			Name: "shlex", D: 1.0, RefStable: 65, RefGaps: 10, FoundGaps: 10, WallSeconds: 1,
			OutsideAll: []string{"shlex.go:40 is missing from default"},
		})
		if e.Coverage != 0 || e.Rigor != 0 || e.Score != 0 {
			t.Fatalf("outside -all must zero Coverage at boundary, got %+v", e)
		}
	})

	t.Run("swapping_low_d_and_low_f_across_targets_cannot_hide_bottleneck", func(t *testing.T) {
		balanced := themetric.Combine(
			themetric.Run{Name: "a", D: 0.80, RefStable: 100, False: 5, WallSeconds: 5, BaseWallSeconds: 5},
			themetric.Run{Name: "b", D: 0.80, RefStable: 100, False: 5, WallSeconds: 5, BaseWallSeconds: 5},
		)
		skewed := themetric.Combine(
			themetric.Run{Name: "a", D: 0.64, RefStable: 100, False: 0, WallSeconds: 5, BaseWallSeconds: 5},
			themetric.Run{Name: "b", D: 1.00, RefStable: 100, False: 10, WallSeconds: 5, BaseWallSeconds: 5},
		)
		// Both have identical geometric-mean D (0.80) and geometric-mean F (exp(-0.10)),
		// yet per-run harmonic mean penalizes the skewed bottleneck harder.
		if skewed.Score >= balanced.Score {
			t.Fatalf("per-run Rigor must penalize skewed D/F bottleneck: skewed=%.4f >= balanced=%.4f", skewed.Score, balanced.Score)
		}
	})
}

func TestLayer3GoldenPairs(t *testing.T) {
	mod := func(fn func([]themetric.Run)) []themetric.Run {
		r := healthyRuns()
		fn(r)
		return r
	}

	pairs := []struct {
		name string
		a, b []themetric.Run
	}{
		{"01_healthy_vs_crowded_line", healthyRuns(), mod(func(r []themetric.Run) { r[0].Crowded = []string{"p.go:1 has 2 mutants"} })},
		{"02_healthy_vs_run_hidden_trip", healthyRuns(), mod(func(r []themetric.Run) { r[4].Hidden = 3 })},
		{"03_healthy_vs_total_hidden_trip", healthyRuns(), mod(func(r []themetric.Run) { r[8].Hidden = 20; r[9].Hidden = 15 })},
		{"04_healthy_vs_zero_d_one_run", healthyRuns(), mod(func(r []themetric.Run) { r[2].D = 0 })},
		{"05_healthy_vs_error_budget_trip", healthyRuns(), mod(func(r []themetric.Run) { r[2].False = 100 })},
		{"06_higher_d_glob_vs_base", mod(func(r []themetric.Run) { r[0].D = 0.90 }), healthyRuns()},
		{"07_zero_errors_vs_base", mod(func(r []themetric.Run) { r[8].Hidden = 0; r[8].False = 0; r[8].Timeout = 0 }), healthyRuns()},
		{"08_faster_sjson_vs_base", mod(func(r []themetric.Run) { r[7].WallSeconds = 12 }), healthyRuns()},
		{"09_base_vs_slower_all", healthyRuns(), mod(func(r []themetric.Run) {
			for i := range r {
				r[i].WallSeconds *= 1.5
			}
		})},
		{"10_base_vs_more_false_gaps", healthyRuns(), mod(func(r []themetric.Run) { r[3].False += 10 })},
		{"11_base_vs_more_build_errors", healthyRuns(), mod(func(r []themetric.Run) { r[3].Build += 10 })},
		{"12_timeout_cheaper_than_false_gap", mod(func(r []themetric.Run) { r[3].Timeout += 4 }), mod(func(r []themetric.Run) { r[3].False += 4 })},
		{"13_false_gap_cheaper_than_hidden", mod(func(r []themetric.Run) { r[8].False += 2 }), mod(func(r []themetric.Run) { r[8].Hidden += 2 })},
		{"14_balanced_d_beats_one_weak_run", mod(func(r []themetric.Run) { r[0].D = 0.85; r[1].D = 0.85 }), mod(func(r []themetric.Run) { r[0].D = 0.99; r[1].D = 0.70 })},
		{"15_balanced_speed_beats_one_very_slow", mod(func(r []themetric.Run) {
			r[0].WallSeconds = 8
			r[0].BaseWallSeconds = 8
			r[1].WallSeconds = 8
			r[1].BaseWallSeconds = 8
		}), mod(func(r []themetric.Run) {
			r[0].WallSeconds = 2
			r[0].BaseWallSeconds = 8
			r[1].WallSeconds = 19
			r[1].BaseWallSeconds = 8
		})},
		{"16_big_rigor_gain_beats_tiny_slowdown", mod(func(r []themetric.Run) {
			for i := range r {
				r[i].D = min(1.0, r[i].D+0.05)
				r[i].WallSeconds *= 1.05
			}
		}), healthyRuns()},
		{"17_huge_speedup_beats_tiny_timeout_noise", mod(func(r []themetric.Run) {
			for i := range r {
				r[i].WallSeconds *= 0.5
			}
			r[8].Timeout += 1
		}), healthyRuns()},
		{"18_rigor_drop_not_offset_by_small_speedup", healthyRuns(), mod(func(r []themetric.Run) {
			for i := range r {
				r[i].D *= 0.85
				r[i].WallSeconds *= 0.80
			}
		})},
		{"19_small_run_clean_beats_small_run_false_gaps", healthyRuns(), mod(func(r []themetric.Run) { r[4].False = 6 })},
		{"20_clean_vs_outside_all_one_run", healthyRuns(), mod(func(r []themetric.Run) { r[4].OutsideAll = []string{"p.go:2 is missing from default"} })},
	}

	for _, tc := range pairs {
		ea := themetric.Combine(tc.a...)
		eb := themetric.Combine(tc.b...)
		if ea.Score <= eb.Score {
			t.Errorf("golden pair %s inverted: A=%.4f <= B=%.4f", tc.name, ea.Score, eb.Score)
		}
	}
}

func TestLayer4PerturbationAndPropertyFuzz(t *testing.T) {
	base := themetric.Combine(healthyRuns()...)

	jitter := healthyRuns()
	for i := range jitter {
		jitter[i].WallSeconds *= 1.01
	}
	if delta := math.Abs(base.Score - themetric.Combine(jitter...).Score); delta >= 0.005 {
		t.Errorf("1%% time noise moved score too much: %.5f", delta)
	}

	regressed := healthyRuns()
	for i := range regressed {
		regressed[i].D *= 0.90
	}
	if delta := base.Score - themetric.Combine(regressed...).Score; delta <= 0.035 {
		t.Errorf("10%% detection regression barely moved score: %.5f", delta)
	}

	rng := rand.New(rand.NewPCG(42, 99))
	for trial := range 400 {
		n := 1 + rng.IntN(6)
		runs := make([]themetric.Run, n)
		better := make([]themetric.Run, n)
		scaled := make([]themetric.Run, n)
		factor := 0.25 + rng.Float64()*8.0
		for i := range n {
			refStable := 50 + rng.IntN(400)
			refGaps := 4 + rng.IntN(40)
			foundGaps := refGaps - rng.IntN(max(1, refGaps/6))
			d := 0.2 + rng.Float64()*0.75
			baseWall := 1.0 + rng.Float64()*25.0
			wall := baseWall * (0.5 + rng.Float64()*1.5)
			falseGaps := rng.IntN(3)
			timeouts := rng.IntN(4)

			runs[i] = themetric.Run{
				Name: "r", D: d, RefStable: refStable,
				RefGaps: refGaps, FoundGaps: foundGaps,
				False: falseGaps, Timeout: timeouts,
				WallSeconds: wall, BaseWallSeconds: baseWall,
			}
			better[i] = runs[i]
			better[i].D = min(1.0, d+0.02)
			better[i].WallSeconds = wall * 0.95

			scaled[i] = runs[i]
			scaled[i].WallSeconds = wall * factor
			scaled[i].BaseWallSeconds = baseWall * factor
		}

		eRun := themetric.Combine(runs...)
		eBetter := themetric.Combine(better...)
		eScaled := themetric.Combine(scaled...)

		if eRun.Score <= 0 || eRun.Score > 1 {
			t.Fatalf("trial %d out of (0, 1]: %.6f", trial, eRun.Score)
		}
		if eBetter.Score <= eRun.Score {
			t.Fatalf("trial %d dominance violated: %.6f <= %.6f", trial, eBetter.Score, eRun.Score)
		}
		if math.Abs(eRun.Score-eScaled.Score) > 1e-12 {
			t.Fatalf("trial %d hardware scale drift: %.12f vs %.12f", trial, eRun.Score, eScaled.Score)
		}
	}
}

func TestLayer5BoundaryCliffsAndTreeSnapshots(t *testing.T) {
	// Exact 1% total hidden passes in Combine. Above 1% zeroes Hidden, Fidelity, Rigor, and Score.
	if e := themetric.Combine(themetric.Run{Name: "a", D: 0.9, RefStable: 100, Hidden: 1, WallSeconds: 5}); e.Hidden == 0 || e.Score == 0 {
		t.Errorf("exact 1%% total hidden must pass, got %+v", e)
	}
	// Single Evaluate allows up to 3% on one small target, while Combine caps pooled hidden at 1%.
	if e := themetric.Evaluate(themetric.Run{Name: "a", D: 0.9, RefStable: 200, Hidden: 3, WallSeconds: 5}); e.Hidden == 0 || e.Score == 0 {
		t.Errorf("1.5%% single-run hidden must pass 3%% run ceiling, got %+v", e)
	}
	assert.Prints(t, themetric.Combine(
		themetric.Run{Name: "a", D: 0.9, RefStable: 200, Hidden: 2, WallSeconds: 5, BaseWallSeconds: 5},
		themetric.Run{Name: "neg_ref", D: 0.9, RefStable: -100, False: 1, WallSeconds: 5, BaseWallSeconds: 5},
		themetric.Run{Name: "zero_ref", D: 0.9, RefStable: 0, Hidden: 5, WallSeconds: 5, BaseWallSeconds: 5},
	), `
		M: 0.0000
		  Rigor:       0.0000 (w=0.80, harmonic(Detection, Fidelity)*Coverage^0.30)
		    Detection: 0.9000
		    Coverage:  1.0000
		    Fidelity:  0.0000
		      Hidden:  0.0000
		      Unknown: 0.0000
		      False:   0.0000
		      Build:   0.0000
		      Timeout: 0.0000
		  Speed:       0.5000 (w=0.20)
		Zeroed by:
		  - neg_ref: no stable reference mutants
		  - zero_ref: no stable reference mutants
	`)
	assert.Prints(t, themetric.Combine(themetric.Run{Name: "a", D: 0.9, RefStable: 200, Hidden: 3, WallSeconds: 5, BaseWallSeconds: 5}), `
		M: 0.0000
		  Rigor:       0.0000 (w=0.80, harmonic(Detection, Fidelity)*Coverage^0.30)
		    Detection: 0.9000
		    Coverage:  1.0000
		    Fidelity:  0.0000
		      Hidden:  0.0000
		      Unknown: 1.0000
		      False:   1.0000
		      Build:   1.0000
		      Timeout: 1.0000
		  Speed:       0.5000 (w=0.20)
		Zeroed by:
		  - total hidden 1.50% exceeds 1.00% ceiling
	`)

	// Exact 3% per-run hidden passes. Above 3% zeroes Hidden in Evaluate.
	if e := themetric.Evaluate(themetric.Run{Name: "small", D: 0.9, RefStable: 100, Hidden: 3, WallSeconds: 5}); e.Hidden == 0 || e.Score == 0 {
		t.Errorf("exact 3%% run hidden must pass, got %+v", e)
	}
	if e := themetric.Evaluate(themetric.Run{Name: "small", D: 0.9, RefStable: 100, Hidden: 4, WallSeconds: 5}); e.Hidden != 0 || e.Score != 0 {
		t.Errorf("4%% run hidden must zero Hidden, got %+v", e)
	}

	// Exact 5% unknown and 1-mutant floor pass. Above 5% (>1 mutant) zeroes Unknown.
	if e := themetric.Evaluate(themetric.Run{Name: "a", D: 0.9, RefStable: 100, Unknown: 5, WallSeconds: 5}); e.Unknown == 0 {
		t.Errorf("exact 5%% unknown must pass, got %+v", e)
	}
	if e := themetric.Evaluate(themetric.Run{Name: "tiny", D: 0.9, RefStable: 10, Unknown: 1, WallSeconds: 5}); e.Unknown == 0 {
		t.Errorf("single unknown on tiny target must respect floor=1, got %+v", e)
	}
	if e := themetric.Evaluate(themetric.Run{Name: "tiny", D: 0.9, RefStable: 10, Unknown: 2, WallSeconds: 5}); e.Unknown != 0 || e.Score != 0 {
		t.Errorf("2/10 (20%%) unknown must zero Unknown, got %+v", e)
	}

	// Per-run gap coverage: 25% missed and 2-line floor pass. Exceeding both zeroes Coverage.
	if e := themetric.Evaluate(themetric.Run{Name: "a", D: 0.9, RefStable: 100, RefGaps: 20, FoundGaps: 15, WallSeconds: 5}); e.Coverage == 0 {
		t.Errorf("exact 25%% missed must pass in Evaluate, got %+v", e)
	}
	if e := themetric.Evaluate(themetric.Run{Name: "a", D: 0.9, RefStable: 100, RefGaps: 20, FoundGaps: 14, WallSeconds: 5}); e.Coverage != 0 || e.Score != 0 {
		t.Errorf("30%% missed must zero Coverage in Evaluate, got %+v", e)
	}
	if e := themetric.Evaluate(themetric.Run{Name: "tiny", D: 0.9, RefStable: 50, RefGaps: 4, FoundGaps: 2, WallSeconds: 5}); e.Coverage == 0 {
		t.Errorf("2 missed on 4-gap target must respect 2-line floor, got %+v", e)
	}
	if e := themetric.Evaluate(themetric.Run{Name: "tiny", D: 0.9, RefStable: 50, RefGaps: 4, FoundGaps: 1, WallSeconds: 5}); e.Coverage != 0 {
		t.Errorf("3 missed on 4-gap target must zero Coverage, got %+v", e)
	}
	if e := themetric.Evaluate(themetric.Run{Name: "tiny", D: 0.9, RefStable: 50, RefGaps: 2, FoundGaps: 0, WallSeconds: 5}); e.Coverage != 0 {
		t.Errorf("0/2 found gaps must zero Coverage, got %+v", e)
	}

	// Total gap coverage in Combine: 80/100 passes. 79/100 zeroes Coverage, Rigor, and Score.
	if e := themetric.Combine(
		themetric.Run{Name: "a", D: 0.9, RefStable: 100, RefGaps: 50, FoundGaps: 40, WallSeconds: 5},
		themetric.Run{Name: "b", D: 0.9, RefStable: 100, RefGaps: 50, FoundGaps: 40, WallSeconds: 5},
	); e.Coverage == 0 {
		t.Errorf("exact 80/100 total gaps must pass, got %+v", e)
	}
	assert.Prints(t, themetric.Combine(
		themetric.Run{Name: "a", D: 0.9, RefStable: 100, RefGaps: 50, FoundGaps: 40, WallSeconds: 5, BaseWallSeconds: 5},
		themetric.Run{Name: "b", D: 0.9, RefStable: 100, RefGaps: 50, FoundGaps: 39, WallSeconds: 5, BaseWallSeconds: 5},
	), `
		M: 0.0000
		  Rigor:       0.0000 (w=0.80, harmonic(Detection, Fidelity)*Coverage^0.30)
		    Detection: 0.9000
		    Coverage:  0.0000
		    Fidelity:  1.0000
		      Hidden:  1.0000
		      Unknown: 1.0000
		      False:   1.0000
		      Build:   1.0000
		      Timeout: 1.0000
		  Speed:       0.5000 (w=0.20)
		Zeroed by:
		  - total gap coverage 79/100 below 80.00% floor
	`)

	// Total 2-line floor: 3/5 total gaps misses 2 lines (40%) and still passes.
	if e := themetric.Combine(themetric.Run{Name: "a", D: 0.9, RefStable: 50, RefGaps: 5, FoundGaps: 3, WallSeconds: 5}); e.Coverage == 0 {
		t.Errorf("3/5 gaps must respect total 2-line floor, got %+v", e)
	}

	// Negative or zero RefGaps and FoundGaps above RefGaps normalize cleanly to 1.
	if e := themetric.Combine(
		themetric.Run{Name: "edge", D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 80, WallSeconds: 5},
		themetric.Run{Name: "neg_gaps", D: 0.9, RefStable: 100, RefGaps: -2, FoundGaps: 0, WallSeconds: 5},
	); !(math.Abs(e.Coverage-math.Sqrt(82.0/102.0)) <= 1e-12) {
		t.Errorf("negative RefGaps must behave as no reference gaps, got %+v", e)
	}
	if e := themetric.Evaluate(themetric.Run{Name: "over_gaps", D: 0.9, RefStable: 100, RefGaps: 10, FoundGaps: 15, WallSeconds: 5}); e.Coverage != 1 {
		t.Errorf("FoundGaps > RefGaps must clamp to 1, got %.4f", e.Coverage)
	}
	assert.Prints(t, themetric.Combine(
		themetric.Run{Name: "over_gaps", D: 0.9, RefStable: 100, RefGaps: 10, FoundGaps: 30, WallSeconds: 5, BaseWallSeconds: 5},
		themetric.Run{Name: "under_gaps", D: 0.9, RefStable: 100, RefGaps: 10, FoundGaps: 5, WallSeconds: 5, BaseWallSeconds: 5},
	), `
		M: 0.0000
		  Rigor:       0.0000 (w=0.80, harmonic(Detection, Fidelity)*Coverage^0.30)
		    Detection: 0.9000
		    Coverage:  0.0000
		    Fidelity:  1.0000
		      Hidden:  1.0000
		      Unknown: 1.0000
		      False:   1.0000
		      Build:   1.0000
		      Timeout: 1.0000
		  Speed:       0.5000 (w=0.20)
		Zeroed by:
		  - under_gaps: covered 5/10 gap lines
		  - total gap coverage 15/20 below 80.00% floor
	`)
	assert.Prints(t, themetric.Combine(themetric.Run{
		Name: "neg_found", D: 0.9, RefStable: 100, RefGaps: 10, FoundGaps: -2, WallSeconds: 5, BaseWallSeconds: 5,
	}), `
		M: 0.0000
		  Rigor:       0.0000 (w=0.80, harmonic(Detection, Fidelity)*Coverage^0.30)
		    Detection: 0.9000
		    Coverage:  0.0000
		    Fidelity:  1.0000
		      Hidden:  1.0000
		      Unknown: 1.0000
		      False:   1.0000
		      Build:   1.0000
		      Timeout: 1.0000
		  Speed:       0.5000 (w=0.20)
		Zeroed by:
		  - neg_found: covered 0/10 gap lines
		  - total gap coverage 0/10 below 80.00% floor
	`)

	// Per-run error budget: 20% passes, >20% (> weightFalse) zeroes Fidelity, single False on tiny target passes.
	if e := themetric.Evaluate(themetric.Run{Name: "a", D: 0.9, RefStable: 100, False: 10, WallSeconds: 5}); e.Fidelity == 0 {
		t.Errorf("exact 20%% error budget must pass, got %+v", e)
	}
	if e := themetric.Evaluate(themetric.Run{Name: "a", D: 0.9, RefStable: 100, False: 11, WallSeconds: 5}); e.Fidelity != 0 {
		t.Errorf("22%% error budget must zero Fidelity, got %+v", e)
	}
	if e := themetric.Evaluate(themetric.Run{Name: "tiny", D: 0.9, RefStable: 8, False: 1, WallSeconds: 5}); e.Fidelity == 0 {
		t.Errorf("single False (errs == weightFalse) on tiny target must pass, got %+v", e)
	}

	// Slowdown: exact 2.5x passes. Above 2.5x at >=1.0s base zeroes Speed. Sub-1.0s base ignores fork jitter.
	if e := themetric.Evaluate(themetric.Run{Name: "a", D: 0.9, RefStable: 100, WallSeconds: 5.0, BaseWallSeconds: 2.0}); e.Speed == 0 {
		t.Errorf("exact 2.5x slowdown must pass, got %+v", e)
	}
	if e := themetric.Evaluate(themetric.Run{Name: "a", D: 0.9, RefStable: 100, WallSeconds: 2.51, BaseWallSeconds: 1.0}); e.Speed != 0 {
		t.Errorf("2.51x at 1.0s base must zero Speed, got %+v", e)
	}
	if e := themetric.Evaluate(themetric.Run{Name: "a", D: 0.9, RefStable: 100, WallSeconds: 3.0, BaseWallSeconds: 0.99}); e.Speed == 0 {
		t.Errorf("sub-1s base must not zero Speed on jitter, got %+v", e)
	}

	assert.Prints(t, themetric.Combine(healthyRuns()...), `
		M: 0.8336
		  Rigor:       0.9473 (w=0.80, harmonic(Detection, Fidelity)*Coverage^0.30)
		    Detection: 0.9065
		    Coverage:  1.0000
		    Fidelity:  0.9935
		      Hidden:  0.9994
		      Unknown: 1.0000
		      False:   0.9970
		      Build:   1.0000
		      Timeout: 0.9971
		  Speed:       0.5000 (w=0.20)
	`)

	assert.Prints(t, themetric.Combine(
		themetric.Run{
			Name:            "alpha",
			D:               0.80,
			Crowded:         []string{"alpha.go:7 has 2 mutants"},
			OutsideAll:      []string{"alpha.go:9 is missing from default"},
			RefStable:       100,
			RefGaps:         10,
			FoundGaps:       5,
			Hidden:          4,
			False:           12,
			Unknown:         2,
			WallSeconds:     6.0,
			BaseWallSeconds: 2.0,
		},
		themetric.Run{
			Name:            "beta",
			D:               0.90,
			RefStable:       100,
			RefGaps:         10,
			FoundGaps:       9,
			Hidden:          1,
			False:           1,
			Unknown:         8,
			Build:           1,
			Timeout:         2,
			WallSeconds:     3.0,
			BaseWallSeconds: 2.0,
		},
	), `
		M: 0.0000
		  Rigor:       0.0000 (w=0.80, harmonic(Detection, Fidelity)*Coverage^0.30)
		    Detection: 0.0000
		    Coverage:  0.0000
		    Fidelity:  0.0000
		      Hidden:  0.0000
		      Unknown: 0.0000
		      False:   0.8781
		      Build:   0.9900
		      Timeout: 0.9950
		  Speed:       0.0000 (w=0.20)
		Zeroed by:
		  - alpha: crowded (alpha.go:7 has 2 mutants)
		  - alpha: outside -all (alpha.go:9 is missing from default)
		  - alpha: hidden 4.00% exceeds 3.00% ceiling
		  - alpha: error budget 48.00% exceeds 20.00% ceiling
		  - alpha: slowed 6.00s vs 2.00s base
		  - beta: unknown 8.00% exceeds 5.00% ceiling
		  - beta: error budget 26.00% exceeds 20.00% ceiling
		  - total hidden 2.50% exceeds 1.00% ceiling
		  - total gap coverage 14/20 below 80.00% floor
	`)
}
