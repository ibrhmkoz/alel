package benchmetric_test

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/benchmetric"
)

func healthyRuns() []benchmetric.RepoRun {
	return []benchmetric.RepoRun{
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

func cloneRuns(runs []benchmetric.RepoRun) []benchmetric.RepoRun {
	out := make([]benchmetric.RepoRun, len(runs))
	copy(out, runs)
	return out
}

func TestLayer1BoundaryMonotonicityAndScaleInvariance(t *testing.T) {
	if e := benchmetric.Evaluate(nil); e.Score != 0 {
		t.Fatalf("empty runs must score 0, got %.4f", e.Score)
	}

	extremes := [][]benchmetric.RepoRun{
		{{Repo: "nan_d", D: math.NaN(), Stable: 100, WallSeconds: 5}},
		{{Repo: "inf_t", D: 0.9, Stable: 100, WallSeconds: math.Inf(1)}},
		{{Repo: "nan_t", D: 0.9, Stable: 100, WallSeconds: math.NaN()}},
		{{Repo: "neg_t", D: 0.9, Stable: 100, WallSeconds: -5}},
		{{Repo: "nan_base_t", D: 0.9, Stable: 100, WallSeconds: 5, BaseWallSeconds: math.NaN()}},
		{{Repo: "inf_base_t", D: 0.9, Stable: 100, WallSeconds: 5, BaseWallSeconds: math.Inf(1)}},
		{{Repo: "neg_base_t", D: 0.9, Stable: 100, WallSeconds: 5, BaseWallSeconds: -1}},
		{{Repo: "zero_stable", D: 0.9, Stable: 0, WallSeconds: 5}},
		{{Repo: "over_d", D: 2.5, Stable: 100, WallSeconds: 0}},
	}
	for _, runs := range extremes {
		e := benchmetric.Evaluate(runs)
		if math.IsNaN(e.Score) || math.IsInf(e.Score, 0) || e.Score < 0 || e.Score > 1 {
			t.Fatalf("%s produced invalid score: %v", runs[0].Repo, e.Score)
		}
	}

	// Zero wall time is valid and yields SpeedUtility == 1.0, while negative fails closed.
	zeroTime := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 1, Stable: 100, WallSeconds: 0, BaseWallSeconds: 0}})
	if zeroTime.SpeedUtility != 1 || zeroTime.Score != 1 {
		t.Fatalf("WallSeconds=0 must yield SpeedUtility=1 and Score=1, got %+v", zeroTime)
	}

	base := healthyRuns()
	baseEval := benchmetric.Evaluate(base)

	betterD := cloneRuns(base)
	betterD[0].D = 0.95
	if got := benchmetric.Evaluate(betterD).Score; got <= baseEval.Score {
		t.Errorf("higher D must raise score: %.4f <= %.4f", got, baseEval.Score)
	}

	betterF := cloneRuns(base)
	betterF[8].Hidden = 0
	betterF[8].Timeout = 0
	if got := benchmetric.Evaluate(betterF).Score; got <= baseEval.Score {
		t.Errorf("fewer errors must raise score: %.4f <= %.4f", got, baseEval.Score)
	}

	faster := cloneRuns(base)
	faster[7].WallSeconds = 12.0
	if got := benchmetric.Evaluate(faster).Score; got <= baseEval.Score {
		t.Errorf("faster wall time must raise score: %.4f <= %.4f", got, baseEval.Score)
	}

	// Slowing shlex from 0.8s to 1.8s must lower score in both modes.
	// No flat sub-2s ceiling remains.
	fastSub2 := []benchmetric.RepoRun{{Repo: "shlex", D: 1, Stable: 65, WallSeconds: 0.8}}
	slowSub2 := []benchmetric.RepoRun{{Repo: "shlex", D: 1, Stable: 65, WallSeconds: 1.8}}
	if benchmetric.Evaluate(slowSub2).Score >= benchmetric.Evaluate(fastSub2).Score {
		t.Errorf("sub-2s slowdown (0.8s -> 1.8s) must strictly lower standalone score")
	}
	slowerShlex := cloneRuns(base)
	slowerShlex[4].WallSeconds = 1.8
	if benchmetric.Evaluate(slowerShlex).Score >= baseEval.Score {
		t.Errorf("sub-2s slowdown on shlex (1.2s -> 1.8s) must strictly lower paired score")
	}

	// Scaling WallSeconds and BaseWallSeconds by 3.5x simulates a slower CI host.
	// Paired Score and delta must stay identical.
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
	if math.Abs(benchmetric.Evaluate(baseCI).Score-baseEval.Score) > 1e-12 {
		t.Errorf("base score shifted across hardware speed: %.12f vs %.12f", benchmetric.Evaluate(baseCI).Score, baseEval.Score)
	}
	deltaMac := benchmetric.Evaluate(prMac).Score/baseEval.Score - 1
	deltaCI := benchmetric.Evaluate(prCI).Score/benchmetric.Evaluate(baseCI).Score - 1
	if math.Abs(deltaMac-deltaCI) > 1e-12 {
		t.Errorf("PR delta shifted across hardware speed: mac=%.12f ci=%.12f", deltaMac, deltaCI)
	}
}

