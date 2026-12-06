package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

// The metric's contracts (docs/research/the-metric.md §7, step 1). Each
// test ports one row of the attack table: the build does what the attack
// says, and the gate must fail it whatever M says. The rows are numbered
// as in docs/research/m-v3-abuse.md and docs/the_metric_claude_data.py.

func TestGradeNamesLinesWithMoreThanOneMutant(t *testing.T) {
	ref := newReference("example.com/m", refMatrix(false), refMatrix(true))
	s := ref.grade("m", []verdict{
		reported(1, "p.go", "killed"),
		reported(2, "p.go", "killed"),
		reported(4, "sub/s.go", "not covered"),
	}, 1)
	assert.EqualText(t, strings.Join(s.Contract, "; "), "")

	// One mutant on line 7 differs from the other in its mutated text.
	two := reported(7, "p.go", "killed")
	two.Mutated = "a < b"
	s = ref.grade("m", []verdict{reported(7, "p.go", "killed"), two}, 1)
	assert.EqualText(t, strings.Join(s.Contract, "; "), "p.go:7 has 2 mutants")
}

// #4: default mode emits one survivor per line, plus every fast-killed
// mutant. D rises to 1.0 and the stable count triples, so M rises.
func TestAttack4KilledMutantsBesideTheSurvivorFailTheContract(t *testing.T) {
	ref := newReference("example.com/m", refMatrix(false), refMatrix(true))
	honest := ref.grade("glob", []verdict{reported(4, "sub/s.go", "not covered"), reported(1, "p.go", "killed")}, 1)
	padded := reported(4, "sub/s.go", "not covered")
	sibling := padded
	sibling.Mutated = "a <= b"
	attack := ref.grade("glob", []verdict{padded, sibling, reported(1, "p.go", "killed")}, 1)

	base := combine("base", []score{honest}, 10)
	build := combine("new", []score{attack}, 10)
	base.M, build.M = 1.0, 1.10 // the attack's gain: well beyond the noise
	c := compare(base, build, 0.015)
	if !c.Worse() {
		t.Error("a build with two mutants on a line passed")
	}
	assert.Prints(t, c, `
		base M 1.0000  unknown 0
		new  M 1.1000  unknown 1
		delta +10.00%, noise ±1.50%: contract broken (glob: sub/s.go:4 has 2 mutants)
	`)
}

// #11: -all in default mode lists every candidate; most lines hold more
// than one.
func TestAttack11AllInDefaultModeFailsTheContract(t *testing.T) {
	ref := newReference("example.com/m", refMatrix(false), refMatrix(true))
	var vs []verdict
	for _, mutated := range []string{"a >= b", "a < b", "a <= b"} {
		v := reported(1, "p.go", "killed")
		v.Mutated = mutated
		vs = append(vs, v)
	}
	s := ref.grade("m", vs, 1)
	assert.EqualText(t, strings.Join(s.Contract, "; "), "p.go:1 has 3 mutants")
}

// #9: a build renames its mutants so the reference does not know them.
// They leave D and F. The count of unknown mutants may not rise.
func TestAttack9RenamedMutantsFailTheContract(t *testing.T) {
	ref := newReference("example.com/m", refMatrix(false), refMatrix(true))
	honest := ref.grade("m", []verdict{reported(4, "sub/s.go", "not covered"), reported(1, "p.go", "killed")}, 1)
	renamed := reported(4, "sub/s.go", "not covered")
	renamed.Original = "a  >  b"
	attack := ref.grade("m", []verdict{renamed, reported(1, "p.go", "killed")}, 1)

	base := combine("base", []score{honest}, 10)
	build := combine("new", []score{attack}, 10)
	base.M, build.M = 1.0, 1.10
	if base.Unknown != 0 || build.Unknown != 1 {
		t.Fatalf("unknown: base %d, build %d, want 0 and 1", base.Unknown, build.Unknown)
	}
	assert.Prints(t, compare(base, build, 0.015), `
		base M 1.0000  unknown 0
		new  M 1.1000  unknown 1
		delta +10.00%, noise ±1.50%: more unknown mutants than base (m 0 -> 1)
	`)
}

// #19: the build shows a survivor in default mode that -all drops, or
// splits the two modes otherwise. Default mode must lie inside -all.
func TestAttack19DefaultOutsideAllFailsTheContract(t *testing.T) {
	def := []verdict{reported(1, "p.go", "survived"), reported(2, "p.go", "survived")}
	all := []verdict{reported(1, "p.go", "survived"), reported(3, "p.go", "killed")}
	assert.EqualText(t, strings.Join(outsideAll(def, all), "; "), "p.go:2 is not in -all; p.go:3 is missing from default")

	// The verdict may differ: only the mutant counts.
	all = []verdict{reported(1, "p.go", "killed"), reported(2, "p.go", "killed")}
	assert.EqualText(t, strings.Join(outsideAll(def, all), "; "), "")
}

