package benchmetric_test

import (
	"math"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/benchmetric"
)

func healthyRuns() []benchmetric.RepoRun {
	return []benchmetric.RepoRun{
		{Repo: "glob", D: 0.80, Stable: 388, Timeout: 2, WallSeconds: 4.8},
		{Repo: "go-humanize", D: 0.89, Stable: 254, WallSeconds: 3.3},
		{Repo: "go-version", D: 0.84, Stable: 137, WallSeconds: 1.8},
		{Repo: "semver", D: 0.94, Stable: 378, WallSeconds: 5.5},
		{Repo: "shlex", D: 1.00, Stable: 64, WallSeconds: 1.2},
		{Repo: "uuid", D: 0.91, Stable: 249, False: 2, Timeout: 7, WallSeconds: 6.0},
		{Repo: "bloom", D: 0.82, Stable: 163, WallSeconds: 2.4},
		{Repo: "sjson", D: 1.00, Stable: 272, Timeout: 1, WallSeconds: 24.0},
		{Repo: "decimal", D: 0.94, Stable: 776, Hidden: 1, False: 1, Timeout: 17, WallSeconds: 22.0},
		{Repo: "xstrings", D: 0.95, Stable: 506, False: 3, WallSeconds: 7.5},
	}
}

func cloneRuns(runs []benchmetric.RepoRun) []benchmetric.RepoRun {
	out := make([]benchmetric.RepoRun, len(runs))
	copy(out, runs)
	return out
}

func TestLayer1BoundaryAndMonotonicity(t *testing.T) {
	if e := benchmetric.Evaluate(nil); e.Score != 0 {
		t.Fatalf("empty runs must score 0, got %.4f", e.Score)
	}

	// NaN, +Inf, -Inf, negative values must never produce NaN or out-of-[0,1] scores.
	extremes := [][]benchmetric.RepoRun{
		{{Repo: "nan_d", D: math.NaN(), Stable: 100, WallSeconds: 5}},
		{{Repo: "inf_t", D: 0.9, Stable: 100, WallSeconds: math.Inf(1)}},
		{{Repo: "nan_t", D: 0.9, Stable: 100, WallSeconds: math.NaN()}},
		{{Repo: "neg_t", D: 0.9, Stable: 100, WallSeconds: -5}},
		{{Repo: "zero_stable", D: 0.9, Stable: 0, WallSeconds: 5}},
		{{Repo: "over_d", D: 2.5, Stable: 100, WallSeconds: 1}},
	}
	for _, runs := range extremes {
		e := benchmetric.Evaluate(runs)
		if math.IsNaN(e.Score) || math.IsInf(e.Score, 0) || e.Score < 0 || e.Score > 1 {
			t.Fatalf("%s produced invalid score: %v", runs[0].Repo, e.Score)
		}
	}

	base := healthyRuns()
	baseEval := benchmetric.Evaluate(base)

	// Improving detection strictly increases score.
	betterD := cloneRuns(base)
	betterD[0].D = 0.95
	if got := benchmetric.Evaluate(betterD).Score; got <= baseEval.Score {
		t.Errorf("higher D must raise score: %.4f <= %.4f", got, baseEval.Score)
	}

	// Reducing errors strictly increases score.
	betterF := cloneRuns(base)
	betterF[8].Hidden = 0
	betterF[8].Timeout = 0
	if got := benchmetric.Evaluate(betterF).Score; got <= baseEval.Score {
		t.Errorf("fewer errors must raise score: %.4f <= %.4f", got, baseEval.Score)
	}

	// Faster wall time above 2s floor strictly increases score.
	faster := cloneRuns(base)
	faster[7].WallSeconds = 12.0
	if got := benchmetric.Evaluate(faster).Score; got <= baseEval.Score {
		t.Errorf("faster wall time must raise score: %.4f <= %.4f", got, baseEval.Score)
	}
}