func TestLayer2ExploitSimulations(t *testing.T) {
	t.Run("drop_all_survivors_exploit_collapses_to_zero", func(t *testing.T) {
		// Dropping every survivor cuts time and hides False and Timeout errors.
		// Zero reported test gaps must collapse Score to 0.
		gamed := healthyRuns()
		for i := range gamed {
			gamed[i].FoundGaps = 0
			gamed[i].Hidden = 0
			gamed[i].False = 0
			gamed[i].Timeout = 0
			gamed[i].WallSeconds *= 0.55
		}
		e := benchmetric.Evaluate(gamed)
		if e.Score != 0 || e.CoverageUtility != 0 || e.GuardrailFactor != 0 {
			t.Fatalf("dropping all survivors must score 0, got %+v", e)
		}
	})

	t.Run("sneaky_19pct_survivor_drop_under_guardrail_still_loses", func(t *testing.T) {
		// Dropping 19% of gap lines stays inside the 20% global ceiling.
		// Even with 15% faster wall time it must lose to baseline.
		base := healthyRuns()
		gamed := cloneRuns(base)
		for i := range gamed {
			keep := int(math.Ceil(float64(gamed[i].RefGaps) * 0.81))
			gamed[i].FoundGaps = keep
			gamed[i].WallSeconds *= 0.85
		}
		eb := benchmetric.Evaluate(base)
		eg := benchmetric.Evaluate(gamed)
		if eg.GuardrailFactor != 1 {
			t.Fatalf("expected 19%% drop to test utility inside guardrail, got %+v", eg.Guardrails)
		}
		if eg.Score >= eb.Score {
			t.Fatalf("sneaky 19%% gap drop + 15%% speedup beat baseline: gamed=%.4f >= base=%.4f", eg.Score, eb.Score)
		}
	})

	t.Run("shrinking_reported_stable_cannot_move_fixed_ref_denominator", func(t *testing.T) {
		honest := []benchmetric.RepoRun{{Repo: "a", D: 0.9, Stable: 100, RefStable: 100, False: 5, WallSeconds: 5}}
		shrunk := []benchmetric.RepoRun{{Repo: "a", D: 0.9, Stable: 10, RefStable: 100, False: 5, WallSeconds: 5}}
		bloated := []benchmetric.RepoRun{{Repo: "a", D: 0.9, Stable: 500, RefStable: 100, False: 5, WallSeconds: 5}}
		want := benchmetric.Evaluate(honest).FidelityUtility
		if got := benchmetric.Evaluate(shrunk).FidelityUtility; got != want {
			t.Errorf("shrinking Stable changed RefStable-locked fidelity: %.4f != %.4f", got, want)
		}
		if got := benchmetric.Evaluate(bloated).FidelityUtility; got != want {
			t.Errorf("bloating Stable diluted RefStable-locked fidelity: %.4f != %.4f", got, want)
		}
	})

	t.Run("renaming_false_or_timeout_to_unknown_never_raises_score", func(t *testing.T) {
		base := healthyRuns()
		renamed := cloneRuns(base)
		// Turning uuid's 2 False and 3 Timeouts into 5 Unknown mutants must lower fidelity.
		renamed[5].False = 0
		renamed[5].Timeout = 4
		renamed[5].Unknown = 5
		if benchmetric.Evaluate(renamed).Score >= benchmetric.Evaluate(base).Score {
			t.Fatalf("renaming errors to Unknown must not raise score")
		}
	})

	t.Run("small_repo_hidden_gap_sacrifice", func(t *testing.T) {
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
		gamed[7].WallSeconds = 19.0
		gamed[8].WallSeconds = 17.0
		for _, idx := range []int{0, 1, 2, 3, 4, 6} {
			gamed[idx].WallSeconds += 1.5
		}
		if benchmetric.Evaluate(gamed).Score >= benchmetric.Evaluate(base).Score {
			t.Fatalf("slowing 6 small repos to shave 2 big repos must lower M_v4: gamed=%.4f base=%.4f",
				benchmetric.Evaluate(gamed).Score, benchmetric.Evaluate(base).Score)
		}
	})

	t.Run("global_hidden_ceiling_cannot_be_bought_with_speed", func(t *testing.T) {
		runs := healthyRuns()
		for i := range runs {
			runs[i].WallSeconds = 0.5
			runs[i].Hidden = int(math.Ceil(float64(runs[i].RefStable) * 0.015))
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
		{"15_balanced_speed_beats_one_very_slow", mod(func(r []benchmetric.RepoRun) {
			r[0].WallSeconds = 8
			r[0].BaseWallSeconds = 8
			r[1].WallSeconds = 8
			r[1].BaseWallSeconds = 8
		}), mod(func(r []benchmetric.RepoRun) {
			r[0].WallSeconds = 2
			r[0].BaseWallSeconds = 8
			r[1].WallSeconds = 19
			r[1].BaseWallSeconds = 8
		})},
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
		{"20_clean_vs_zero_gap_coverage_one_repo", healthyRuns(), mod(func(r []benchmetric.RepoRun) { r[4].FoundGaps = 0 })},
	}

	for _, tc := range pairs {
		ea := benchmetric.Evaluate(tc.a)
		eb := benchmetric.Evaluate(tc.b)
		if ea.Score <= eb.Score {
			t.Errorf("golden pair %s inverted: A=%.4f <= B=%.4f", tc.name, ea.Score, eb.Score)
		}
	}
}

func TestLayer4PerturbationAndPropertyFuzz(t *testing.T) {
	base := benchmetric.Evaluate(healthyRuns())

	jitter := healthyRuns()
	for i := range jitter {
		jitter[i].WallSeconds *= 1.01
	}
	if delta := math.Abs(base.Score - benchmetric.Evaluate(jitter).Score); delta >= 0.005 {
		t.Errorf("1%% time noise moved score too much: %.5f", delta)
	}

	regressed := healthyRuns()
	for i := range regressed {
		regressed[i].D *= 0.90
	}
	if delta := base.Score - benchmetric.Evaluate(regressed).Score; delta <= 0.035 {
		t.Errorf("10%% detection regression barely moved score: %.5f", delta)
	}

	// Randomized stress test across 400 multi-repo runs checking bounds, dominance, and scale invariance.
	rng := rand.New(rand.NewPCG(42, 99))
	for trial := range 400 {
		n := 1 + rng.IntN(6)
		runs := make([]benchmetric.RepoRun, n)
		better := make([]benchmetric.RepoRun, n)
		scaled := make([]benchmetric.RepoRun, n)
		factor := 0.25 + rng.Float64()*8.0
		for i := range n {
			refStable := 50 + rng.IntN(400)
			refGaps := 4 + rng.IntN(40)
			foundGaps := refGaps - rng.IntN(max(1, refGaps/6))
			d := 0.2 + rng.Float64()*0.75
			baseWall := 1.0 + rng.Float64()*25.0
			wall := baseWall * (0.5 + rng.Float64()*1.5)
			falseCount := rng.IntN(3)
			timeoutCount := rng.IntN(5)
			runs[i] = benchmetric.RepoRun{
				Repo:            "r",
				D:               d,
				Stable:          refStable,
				RefStable:       refStable,
				RefGaps:         refGaps,
				FoundGaps:       foundGaps,
				False:           falseCount,
				Timeout:         timeoutCount,
				WallSeconds:     wall,
				BaseWallSeconds: baseWall,
			}
			better[i] = runs[i]
			better[i].D = min(1.0, d+0.02)
			better[i].FoundGaps = min(refGaps, foundGaps+1)
			better[i].WallSeconds = wall * 0.95
			if better[i].False > 0 {
				better[i].False--
			}
			scaled[i] = runs[i]
			scaled[i].WallSeconds *= factor
			scaled[i].BaseWallSeconds *= factor
		}
		ev := benchmetric.Evaluate(runs)
		evBetter := benchmetric.Evaluate(better)
		evScaled := benchmetric.Evaluate(scaled)
		if math.IsNaN(ev.Score) || ev.Score < 0 || ev.Score > 1 {
			t.Fatalf("trial %d score out of [0, 1]: %v", trial, ev.Score)
		}
		if evBetter.Score < ev.Score {
			t.Fatalf("trial %d Pareto improvement lowered score: %.6f < %.6f", trial, evBetter.Score, ev.Score)
		}
		if math.Abs(evScaled.Score-ev.Score) > 1e-11 {
			t.Fatalf("trial %d scale invariance broken: %.12f vs %.12f", trial, evScaled.Score, ev.Score)
		}
	}
}

func FuzzEvaluateInvariants(f *testing.F) {
	f.Add(0.9, 100, 20, 18, 0, 1, 2, 0, 1, 5.0, 5.0)
	f.Add(0.0, 0, 0, 0, 5, 50, 0, 10, 20, -1.0, 0.0)
	f.Fuzz(func(t *testing.T, d float64, refStable, refGaps, foundGaps, hidden, falseCnt, timeout, build, unknown int, wall, baseWall float64) {
		e := benchmetric.Evaluate([]benchmetric.RepoRun{{
			Repo:            "fuzz",
			D:               d,
			Stable:          refStable,
			RefStable:       refStable,
			RefGaps:         refGaps,
			FoundGaps:       foundGaps,
			Hidden:          hidden,
			False:           falseCnt,
			Timeout:         timeout,
			Build:           build,
			Unknown:         unknown,
			WallSeconds:     wall,
			BaseWallSeconds: baseWall,
		}})
		if math.IsNaN(e.Score) || math.IsInf(e.Score, 0) || e.Score < 0 || e.Score > 1 {
			t.Fatalf("invalid fuzz score: %+v", e)
		}
	})
}

func TestLayer5DivergencesAndString(t *testing.T) {
	runs := healthyRuns()
	for i := range runs {
		runs[i].BaseWallSeconds = 0
		runs[i].WallSeconds = 2.0
	}
	runs[4].False = 10
	runs[0].Unknown = 3
	runs[1].D = 0.30
	runs[2].D = 0.30
	runs[3].D = 0.30
	runs[4].D = 0.30
	e := benchmetric.Evaluate(runs)
	if len(e.Divergences) != 3 {
		t.Fatalf("expected all 3 counter-metric divergences, got %d: %+v", len(e.Divergences), e.Divergences)
	}
	rendered := e.String()
	for _, want := range []string{
		"M_v4:",
		"Quality:",
		"Speed:",
		"Guardrails:",
		"repo_fidelity",
		"[TRIP 0.00]",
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

func TestGuardrailExactBoundaries(t *testing.T) {
	for _, badTime := range []float64{-5, -0.001, math.Inf(-1), math.Inf(1), math.NaN()} {
		e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 1, Stable: 100, WallSeconds: badTime}})
		if e.Score != 0 {
			t.Errorf("WallSeconds=%v must fail closed to 0, got %.4f", badTime, e.Score)
		}
		eb := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 1, Stable: 100, WallSeconds: 5, BaseWallSeconds: badTime}})
		if eb.Score != 0 {
			t.Errorf("BaseWallSeconds=%v must fail closed to 0, got %.4f", badTime, eb.Score)
		}
	}

	// Exact 0.50 speed utility at 30.0s standalone and at WallSeconds == BaseWallSeconds paired.
	at30 := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 1, Stable: 100, WallSeconds: 30.0}})
	if math.Abs(at30.SpeedUtility-0.50) > 1e-9 {
		t.Errorf("SpeedUtility(30s) = %.6f, want 0.500000", at30.SpeedUtility)
	}
	atPaired := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 1, Stable: 100, WallSeconds: 7.5, BaseWallSeconds: 7.5}})
	if math.Abs(atPaired.SpeedUtility-0.50) > 1e-9 {
		t.Errorf("paired SpeedUtility(7.5s, 7.5s) = %.6f, want 0.500000", atPaired.SpeedUtility)
	}
	at2 := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 1, Stable: 100, WallSeconds: 2.0}})
	at21 := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 1, Stable: 100, WallSeconds: 2.1}})
	if drop := at2.SpeedUtility - at21.SpeedUtility; drop <= 0 || drop >= 0.005 {
		t.Errorf("2.0s -> 2.1s drop = %.5f, want in (0, 0.005)", drop)
	}

	// Global hidden: 1/100 passes, 2/100 trips.
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, Hidden: 1, WallSeconds: 5}}); e.GuardrailFactor != 1 {
		t.Errorf("1/100 hidden must pass 1%% global ceiling, got %.2f", e.GuardrailFactor)
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, Hidden: 2, WallSeconds: 5}}); e.GuardrailFactor != 0 {
		t.Errorf("2/100 hidden must trip 1%% global ceiling, got %.2f", e.GuardrailFactor)
	}

	// Per-repo hidden allows 3/100 when global <= 1% and trips at 4/100.
	// The highest rate wins in the reason text.
	repo3 := []benchmetric.RepoRun{
		{Repo: "big", D: 0.9, RefStable: 1000, WallSeconds: 5},
		{Repo: "small", D: 0.9, RefStable: 100, Hidden: 3, WallSeconds: 5},
	}
	if e := benchmetric.Evaluate(repo3); e.GuardrailFactor != 1 {
		t.Errorf("3/100 per-repo hidden must pass, got %.2f", e.GuardrailFactor)
	}
	repo4 := []benchmetric.RepoRun{
		{Repo: "big", D: 0.9, RefStable: 1000, WallSeconds: 5},
		{Repo: "mid", D: 0.9, RefStable: 100, Hidden: 4, WallSeconds: 5},
		{Repo: "worse", D: 0.9, RefStable: 100, Hidden: 5, WallSeconds: 5},
	}
	if e := benchmetric.Evaluate(repo4); e.GuardrailFactor != 0 || !strings.Contains(e.String(), "worse has 5.00% hidden") {
		t.Errorf("expected worse repo_hidden reason:\n%s", e.String())
	}

	// Repo unknown allows 5/100 and trips at 6/100.
	// On a tiny 6-line matrix, 1 passes and 2 trips.
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, Unknown: 5, WallSeconds: 5}}); e.GuardrailFactor != 1 {
		t.Errorf("5/100 unknown must pass, got %.2f", e.GuardrailFactor)
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, Unknown: 6, WallSeconds: 5}}); e.GuardrailFactor != 0 {
		t.Errorf("6/100 unknown must trip, got %.2f", e.GuardrailFactor)
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "tiny", D: 0.9, RefStable: 6, Unknown: 1, WallSeconds: 5}}); e.GuardrailFactor != 1 {
		t.Errorf("1/6 unknown floor must pass, got %.2f", e.GuardrailFactor)
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "tiny", D: 0.9, RefStable: 6, Unknown: 2, WallSeconds: 5}}); e.GuardrailFactor != 0 {
		t.Errorf("2/6 unknown must trip, got %.2f", e.GuardrailFactor)
	}

	// Per-repo gap coverage passes at 75/100 and trips at 74/100.
	// Global gap coverage passes at 800/1000 and trips at 799/1000.
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 100, WallSeconds: 5}}); e.CoverageUtility != 1 {
		t.Errorf("100/100 gap coverage must equal 1, got %.4f", e.CoverageUtility)
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 120, WallSeconds: 5}}); e.CoverageUtility != 1 {
		t.Errorf("FoundGaps > RefGaps must clamp to 1, got %.4f", e.CoverageUtility)
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 80, WallSeconds: 5}}); e.GuardrailFactor != 1 {
		t.Errorf("80/100 gap coverage must pass, got %.2f", e.GuardrailFactor)
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{
		{Repo: "big", D: 0.9, RefStable: 500, RefGaps: 400, FoundGaps: 400, WallSeconds: 5},
		{Repo: "edge", D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 75, WallSeconds: 5},
	}); e.GuardrailFactor != 1 {
		t.Errorf("75/100 per-repo gap coverage must pass when global >= 80%%, got %.2f", e.GuardrailFactor)
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{
		{Repo: "big", D: 0.9, RefStable: 500, RefGaps: 400, FoundGaps: 400, WallSeconds: 5},
		{Repo: "edge", D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 74, WallSeconds: 5},
	}); e.GuardrailFactor != 0 || !strings.Contains(e.String(), "edge covered 74/100 gap lines") {
		t.Errorf("74/100 per-repo gap coverage must trip:\n%s", e.String())
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "goh", D: 0.9, RefStable: 100, RefGaps: 4, FoundGaps: 2, WallSeconds: 5}}); e.GuardrailFactor != 1 {
		t.Errorf("2/4 tiny repo gap floor must pass, got %.2f", e.GuardrailFactor)
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "goh", D: 0.9, RefStable: 100, RefGaps: 4, FoundGaps: 1, WallSeconds: 5}}); e.GuardrailFactor != 0 {
		t.Errorf("1/4 tiny repo gap coverage must trip, got %.2f", e.GuardrailFactor)
	}
	global80 := make([]benchmetric.RepoRun, 10)
	for i := range global80 {
		global80[i] = benchmetric.RepoRun{Repo: "r", D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 80, WallSeconds: 5}
	}
	if e := benchmetric.Evaluate(global80); e.GuardrailFactor != 1 {
		t.Errorf("800/1000 global gap coverage must pass, got %.2f", e.GuardrailFactor)
	}
	global799 := cloneRuns(global80)
	global799[0].FoundGaps = 79
	if e := benchmetric.Evaluate(global799); e.GuardrailFactor != 0 || !strings.Contains(e.String(), "799/1000 global gap lines") {
		t.Errorf("799/1000 global gap coverage must trip:\n%s", e.String())
	}

	// Repo fidelity floor: 0.80 passes (10 False / 100), 0.78 trips (11 False / 100), 0.00 collapses.
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, False: 10, WallSeconds: 5}}); e.GuardrailFactor != 1 {
		t.Errorf("0.80 repo fidelity must pass floor, got %.2f", e.GuardrailFactor)
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, False: 11, WallSeconds: 5}}); e.GuardrailFactor != 0 {
		t.Errorf("0.78 repo fidelity must trip floor, got %.2f", e.GuardrailFactor)
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 10, False: 5, WallSeconds: 5}}); e.FidelityUtility != 0 || e.PooledFidelity != 0 {
		t.Errorf("errs == denom must yield 0 fidelity, got %+v", e)
	}

	// Repo slowdown passes at 2.5x and trips above 2.5x when base >= 1.0s.
	// Sub-second bases skip the guardrail.
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, WallSeconds: 2.5, BaseWallSeconds: 1.0}}); e.GuardrailFactor != 1 {
		t.Errorf("exact 2.5x at 1.0s base must pass, got %.2f", e.GuardrailFactor)
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, WallSeconds: 2.51, BaseWallSeconds: 1.0}}); e.GuardrailFactor != 0 || !strings.Contains(e.String(), "repo_slowdown") {
		t.Errorf("2.51x at 1.0s base must trip repo_slowdown:\n%s", e.String())
	}
	if e := benchmetric.Evaluate([]benchmetric.RepoRun{{Repo: "a", D: 0.9, RefStable: 100, WallSeconds: 3.0, BaseWallSeconds: 0.99}}); e.GuardrailFactor != 1 {
		t.Errorf("sub-1s base must not trip repo_slowdown on noise, got %.2f", e.GuardrailFactor)
	}
}

