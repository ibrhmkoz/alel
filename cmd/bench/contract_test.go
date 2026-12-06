package main

import (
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
	assert.EqualText(t, strings.Join(outsideAll(def, all), "; "), "p.go:2 is not in -all")

	// The verdict may differ: only the mutant counts.
	all = []verdict{reported(1, "p.go", "killed"), reported(2, "p.go", "killed")}
	assert.EqualText(t, strings.Join(outsideAll(def, all), "; "), "")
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