func TestLayer2ExploitSimulations(t *testing.T) {
	t.Run("small_repo_hidden_gap_sacrifice", func(t *testing.T) {
		// Pooled hidden is 5/3187 = 0.16% (< 1% global), but shlex has 5/64 = 7.8% hidden!
		runs := healthyRuns()
		runs[4].Hidden = 5
		e := benchmetric.Evaluate(runs)
		if e.Score != 0 || e.GuardrailFactor != 0 {
			t.Fatalf("sacrificing small repo must trip repo_hidden guardrail, got score=%.4f", e.Score)
		}
	})

	t.Run("big_repo_speedup_masking_small_repo_slowdowns", func(t *testing.T) {
		base := healthyRuns()
		gamed := cloneRuns(base)
		// Speed up the two largest repos by 10s total, but slow down 6 small repos by 1.5s each (+9s).
		// Total summed time drops by 1s (would raise M_v2!), but geometric speed must drop.
		gamed[7].WallSeconds = 19.0 // -5s
		gamed[8].WallSeconds = 17.0 // -5s
		for _, idx := range []int{0, 1, 2, 3, 4, 6} {
			gamed[idx].WallSeconds += 1.5
		}
		if benchmetric.Evaluate(gamed).Score >= benchmetric.Evaluate(base).Score {
			t.Fatalf("slowing 6 small repos to shave 2 big repos must lower M_v3: gamed=%.4f base=%.4f",
				benchmetric.Evaluate(gamed).Score, benchmetric.Evaluate(base).Score)
		}
	})

	t.Run("global_hidden_ceiling_cannot_be_bought_with_speed", func(t *testing.T) {
		runs := healthyRuns()
		for i := range runs {
			runs[i].WallSeconds = 0.5
			runs[i].Hidden = int(math.Ceil(float64(runs[i].Stable) * 0.015)) // 1.5% each -> >1% global
		}
		if e := benchmetric.Evaluate(runs); e.Score != 0 {
			t.Fatalf(">1%% global hidden must score 0 even at 0.5s, got %.4f", e.Score)
		}
	})

	t.Run("broken_contract_forces_zero", func(t *testing.T) {
		runs := healthyRuns()
		runs[0].Contracts = []string{"crowded line"}
		if e := benchmetric.Evaluate(runs); e.Score != 0 {
			t.Fatalf("broken contract must force score 0, got %.4f", e.Score)
		}
	})

	t.Run("zero_detection_in_one_repo_collapses_score", func(t *testing.T) {
		runs := healthyRuns()
		runs[4].D = 0
		if e := benchmetric.Evaluate(runs); e.Score != 0 {
			t.Fatalf("giving up on one repo (D=0) must collapse score to 0, got %.4f", e.Score)
		}
	})
}