func TestEvaluationStringSnapshots(t *testing.T) {
	// Snapshot 1 checks two-repo gap coverage and every guardrail trip line.
	tripped := benchmetric.Evaluate([]benchmetric.RepoRun{
		{
			Repo:            "alpha",
			D:               0.80,
			RefStable:       100,
			RefGaps:         10,
			FoundGaps:       5,
			Hidden:          4,
			False:           12,
			Unknown:         6,
			WallSeconds:     6.0,
			BaseWallSeconds: 2.0,
			Contracts:       []string{"crowded line"},
		},
		{
			Repo:            "beta",
			D:               0.90,
			RefStable:       100,
			RefGaps:         10,
			FoundGaps:       4,
			Hidden:          3,
			False:           10,
			Unknown:         8,
			WallSeconds:     7.0,
			BaseWallSeconds: 2.0,
		},
	})
	if tripped.CoverageUtility <= 0.50 || tripped.CoverageUtility >= 0.60 {
		t.Fatalf("unexpected 2-repo CoverageUtility: %.4f", tripped.CoverageUtility)
	}
	wantTripped := strings.Join([]string{
		"M_v4: 0.0000 (Guardrails: 0.00 | Utility: 0.4294)",
		"  Quality:   0.4989 (w=0.80, harmonic(D=0.8485, F=0.4643)*C^0.30, C=0.5401)",
		"  Speed:     0.2357 (w=0.20, geom per-repo)",
		"Guardrails:",
		"  - contracts        [TRIP 0.00] 1 broken (alpha: crowded line)",
		"  - global_hidden    [TRIP 0.00] 3.50% hidden gaps exceeds 1.00% ceiling",
		"  - repo_hidden      [TRIP 0.00] alpha has 4.00% hidden gaps (ceiling 3.00%)",
		"  - repo_unknown     [TRIP 0.00] beta has 8.00% unknown mutants (ceiling 5.00%)",
		"  - gap_coverage     [TRIP 0.00] alpha covered 5/10 gap lines",
		"  - repo_fidelity    [TRIP 0.00] alpha fidelity 0.44 below 0.80 floor",
		"  - repo_slowdown    [TRIP 0.00] alpha slowed 6.00s vs 2.00s base",
		"Counter-Metric Warnings:",
		"  ! unknown_mutants: 14 reported mutants missing from reference",
		"",
	}, "\n")
	if got := tripped.String(); got != wantTripped {
		t.Errorf("tripped String() mismatch:\ngot:\n%s\nwant:\n%s", got, wantTripped)
	}

	// Snapshot 2 checks missing stable repos and negative RefGaps.
	missing := benchmetric.Evaluate([]benchmetric.RepoRun{
		{Repo: "empty_first", D: 0.9, Stable: 0, RefGaps: -3, WallSeconds: 5},
		{Repo: "empty_second", D: 0.9, Stable: -2, WallSeconds: 5},
	})
	if math.IsNaN(missing.PooledFidelity) || missing.PooledFidelity != 0 {
		t.Fatalf("expected PooledFidelity=0 on empty stable repos, got %v", missing.PooledFidelity)
	}
	negGaps := benchmetric.Evaluate([]benchmetric.RepoRun{
		{Repo: "neg_gaps", D: 0.9, RefStable: 100, RefGaps: -3, FoundGaps: 0, WallSeconds: 5},
	})
	if negGaps.CoverageUtility != 1 || negGaps.GuardrailFactor != 1 {
		t.Fatalf("negative RefGaps must behave as no reference gaps: %+v", negGaps)
	}
	negGapsEdge := benchmetric.Evaluate([]benchmetric.RepoRun{
		{Repo: "edge", D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 80, WallSeconds: 5},
		{Repo: "neg_gaps", D: 0.9, RefStable: 100, RefGaps: -3, FoundGaps: 0, WallSeconds: 5},
	})
	if negGapsEdge.GuardrailFactor != 1 {
		t.Fatalf("negative RefGaps must behave as no reference gaps: %+v", negGaps)
	}
	negStable := benchmetric.Evaluate([]benchmetric.RepoRun{
		{Repo: "neg_stable", D: 0.9, Stable: -5, Hidden: 1, WallSeconds: 5},
	})
	if negStable.FidelityUtility != 0 || !strings.Contains(negStable.String(), "repo neg_stable has no stable reference mutants") {
		t.Fatalf("negative Stable must fail closed: %+v", negStable)
	}
	if !strings.Contains(missing.String(), "repo empty_first has no stable reference mutants") ||
		!strings.Contains(missing.String(), "gap_coverage     [OK 1.00] ok") {
		t.Errorf("unexpected missing-stable String():\n%s", missing.String())
	}

	// Snapshot 3 checks tie-breaking on worst fidelity and lowest repo_fidelity.
	tied := benchmetric.Evaluate([]benchmetric.RepoRun{
		{Repo: "big", D: 0.95, RefStable: 2000, WallSeconds: 5},
		{Repo: "first_tie", D: 0.95, RefStable: 100, False: 6, WallSeconds: 5},
		{Repo: "second_tie", D: 0.95, RefStable: 100, False: 6, WallSeconds: 5},
	})
	if !strings.Contains(tied.String(), "hides first_tie at 0.880") {
		t.Errorf("expected first_tie in divergence:\n%s", tied.String())
	}
	lowerWins := benchmetric.Evaluate([]benchmetric.RepoRun{
		{Repo: "mild_low", D: 0.95, RefStable: 100, False: 11, WallSeconds: 5},
		{Repo: "worse_low", D: 0.95, RefStable: 100, False: 15, WallSeconds: 5},
	})
	if !strings.Contains(lowerWins.String(), "worse_low fidelity 0.70 below 0.80 floor") {
		t.Errorf("expected worse_low in repo_fidelity:\n%s", lowerWins.String())
	}
}
