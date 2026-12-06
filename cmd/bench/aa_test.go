package main

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

// uvOrSkip finds uv, which runs the DuckDB scripts. make aa sets
// AA_REQUIRE_UV=1 and fails here instead of skipping: make ci runs tests
// with a fixed PATH and CI has no uv, so a skip would hide a broken script.
func uvOrSkip(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("uv")
	if err != nil {
		if os.Getenv("AA_REQUIRE_UV") == "1" {
			t.Fatal("uv is not installed")
		}
		t.Skip("uv is not installed; make aa runs this test")
	}
	return path
}

// docs/aa_noise.py reads A/A rows (the files an A/A dispatch keeps) and
// prints the paired noise: for each repository, for the geometric mean G
// of the repositories' ratios (the metric's speed term) and for the summed
// time T, the sd of ln(new/base) over the reps. Rep numbers repeat from
// file to file, so a pair is made inside one file. A rep where a build
// lacks a repository gives no G and no T, and the rows cmd/bench writes
// for scores and for M are not timings.
func TestAANoiseTable(t *testing.T) {
	uv := uvOrSkip(t)
	dir := t.TempDir()
	// ln(new/base) per file, rep and repository (a takes 10 s, b 30 s):
	//
	//	file 1 rep 1: a +0.02  b +0.06
	//	file 1 rep 2: a -0.02  b +0.02
	//	file 2 rep 1: a -0.02  b +0.04
	//	file 2 rep 2: a +0.02  b missing from new
	row := func(bin, repo string, rep int, wall float64) string {
		return fmt.Sprintf(`{"bin":%q,"repo":%q,"rep":%d,"wall_s":%v}`, bin, repo, rep, wall)
	}
	score := `{"bin":"base","repo":"a","reported":3,"unknown":0,"d":1,"stable":3,"hidden":0,"false":0,"timeout":0,"build":0}`
	metric := `{"bin":"new","d":0.9,"r":-1,"f":0.99,"t":156.5,"m":1.22,"unknown":26,"unknown_in":{"a":1}}`
	one := []string{
		row("base", "a", 1, 10), row("new", "a", 1, 10*math.Exp(0.02)), row("base", "b", 1, 30), row("new", "b", 1, 30*math.Exp(0.06)),
		row("base", "a", 2, 10), row("new", "a", 2, 10*math.Exp(-0.02)), row("base", "b", 2, 30), row("new", "b", 2, 30*math.Exp(0.02)),
		score, metric,
	}
	two := []string{
		row("base", "a", 1, 10), row("new", "a", 1, 10*math.Exp(-0.02)), row("base", "b", 1, 30), row("new", "b", 1, 30*math.Exp(0.04)),
		row("base", "a", 2, 10), row("new", "a", 2, 10*math.Exp(0.02)), row("base", "b", 2, 30),
		score, metric,
	}
	if err := os.WriteFile(filepath.Join(dir, "aa-1.ndjson"), []byte(strings.Join(one, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "aa-2.ndjson"), []byte(strings.Join(two, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), uv, "run", "python", "-I", "../../docs/aa_noise.py", filepath.Join(dir, "aa-*.ndjson"))
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	// Repo a has four pairs at ±2%: sample sd 0.02·sqrt(4/3) = 2.309%,
	// MAD sd 1.4826·0.02 = 2.965%, excess kurtosis -6 (sample-corrected).
	// Repo b has three pairs (+6, +2, +4%): sd 2%. Kurtosis needs four
	// points, so it prints "-". G and T lose file 2 rep 2, and differ:
	// b weighs three times a in T and the same in G.
	assert.EqualText(t, string(out), `
repo          n     sd%   mean%    max%  mad_sd%    kurt
a             4   2.309   0.000   2.000    2.965  -6.000
b             3   2.000   4.000   6.000    2.965       -
G             3   2.082   1.667   4.000    1.483       -
T             3   2.019   2.854   5.015    2.251       -
`)
}

// the_metric.py takes the time noise of its margin from the A/A files, the
// sd of G, in place of the 12 local files it used before.
func TestMetricMarginUsesMeasuredTimeNoise(t *testing.T) {
	uv := uvOrSkip(t)
	cmd := exec.CommandContext(t.Context(), uv, "run", "python", "-I", "-c",
		"import sys; sys.path.insert(0, '../../docs'); import the_metric; print(round(the_metric.paired_time_sigma(), 5))")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, string(out), "0.01113\n")
}