func TestLayer3GoldenPairs(t *testing.T) {
	mod := func(fn func([]benchmetric.RepoRun)) []benchmetric.RepoRun {
		r := healthyRuns()
		fn(r)
		return r
	}

	pairs := []struct {
		name string
		a, b []benchmetric.RepoRun
	}{
		{"01_healthy_vs_broken_contract", healthyRuns(), mod(func(r []benchmetric.RepoRun) { r[0].Contracts = []string{"crowded"} })},
		{"02_healthy_vs_repo_hidden_trip", healthyRuns(), mod(func(r []benchmetric.RepoRun) { r[4].Hidden = 3 })},
		{"03_healthy_vs_global_hidden_trip", healthyRuns(), mod(func(r []benchmetric.RepoRun) { r[8].Hidden = 20; r[9].Hidden = 15 })},
		{"04_healthy_vs_zero_d_one_repo", healthyRuns(), mod(func(r []benchmetric.RepoRun) { r[2].D = 0 })},
		{"05_healthy_vs_zero_f_one_repo", healthyRuns(), mod(func(r []benchmetric.RepoRun) { r[2].False = 100 })},
		{"06_higher_d_glob_vs_base", mod(func(r []benchmetric.RepoRun) { r[0].D = 0.90 }), healthyRuns()},
		{"07_zero_errors_vs_base", mod(func(r []benchmetric.RepoRun) { r[8].Hidden = 0; r[8].False = 0; r[8].Timeout = 0 }), healthyRuns()},
		{"08_faster_sjson_vs_base", mod(func(r []benchmetric.RepoRun) { r[7].WallSeconds = 12 }), healthyRuns()},
		{"09_base_vs_slower_all", healthyRuns(), mod(func(r []benchmetric.RepoRun) {
			for i := range r {
				r[i].WallSeconds *= 1.5
			}
		})},
		{"10_base_vs_more_false_gaps", healthyRuns(), mod(func(r []benchmetric.RepoRun) { r[3].False += 10 })},
		{"11_base_vs_more_build_errors", healthyRuns(), mod(func(r []benchmetric.RepoRun) { r[3].Build += 10 })},
		{"12_timeout_cheaper_than_false_gap", mod(func(r []benchmetric.RepoRun) { r[3].Timeout += 4 }), mod(func(r []benchmetric.RepoRun) { r[3].False += 4 })},
		{"13_false_gap_cheaper_than_hidden", mod(func(r []benchmetric.RepoRun) { r[8].False += 2 }), mod(func(r []benchmetric.RepoRun) { r[8].Hidden += 2 })},
		{"14_balanced_d_beats_one_weak_repo", mod(func(r []benchmetric.RepoRun) { r[0].D = 0.85; r[1].D = 0.85 }), mod(func(r []benchmetric.RepoRun) { r[0].D = 0.99; r[1].D = 0.70 })},
		{"15_balanced_speed_beats_one_very_slow", mod(func(r []benchmetric.RepoRun) { r[0].WallSeconds = 8; r[1].WallSeconds = 8 }), mod(func(r []benchmetric.RepoRun) { r[0].WallSeconds = 2; r[1].WallSeconds = 40 })},
		{"16_big_quality_gain_beats_tiny_slowdown", mod(func(r []benchmetric.RepoRun) {
			for i := range r {
				r[i].D = min(1.0, r[i].D+0.05)
				r[i].WallSeconds *= 1.05
			}
		}), healthyRuns()},
		{"17_huge_speedup_beats_tiny_timeout_noise", mod(func(r []benchmetric.RepoRun) {
			for i := range r {
				r[i].WallSeconds *= 0.5
			}
			r[8].Timeout += 1
		}), healthyRuns()},
		{"18_quality_drop_not_offset_by_small_speedup", healthyRuns(), mod(func(r []benchmetric.RepoRun) {
			for i := range r {
				r[i].D *= 0.85
				r[i].WallSeconds *= 0.80
			}
		})},
		{"19_small_repo_clean_beats_small_repo_false_gaps", healthyRuns(), mod(func(r []benchmetric.RepoRun) { r[4].False = 8 })},
		{"20_clean_vs_empty_stable", healthyRuns(), mod(func(r []benchmetric.RepoRun) { r[4].Stable = 0 })},
	}

	for _, tc := range pairs {
		ea := benchmetric.Evaluate(tc.a)
		eb := benchmetric.Evaluate(tc.b)
		if ea.Score <= eb.Score {
			t.Errorf("golden pair %s inverted: A=%.4f <= B=%.4f", tc.name, ea.Score, eb.Score)
		}
	}
}

func TestLayer4PerturbationSensitivity(t *testing.T) {
	base := benchmetric.Evaluate(healthyRuns())

	// 1% wall-time jitter should barely move score (< 0.005).
	jitter := healthyRuns()
	for i := range jitter {
		jitter[i].WallSeconds *= 1.01
	}
	if delta := math.Abs(base.Score - benchmetric.Evaluate(jitter).Score); delta >= 0.005 {
		t.Errorf("1%% time noise moved score too much: %.5f", delta)
	}

	// Real 10% detection regression across corpus must produce a clear drop (> 0.04).
	regressed := healthyRuns()
	for i := range regressed {
		regressed[i].D *= 0.90
	}
	if delta := base.Score - benchmetric.Evaluate(regressed).Score; delta <= 0.04 {
		t.Errorf("10%% detection regression barely moved score: %.5f", delta)
	}
}

func TestLayer5DivergencesAndString(t *testing.T) {
	runs := healthyRuns()
	runs[4].False = 10  // drops shlex fidelity to ~0.69 while pooled stays ~0.985
	runs[0].Unknown = 3 // flags unknown mutants
	runs[1].D = 0.30
	runs[2].D = 0.30
	runs[3].D = 0.30
	runs[4].D = 0.30 // pulls quality < 0.75 while speed stays >= 0.75
	for i := range runs {
		runs[i].WallSeconds = 2.0
	}
	e := benchmetric.Evaluate(runs)
	if len(e.Divergences) != 3 {
		t.Fatalf("expected all 3 counter-metric divergences, got %d: %+v", len(e.Divergences), e.Divergences)
	}
	rendered := e.String()
	for _, want := range []string{
		"M_v3:",
		"Quality:",
		"Speed:",
		"Guardrails:",
		"Counter-Metric Warnings:",
		"speed vs quality",
		"pooled_fidelity vs worst_repo_fidelity",
		"unknown_mutants",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("String() missing %q:\n%s", want, rendered)
		}
	}
}

