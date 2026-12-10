package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

func TestComparison(t *testing.T) {
	base := metric{Bin: "base", M: 1.3740}

	assert.Prints(t, compare(base, metric{Bin: "new", M: 1.3740}, 0.015), `
		base M 1.3740  unknown 0
		new  M 1.3740  unknown 0
		delta +0.00%, noise ±1.50%: within noise
	`)
	assert.Prints(t, compare(base, metric{Bin: "new", M: 1.3600}, 0.015), `
		base M 1.3740  unknown 0
		new  M 1.3600  unknown 0
		delta -1.02%, noise ±1.50%: within noise
	`)
	assert.Prints(t, compare(base, metric{Bin: "new", M: 1.3400}, 0.015), `
		base M 1.3740  unknown 0
		new  M 1.3400  unknown 0
		delta -2.47%, noise ±1.50%: worse beyond noise
	`)
	assert.Prints(t, compare(base, metric{Bin: "new", M: 1.4200}, 0.015), `
		base M 1.3740  unknown 0
		new  M 1.4200  unknown 0
		delta +3.35%, noise ±1.50%: better beyond noise
	`)
}

func TestComparisonFailsOnMoreUnknownMutants(t *testing.T) {
	base := metric{Bin: "base", M: 1.3740, Unknown: 2}
	assert.Prints(t, compare(base, metric{Bin: "new", M: 1.4000, Unknown: 3}, 0.015), `
		base M 1.3740  unknown 2
		new  M 1.4000  unknown 3
		delta +1.89%, noise ±1.50%: more unknown mutants than base
	`)
	if !compare(base, metric{Bin: "new", M: 1.4000, Unknown: 3}, 0.015).Worse() {
		t.Error("one more unknown mutant must fail")
	}
	if compare(base, metric{Bin: "new", M: 1.3740, Unknown: 1}, 0.015).Worse() {
		t.Error("fewer unknown mutants must not fail")
	}
}

func TestComparisonFailsOnlyWhenWorse(t *testing.T) {
	base := metric{Bin: "base", M: 1.0}
	for _, c := range []struct {
		newM  float64
		noise float64
		worse bool
	}{
		{0.98, 0.02, false}, // exactly on the band
		{0.979, 0.02, true},
		{1.5, 0.02, false},
		{0, 0.02, true}, // a build that hides gaps scores 0
	} {
		if got := compare(base, metric{Bin: "new", M: c.newM}, c.noise).Worse(); got != c.worse {
			t.Errorf("new M %v, noise %v: Worse() = %v, want %v", c.newM, c.noise, got, c.worse)
		}
	}
}

func TestComparisonWithBaseScoringZero(t *testing.T) {
	assert.Prints(t, compare(metric{Bin: "base", M: 0}, metric{Bin: "new", M: 0.5}, 0.02), `
		base M 0.0000  unknown 0
		new  M 0.5000  unknown 0
		delta +0.00%, noise ±2.00%: better beyond noise
	`)
	c := compare(metric{Bin: "base", M: 0}, metric{Bin: "new", M: 0}, 0.02)
	if c.Worse() {
		t.Errorf("0 against 0 is worse: %v", c)
	}
}

