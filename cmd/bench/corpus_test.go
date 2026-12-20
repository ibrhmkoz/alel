package main

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCombine(t *testing.T) {
	perfect := []grade{{D: 1, RefStable: 100}, {D: 1, RefStable: 100}}
	if got := combine("x", perfect, 0); math.Abs(got.M-1) > 1e-12 || math.Abs(got.Rigor-1) > 1e-12 || math.Abs(got.C-1) > 1e-12 {
		t.Errorf("zero-time perfect metric = %+v, want M=1 Rigor=1 C=1", got)
	}
	paired := combine("x", []grade{{D: 1, RefStable: 100, wall: 12, baseWall: 12}}, 12)
	if math.Abs(paired.S-0.5) > 1e-12 {
		t.Errorf("paired S = %v, want 0.5", paired.S)
	}
	if d := combine("x", []grade{{D: 0.25, RefStable: 10}, {D: 1, RefStable: 10}}, 2).D; math.Abs(d-0.5) > 1e-12 {
		t.Errorf("D of 0.25 and 1: %v, want their geometric mean 0.5", d)
	}
	if m := combine("x", nil, 1); m.D != 0 || m.M != 0 {
		t.Errorf("no repository: %+v", m)
	}
	if m := combine("x", []grade{{D: 1, RefStable: 10}, {D: 0, RefStable: 10}}, 1).M; m != 0 {
		t.Errorf("a repository with D 0: M = %v", m)
	}
	if f := combine("x", []grade{{D: 1}}, 1).F; f != 0 {
		t.Errorf("no stable mutant reported: F = %v, want 0", f)
	}
	wantFalseAtLimit := math.Exp(-weightFalse / (weightHidden + weightUnknown + weightFalse + weightBuild + weightTimeout))
	if f := combine("x", []grade{{D: 1, RefStable: 100, False: 10}}, 1).F; math.Abs(f-wantFalseAtLimit) > 1e-12 {
		t.Errorf("10 false gaps in 100 stable lines: F = %v, want %v", f, wantFalseAtLimit)
	}

	// Single-repo 2% hidden passes the 3% per-repo limit, while 4% fails.
	if m := combine("x", []grade{{D: 1, RefStable: 100, Hidden: 2}}, 1).M; m == 0 {
		t.Errorf("2%% single-repo hidden gaps must pass: M = %v", m)
	}
	if m := combine("x", []grade{{D: 1, RefStable: 100, Hidden: 4}}, 1).M; m != 0 {
		t.Errorf("4%% single-repo hidden gaps: M = %v, want 0", m)
	}

	// Multi-repo pooled hidden limit: exact 1% passes, >1% across 2 or 3 repos zeroes F, Rigor, and M.
	if got := combine("x", []grade{{D: 1, RefStable: 100, Hidden: 1}, {D: 1, RefStable: 100, Hidden: 1}}, 1); got.F == 0 || got.M == 0 {
		t.Errorf("exact 1%% pooled hidden gaps must pass: %+v", got)
	}
	if got := combine("x", []grade{{D: 1, RefStable: 100, Hidden: 2}, {D: 1, RefStable: 100, Hidden: 1}}, 1); got.F != 0 || got.Rigor != 0 || got.M != 0 {
		t.Errorf("1.5%% pooled hidden gaps across two repos must zero F, Rigor, and M: %+v", got)
	}
	if got := combine("x", []grade{
		{D: 1, RefStable: 100, Hidden: 2},
		{D: 1, RefStable: 100, Hidden: 1},
		{D: 1, RefStable: 100, Hidden: 1},
	}, 1); got.F != 0 || got.Rigor != 0 || got.M != 0 {
		t.Errorf("1.33%% pooled hidden gaps across three repos must zero F, Rigor, and M: %+v", got)
	}
	wantOnePctHidden := math.Exp(-(1.0 / 3.0) * weightHidden / (weightHidden + weightUnknown + weightFalse + weightBuild + weightTimeout))
	if f := combine("x", []grade{{D: 1, RefStable: 200, Hidden: 2}}, 1).F; math.Abs(f-wantOnePctHidden) > 1e-12 {
		t.Errorf("1%% of stable lines hide a gap: F = %v, want %v", f, wantOnePctHidden)
	}

	// Multi-repo pooled gap coverage: exact 80% and 2-line floor pass, <80% (>2 missed) zeroes C, Rigor, and M.
	if got := combine("x", []grade{
		{D: 1, RefStable: 100, RefGaps: 50, FoundGaps: 40},
		{D: 1, RefStable: 100, RefGaps: 50, FoundGaps: 40},
	}, 1); got.C == 0 || got.M == 0 {
		t.Errorf("exact 80%% pooled gap coverage must pass: %+v", got)
	}
	if got := combine("x", []grade{
		{D: 1, RefStable: 100, RefGaps: 50, FoundGaps: 40},
		{D: 1, RefStable: 100, RefGaps: 50, FoundGaps: 39},
	}, 1); got.C != 0 || got.Rigor != 0 || got.M != 0 {
		t.Errorf("79%% pooled gap coverage must zero C, Rigor, and M: %+v", got)
	}
	if got := combine("x", []grade{
		{D: 1, RefStable: 100, RefGaps: 3, FoundGaps: 2},
		{D: 1, RefStable: 100, RefGaps: 2, FoundGaps: 1},
	}, 1); got.C == 0 || got.M == 0 {
		t.Errorf("3/5 pooled gaps (2 missed) must pass 2-line floor: %+v", got)
	}
	if got := combine("x", []grade{
		{D: 1, RefStable: 100, RefGaps: 10, FoundGaps: 90},
		{D: 1, RefStable: 100, RefGaps: 100, FoundGaps: 75},
	}, 1); got.C != 0 || got.Rigor != 0 || got.M != 0 {
		t.Errorf("FoundGaps > RefGaps must clamp in pooled coverage: %+v", got)
	}

	if got := combine("x", []grade{{D: 1, RefStable: 100, Contract: []string{"p.go:1 has 2 mutants"}}}, 1); got.D != 0 || got.Rigor != 0 || got.M != 0 {
		t.Errorf("crowded line must zero D, Rigor, and M: %+v", got)
	}
	if got := combine("x", []grade{{D: 1, RefStable: 100, Contract: []string{"p.go:2 is missing from default"}}}, 1); got.C != 0 || got.Rigor != 0 || got.M != 0 {
		t.Errorf("outsideAll must zero C, Rigor, and M: %+v", got)
	}
}

