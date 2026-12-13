package themetric_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/themetric"
)

func healthyRuns() []themetric.RepoRun {
	return []themetric.RepoRun{
		{Repo: "glob", D: 0.80, Stable: 388, RefStable: 395, RefGaps: 126, FoundGaps: 126, Timeout: 2, WallSeconds: 4.8, BaseWallSeconds: 4.8},
		{Repo: "go-humanize", D: 0.89, Stable: 254, RefStable: 258, RefGaps: 4, FoundGaps: 4, WallSeconds: 3.3, BaseWallSeconds: 3.3},
		{Repo: "go-version", D: 0.84, Stable: 137, RefStable: 140, RefGaps: 11, FoundGaps: 11, WallSeconds: 1.8, BaseWallSeconds: 1.8},
		{Repo: "semver", D: 0.94, Stable: 378, RefStable: 381, RefGaps: 63, FoundGaps: 63, WallSeconds: 5.5, BaseWallSeconds: 5.5},
		{Repo: "shlex", D: 1.00, Stable: 64, RefStable: 65, RefGaps: 24, FoundGaps: 24, WallSeconds: 1.2, BaseWallSeconds: 1.2},
		{Repo: "uuid", D: 0.91, Stable: 249, RefStable: 256, RefGaps: 62, FoundGaps: 62, False: 2, Timeout: 7, WallSeconds: 6.0, BaseWallSeconds: 6.0},
		{Repo: "bloom", D: 0.82, Stable: 163, RefStable: 164, RefGaps: 11, FoundGaps: 11, WallSeconds: 2.4, BaseWallSeconds: 2.4},
		{Repo: "sjson", D: 1.00, Stable: 272, RefStable: 274, RefGaps: 69, FoundGaps: 69, Timeout: 1, WallSeconds: 24.0, BaseWallSeconds: 24.0},
		{Repo: "decimal", D: 0.94, Stable: 776, RefStable: 778, RefGaps: 56, FoundGaps: 56, Hidden: 1, False: 1, Timeout: 17, WallSeconds: 22.0, BaseWallSeconds: 22.0},
		{Repo: "xstrings", D: 0.95, Stable: 506, RefStable: 510, RefGaps: 22, FoundGaps: 22, False: 3, WallSeconds: 7.5, BaseWallSeconds: 7.5},
	}
}

func cloneRuns(runs []themetric.RepoRun) []themetric.RepoRun {
	out := make([]themetric.RepoRun, len(runs))
	copy(out, runs)
	return out
}

