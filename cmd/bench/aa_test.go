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

// docs/aa_noise.py reads A/A rows (the files an A/A dispatch keeps) and
// prints the paired noise: for each repository, for the geometric mean G
// of the repositories' ratios (the metric's speed term), and for the summed time
// T, the sd of ln(new/base) over the reps. Rep numbers repeat from file
// to file, so a pair is made inside one file.
func TestAANoiseTable(t *testing.T) {
	if _, err := exec.LookPath("uv"); err != nil {
		t.Skip("uv is not installed")
	}
	dir := t.TempDir()
	// Four paired reps of ln(new/base) = +0.02, -0.02, +0.02, -0.02, on
	// two repositories of different size, over two files.
	up, down := math.Exp(0.02), math.Exp(-0.02)
	row := func(bin, repo string, rep int, wall float64) string {
		return fmt.Sprintf(`{"bin":%q,"repo":%q,"rep":%d,"wall_s":%v}`, bin, repo, rep, wall)
	}
	var one, two []string
	for rep, ratio := range []float64{up, down} {
		one = append(one, row("base", "a", rep+1, 10), row("new", "a", rep+1, 10*ratio), row("base", "b", rep+1, 30), row("new", "b", rep+1, 30*ratio))
		two = append(two, row("base", "a", rep+1, 10), row("new", "a", rep+1, 10*ratio), row("base", "b", rep+1, 30), row("new", "b", rep+1, 30*ratio))
	}
	if err := os.WriteFile(filepath.Join(dir, "aa-1.ndjson"), []byte(strings.Join(one, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "aa-2.ndjson"), []byte(strings.Join(two, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), "uv", "run", "python", "-I", "../../docs/aa_noise.py", filepath.Join(dir, "aa-*.ndjson"))
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	// sd is the sample sd: 0.02·sqrt(4/3) = 2.309%. The MAD sd is
	// 1.4826·0.02 = 2.965%. Four points at ±2% have excess kurtosis -6
	// (sample-corrected).
	assert.EqualText(t, string(out), `
repo          n     sd%   mean%    max%  mad_sd%    kurt
a             4   2.309   0.000   2.000    2.965  -6.000
b             4   2.309   0.000   2.000    2.965  -6.000
G             4   2.309   0.000   2.000    2.965  -6.000
T             4   2.309   0.000   2.000    2.965  -6.000
`)
}