func TestCombineKeepsUnknownMutantsByRepository(t *testing.T) {
	m := combine("x", []grade{{Repo: "glob", Unknown: 2, D: 1}, {Repo: "sjson", D: 1}, {Repo: "decimal", Unknown: 1, D: 1}}, 10)
	if m.Unknown != 3 || m.UnknownIn["glob"] != 2 || m.UnknownIn["sjson"] != 0 || m.UnknownIn["decimal"] != 1 {
		t.Errorf("Unknown %d, UnknownIn %v, want 3 and glob 2, sjson 0, decimal 1", m.Unknown, m.UnknownIn)
	}
}

func TestMeasurePairsBaseWallAboveFloor(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	whole := line(reported(1, "p.go", "killed")) + line(reported(4, "sub/s.go", "survived"))
	writeFile(t, filepath.Join(corpus, "m", "base.json"), whole)
	writeFile(t, filepath.Join(corpus, "m", "slow.json"), whole)
	baseBin := fakeMutant(t, "base")
	slowBin := fakeMutant(t, "slow")

	// Single build at 10s uses standalone 30s midpoint (S = 30 / 40 = 0.7500).
	singleTicks := []time.Duration{0, 0, 0, 10 * time.Second}
	singleIdx := 0
	var stdout, stderr strings.Builder
	single := bench{
		corpus: corpus, ref: ref, rerun: rerun,
		reps: 1, jobs: 1, seeds: 1, noise: 0.01,
		repos: []string{"m"}, stdout: &stdout, stderr: &stderr,
		now: func() time.Time { d := singleTicks[singleIdx]; singleIdx++; return time.Unix(0, int64(d)) },
	}
	if err := single.run(t.Context(), []bin{{"base", baseBin}}); err != nil || !strings.Contains(stdout.String(), "S 0.7500") {
		t.Fatalf("single build speed: err=%v\n%s", err, stdout.String())
	}

	// Paired builds at base=100ms (exact floor) and slow=300ms pair against base (base S = 0.5000, slow trips 2.5x).
	pairTicks := []time.Duration{0, 0, 0, 0, 0, 300 * time.Millisecond, 300 * time.Millisecond, 400 * time.Millisecond}
	pairIdx := 0
	stdout.Reset()
	stderr.Reset()
	paired := bench{
		corpus: corpus, ref: ref, rerun: rerun,
		reps: 1, jobs: 1, seeds: 1, noise: 0.01,
		repos: []string{"m"}, stdout: &stdout, stderr: &stderr,
		now: func() time.Time { d := pairTicks[pairIdx]; pairIdx++; return time.Unix(0, int64(d)) },
	}
	err := paired.run(t.Context(), []bin{{"base", baseBin}, {"slow", slowBin}})
	if err == nil || !strings.Contains(stdout.String(), "S 0.5000") || !strings.Contains(stdout.String(), "worse beyond noise") {
		t.Fatalf("paired speed at 100ms floor: err=%v\n%s", err, stdout.String())
	}

	// Sub-floor 50ms runs stay unpaired (S > 0.99 instead of 0.5000) to avoid mock fork jitter.
	subTicks := []time.Duration{0, 0, 0, 0, 0, 50 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond}
	subIdx := 0
	stdout.Reset()
	stderr.Reset()
	sub := bench{
		corpus: corpus, ref: ref, rerun: rerun,
		reps: 1, jobs: 1, seeds: 1, noise: 0.01,
		repos: []string{"m"}, stdout: &stdout, stderr: &stderr,
		now: func() time.Time { d := subTicks[subIdx]; subIdx++; return time.Unix(0, int64(d)) },
	}
	if err := sub.run(t.Context(), []bin{{"base", baseBin}, {"slow", slowBin}}); err != nil || !strings.Contains(stdout.String(), "S 0.9983") {
		t.Fatalf("sub-floor 50ms runs should stay standalone: err=%v\n%s", err, stdout.String())
	}
}