func TestLayer1BoundaryMonotonicityAndScaleInvariance(t *testing.T) {
	if e := themetric.Evaluate(nil); e.Score != 0 {
		t.Fatalf("empty runs must score 0, got %.4f", e.Score)
	}

	extremes := [][]themetric.RepoRun{
		{{Repo: "nan_d", D: math.NaN(), Stable: 100, WallSeconds: 5}},
		{{Repo: "zero_d", D: 0, Stable: 100, WallSeconds: 5}},
		{{Repo: "neg_d", D: -0.2, Stable: 100, WallSeconds: 5}},
		{{Repo: "inf_t", D: 0.9, Stable: 100, WallSeconds: math.Inf(1)}},
		{{Repo: "neg_inf_t", D: 0.9, Stable: 100, WallSeconds: math.Inf(-1)}},
		{{Repo: "nan_t", D: 0.9, Stable: 100, WallSeconds: math.NaN()}},
		{{Repo: "neg_t", D: 0.9, Stable: 100, WallSeconds: -5}},
		{{Repo: "nan_base_t", D: 0.9, Stable: 100, WallSeconds: 5, BaseWallSeconds: math.NaN()}},
		{{Repo: "inf_base_t", D: 0.9, Stable: 100, WallSeconds: 5, BaseWallSeconds: math.Inf(1)}},
		{{Repo: "neg_base_t", D: 0.9, Stable: 100, WallSeconds: 5, BaseWallSeconds: -1}},
		{{Repo: "zero_stable", D: 0.9, Stable: 0, WallSeconds: 5}},
		{{Repo: "neg_stable", D: 0.9, Stable: -5, WallSeconds: 5}},
		{{Repo: "over_d", D: 2.5, Stable: 100, WallSeconds: 0}},
	}
	for _, runs := range extremes {
		e := themetric.Evaluate(runs)
		if math.IsNaN(e.Score) || math.IsInf(e.Score, 0) || e.Score < 0 || e.Score > 1 {
			t.Fatalf("%s produced invalid score: %v", runs[0].Repo, e.Score)
		}
	}

	assert.Prints(t, themetric.Evaluate([]themetric.RepoRun{{Repo: "over_d", D: 2.5, Stable: 100, WallSeconds: 0}}), `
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

	assert.Prints(t, themetric.Evaluate([]themetric.RepoRun{{Repo: "zero_d", D: 0, Stable: 0, WallSeconds: 5, BaseWallSeconds: 5}}), `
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

	// Two-repo geometric mean checks non-unit count (>1) on Coverage and Unknown.
	twoRepo := themetric.Evaluate([]themetric.RepoRun{
		{Repo: "r1", D: 0.80, RefStable: 100, RefGaps: 10, FoundGaps: 9, Unknown: 2, WallSeconds: 5, BaseWallSeconds: 5},
		{Repo: "r2", D: 0.80, RefStable: 100, RefGaps: 10, FoundGaps: 8, Unknown: 4, WallSeconds: 5, BaseWallSeconds: 5},
	})
	wantCov := math.Sqrt((11.0 / 12.0) * (10.0 / 12.0))
	wantUnk := math.Sqrt(math.Exp(-0.04) * math.Exp(-0.08))
	if math.Abs(twoRepo.Coverage-wantCov) > 1e-12 || math.Abs(twoRepo.Unknown-wantUnk) > 1e-12 {
		t.Fatalf("two-repo geom mean mismatch: cov=%.6f (want %.6f) unk=%.6f (want %.6f)",
			twoRepo.Coverage, wantCov, twoRepo.Unknown, wantUnk)
	}

	assert.Prints(t, themetric.Evaluate([]themetric.RepoRun{{
		Repo: "neg_counts", D: 1, RefStable: 100,
		Hidden: -2, Unknown: -3, False: -4, Build: -5, Timeout: -6,
		WallSeconds: 0,
	}}), `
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

	base := healthyRuns()
	baseEval := themetric.Evaluate(base)

	// Fidelity equals the exact product of its 5 error leaves when budget holds.
	wantFidelity := baseEval.Hidden * baseEval.Unknown * baseEval.False * baseEval.Build * baseEval.Timeout
	if math.Abs(baseEval.Fidelity-wantFidelity) > 1e-12 {
		t.Fatalf("Fidelity %.12f != leaf product %.12f", baseEval.Fidelity, wantFidelity)
	}

	betterD := cloneRuns(base)
	betterD[0].D = 0.95
	if got := themetric.Evaluate(betterD).Score; got <= baseEval.Score {
		t.Errorf("higher D must raise score: %.4f <= %.4f", got, baseEval.Score)
	}

	betterF := cloneRuns(base)
	betterF[8].Hidden = 0
	betterF[8].Timeout = 0
	if got := themetric.Evaluate(betterF).Score; got <= baseEval.Score {
		t.Errorf("fewer errors must raise score: %.4f <= %.4f", got, baseEval.Score)
	}

	faster := cloneRuns(base)
	faster[7].WallSeconds = 12.0
	if got := themetric.Evaluate(faster).Score; got <= baseEval.Score {
		t.Errorf("faster wall time must raise score: %.4f <= %.4f", got, baseEval.Score)
	}

	fastSub2 := []themetric.RepoRun{{Repo: "shlex", D: 1, Stable: 65, WallSeconds: 0.8}}
	slowSub2 := []themetric.RepoRun{{Repo: "shlex", D: 1, Stable: 65, WallSeconds: 1.8}}
	if themetric.Evaluate(slowSub2).Score >= themetric.Evaluate(fastSub2).Score {
		t.Errorf("sub-2s slowdown (0.8s -> 1.8s) must strictly lower standalone score")
	}
	slowerShlex := cloneRuns(base)
	slowerShlex[4].WallSeconds = 1.8
	if themetric.Evaluate(slowerShlex).Score >= baseEval.Score {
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
	deltaMac := themetric.Evaluate(prMac).Score - baseEval.Score
	deltaCI := themetric.Evaluate(prCI).Score - themetric.Evaluate(baseCI).Score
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
		e := themetric.Evaluate(gamed)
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
		eb := themetric.Evaluate(base)
		eg := themetric.Evaluate(gamed)
		if len(eg.Reasons) != 0 {
			t.Fatalf("expected 19%% drop to stay inside cliff, got %v", eg.Reasons)
		}
		if eg.Score >= eb.Score {
			t.Fatalf("sneaky 19%% gap drop + 15%% speedup beat baseline: gamed=%.4f >= base=%.4f", eg.Score, eb.Score)
		}
	})

	t.Run("shrinking_reported_stable_cannot_move_fixed_ref_denominator", func(t *testing.T) {
		honest := []themetric.RepoRun{{Repo: "a", D: 0.9, Stable: 100, RefStable: 100, False: 5, WallSeconds: 5}}
		shrunk := []themetric.RepoRun{{Repo: "a", D: 0.9, Stable: 10, RefStable: 100, False: 5, WallSeconds: 5}}
		bloated := []themetric.RepoRun{{Repo: "a", D: 0.9, Stable: 500, RefStable: 100, False: 5, WallSeconds: 5}}
		want := themetric.Evaluate(honest).Fidelity
		if got := themetric.Evaluate(shrunk).Fidelity; got != want {
			t.Errorf("shrinking Stable changed RefStable-locked fidelity: %.4f != %.4f", got, want)
		}
		if got := themetric.Evaluate(bloated).Fidelity; got != want {
			t.Errorf("bloating Stable diluted RefStable-locked fidelity: %.4f != %.4f", got, want)
		}
	})

	t.Run("renaming_false_or_timeout_to_unknown_never_raises_score", func(t *testing.T) {
		base := healthyRuns()
		renamed := cloneRuns(base)
		renamed[5].False = 0
		renamed[5].Timeout = 4
		renamed[5].Unknown = 5
		if themetric.Evaluate(renamed).Score >= themetric.Evaluate(base).Score {
			t.Fatalf("renaming errors to Unknown must not raise score")
		}
	})

	t.Run("small_repo_hidden_gap_sacrifice_zeroes_hidden_leaf", func(t *testing.T) {
		runs := healthyRuns()
		runs[4].Hidden = 5
		e := themetric.Evaluate(runs)
		if e.Hidden != 0 || e.Fidelity != 0 || e.Score != 0 {
			t.Fatalf("sacrificing small repo must zero Hidden leaf and Score, got %+v", e)
		}
	})

	t.Run("big_repo_speedup_masking_small_repo_slowdowns", func(t *testing.T) {
		base := healthyRuns()
		gamed := cloneRuns(base)
		gamed[7].WallSeconds = 19.0
		gamed[8].WallSeconds = 17.0
		for _, idx := range []int{0, 1, 2, 3, 4, 6} {
			gamed[idx].WallSeconds += 1.5
		}
		if themetric.Evaluate(gamed).Score >= themetric.Evaluate(base).Score {
			t.Fatalf("slowing 6 small repos to shave 2 big repos must lower M")
		}
	})

	t.Run("global_hidden_ceiling_cannot_be_bought_with_speed", func(t *testing.T) {
		runs := healthyRuns()
		for i := range runs {
			runs[i].WallSeconds = 0.5
			runs[i].Hidden = int(math.Ceil(float64(runs[i].RefStable) * 0.015))
		}
		e := themetric.Evaluate(runs)
		if e.Hidden != 0 || e.Score != 0 {
			t.Fatalf(">1%% global hidden must zero Hidden and Score even at 0.5s, got %+v", e)
		}
	})

	t.Run("crowded_line_zeroes_detection_at_leaf_boundary", func(t *testing.T) {
		runs := healthyRuns()
		runs[0].D = 1.0
		runs[0].Crowded = []string{"glob.go:12 has 3 mutants"}
		e := themetric.Evaluate(runs)
		if e.Detection != 0 || e.Rigor != 0 || e.Score != 0 {
			t.Fatalf("crowded line must zero Detection at leaf boundary, got %+v", e)
		}
	})

	t.Run("outside_all_zeroes_coverage_at_leaf_boundary", func(t *testing.T) {
		runs := healthyRuns()
		runs[4].OutsideAll = []string{"shlex.go:40 is missing from default"}
		e := themetric.Evaluate(runs)
		if e.Coverage != 0 || e.Rigor != 0 || e.Score != 0 {
			t.Fatalf("outside -all must zero Coverage at leaf boundary, got %+v", e)
		}
	})
}

func TestLayer3GoldenPairs(t *testing.T) {
	mod := func(fn func([]themetric.RepoRun)) []themetric.RepoRun {
		r := healthyRuns()
		fn(r)
		return r
	}

	pairs := []struct {
		name string
		a, b []themetric.RepoRun
	}{
		{"01_healthy_vs_crowded_line", healthyRuns(), mod(func(r []themetric.RepoRun) { r[0].Crowded = []string{"p.go:1 has 2 mutants"} })},
		{"02_healthy_vs_repo_hidden_trip", healthyRuns(), mod(func(r []themetric.RepoRun) { r[4].Hidden = 3 })},
		{"03_healthy_vs_global_hidden_trip", healthyRuns(), mod(func(r []themetric.RepoRun) { r[8].Hidden = 20; r[9].Hidden = 15 })},
		{"04_healthy_vs_zero_d_one_repo", healthyRuns(), mod(func(r []themetric.RepoRun) { r[2].D = 0 })},
		{"05_healthy_vs_error_budget_trip", healthyRuns(), mod(func(r []themetric.RepoRun) { r[2].False = 100 })},
		{"06_higher_d_glob_vs_base", mod(func(r []themetric.RepoRun) { r[0].D = 0.90 }), healthyRuns()},
		{"07_zero_errors_vs_base", mod(func(r []themetric.RepoRun) { r[8].Hidden = 0; r[8].False = 0; r[8].Timeout = 0 }), healthyRuns()},
		{"08_faster_sjson_vs_base", mod(func(r []themetric.RepoRun) { r[7].WallSeconds = 12 }), healthyRuns()},
		{"09_base_vs_slower_all", healthyRuns(), mod(func(r []themetric.RepoRun) {
			for i := range r {
				r[i].WallSeconds *= 1.5
			}
		})},
		{"10_base_vs_more_false_gaps", healthyRuns(), mod(func(r []themetric.RepoRun) { r[3].False += 10 })},
		{"11_base_vs_more_build_errors", healthyRuns(), mod(func(r []themetric.RepoRun) { r[3].Build += 10 })},
		{"12_timeout_cheaper_than_false_gap", mod(func(r []themetric.RepoRun) { r[3].Timeout += 4 }), mod(func(r []themetric.RepoRun) { r[3].False += 4 })},
		{"13_false_gap_cheaper_than_hidden", mod(func(r []themetric.RepoRun) { r[8].False += 2 }), mod(func(r []themetric.RepoRun) { r[8].Hidden += 2 })},
		{"14_balanced_d_beats_one_weak_repo", mod(func(r []themetric.RepoRun) { r[0].D = 0.85; r[1].D = 0.85 }), mod(func(r []themetric.RepoRun) { r[0].D = 0.99; r[1].D = 0.70 })},
		{"15_balanced_speed_beats_one_very_slow", mod(func(r []themetric.RepoRun) {
			r[0].WallSeconds = 8
			r[0].BaseWallSeconds = 8
			r[1].WallSeconds = 8
			r[1].BaseWallSeconds = 8
		}), mod(func(r []themetric.RepoRun) {
			r[0].WallSeconds = 2
			r[0].BaseWallSeconds = 8
			r[1].WallSeconds = 19
			r[1].BaseWallSeconds = 8
		})},
		{"16_big_rigor_gain_beats_tiny_slowdown", mod(func(r []themetric.RepoRun) {
			for i := range r {
				r[i].D = min(1.0, r[i].D+0.05)
				r[i].WallSeconds *= 1.05
			}
		}), healthyRuns()},
		{"17_huge_speedup_beats_tiny_timeout_noise", mod(func(r []themetric.RepoRun) {
			for i := range r {
				r[i].WallSeconds *= 0.5
			}
			r[8].Timeout += 1
		}), healthyRuns()},
		{"18_rigor_drop_not_offset_by_small_speedup", healthyRuns(), mod(func(r []themetric.RepoRun) {
			for i := range r {
				r[i].D *= 0.85
				r[i].WallSeconds *= 0.80
			}
		})},
		{"19_small_repo_clean_beats_small_repo_false_gaps", healthyRuns(), mod(func(r []themetric.RepoRun) { r[4].False = 6 })},
		{"20_clean_vs_outside_all_one_repo", healthyRuns(), mod(func(r []themetric.RepoRun) { r[4].OutsideAll = []string{"p.go:2 is missing from default"} })},
	}

	for _, tc := range pairs {
		ea := themetric.Evaluate(tc.a)
		eb := themetric.Evaluate(tc.b)
		if ea.Score <= eb.Score {
			t.Errorf("golden pair %s inverted: A=%.4f <= B=%.4f", tc.name, ea.Score, eb.Score)
		}
	}
}

func TestLayer4PerturbationAndPropertyFuzz(t *testing.T) {
	base := themetric.Evaluate(healthyRuns())

	jitter := healthyRuns()
	for i := range jitter {
		jitter[i].WallSeconds *= 1.01
	}
	if delta := math.Abs(base.Score - themetric.Evaluate(jitter).Score); delta >= 0.005 {
		t.Errorf("1%% time noise moved score too much: %.5f", delta)
	}

	regressed := healthyRuns()
	for i := range regressed {
		regressed[i].D *= 0.90
	}
	if delta := base.Score - themetric.Evaluate(regressed).Score; delta <= 0.035 {
		t.Errorf("10%% detection regression barely moved score: %.5f", delta)
	}

	rng := rand.New(rand.NewPCG(42, 99))
	for trial := range 400 {
		n := 1 + rng.IntN(6)
		runs := make([]themetric.RepoRun, n)
		better := make([]themetric.RepoRun, n)
		scaled := make([]themetric.RepoRun, n)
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

			runs[i] = themetric.RepoRun{
				Repo: "r", D: d, RefStable: refStable,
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

		eRun := themetric.Evaluate(runs)
		eBetter := themetric.Evaluate(better)
		eScaled := themetric.Evaluate(scaled)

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
	// Exact 1% global hidden passes. Above 1% zeroes Hidden.
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, Hidden: 1, WallSeconds: 5}}); e.Hidden == 0 || e.Score == 0 {
		t.Errorf("exact 1%% global hidden must pass, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 200, Hidden: 3, WallSeconds: 5}}); e.Hidden != 0 || e.Score != 0 {
		t.Errorf("1.5%% global hidden must zero Hidden, got %+v", e)
	}

	// Exact 3% repo hidden passes when global <= 1%. Above 3% zeroes Hidden.
	if e := themetric.Evaluate([]themetric.RepoRun{
		{Repo: "big", D: 0.9, RefStable: 1000, WallSeconds: 5},
		{Repo: "small", D: 0.9, RefStable: 100, Hidden: 3, WallSeconds: 5},
	}); e.Hidden == 0 || e.Score == 0 {
		t.Errorf("exact 3%% repo hidden must pass, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{
		{Repo: "big", D: 0.9, RefStable: 1000, WallSeconds: 5},
		{Repo: "small", D: 0.9, RefStable: 100, Hidden: 4, WallSeconds: 5},
	}); e.Hidden != 0 || e.Score != 0 {
		t.Errorf("4%% repo hidden must zero Hidden, got %+v", e)
	}

	// Exact 5% unknown and 1-mutant floor pass. Above 5% (>1 mutant) zeroes Unknown.
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, Unknown: 5, WallSeconds: 5}}); e.Unknown == 0 {
		t.Errorf("exact 5%% unknown must pass, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "tiny", D: 0.9, RefStable: 10, Unknown: 1, WallSeconds: 5}}); e.Unknown == 0 {
		t.Errorf("single unknown on tiny repo must respect floor=1, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "tiny", D: 0.9, RefStable: 10, Unknown: 2, WallSeconds: 5}}); e.Unknown != 0 || e.Score != 0 {
		t.Errorf("2/10 (20%%) unknown must zero Unknown, got %+v", e)
	}

	// Repo gap coverage: 25% missed and 2-line floor pass. Exceeding both zeroes Coverage.
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, RefGaps: 20, FoundGaps: 16, WallSeconds: 5}}); e.Coverage == 0 {
		t.Errorf("exact 20%% missed must pass, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{
		{Repo: "big", D: 0.9, RefStable: 500, RefGaps: 100, FoundGaps: 100, WallSeconds: 5},
		{Repo: "a", D: 0.9, RefStable: 100, RefGaps: 20, FoundGaps: 15, WallSeconds: 5},
	}); e.Coverage == 0 {
		t.Errorf("exact 25%% repo missed with healthy global must pass, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{
		{Repo: "big", D: 0.9, RefStable: 500, RefGaps: 100, FoundGaps: 100, WallSeconds: 5},
		{Repo: "a", D: 0.9, RefStable: 100, RefGaps: 20, FoundGaps: 14, WallSeconds: 5},
	}); e.Coverage != 0 || e.Score != 0 {
		t.Errorf("30%% repo missed must zero Coverage, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "tiny", D: 0.9, RefStable: 50, RefGaps: 4, FoundGaps: 2, WallSeconds: 5}}); e.Coverage == 0 {
		t.Errorf("2 missed on 4-gap repo must respect 2-line floor, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "tiny", D: 0.9, RefStable: 50, RefGaps: 4, FoundGaps: 1, WallSeconds: 5}}); e.Coverage != 0 {
		t.Errorf("3 missed on 4-gap repo must zero Coverage, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "tiny", D: 0.9, RefStable: 50, RefGaps: 2, FoundGaps: 0, WallSeconds: 5}}); e.Coverage != 0 {
		t.Errorf("0/2 found gaps must zero Coverage, got %+v", e)
	}

	// Global gap coverage: 80/100 passes. 79/100 (spread at 21% per repo) zeroes corpus Coverage.
	if e := themetric.Evaluate([]themetric.RepoRun{
		{Repo: "a", D: 0.9, RefStable: 100, RefGaps: 50, FoundGaps: 40, WallSeconds: 5},
		{Repo: "b", D: 0.9, RefStable: 100, RefGaps: 50, FoundGaps: 40, WallSeconds: 5},
	}); e.Coverage == 0 {
		t.Errorf("exact 80/100 global gaps must pass, got %+v", e)
	}
	assert.Prints(t, themetric.Evaluate([]themetric.RepoRun{
		{Repo: "a", D: 0.9, RefStable: 100, RefGaps: 50, FoundGaps: 40, WallSeconds: 5, BaseWallSeconds: 5},
		{Repo: "b", D: 0.9, RefStable: 100, RefGaps: 50, FoundGaps: 39, WallSeconds: 5, BaseWallSeconds: 5},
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
		  - global gap coverage 79/100 below 80.00% floor
	`)

	// Global 2-line floor: 3/5 global gaps misses 2 lines (40%) and still passes.
	if e := themetric.Evaluate([]themetric.RepoRun{
		{Repo: "a", D: 0.9, RefStable: 50, RefGaps: 5, FoundGaps: 3, WallSeconds: 5},
	}); e.Coverage == 0 {
		t.Errorf("3/5 gaps must respect global 2-line floor, got %+v", e)
	}

	// Negative or zero RefGaps and FoundGaps above RefGaps normalize cleanly to 1.
	if e := themetric.Evaluate([]themetric.RepoRun{
		{Repo: "edge", D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 80, WallSeconds: 5},
		{Repo: "neg_gaps", D: 0.9, RefStable: 100, RefGaps: -2, FoundGaps: 0, WallSeconds: 5},
	}); !(math.Abs(e.Coverage-math.Sqrt(82.0/102.0)) <= 1e-12) {
		t.Errorf("negative RefGaps must behave as no reference gaps, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{
		{Repo: "over_gaps", D: 0.9, RefStable: 100, RefGaps: 10, FoundGaps: 15, WallSeconds: 5},
	}); e.Coverage != 1 {
		t.Errorf("FoundGaps > RefGaps must clamp to 1, got %.4f", e.Coverage)
	}
	assert.Prints(t, themetric.Evaluate([]themetric.RepoRun{
		{Repo: "neg_found", D: 0.9, RefStable: 100, RefGaps: 10, FoundGaps: -2, WallSeconds: 5, BaseWallSeconds: 5},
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
		  - global gap coverage 0/10 below 80.00% floor
	`)

	// Repo error budget: 20% passes, >20% (> weightFalse) zeroes Fidelity, single False on tiny repo passes.
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, False: 10, WallSeconds: 5}}); e.Fidelity == 0 {
		t.Errorf("exact 20%% error budget must pass, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, False: 11, WallSeconds: 5}}); e.Fidelity != 0 {
		t.Errorf("22%% error budget must zero Fidelity, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "tiny", D: 0.9, RefStable: 8, False: 1, WallSeconds: 5}}); e.Fidelity == 0 {
		t.Errorf("single False (errs == weightFalse) on tiny repo must pass, got %+v", e)
	}

	// Repo slowdown: exact 2.5x passes. Above 2.5x at >=1.0s base zeroes Speed. Sub-1.0s base ignores fork jitter.
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, WallSeconds: 5.0, BaseWallSeconds: 2.0}}); e.Speed == 0 {
		t.Errorf("exact 2.5x slowdown must pass, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, WallSeconds: 2.51, BaseWallSeconds: 1.0}}); e.Speed != 0 {
		t.Errorf("2.51x at 1.0s base must zero Speed, got %+v", e)
	}
	if e := themetric.Evaluate([]themetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, WallSeconds: 3.0, BaseWallSeconds: 0.99}}); e.Speed == 0 {
		t.Errorf("sub-1s base must not zero Speed on jitter, got %+v", e)
	}

	assert.Prints(t, themetric.Evaluate(healthyRuns()), `
		M: 0.8341
		  Rigor:       0.9480 (w=0.80, harmonic(Detection, Fidelity)*Coverage^0.30)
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

	assert.Prints(t, themetric.Evaluate([]themetric.RepoRun{
		{
			Repo:            "alpha",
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
		{
			Repo:            "beta",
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
	}), `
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
		  - global hidden 2.50% exceeds 1.00% ceiling
		  - global gap coverage 14/20 below 80.00% floor
	`)
}