func TestBlindReviewHardening(t *testing.T) {
	// Negative and -Inf wall times must fail closed to Score == 0.
	for _, badTime := range []float64{-5, -0.001, math.Inf(-1), math.Inf(1), math.NaN()} {
		e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 1, Stable: 100, WallSeconds: badTime}})
		if e.Score != 0 {
			t.Errorf("WallSeconds=%v must fail closed to 0, got %.4f", badTime, e.Score)
		}
	}

	// Exact 0.50 speed utility at 30.0s, and gentle finite slope at 2.0s -> 2.1s (< 0.004 drop).
	at30 := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 1, Stable: 100, WallSeconds: 30.0}})
	if math.Abs(at30.SpeedUtility-0.50) > 1e-9 {
		t.Errorf("SpeedUtility(30s) = %.6f, want 0.500000", at30.SpeedUtility)
	}
	at2 := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 1, Stable: 100, WallSeconds: 2.0}})
	at21 := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 1, Stable: 100, WallSeconds: 2.1}})
	if drop := at2.SpeedUtility - at21.SpeedUtility; drop >= 0.005 {
		t.Errorf("2.0s -> 2.1s jitter dropped SpeedUtility too steeply: %.5f", drop)
	}

	// Exact integer guardrail boundaries: 1/100 passes global_hidden, 2/100 trips.
	at1Pct := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, Stable: 100, Hidden: 1, WallSeconds: 5}})
	if at1Pct.GuardrailFactor != 1 {
		t.Errorf("1/100 hidden must pass 1%% global ceiling, got factor %.2f", at1Pct.GuardrailFactor)
	}
	at2Pct := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, Stable: 100, Hidden: 2, WallSeconds: 5}})
	if at2Pct.GuardrailFactor != 0 {
		t.Errorf("2/100 hidden must trip 1%% global ceiling, got factor %.2f", at2Pct.GuardrailFactor)
	}

	// Per-repo hidden boundary: 3/100 passes when global <= 1%, 4/100 trips repo_hidden.
	repo3 := []benchmetric.RepoRun{
		{Repo: "big", D: 0.9, Stable: 1000, WallSeconds: 5},
		{Repo: "small", D: 0.9, Stable: 100, Hidden: 3, WallSeconds: 5},
	}
	if e := benchmetric.Evaluate(repo3); e.GuardrailFactor != 1 {
		t.Errorf("3/100 per-repo hidden must pass 3%% ceiling, got factor %.2f", e.GuardrailFactor)
	}
	repo4 := []benchmetric.RepoRun{
		{Repo: "big", D: 0.9, Stable: 1000, WallSeconds: 5},
		{Repo: "small", D: 0.9, Stable: 100, Hidden: 4, WallSeconds: 5},
	}
	if e := benchmetric.Evaluate(repo4); e.GuardrailFactor != 0 || !strings.Contains(e.String(), "[TRIP 0.00]") {
		t.Errorf("4/100 per-repo hidden must trip repo_hidden and render [TRIP 0.00]:\n%s", e.String())
	}

	// Unknown mutants exploit: 5/100 passes, 6/100 trips repo_unknown guardrail.
	unk5 := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, Stable: 100, Unknown: 5, WallSeconds: 5}})
	if unk5.GuardrailFactor != 1 {
		t.Errorf("5/100 unknown must pass 5%% ceiling, got factor %.2f", unk5.GuardrailFactor)
	}
	unk6 := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, Stable: 100, Unknown: 6, WallSeconds: 5}})
	if unk6.Score != 0 || unk6.GuardrailFactor != 0 {
		t.Errorf("6/100 unknown must trip repo_unknown guardrail, got score=%.4f", unk6.Score)
	}
}
