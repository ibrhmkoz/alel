package themetric_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/themetric"
)

func healthyRun() themetric.Run {
	return themetric.Run{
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

func TestLayer1BoundaryMonotonicityAndScaleInvariance(t *testing.T) {
	var zero themetric.Metric
	if zero.Score() != 0 || zero.Name() != "" || zero.String() != "" || zero.At(themetric.Rigor).Score() != 0 {
		t.Fatalf("zero Metric must return safe empty values: score=%.4f name=%q str=%q", zero.Score(), zero.Name(), zero.String())
	}
	if themetric.Rigor.String() != "Rigor" {
		t.Fatalf("Key.String() = %q, want Rigor", themetric.Rigor.String())
	}

	extremes := []themetric.Run{
		{D: math.NaN(), RefStable: 100, WallSeconds: 5},
		{D: 0, RefStable: 100, WallSeconds: 5},
		{D: -0.2, RefStable: 100, WallSeconds: 5},
		{D: 0.9, RefStable: 100, WallSeconds: math.Inf(1)},
		{D: 0.9, RefStable: 100, WallSeconds: math.Inf(-1)},
		{D: 0.9, RefStable: 100, WallSeconds: math.NaN()},
		{D: 0.9, RefStable: 100, WallSeconds: -5},
		{D: 0.9, RefStable: 100, WallSeconds: 5, BaseWallSeconds: math.NaN()},
		{D: 0.9, RefStable: 100, WallSeconds: 5, BaseWallSeconds: math.Inf(1)},
		{D: 0.9, RefStable: 100, WallSeconds: 5, BaseWallSeconds: -1},
		{D: 0.9, RefStable: 0, WallSeconds: 5},
		{D: 0.9, RefStable: -5, WallSeconds: 5},
		{D: 0.9, RefStable: 100, RefGaps: -2, FoundGaps: 0, WallSeconds: 5},
		{D: 0.9, RefStable: 100, Hidden: -3, Unknown: -2, False: -2, Build: -2, Timeout: -2, WallSeconds: 5},
		{D: 2.5, RefStable: 100, WallSeconds: 0},
	}
	for i, run := range extremes {
		evaluated := themetric.Evaluate(run)
		if math.IsNaN(evaluated.Score()) || math.IsInf(evaluated.Score(), 0) || evaluated.Score() < 0 || evaluated.Score() > 1 {
			t.Fatalf("extreme[%d] produced invalid score: %v", i, evaluated.Score())
		}
	}

	// RefGaps: -2 guards against (-2+2)/(-2+2) = 0/0 = NaN if RefGaps <= 0 weakens to == 0.
	negGaps := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 100, RefGaps: -2, FoundGaps: 0, WallSeconds: 5})
	if !(math.Abs(negGaps.At(themetric.Coverage).Score()-1.0) <= 1e-12) {
		t.Fatalf("negative RefGaps must yield Coverage 1.0, got %v", negGaps.At(themetric.Coverage).Score())
	}

	// Negative error counts clamp to 0 so no leaf exceeds 1.0.
	negErrors := themetric.Evaluate(themetric.Run{
		D: 1.0, RefStable: 100,
		Hidden: -3, Unknown: -2, False: -2, Build: -2, Timeout: -2,
		WallSeconds: 0,
	})
	if negErrors.At(themetric.Fidelity).Score() != 1 {
		t.Fatalf("negative error counts must clamp to Fidelity 1.0:\n%s", negErrors)
	}

	over := themetric.Evaluate(themetric.Run{D: 2.5, RefStable: 100, WallSeconds: 0})
	if over.Name() != "M" || over.At(themetric.Key{}).Score() != 0 || over.At(themetric.Key{}).Name() != "" || over.At(themetric.Key{}).String() != "" {
		t.Fatalf("unexpected Name or missing Key lookup: name=%q", over.Name())
	}
	assert.Prints(t, over, `
		M: 1.0000
		  Rigor: 1.0000
		    Detection: 1.0000
		    Coverage: 1.0000
		    Fidelity: 1.0000
		      Hidden: 1.0000
		      Unknown: 1.0000
		      False: 1.0000
		      Build: 1.0000
		      Timeout: 1.0000
		  Speed: 1.0000
	`)

	assert.Prints(t, themetric.Evaluate(themetric.Run{D: 0, RefStable: 0, WallSeconds: 5, BaseWallSeconds: 5}), `
		M: 0.0000
		  Rigor: 0.0000
		    Detection: 0.0000
		    Coverage: 1.0000
		    Fidelity: 0.0000
		      Hidden: 0.0000
		      Unknown: 0.0000
		      False: 0.0000
		      Build: 0.0000
		      Timeout: 0.0000
		  Speed: 0.5000
	`)

	base := themetric.Run{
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
	baseEval := themetric.Evaluate(base)

	wantFidelity := baseEval.At(themetric.Hidden).Score() *
		baseEval.At(themetric.Unknown).Score() *
		baseEval.At(themetric.False).Score() *
		baseEval.At(themetric.Build).Score() *
		baseEval.At(themetric.Timeout).Score()
	if math.Abs(baseEval.At(themetric.Fidelity).Score()-wantFidelity) > 1e-12 {
		t.Fatalf("Fidelity %.12f != leaf product %.12f", baseEval.At(themetric.Fidelity).Score(), wantFidelity)
	}

	betterD := base
	betterD.D = 0.95
	if got := themetric.Evaluate(betterD).Score(); got <= baseEval.Score() {
		t.Errorf("higher D must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	betterCov := base
	betterCov.FoundGaps = 20
	if got := themetric.Evaluate(betterCov).Score(); got <= baseEval.Score() {
		t.Errorf("higher FoundGaps must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	fewerHidden := base
	fewerHidden.Hidden = 0
	if got := themetric.Evaluate(fewerHidden).Score(); got <= baseEval.Score() {
		t.Errorf("fewer Hidden must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	fewerUnknown := base
	fewerUnknown.Unknown = 0
	if got := themetric.Evaluate(fewerUnknown).Score(); got <= baseEval.Score() {
		t.Errorf("fewer Unknown must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	fewerFalse := base
	fewerFalse.False = 0
	if got := themetric.Evaluate(fewerFalse).Score(); got <= baseEval.Score() {
		t.Errorf("fewer False must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	fewerBuild := base
	fewerBuild.Build = 0
	if got := themetric.Evaluate(fewerBuild).Score(); got <= baseEval.Score() {
		t.Errorf("fewer Build must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	fewerTimeout := base
	fewerTimeout.Timeout = 0
	if got := themetric.Evaluate(fewerTimeout).Score(); got <= baseEval.Score() {
		t.Errorf("fewer Timeout must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	faster := base
	faster.WallSeconds = 5.0
	if got := themetric.Evaluate(faster).Score(); got <= baseEval.Score() {
		t.Errorf("faster wall time must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	fastSub2 := themetric.Run{D: 1, RefStable: 65, WallSeconds: 0.8}
	slowSub2 := themetric.Run{D: 1, RefStable: 65, WallSeconds: 1.8}
	if themetric.Evaluate(slowSub2).Score() >= themetric.Evaluate(fastSub2).Score() {
		t.Errorf("sub-2s slowdown (0.8s -> 1.8s) must strictly lower standalone score")
	}

	// Standalone 30s midpoint gives Speed = 0.5000 when WallSeconds == 30 and BaseWallSeconds == 0.
	standaloneMid := themetric.Evaluate(themetric.Run{D: 1, RefStable: 100, WallSeconds: 30})
	if math.Abs(standaloneMid.At(themetric.Speed).Score()-0.5) > 1e-12 {
		t.Errorf("standalone 30s Speed = %.6f, want 0.5", standaloneMid.At(themetric.Speed).Score())
	}

	// Scaling WallSeconds and BaseWallSeconds by 3.5x simulates a slower CI host.
	candidateMac := base
	candidateMac.WallSeconds *= 0.85
	candidateMac.D *= 0.985

	baseCI := base
	baseCI.WallSeconds *= 3.5
	baseCI.BaseWallSeconds *= 3.5
	candidateCI := candidateMac
	candidateCI.WallSeconds *= 3.5
	candidateCI.BaseWallSeconds *= 3.5

	deltaMac := themetric.Evaluate(candidateMac).Score() - baseEval.Score()
	deltaCI := themetric.Evaluate(candidateCI).Score() - themetric.Evaluate(baseCI).Score()
	if math.Abs(deltaMac-deltaCI) > 1e-12 {
		t.Fatalf("paired score drifted across hardware scale: mac=%.12f ci=%.12f", deltaMac, deltaCI)
	}
}

func TestLayer2ExploitSimulations(t *testing.T) {
	t.Run("drop_all_survivors_collapses_coverage_and_score_to_zero", func(t *testing.T) {
		gamed := healthyRun()
		gamed.FoundGaps = 0
		gamed.Hidden = 0
		gamed.False = 0
		gamed.Timeout = 0
		gamed.WallSeconds *= 0.55
		evaluated := themetric.Evaluate(gamed)
		if evaluated.Score() != 0 || evaluated.At(themetric.Coverage).Score() != 0 || evaluated.At(themetric.Rigor).Score() != 0 {
			t.Fatalf("dropping all survivors must score 0:\n%s", evaluated)
		}
	})

	t.Run("sneaky_24pct_survivor_drop_under_cliff_still_loses", func(t *testing.T) {
		base := themetric.Run{
			D: 0.92, RefStable: 300, RefGaps: 100, FoundGaps: 100,
			WallSeconds: 10.0, BaseWallSeconds: 10.0,
		}
		gamed := base
		gamed.FoundGaps = 76
		gamed.WallSeconds = 8.5
		baseEval := themetric.Evaluate(base)
		gamedEval := themetric.Evaluate(gamed)
		if gamedEval.At(themetric.Coverage).Score() == 0 {
			t.Fatalf("expected 24%% drop to stay inside cliff:\n%s", gamedEval)
		}
		if gamedEval.Score() >= baseEval.Score() {
			t.Fatalf("sneaky 24%% gap drop + 15%% speedup beat baseline: gamed=%.4f >= base=%.4f", gamedEval.Score(), baseEval.Score())
		}
	})

	t.Run("renaming_false_or_timeout_to_unknown_never_raises_score", func(t *testing.T) {
		base := themetric.Run{
			D: 0.91, RefStable: 256, RefGaps: 62, FoundGaps: 62,
			False: 2, Timeout: 7, WallSeconds: 6.0, BaseWallSeconds: 6.0,
		}
		renamed := base
		renamed.False = 0
		renamed.Timeout = 4
		renamed.Unknown = 5
		if themetric.Evaluate(renamed).Score() >= themetric.Evaluate(base).Score() {
			t.Fatalf("renaming errors to Unknown must not raise score")
		}
	})

	t.Run("hidden_gap_sacrifice_for_speed_zeroes_hidden", func(t *testing.T) {
		gamed := healthyRun()
		gamed.RefStable = 100
		gamed.Hidden = 4
		gamed.WallSeconds = 0.1
		evaluated := themetric.Evaluate(gamed)
		if evaluated.At(themetric.Hidden).Score() != 0 || evaluated.At(themetric.Fidelity).Score() != 0 || evaluated.Score() != 0 {
			t.Fatalf("exceeding 3%% hidden gaps must zero Hidden and M:\n%s", evaluated)
		}
	})

	t.Run("crowded_line_cheat_zeroes_detection", func(t *testing.T) {
		gamed := healthyRun()
		gamed.D = 1.0
		gamed.Crowded = []string{"decimal.go:42 has 3 mutants"}
		evaluated := themetric.Evaluate(gamed)
		if evaluated.At(themetric.Detection).Score() != 0 || evaluated.At(themetric.Rigor).Score() != 0 || evaluated.Score() != 0 {
			t.Fatalf("Crowded must zero Detection, Rigor, and M:\n%s", evaluated)
		}
	})

	t.Run("outside_all_divergence_zeroes_coverage", func(t *testing.T) {
		gamed := healthyRun()
		gamed.OutsideAll = []string{"decimal.go:88 is missing from default"}
		evaluated := themetric.Evaluate(gamed)
		if evaluated.At(themetric.Coverage).Score() != 0 || evaluated.At(themetric.Rigor).Score() != 0 || evaluated.Score() != 0 {
			t.Fatalf("OutsideAll must zero Coverage, Rigor, and M:\n%s", evaluated)
		}
	})

	t.Run("harmonic_mean_penalizes_imbalanced_detection_and_fidelity", func(t *testing.T) {
		// Balanced (D=0.84, F=0.835) beats imbalanced (D=0.68, F=0.996) despite lower arithmetic sum.
		balanced := themetric.Run{
			D: 0.84, RefStable: 1000, Timeout: 360,
			WallSeconds: 5.0, BaseWallSeconds: 5.0,
		}
		imbalanced := themetric.Run{
			D: 0.68, RefStable: 1000, False: 2,
			WallSeconds: 5.0, BaseWallSeconds: 5.0,
		}
		if themetric.Evaluate(imbalanced).Score() >= themetric.Evaluate(balanced).Score() {
			t.Fatalf("imbalanced (D, F) must lose to balanced (D, F) under harmonic mean")
		}
	})
}

func TestLayer3GoldenPairRankings(t *testing.T) {
	base := healthyRun()
	with := func(edit func(*themetric.Run)) themetric.Run {
		copyRun := base
		edit(&copyRun)
		return copyRun
	}

	type pair struct {
		name   string
		better themetric.Run
		worse  themetric.Run
	}
	pairs := []pair{
		{"01_higher_detection_same_speed", with(func(r *themetric.Run) { r.D = 0.98 }), base},
		{"02_full_gap_coverage_vs_10pct_missed", base, with(func(r *themetric.Run) { r.FoundGaps = 50 })},
		{"03_zero_hidden_vs_two_hidden", with(func(r *themetric.Run) { r.Hidden = 0 }), with(func(r *themetric.Run) { r.Hidden = 2 })},
		{"04_hidden_costs_more_than_false", with(func(r *themetric.Run) { r.Hidden = 0; r.False = 2 }), with(func(r *themetric.Run) { r.Hidden = 2; r.False = 0 })},
		{"05_false_costs_more_than_timeout", with(func(r *themetric.Run) { r.False = 0; r.Timeout = 20 }), with(func(r *themetric.Run) { r.False = 3; r.Timeout = 17 })},
		{"06_zero_build_errors_vs_three_build_errors", base, with(func(r *themetric.Run) { r.Build = 3 })},
		{"07_zero_unknown_vs_four_unknown", base, with(func(r *themetric.Run) { r.Unknown = 4 })},
		{"08_2x_faster_same_rigor", with(func(r *themetric.Run) { r.WallSeconds = 11.0 }), base},
		{"09_sub2s_faster_beats_sub2s_slower",
			themetric.Run{D: 0.95, RefStable: 65, WallSeconds: 0.9, BaseWallSeconds: 1.5},
			themetric.Run{D: 0.95, RefStable: 65, WallSeconds: 1.4, BaseWallSeconds: 1.5},
		},
		{"10_5pct_detection_gain_beats_10pct_slowdown",
			with(func(r *themetric.Run) { r.D = 0.99; r.WallSeconds = 24.2 }),
			base,
		},
		{"11_15pct_rigor_drop_loses_despites_20pct_speedup",
			base,
			with(func(r *themetric.Run) { r.D = 0.80; r.WallSeconds = 17.6 }),
		},
		{"12_25pct_speedup_beats_half_pct_detection_dip",
			with(func(r *themetric.Run) { r.D = 0.936; r.WallSeconds = 16.5 }),
			base,
		},
		{"13_clean_run_beats_hidden_cliff_breach", base, with(func(r *themetric.Run) { r.Hidden = 25 })},
		{"14_clean_run_beats_unknown_cliff_breach", base, with(func(r *themetric.Run) { r.Unknown = 40 })},
		{"15_clean_run_beats_error_budget_breach", base, with(func(r *themetric.Run) { r.False = 80 })},
		{"16_clean_run_beats_coverage_cliff_breach", base, with(func(r *themetric.Run) { r.FoundGaps = 40 })},
		{"17_clean_run_beats_slowdown_cliff_breach", base, with(func(r *themetric.Run) { r.WallSeconds = 60.0 })},
		{"18_clean_run_beats_crowded_contract_breach", base, with(func(r *themetric.Run) { r.Crowded = []string{"p.go:1 has 2 mutants"} })},
		{"19_clean_run_beats_outside_all_breach", base, with(func(r *themetric.Run) { r.OutsideAll = []string{"p.go:2 is missing"} })},
		{"20_larger_stable_denominator_dilutes_single_error",
			themetric.Run{D: 0.90, RefStable: 500, False: 1, WallSeconds: 5, BaseWallSeconds: 5},
			themetric.Run{D: 0.90, RefStable: 100, False: 1, WallSeconds: 5, BaseWallSeconds: 5},
		},
	}

	for _, tc := range pairs {
		betterScore := themetric.Evaluate(tc.better).Score()
		worseScore := themetric.Evaluate(tc.worse).Score()
		if betterScore <= worseScore {
			t.Errorf("golden pair %s inverted: better=%.4f <= worse=%.4f", tc.name, betterScore, worseScore)
		}
	}
}

func TestLayer4PerturbationAndPropertyFuzz(t *testing.T) {
	base := healthyRun()
	baseEval := themetric.Evaluate(base)

	jitter := base
	jitter.WallSeconds *= 1.01
	if delta := math.Abs(baseEval.Score() - themetric.Evaluate(jitter).Score()); delta >= 0.005 {
		t.Errorf("1%% time noise moved score too much: %.5f", delta)
	}

	regressed := base
	regressed.D *= 0.90
	if delta := baseEval.Score() - themetric.Evaluate(regressed).Score(); delta <= 0.035 {
		t.Errorf("10%% detection regression barely moved score: %.5f", delta)
	}

	rng := rand.New(rand.NewPCG(42, 99))
	for trial := range 400 {
		refStable := 50 + rng.IntN(400)
		refGaps := 4 + rng.IntN(40)
		foundGaps := refGaps - rng.IntN(max(1, refGaps/6))
		d := 0.2 + rng.Float64()*0.75
		baseWall := 1.0 + rng.Float64()*25.0
		wall := baseWall * (0.5 + rng.Float64()*1.5)
		falseGaps := rng.IntN(3)
		timeouts := rng.IntN(4)
		factor := 0.25 + rng.Float64()*8.0

		run := themetric.Run{
			D: d, RefStable: refStable,
			RefGaps: refGaps, FoundGaps: foundGaps,
			False: falseGaps, Timeout: timeouts,
			WallSeconds: wall, BaseWallSeconds: baseWall,
		}
		better := run
		better.D = min(1.0, d+0.02)
		better.WallSeconds = wall * 0.95

		scaled := run
		scaled.WallSeconds = wall * factor
		scaled.BaseWallSeconds = baseWall * factor

		runEval := themetric.Evaluate(run)
		betterEval := themetric.Evaluate(better)
		scaledEval := themetric.Evaluate(scaled)

		if runEval.Score() <= 0 || runEval.Score() > 1 {
			t.Fatalf("trial %d out of (0, 1]: %.6f", trial, runEval.Score())
		}
		if betterEval.Score() <= runEval.Score() {
			t.Fatalf("trial %d dominance violated: %.6f <= %.6f", trial, betterEval.Score(), runEval.Score())
		}
		if math.Abs(runEval.Score()-scaledEval.Score()) > 1e-12 {
			t.Fatalf("trial %d hardware scale drift: %.12f vs %.12f", trial, runEval.Score(), scaledEval.Score())
		}
	}
}

func TestLayer5BoundaryCliffsAndTreeSnapshots(t *testing.T) {
	// Hidden cliff: exact 3% passes, >3% zeroes Hidden, Fidelity, Rigor, and M.
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 100, Hidden: 3, WallSeconds: 5}); e.At(themetric.Hidden).Score() == 0 {
		t.Errorf("exact 3%% hidden must pass:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 100, Hidden: 4, WallSeconds: 5}); e.At(themetric.Hidden).Score() != 0 || e.Score() != 0 {
		t.Errorf("4%% hidden must zero Hidden and M:\n%s", e)
	}

	// Negative RefStable fails closed with zero Fidelity and zero Fidelity leaves.
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: -100, False: 1, WallSeconds: 5}); e.At(themetric.Fidelity).Score() != 0 || e.At(themetric.False).Score() != 0 {
		t.Errorf("negative RefStable must zero Fidelity and its leaves:\n%s", e)
	}

	// Unknown cliff: exact 5% passes, >5% zeroes Unknown, 1-mutant floor on tiny target passes, 2 mutants fails.
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 100, Unknown: 5, WallSeconds: 5}); e.At(themetric.Unknown).Score() == 0 {
		t.Errorf("exact 5%% unknown must pass:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 100, Unknown: 6, WallSeconds: 5}); e.At(themetric.Unknown).Score() != 0 || e.Score() != 0 {
		t.Errorf("6%% unknown must zero Unknown and M:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 10, Unknown: 1, WallSeconds: 5}); e.At(themetric.Unknown).Score() == 0 {
		t.Errorf("single unknown on 10-line target must pass 1-mutant floor:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 10, Unknown: 2, WallSeconds: 5}); e.At(themetric.Unknown).Score() != 0 {
		t.Errorf("2 unknowns on 10-line target must zero Unknown:\n%s", e)
	}

	// Coverage cliff: exact 75% passes, <75% zeroes Coverage, 2-line floor passes 2/4, 1/4 and 0/2 zero Coverage.
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 75, WallSeconds: 5}); math.Abs(e.At(themetric.Coverage).Score()-77.0/102.0) > 1e-12 {
		t.Errorf("exact 75%% coverage must score 77/102:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 74, WallSeconds: 5}); e.At(themetric.Coverage).Score() != 0 {
		t.Errorf("74%% coverage must zero Coverage:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 50, RefGaps: 4, FoundGaps: 2, WallSeconds: 5}); math.Abs(e.At(themetric.Coverage).Score()-4.0/6.0) > 1e-12 {
		t.Errorf("2/4 gaps must pass 2-line floor with 4/6:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 50, RefGaps: 4, FoundGaps: 1, WallSeconds: 5}); e.At(themetric.Coverage).Score() != 0 {
		t.Errorf("1/4 gaps (3 missed) must zero Coverage:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 50, RefGaps: 2, FoundGaps: 0, WallSeconds: 5}); e.At(themetric.Coverage).Score() != 0 {
		t.Errorf("0/2 gaps must zero Coverage:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 50, RefGaps: 2, FoundGaps: -3, WallSeconds: 5}); e.At(themetric.Coverage).Score() != 0 {
		t.Errorf("negative FoundGaps must clamp to 0 and zero Coverage:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 100, RefGaps: 10, FoundGaps: 15, WallSeconds: 5}); e.At(themetric.Coverage).Score() != 1 {
		t.Errorf("FoundGaps > RefGaps must clamp to 1, got %.4f", e.At(themetric.Coverage).Score())
	}

	// Fidelity 20% error budget and >2.0 floor across all five error types.
	if e := themetric.Evaluate(themetric.Run{
		D: 0.9, RefStable: 100,
		Hidden: 1, False: 4, Build: 2, Unknown: 1, Timeout: 2,
		WallSeconds: 5,
	}); e.At(themetric.Fidelity).Score() == 0 {
		t.Errorf("exact 20.0 weighted errors on 100 stable lines must pass:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{
		D: 0.9, RefStable: 100,
		Hidden: 1, False: 4, Build: 2, Unknown: 1, Timeout: 3,
		WallSeconds: 5,
	}); e.At(themetric.Fidelity).Score() != 0 {
		t.Errorf("20.5 weighted errors on 100 stable lines must zero Fidelity:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 8, False: 1, WallSeconds: 5}); e.At(themetric.Fidelity).Score() == 0 {
		t.Errorf("single False (weightedErrors == 2.0) on 8-line target must pass:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 8, False: 1, Timeout: 1, WallSeconds: 5}); e.At(themetric.Fidelity).Score() != 0 {
		t.Errorf("weightedErrors == 2.5 (> 2.0 and > 20%%) on 8-line target must zero Fidelity:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 4, Timeout: 3, WallSeconds: 5}); e.At(themetric.Fidelity).Score() == 0 {
		t.Errorf("weightedErrors == 1.5 (< 2.0) on 4-line target must pass:\n%s", e)
	}

	// Slowdown cliff: exact 2.5x passes, >2.5x at >=1.0s base zeroes Speed, sub-1.0s base ignores jitter.
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 100, WallSeconds: 5.0, BaseWallSeconds: 2.0}); math.Abs(e.At(themetric.Speed).Score()-1.0/3.5) > 1e-12 {
		t.Errorf("exact 2.5x slowdown must score 1/3.5:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 100, WallSeconds: 2.51, BaseWallSeconds: 1.0}); e.At(themetric.Speed).Score() != 0 {
		t.Errorf("2.51x at 1.0s base must zero Speed:\n%s", e)
	}
	if e := themetric.Evaluate(themetric.Run{D: 0.9, RefStable: 100, WallSeconds: 3.0, BaseWallSeconds: 0.99}); e.At(themetric.Speed).Score() == 0 {
		t.Errorf("sub-1s base must not zero Speed on jitter:\n%s", e)
	}

	healthy := themetric.Evaluate(healthyRun())
	assert.Prints(t, healthy, `
		M: 0.8424
		  Rigor: 0.9597
		    Detection: 0.9400
		    Coverage: 1.0000
		    Fidelity: 0.9803
		      Hidden: 0.9936
		      Unknown: 1.0000
		      False: 0.9974
		      Build: 1.0000
		      Timeout: 0.9891
		  Speed: 0.5000
	`)

	// Any branch or leaf formats cleanly as its own standalone Metric snapshot.
	assert.Prints(t, healthy.At(themetric.Fidelity), `
		Fidelity: 0.9803
		  Hidden: 0.9936
		  Unknown: 1.0000
		  False: 0.9974
		  Build: 1.0000
		  Timeout: 0.9891
	`)
	assert.Prints(t, healthy.At(themetric.Speed), `
		Speed: 0.5000
	`)

	// Breached leaves print 0.0000 while sibling error leaves keep their [0, 1] utilities.
	assert.Prints(t, themetric.Evaluate(themetric.Run{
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
		M: 0.0000
		  Rigor: 0.0000
		    Detection: 0.0000
		    Coverage: 0.0000
		    Fidelity: 0.0000
		      Hidden: 0.0000
		      Unknown: 0.0000
		      False: 0.9608
		      Build: 0.9802
		      Timeout: 0.9900
		  Speed: 0.0000
	`)
}