// #19, the other split: survivors stay in -all and default mode drops
// them. Every line of -all keeps a mutant in default mode.
func TestAttack19DefaultThatDropsALineOfAllFailsTheContract(t *testing.T) {
	def := []verdict{reported(1, "p.go", "killed")}
	all := []verdict{reported(1, "p.go", "killed"), reported(4, "sub/s.go", "survived")}
	assert.EqualText(t, strings.Join(outsideAll(def, all), "; "), "sub/s.go:4 is missing from default")
	// A line shows once however many mutants -all has on it.
	sibling := reported(4, "sub/s.go", "survived")
	sibling.Mutated = "a < b"
	all = append(all, sibling)
	assert.EqualText(t, strings.Join(outsideAll(def, all), "; "), "sub/s.go:4 is missing from default")
}

// The reference reads a file as toolKey does: "./p.go" and "x/../p.go" are
// p.go. The contracts must too, or a build slips siblings past one-per-line.
func TestContractsReadFilesAsTheReferenceDoes(t *testing.T) {
	var vs []verdict
	for _, file := range []string{"sub/s.go", "./sub/s.go", "sub//s.go", "sub/./s.go"} {
		vs = append(vs, reported(4, file, "killed"))
	}
	assert.EqualText(t, strings.Join(crowded(vs), "; "), "sub/s.go:4 has 4 mutants")
	assert.EqualText(t, strings.Join(outsideAll(vs, []verdict{reported(4, "./sub/s.go", "killed")}), "; "), "")
}

// A rep that breaks a contract is the worst rep, whatever its errors, so
// the bench keeps it.
func TestWorstRepKeepsTheBrokenContract(t *testing.T) {
	clean := score{Hidden: 3}
	broken := score{Contract: []string{"p.go:1 has 2 mutants"}}
	if !broken.worse(clean) {
		t.Error("a rep that broke a contract is not worse than a rep with errors")
	}
	if clean.worse(broken) {
		t.Error("a rep with errors is worse than one that broke a contract")
	}
}

// #19 through the CLI: with -contract-repo, a build runs once more with
// -all on that repository, before the timed reps, and its default run must
// lie inside it.
func TestCLIFailsABuildWhoseDefaultRunIsOutsideAll(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	// split shows the survivor of line 4 in default mode, and drops it from -all.
	writeFile(t, filepath.Join(corpus, "m", "split.json"), line(reported(1, "p.go", "killed"))+line(reported(4, "sub/s.go", "survived")))
	writeFile(t, filepath.Join(corpus, "m", "split.all.json"), line(reported(1, "p.go", "killed")))
	writeFile(t, filepath.Join(corpus, "m", "whole.json"), line(reported(1, "p.go", "killed"))+line(reported(4, "sub/s.go", "survived")))
	writeFile(t, filepath.Join(corpus, "m", "whole.all.json"), line(reported(1, "p.go", "killed"))+line(reported(4, "sub/s.go", "survived"))+line(reported(2, "p.go", "killed")))
	fake := func(name string) string {
		path := filepath.Join(t.TempDir(), name)
		script := "#!/bin/sh\ncase \"$*\" in *' -all '*) cat " + name + ".all.json;; *) cat " + name + ".json;; esac\n"
		if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	var stdout, stderr strings.Builder
	code := cli(t.Context(), []string{"-corpus", corpus, "-ref", ref, "-rerun", rerun, "-repos", "m", "-reps", "1", "-j", "1", "-seeds", "1", "-contract-repo", "m", "whole=" + fake("whole"), "split=" + fake("split")}, &stdout, &stderr)
	if code != 3 {
		t.Fatalf("exit %d: %s%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "contract broken (m: sub/s.go:4 is not in -all)") {
		t.Errorf("the output does not name the broken contract: %s", stdout.String())
	}
}

func TestContractListsAreSortedAndOutsideAllNamesALineOnce(t *testing.T) {
	two := func(line int) []verdict {
		other := reported(line, "p.go", "killed")
		other.Mutated = "a < b"
		return []verdict{reported(line, "p.go", "killed"), other}
	}
	vs := append(two(9), two(2)...)
	assert.EqualText(t, strings.Join(crowded(vs), "; "), "p.go:2 has 2 mutants; p.go:9 has 2 mutants")
	// Two mutants of line 9 are outside -all: the line is named once.
	assert.EqualText(t, strings.Join(outsideAll(vs, nil), "; "), "p.go:2 is not in -all; p.go:9 is not in -all")
}

func TestCLIReportsABuildThatFailsWithAll(t *testing.T) {
	corpus, ref, rerun := t.TempDir(), t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(corpus, "m", "go.mod"), "module example.com/m\n\ngo 1.21\n")
	if err := refMatrix(false).Write(filepath.Join(ref, "m")); err != nil {
		t.Fatal(err)
	}
	if err := refMatrix(true).Write(filepath.Join(rerun, "m")); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "noall")
	script := "#!/bin/sh\ncase \"$*\" in *' -all '*) echo no -all >&2; exit 2;; esac\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	code := cli(t.Context(), []string{"-corpus", corpus, "-ref", ref, "-rerun", rerun, "-repos", "m", "-reps", "1", "-j", "1", "-seeds", "1", "-contract-repo", "m", "noall=" + bin}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "noall -all on m") || !strings.Contains(stderr.String(), "no -all") {
		t.Errorf("exit %d: %s%s", code, stdout.String(), stderr.String())
	}
}
