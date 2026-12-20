package main

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/ibrhmkoz/merit"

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

func TestLayer1BoundaryMonotonicityAndScaleInvariance(t *testing.T) {
	var zero merit.Node
	if !zero.IsZero() || zero.Score() != 0 || zero.Key() != "" || zero.String() != "" || !zero.At(Rigor).IsZero() {
		t.Fatalf("zero Metric must return safe empty values: isZero=%v score=%.4f key=%q str=%q", zero.IsZero(), zero.Score(), zero.Key(), zero.String())
	}
	if Rigor.String() != "Rigor" {
		t.Fatalf("Key.String() = %q, want Rigor", Rigor.String())
	}

	extremes := []Run{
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
		evaluated := Evaluate(run)
		if math.IsNaN(evaluated.Score()) || math.IsInf(evaluated.Score(), 0) || evaluated.Score() < 0 || evaluated.Score() > 1 {
			t.Fatalf("extreme[%d] produced invalid score: %v", i, evaluated.Score())
		}
	}

	// RefGaps: -2 guards against (-2+2)/(-2+2) = 0/0 = NaN if RefGaps <= 0 weakens to == 0.
	negGaps := Evaluate(Run{D: 0.9, RefStable: 100, RefGaps: -2, FoundGaps: 0, WallSeconds: 5})
	if !(math.Abs(negGaps.At(Coverage).Score()-1.0) <= 1e-12) {
		t.Fatalf("negative RefGaps must yield Coverage 1.0, got %v", negGaps.At(Coverage).Score())
	}

	// Negative error counts clamp to 0 so no leaf exceeds 1.0.
	negErrors := Evaluate(Run{
		D: 1.0, RefStable: 100,
		Hidden: -3, Unknown: -2, False: -2, Build: -2, Timeout: -2,
		WallSeconds: 0,
	})
	if negErrors.At(Fidelity).Score() != 1 {
		t.Fatalf("negative error counts must clamp to Fidelity 1.0:\n%s", negErrors)
	}

	over := Evaluate(Run{D: 2.5, RefStable: 100, WallSeconds: 0})
	if over.Key() != M || !over.At(merit.Key("")).IsZero() || over.At(merit.Key("")).Score() != 0 || over.At(merit.Key("")).Key() != "" || over.At(merit.Key("")).String() != "" {
		t.Fatalf("unexpected Key or missing Key lookup: key=%q", over.Key())
	}
	assert.Prints(t, over, `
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

	assert.Prints(t, Evaluate(Run{D: 0, RefStable: 0, WallSeconds: 5, BaseWallSeconds: 5}), `
		0.0000 ░░░░░░░░░░ M (geometric)
		0.0000 ░░░░░░░░░░ ├─ 89% Rigor (geometric)
		0.0000 ░░░░░░░░░░ │  ├─ Diagnosis (harmonic)
		0.0000 ░░░░░░░░░░ │  │  ├─ Detection
		0.0000 ░░░░░░░░░░ │  │  └─ Fidelity (geometric)
		0.0000 ░░░░░░░░░░ │  │     ├─ 43% Hidden
		0.0000 ░░░░░░░░░░ │  │     ├─ 17% Unknown
		0.0000 ░░░░░░░░░░ │  │     ├─ 17% False
		0.0000 ░░░░░░░░░░ │  │     ├─ 17% Build
		0.0000 ░░░░░░░░░░ │  │     └─  4% Timeout
		1.0000 ██████████ │  └─ Coverage
		0.5000 █████░░░░░ └─ 11% Speed
	`)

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
	baseEval := Evaluate(base)

	wantFidelity := merit.WeightedGeometric(
		Fidelity,
		merit.Weight(baseEval.At(Hidden), wHidden),
		merit.Weight(baseEval.At(Unknown), wUnknown),
		merit.Weight(baseEval.At(False), wFalse),
		merit.Weight(baseEval.At(Build), wBuild),
		merit.Weight(baseEval.At(Timeout), wTimeout),
	).Score()
	if math.Abs(baseEval.At(Fidelity).Score()-wantFidelity) > 1e-12 {
		t.Fatalf("Fidelity %.12f != weighted geometric %.12f", baseEval.At(Fidelity).Score(), wantFidelity)
	}

	// Equal 1/3 budget usage across all 5 error leaves scores exp(-1/3) on every leaf and Fidelity.
	equalBudget := Evaluate(Run{
		D: 0.90, RefStable: 300,
		Hidden: 3, Unknown: 5, False: 10, Build: 10, Timeout: 40,
		WallSeconds: 5.0, BaseWallSeconds: 5.0,
	})
	wantThird := math.Exp(-1.0 / 3.0)
	if math.Abs(equalBudget.At(Hidden).Score()-wantThird) > 1e-12 || math.Abs(equalBudget.At(Fidelity).Score()-wantThird) > 1e-12 {
		t.Fatalf("equal budget usage must preserve Harrington scale: Fidelity=%.12f Hidden=%.12f want=%.12f",
			equalBudget.At(Fidelity).Score(), equalBudget.At(Hidden).Score(), wantThird)
	}

	betterD := base
	betterD.D = 0.95
	if got := Evaluate(betterD).Score(); got <= baseEval.Score() {
		t.Errorf("higher D must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	betterCov := base
	betterCov.FoundGaps = 20
	if got := Evaluate(betterCov).Score(); got <= baseEval.Score() {
		t.Errorf("higher FoundGaps must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	fewerHidden := base
	fewerHidden.Hidden = 0
	if got := Evaluate(fewerHidden).Score(); got <= baseEval.Score() {
		t.Errorf("fewer Hidden must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	fewerUnknown := base
	fewerUnknown.Unknown = 0
	if got := Evaluate(fewerUnknown).Score(); got <= baseEval.Score() {
		t.Errorf("fewer Unknown must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	fewerFalse := base
	fewerFalse.False = 0
	if got := Evaluate(fewerFalse).Score(); got <= baseEval.Score() {
		t.Errorf("fewer False must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	fewerBuild := base
	fewerBuild.Build = 0
	if got := Evaluate(fewerBuild).Score(); got <= baseEval.Score() {
		t.Errorf("fewer Build must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	fewerTimeout := base
	fewerTimeout.Timeout = 0
	if got := Evaluate(fewerTimeout).Score(); got <= baseEval.Score() {
		t.Errorf("fewer Timeout must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	faster := base
	faster.WallSeconds = 5.0
	if got := Evaluate(faster).Score(); got <= baseEval.Score() {
		t.Errorf("faster wall time must raise score: %.4f <= %.4f", got, baseEval.Score())
	}

	fastSub2 := Run{D: 1, RefStable: 65, WallSeconds: 0.8}
	slowSub2 := Run{D: 1, RefStable: 65, WallSeconds: 1.8}
	if Evaluate(slowSub2).Score() >= Evaluate(fastSub2).Score() {
		t.Errorf("sub-2s slowdown (0.8s -> 1.8s) must strictly lower standalone score")
	}

	// Standalone 30s midpoint gives Speed = 0.5000 when WallSeconds == 30 and BaseWallSeconds == 0.
	standaloneMid := Evaluate(Run{D: 1, RefStable: 100, WallSeconds: 30})
	if math.Abs(standaloneMid.At(Speed).Score()-0.5) > 1e-12 {
		t.Errorf("standalone 30s Speed = %.6f, want 0.5", standaloneMid.At(Speed).Score())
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

	deltaMac := Evaluate(candidateMac).Score() - baseEval.Score()
	deltaCI := Evaluate(candidateCI).Score() - Evaluate(baseCI).Score()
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
		evaluated := Evaluate(gamed)
		if evaluated.Score() != 0 || evaluated.At(Coverage).Score() != 0 || evaluated.At(Rigor).Score() != 0 {
			t.Fatalf("dropping all survivors must score 0:\n%s", evaluated)
		}
	})

	t.Run("sneaky_24pct_survivor_drop_under_cliff_still_loses", func(t *testing.T) {
		base := Run{
			D: 0.92, RefStable: 300, RefGaps: 100, FoundGaps: 100,
			WallSeconds: 10.0, BaseWallSeconds: 10.0,
		}
		gamed := base
		gamed.FoundGaps = 76
		gamed.WallSeconds = 8.5
		baseEval := Evaluate(base)
		gamedEval := Evaluate(gamed)
		if gamedEval.At(Coverage).Score() == 0 {
			t.Fatalf("expected 24%% drop to stay inside cliff:\n%s", gamedEval)
		}
		if gamedEval.Score() >= baseEval.Score() {
			t.Fatalf("sneaky 24%% gap drop + 15%% speedup beat baseline: gamed=%.4f >= base=%.4f", gamedEval.Score(), baseEval.Score())
		}
	})

	t.Run("renaming_false_or_timeout_to_unknown_never_raises_score", func(t *testing.T) {
		base := Run{
			D: 0.91, RefStable: 256, RefGaps: 62, FoundGaps: 62,
			False: 2, Timeout: 7, WallSeconds: 6.0, BaseWallSeconds: 6.0,
		}
		renamed := base
		renamed.False = 0
		renamed.Timeout = 4
		renamed.Unknown = 5
		if Evaluate(renamed).Score() >= Evaluate(base).Score() {
			t.Fatalf("renaming errors to Unknown must not raise score")
		}
	})

	t.Run("hidden_gap_sacrifice_for_speed_zeroes_hidden", func(t *testing.T) {
		gamed := healthyRun()
		gamed.RefStable = 100
		gamed.Hidden = 4
		gamed.WallSeconds = 0.1
		evaluated := Evaluate(gamed)
		if evaluated.At(Hidden).Score() != 0 || evaluated.At(Fidelity).Score() != 0 || evaluated.Score() != 0 {
			t.Fatalf("exceeding 3%% hidden gaps must zero Hidden and M:\n%s", evaluated)
		}
	})

	t.Run("crowded_line_cheat_zeroes_detection", func(t *testing.T) {
		gamed := healthyRun()
		gamed.D = 1.0
		gamed.Crowded = []string{"decimal.go:42 has 3 mutants"}
		evaluated := Evaluate(gamed)
		if evaluated.At(Detection).Score() != 0 || evaluated.At(Rigor).Score() != 0 || evaluated.Score() != 0 {
			t.Fatalf("Crowded must zero Detection, Rigor, and M:\n%s", evaluated)
		}
	})

	t.Run("outside_all_divergence_zeroes_coverage", func(t *testing.T) {
		gamed := healthyRun()
		gamed.OutsideAll = []string{"decimal.go:88 is missing from default"}
		evaluated := Evaluate(gamed)
		if evaluated.At(Coverage).Score() != 0 || evaluated.At(Rigor).Score() != 0 || evaluated.Score() != 0 {
			t.Fatalf("OutsideAll must zero Coverage, Rigor, and M:\n%s", evaluated)
		}
	})

	t.Run("harmonic_mean_penalizes_imbalanced_detection_and_fidelity", func(t *testing.T) {
		// Balanced (D=0.84, F=0.835) beats imbalanced (D=0.68, F=0.996) despite lower arithmetic sum.
		balanced := Run{
			D: 0.84, RefStable: 1000, Timeout: 360,
			WallSeconds: 5.0, BaseWallSeconds: 5.0,
		}
		imbalanced := Run{
			D: 0.68, RefStable: 1000, False: 2,
			WallSeconds: 5.0, BaseWallSeconds: 5.0,
		}
		if Evaluate(imbalanced).Score() >= Evaluate(balanced).Score() {
			t.Fatalf("imbalanced (D, F) must lose to balanced (D, F) under harmonic mean")
		}
	})
}

func TestLayer3GoldenPairRankings(t *testing.T) {
	base := healthyRun()
	with := func(edit func(*Run)) Run {
		copyRun := base
		edit(&copyRun)
		return copyRun
	}

	type pair struct {
		name   string
		better Run
		worse  Run
	}
	pairs := []pair{
		{"01_higher_detection_same_speed", with(func(r *Run) { r.D = 0.98 }), base},
		{"02_full_gap_coverage_vs_10pct_missed", base, with(func(r *Run) { r.FoundGaps = 50 })},
		{"03_zero_hidden_vs_two_hidden", with(func(r *Run) { r.Hidden = 0 }), with(func(r *Run) { r.Hidden = 2 })},
		{"04_hidden_costs_more_than_false", with(func(r *Run) { r.Hidden = 0; r.False = 2 }), with(func(r *Run) { r.Hidden = 2; r.False = 0 })},
		{"05_false_costs_more_than_timeout", with(func(r *Run) { r.False = 0; r.Timeout = 20 }), with(func(r *Run) { r.False = 3; r.Timeout = 17 })},
		{"06_zero_build_errors_vs_three_build_errors", base, with(func(r *Run) { r.Build = 3 })},
		{"07_zero_unknown_vs_four_unknown", base, with(func(r *Run) { r.Unknown = 4 })},
		{"08_2x_faster_same_rigor", with(func(r *Run) { r.WallSeconds = 11.0 }), base},
		{"09_sub2s_faster_beats_sub2s_slower",
			Run{D: 0.95, RefStable: 65, WallSeconds: 0.9, BaseWallSeconds: 1.5},
			Run{D: 0.95, RefStable: 65, WallSeconds: 1.4, BaseWallSeconds: 1.5},
		},
		{"10_5pct_detection_gain_beats_10pct_slowdown",
			with(func(r *Run) { r.D = 0.99; r.WallSeconds = 24.2 }),
			base,
		},
		{"11_15pct_rigor_drop_loses_despites_20pct_speedup",
			base,
			with(func(r *Run) { r.D = 0.80; r.WallSeconds = 17.6 }),
		},
		{"12_25pct_speedup_beats_half_pct_detection_dip",
			with(func(r *Run) { r.D = 0.936; r.WallSeconds = 16.5 }),
			base,
		},
		{"13_clean_run_beats_hidden_cliff_breach", base, with(func(r *Run) { r.Hidden = 25 })},
		{"14_clean_run_beats_unknown_cliff_breach", base, with(func(r *Run) { r.Unknown = 40 })},
		{"15_clean_run_beats_error_budget_breach", base, with(func(r *Run) { r.False = 80 })},
		{"16_clean_run_beats_coverage_cliff_breach", base, with(func(r *Run) { r.FoundGaps = 40 })},
		{"17_clean_run_beats_slowdown_cliff_breach", base, with(func(r *Run) { r.WallSeconds = 60.0 })},
		{"18_clean_run_beats_crowded_contract_breach", base, with(func(r *Run) { r.Crowded = []string{"p.go:1 has 2 mutants"} })},
		{"19_clean_run_beats_outside_all_breach", base, with(func(r *Run) { r.OutsideAll = []string{"p.go:2 is missing"} })},
		{"20_larger_stable_denominator_dilutes_single_error",
			Run{D: 0.90, RefStable: 500, False: 1, WallSeconds: 5, BaseWallSeconds: 5},
			Run{D: 0.90, RefStable: 100, False: 1, WallSeconds: 5, BaseWallSeconds: 5},
		},
	}

	for _, tc := range pairs {
		betterScore := Evaluate(tc.better).Score()
		worseScore := Evaluate(tc.worse).Score()
		if betterScore <= worseScore {
			t.Errorf("golden pair %s inverted: better=%.4f <= worse=%.4f", tc.name, betterScore, worseScore)
		}
	}
}

func TestLayer4PerturbationAndPropertyFuzz(t *testing.T) {
	base := healthyRun()
	baseEval := Evaluate(base)

	jitter := base
	jitter.WallSeconds *= 1.01
	if delta := math.Abs(baseEval.Score() - Evaluate(jitter).Score()); delta >= 0.005 {
		t.Errorf("1%% time noise moved score too much: %.5f", delta)
	}

	regressed := base
	regressed.D *= 0.90
	if delta := baseEval.Score() - Evaluate(regressed).Score(); delta <= 0.020 {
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

		run := Run{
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

		runEval := Evaluate(run)
		betterEval := Evaluate(better)
		scaledEval := Evaluate(scaled)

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
	// Hidden cliff: exact 3% passes, >3% zeroes Hidden, Fidelity, Rigor, and M, with 0 grace floor on small targets.
	if e := Evaluate(Run{D: 0.9, RefStable: 100, Hidden: 3, WallSeconds: 5}); e.At(Hidden).Score() == 0 {
		t.Errorf("exact 3%% hidden must pass:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 100, Hidden: 4, WallSeconds: 5}); e.At(Hidden).Score() != 0 || e.Score() != 0 {
		t.Errorf("4%% hidden must zero Hidden and M:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 10, Hidden: 1, WallSeconds: 5}); e.At(Hidden).Score() != 0 {
		t.Errorf("single hidden gap on 10-line target (10%%) must zero Hidden:\n%s", e)
	}

	// Negative RefStable fails closed with zero Fidelity and zero Fidelity leaves.
	if e := Evaluate(Run{D: 0.9, RefStable: -100, False: 1, WallSeconds: 5}); e.At(Fidelity).Score() != 0 || e.At(False).Score() != 0 || e.At(Unknown).Score() != 0 || e.At(Hidden).Score() != 0 {
		t.Errorf("negative RefStable must zero Fidelity and its leaves:\n%s", e)
	}

	// Unknown cliff: exact 5% passes, >5% zeroes Unknown, 1-mutant floor on tiny target passes, 2 mutants fails.
	if e := Evaluate(Run{D: 0.9, RefStable: 100, Unknown: 4, WallSeconds: 5}); e.At(Unknown).Score() == 0 {
		t.Errorf("4%% unknown must pass:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 100, Unknown: 5, WallSeconds: 5}); e.At(Unknown).Score() == 0 {
		t.Errorf("exact 5%% unknown must pass:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 100, Unknown: 6, WallSeconds: 5}); e.At(Unknown).Score() != 0 || e.Score() != 0 {
		t.Errorf("6%% unknown must zero Unknown and M:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 10, Unknown: 1, WallSeconds: 5}); e.At(Unknown).Score() == 0 {
		t.Errorf("single unknown on 10-line target must pass 1-mutant floor:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 10, Unknown: 2, WallSeconds: 5}); e.At(Unknown).Score() != 0 {
		t.Errorf("2 unknowns on 10-line target must zero Unknown:\n%s", e)
	}

	// Coverage cliff: exact 75% passes, <75% zeroes Coverage, 2-line floor passes 2/4, 1/4 and 0/2 zero Coverage.
	if e := Evaluate(Run{D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 75, WallSeconds: 5}); math.Abs(e.At(Coverage).Score()-77.0/102.0) > 1e-12 {
		t.Errorf("exact 75%% coverage must score 77/102:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 100, RefGaps: 100, FoundGaps: 74, WallSeconds: 5}); e.At(Coverage).Score() != 0 {
		t.Errorf("74%% coverage must zero Coverage:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 50, RefGaps: 3, FoundGaps: 2, WallSeconds: 5}); math.Abs(e.At(Coverage).Score()-4.0/5.0) > 1e-12 {
		t.Errorf("2/3 gaps (1 missed) must pass 2-line floor with 4/5:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 50, RefGaps: 4, FoundGaps: 2, WallSeconds: 5}); math.Abs(e.At(Coverage).Score()-4.0/6.0) > 1e-12 {
		t.Errorf("2/4 gaps must pass 2-line floor with 4/6:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 50, RefGaps: 4, FoundGaps: 1, WallSeconds: 5}); e.At(Coverage).Score() != 0 {
		t.Errorf("1/4 gaps (3 missed) must zero Coverage:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 50, RefGaps: 2, FoundGaps: 0, WallSeconds: 5}); e.At(Coverage).Score() != 0 {
		t.Errorf("0/2 gaps must zero Coverage:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 50, RefGaps: 1, FoundGaps: -1, WallSeconds: 5}); e.At(Coverage).Score() != 0 {
		t.Errorf("negative FoundGaps must clamp to 0 and zero Coverage:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 100, RefGaps: 10, FoundGaps: 15, WallSeconds: 5}); e.At(Coverage).Score() != 1 {
		t.Errorf("FoundGaps > RefGaps must clamp to 1, got %.4f", e.At(Coverage).Score())
	}

	// Per-leaf 20% weighted error ceilings and >2.0 floor on False, Build, and Timeout.
	if e := Evaluate(Run{D: 0.9, RefStable: 100, False: 10, WallSeconds: 5}); e.At(False).Score() == 0 {
		t.Errorf("exact 10%% False (20.0 weighted) on 100 stable lines must pass:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 100, False: 11, WallSeconds: 5}); e.At(False).Score() != 0 || e.At(Fidelity).Score() != 0 {
		t.Errorf("11%% False (22.0 weighted) on 100 stable lines must zero False and Fidelity:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 100, Build: 10, WallSeconds: 5}); e.At(Build).Score() == 0 {
		t.Errorf("exact 10%% Build (20.0 weighted) on 100 stable lines must pass:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 100, Build: 11, WallSeconds: 5}); e.At(Build).Score() != 0 || e.At(Fidelity).Score() != 0 {
		t.Errorf("11%% Build (22.0 weighted) on 100 stable lines must zero Build and Fidelity:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 100, Timeout: 40, WallSeconds: 5}); e.At(Timeout).Score() == 0 {
		t.Errorf("exact 40%% Timeout (20.0 weighted) on 100 stable lines must pass:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 100, Timeout: 41, WallSeconds: 5}); e.At(Timeout).Score() != 0 || e.At(Fidelity).Score() != 0 {
		t.Errorf("41%% Timeout (20.5 weighted) on 100 stable lines must zero Timeout and Fidelity:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 8, False: 1, WallSeconds: 5}); e.At(False).Score() == 0 {
		t.Errorf("single False on 8-line target must pass 1-mutant floor:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 8, False: 2, WallSeconds: 5}); e.At(False).Score() != 0 {
		t.Errorf("2 False on 8-line target must zero False:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 8, Build: 1, WallSeconds: 5}); e.At(Build).Score() == 0 {
		t.Errorf("single Build on 8-line target must pass 1-mutant floor:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 8, Build: 2, WallSeconds: 5}); e.At(Build).Score() != 0 {
		t.Errorf("2 Build on 8-line target must zero Build:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 4, Timeout: 3, WallSeconds: 5}); e.At(Timeout).Score() == 0 {
		t.Errorf("3 Timeout (weighted == 1.5) on 4-line target must pass:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 4, Timeout: 4, WallSeconds: 5}); e.At(Timeout).Score() == 0 {
		t.Errorf("4 Timeout (weighted == 2.0) on 4-line target must pass:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 4, Timeout: 5, WallSeconds: 5}); e.At(Timeout).Score() != 0 {
		t.Errorf("5 Timeout (weighted == 2.5) on 4-line target must zero Timeout:\n%s", e)
	}

	// Slowdown cliff: exact 2.5x passes, >2.5x at >=1.0s base zeroes Speed, sub-1.0s base ignores jitter.
	if e := Evaluate(Run{D: 0.9, RefStable: 100, WallSeconds: 5.0, BaseWallSeconds: 2.0}); math.Abs(e.At(Speed).Score()-1.0/3.5) > 1e-12 {
		t.Errorf("exact 2.5x slowdown must score 1/3.5:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 100, WallSeconds: 2.51, BaseWallSeconds: 1.0}); e.At(Speed).Score() != 0 {
		t.Errorf("2.51x at 1.0s base must zero Speed:\n%s", e)
	}
	if e := Evaluate(Run{D: 0.9, RefStable: 100, WallSeconds: 3.0, BaseWallSeconds: 0.99}); e.At(Speed).Score() == 0 {
		t.Errorf("sub-1s base must not zero Speed on jitter:\n%s", e)
	}
	for _, badSpeed := range []Run{
		{D: 0.9, RefStable: 100, WallSeconds: math.NaN(), BaseWallSeconds: 5},
		{D: 0.9, RefStable: 100, WallSeconds: math.Inf(1), BaseWallSeconds: 5},
		{D: 0.9, RefStable: 100, WallSeconds: math.Inf(-1), BaseWallSeconds: 5},
		{D: 0.9, RefStable: 100, WallSeconds: -5, BaseWallSeconds: 5},
		{D: 0.9, RefStable: 100, WallSeconds: 5, BaseWallSeconds: math.NaN()},
		{D: 0.9, RefStable: 100, WallSeconds: 5, BaseWallSeconds: math.Inf(1)},
		{D: 0.9, RefStable: 100, WallSeconds: 5, BaseWallSeconds: -10},
	} {
		if e := Evaluate(badSpeed); e.At(Speed).Score() != 0 || e.Score() != 0 {
			t.Errorf("invalid speed run %+v must zero Speed and M:\n%s", badSpeed, e)
		}
	}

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

	// Any branch or leaf formats cleanly as its own standalone Metric snapshot.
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

	// Breached leaves print 0.0000 while sibling error leaves keep their [0, 1] utilities.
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