func TestCLIComparesTwoBuilds(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(corpus, "m", "good.json"), line(reported(1, "p.go", "killed"))+line(reported(3, "sub/s.go", "survived"))+line(reported(4, "sub/s.go", "survived")))
	writeFile(t, filepath.Join(corpus, "m", "hiding.json"), line(reported(1, "p.go", "killed"))+line(reported(4, "sub/s.go", "killed")))
	writeFile(t, filepath.Join(corpus, "m", "renamed.json"), line(reported(1, "p.go", "killed"))+line(reported(3, "sub/s.go", "survived"))+line(reported(4, "sub/s.go", "survived"))+line(reported(9, "zz.go", "killed")))
	flags := []string{"-corpus", corpus, "-ref", ref, "-rerun", rerun, "-repos", "m", "-reps", "1", "-j", "1", "-seeds", "2", "-noise", "0.05"}
	good, hiding := fakeMutant(t, "good"), fakeMutant(t, "hiding")

	var stdout, stderr strings.Builder
	code := cli(t.Context(), append(flags, "base="+good, "new="+good), &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), "within noise") {
		t.Errorf("a build against itself: exit %d: %s%s", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = cli(t.Context(), append(flags, "base="+good, "new="+hiding), &stdout, &stderr)
	if code != 3 || !strings.Contains(stdout.String(), "worse beyond noise") {
		t.Errorf("a build that hides a gap: exit %d, want 3: %s%s", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = cli(t.Context(), append(flags, "base="+hiding, "new="+good), &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), "better beyond noise") {
		t.Errorf("a build that finds the gap: exit %d: %s%s", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = cli(t.Context(), append(flags, "base="+good, "new="+fakeMutant(t, "renamed")), &stdout, &stderr)
	if code != 3 || !strings.Contains(stdout.String(), "more unknown mutants than base") {
		t.Errorf("a build whose mutants the reference lacks: exit %d, want 3: %s%s", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = cli(t.Context(), append(flags, "good="+good), &stdout, &stderr)
	if code != 0 || strings.Contains(stdout.String(), "noise") {
		t.Errorf("one build has nothing to compare: exit %d: %s%s", code, stdout.String(), stderr.String())
	}
}

func TestCLIRerunsWithMoreRepsWhenDeltaIsNearTheBand(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(corpus, "m", "good.json"), line(reported(1, "p.go", "killed"))+line(reported(3, "sub/s.go", "survived"))+line(reported(4, "sub/s.go", "survived")))
	writeFile(t, filepath.Join(corpus, "m", "hiding.json"), line(reported(1, "p.go", "killed"))+line(reported(4, "sub/s.go", "killed")))
	flags := []string{"-corpus", corpus, "-ref", ref, "-rerun", rerun, "-repos", "m", "-reps", "1", "-confirm-reps", "3", "-j", "1", "-seeds", "2", "-noise", "0.05"}

	// A build against itself: delta 0 is inside 2x the band. One untimed
	// and one timed run, then one untimed and three timed.
	good := fakeMutant(t, "good")
	var stdout, stderr strings.Builder
	code := cli(t.Context(), append(flags, "base="+good, "new="+good), &stdout, &stderr)
	args, err := os.ReadFile(good + ".args")
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 || strings.Count(string(args), "\n") != 2*2+2*4 {
		t.Errorf("exit %d, %d runs, want 12: %s%s", code, strings.Count(string(args), "\n"), stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "within 2x the noise: running again with 3 reps") {
		t.Errorf("no word of the rerun: %s", stdout.String())
	}

	// A change far outside the band is not run twice.
	stdout.Reset()
	stderr.Reset()
	far := fakeMutant(t, "hiding")
	code = cli(t.Context(), append(flags, "base="+good, "new="+far), &stdout, &stderr)
	args, err = os.ReadFile(far + ".args")
	if err != nil {
		t.Fatal(err)
	}
	if code != 3 || strings.Count(string(args), "\n") != 2 {
		t.Errorf("exit %d, %d runs, want 2: %s%s", code, strings.Count(string(args), "\n"), stdout.String(), stderr.String())
	}

	// -confirm-reps 0 turns the rerun off.
	stdout.Reset()
	stderr.Reset()
	again := fakeMutant(t, "good")
	code = cli(t.Context(), append(flags, "-confirm-reps", "0", "base="+again, "new="+again), &stdout, &stderr)
	args, err = os.ReadFile(again + ".args")
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 || strings.Count(string(args), "\n") != 4 {
		t.Errorf("exit %d, %d runs, want 4: %s%s", code, strings.Count(string(args), "\n"), stdout.String(), stderr.String())
	}
}

func TestCLIClampsANegativeNoiseToZero(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(corpus, "m", "good.json"), line(reported(1, "p.go", "killed")))
	good := fakeMutant(t, "good")
	var stdout, stderr strings.Builder
	code := cli(t.Context(), []string{"-corpus", corpus, "-ref", ref, "-rerun", rerun, "-repos", "m", "-reps", "1", "-confirm-reps", "0", "-j", "1", "-seeds", "1", "-noise", "-1", "base=" + good, "new=" + good}, &stdout, &stderr)
	// Exit 0 or 3: two runs of one build differ in T, and the band is none.
	if !strings.Contains(stdout.String(), "noise ±0.00%") {
		t.Errorf("noise -1 is not clamped to 0: exit %d: %s%s", code, stdout.String(), stderr.String())
	}
}

func TestCLIRerunDecides(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	good := line(reported(1, "p.go", "killed")) + line(reported(3, "sub/s.go", "survived")) + line(reported(4, "sub/s.go", "survived"))
	hiding := line(reported(1, "p.go", "killed")) + line(reported(4, "sub/s.go", "killed"))
	writeFile(t, filepath.Join(corpus, "m", "good.json"), good)
	writeFile(t, filepath.Join(corpus, "m", "hiding.json"), hiding)
	flags := []string{"-corpus", corpus, "-ref", ref, "-rerun", rerun, "-repos", "m", "-reps", "1", "-confirm-reps", "2", "-j", "1", "-seeds", "1", "-noise", "0.05"}

	// Its first two runs (one untimed, one timed) look like good's.
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	script := "#!/bin/sh\nn=$(cat " + count + " 2>/dev/null || echo 0)\necho $((n+1)) > " + count + "\n" +
		"if [ $n -lt 2 ]; then cat " + corpus + "/m/good.json; elif [ -n \"$DIE\" ]; then exit 2; else cat " + corpus + "/m/hiding.json; fi\n"
	if err := os.WriteFile(filepath.Join(dir, "late"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	code := cli(t.Context(), append(flags, "base="+fakeMutant(t, "good"), "new="+filepath.Join(dir, "late")), &stdout, &stderr)
	if code != 3 || !strings.Contains(stdout.String(), "worse beyond noise") {
		t.Errorf("worse only on the longer run: exit %d, want 3: %s%s", code, stdout.String(), stderr.String())
	}

	if err := os.Remove(count); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DIE", "1")
	stdout.Reset()
	stderr.Reset()
	code = cli(t.Context(), append(flags, "base="+fakeMutant(t, "good"), "new="+filepath.Join(dir, "late")), &stdout, &stderr)
	if code != 1 {
		t.Errorf("a build that fails during the rerun: exit %d, want 1: %s%s", code, stdout.String(), stderr.String())
	}
}

func TestComparisonCountsUnknownMutantsPerRepository(t *testing.T) {
	base := metric{Bin: "base", M: 1.0, Unknown: 2, UnknownIn: map[string]int{"glob": 2, "sjson": 0}}
	moved := metric{Bin: "new", M: 1.0, Unknown: 2, UnknownIn: map[string]int{"glob": 0, "sjson": 2}}
	assert.Prints(t, compare(base, moved, 0.01), `
		base M 1.0000  unknown 2
		new  M 1.0000  unknown 2
		delta +0.00%, noise ±1.00%: more unknown mutants than base (sjson 0 -> 2)
	`)
	fewer := metric{Bin: "new", M: 1.0, Unknown: 1, UnknownIn: map[string]int{"glob": 1, "sjson": 0}}
	if compare(base, fewer, 0.01).Worse() {
		t.Error("fewer unknown mutants in every repository must not fail")
	}
}

func TestCLICountsTheMostUnknownMutantsOfAnyRep(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(corpus, "m", "good.json"), line(reported(1, "p.go", "killed")))
	writeFile(t, filepath.Join(corpus, "m", "extra.json"), line(reported(1, "p.go", "killed"))+line(reported(9, "zz.go", "killed")))
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	// Call 1 is the untimed rep, call 2 rep 1, call 3 rep 2. Only rep 2 has an
	// unknown mutant. It scores no worse than rep 1. It is not "the worst rep".
	script := "#!/bin/sh\nn=$(cat " + count + " 2>/dev/null || echo 0)\necho $((n+1)) > " + count + "\n" +
		"if [ $n -eq 2 ]; then cat " + corpus + "/m/extra.json; else cat " + corpus + "/m/good.json; fi\n"
	if err := os.WriteFile(filepath.Join(dir, "flicker"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	code := cli(t.Context(), []string{"-corpus", corpus, "-ref", ref, "-rerun", rerun, "-repos", "m", "-reps", "3", "-confirm-reps", "0", "-j", "1", "-seeds", "1", "-noise", "0.5",
		"base=" + fakeMutant(t, "good"), "new=" + filepath.Join(dir, "flicker")}, &stdout, &stderr)
	if code != 3 || !strings.Contains(stdout.String(), "more unknown mutants than base") {
		t.Errorf("unknown in one rep: exit %d, want 3: %s%s", code, stdout.String(), stderr.String())
	}
}

func TestCLIScoresTheWorstRep(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(corpus, "m", "good.json"), line(reported(1, "p.go", "killed"))+line(reported(3, "sub/s.go", "survived"))+line(reported(4, "sub/s.go", "survived")))
	writeFile(t, filepath.Join(corpus, "m", "hiding.json"), line(reported(1, "p.go", "killed"))+line(reported(4, "sub/s.go", "killed")))
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	// Call 1 is untimed, call 2 is rep 1 (hides a gap), calls 3 and 4 are
	// clean.
	script := "#!/bin/sh\nn=$(cat " + count + " 2>/dev/null || echo 0)\necho $((n+1)) > " + count + "\n" +
		"if [ $n -eq 1 ]; then cat " + corpus + "/m/hiding.json; else cat " + corpus + "/m/good.json; fi\n"
	if err := os.WriteFile(filepath.Join(dir, "early"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	code := cli(t.Context(), []string{"-corpus", corpus, "-ref", ref, "-rerun", rerun, "-repos", "m", "-reps", "3", "-confirm-reps", "0", "-j", "1", "-seeds", "1", "-noise", "0.05",
		"base=" + fakeMutant(t, "good"), "new=" + filepath.Join(dir, "early")}, &stdout, &stderr)
	if code != 3 {
		t.Errorf("a gap hidden in rep 1 only: exit %d, want 3: %s%s", code, stdout.String(), stderr.String())
	}
}

func TestComparisonRejectsSwappedUnknownMutantKey(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	baseJSON := line(reported(1, "p.go", "killed")) + line(reported(4, "sub/s.go", "survived")) +
		line(reported(98, "old_a.go", "killed")) + line(reported(99, "old_b.go", "killed"))
	swapJSON := line(reported(1, "p.go", "killed")) + line(reported(4, "sub/s.go", "survived")) +
		line(reported(88, "new_a.go", "killed")) + line(reported(89, "new_b.go", "killed"))
	writeFile(t, filepath.Join(corpus, "m", "base_unk.json"), baseJSON)
	writeFile(t, filepath.Join(corpus, "m", "swap_unk.json"), swapJSON)
	baseBin := fakeMutant(t, "base_unk")
	swapBin := fakeMutant(t, "swap_unk")
	flags := []string{"-corpus", corpus, "-ref", ref, "-rerun", rerun, "-repos", "m", "-reps", "1", "-confirm-reps", "0", "-j", "1", "-seeds", "1", "-noise", "0.05"}

	// Same unknown keys against itself must pass.
	var stdout, stderr strings.Builder
	if code := cli(t.Context(), append(flags, "base="+baseBin, "new="+baseBin), &stdout, &stderr); code != 0 {
		t.Fatalf("same unknown keys failed: exit %d\n%s%s", code, stdout.String(), stderr.String())
	}

	// Swapping two unknown keys while keeping count 2 -> 2 must fail and compact repo name once.
	stdout.Reset()
	stderr.Reset()
	code := cli(t.Context(), append(flags, "base="+baseBin, "new="+swapBin), &stdout, &stderr)
	if code != 3 || !strings.Contains(stdout.String(), "more unknown mutants than base (m new key)") {
		t.Fatalf("swapped unknown keys: exit %d\n%s%s", code, stdout.String(), stderr.String())
	}

	// Swapping an unknown key only on rep 2 (not the worst rep) must still be caught.
	dir := t.TempDir()
	cnt := filepath.Join(dir, "count")
	flicker := filepath.Join(dir, "flicker_swap")
	script := "#!/bin/sh\nn=$(cat " + cnt + " 2>/dev/null || echo 0)\necho $((n+1)) > " + cnt + "\n" +
		"if [ $n -eq 2 ]; then cat " + corpus + "/m/swap_unk.json; else cat " + corpus + "/m/base_unk.json; fi\n"
	if err := os.WriteFile(flicker, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	code = cli(t.Context(), []string{"-corpus", corpus, "-ref", ref, "-rerun", rerun, "-repos", "m", "-reps", "2", "-confirm-reps", "0", "-j", "1", "-seeds", "1", "-noise", "0.05", "base=" + baseBin, "new=" + flicker}, &stdout, &stderr)
	if code != 3 || !strings.Contains(stdout.String(), "more unknown mutants than base (m new key)") {
		t.Fatalf("rep-2 key swap escaped: exit %d\n%s%s", code, stdout.String(), stderr.String())
	}
}
