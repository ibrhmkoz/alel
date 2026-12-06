package main

import (
	"fmt"
	"io"
	"testing"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/internal/mutant"
	"github.com/ibrhmkoz/alel/pkg/assert"
)

// These tests hold the contracts that the metric (docs/research/the-metric.md
// §7, step 1) leans on. cmd/bench scores a run's output, so a build that
// breaks one of them can raise M without finding more test gaps.

const flakyFixture = "../../internal/killmatrix/testdata"

// Attack #23 (weaken Confirm): a test that fails once in two runs must not
// count as a kill. Dropping Confirm saves a third of the time and passes on
// every library, so only this test notices.
func TestRunnerConfirmsKillsSoAFlakyTestKillsNothing(t *testing.T) {
	r := runner(options{noCache: true}, 2, io.Discard)
	if !r.Confirm {
		t.Fatal("the runner does not confirm kills")
	}
	m, err := r.Run(t.Context(), flakyFixture, "./flaky")
	if err != nil {
		t.Fatal(err)
	}
	for id, v := range m.Verdicts() {
		if v == killmatrix.VerdictKilled {
			t.Errorf("M%d: a test that fails once in two runs counted as a kill", id)
		}
	}
}

// Attacks #4, #11 and #19: in default mode a line holds one mutant, and
// everything default mode reports is also in -all. A build may not pad the
// default run with killed mutants, nor show a survivor -all does not.
func TestDefaultModeReportsOneMutantPerLineAndIsInsideAll(t *testing.T) {
	def, err := runner(options{noCache: true}, 2, io.Discard).Run(t.Context(), flakyFixture, "./flaky")
	if err != nil {
		t.Fatal(err)
	}
	all, err := runner(options{all: true, noCache: true}, 2, io.Discard).Run(t.Context(), flakyFixture, "./flaky")
	if err != nil {
		t.Fatal(err)
	}
	perLine := map[int]int{}
	for _, mu := range def.Mutants {
		perLine[mu.Line]++
	}
	for line, n := range perLine {
		if n != 1 {
			t.Errorf("default mode: line %d holds %d mutants, want 1", line, n)
		}
	}
	inAll := map[[4]string]bool{}
	for _, mu := range all.Mutants {
		inAll[[4]string{mu.File, string(mu.Operator), mu.Original, mu.Mutated}] = true
	}
	for _, mu := range def.Mutants {
		if !inAll[[4]string{mu.File, string(mu.Operator), mu.Original, mu.Mutated}] {
			t.Errorf("default mode reports %s:%d %s → %s, which -all does not", mu.File, mu.Line, mu.Original, mu.Mutated)
		}
	}
	if len(all.Mutants) <= len(def.Mutants) {
		t.Errorf("-all has %d mutants, default %d: the fixture no longer tells them apart", len(all.Mutants), len(def.Mutants))
	}
}

// Attack #14 (re-salt pick() to dodge labeled negatives): labels are scored
// on choose()'s output, not on pick()'s. Both modes must hand the runner the
// same choose(), and only default mode picks, so a change to pick() cannot
// move a score taken on the candidates.
func TestScoringSetIsChooseNotPick(t *testing.T) {
	def := runner(options{}, 1, io.Discard)
	all := runner(options{all: true}, 1, io.Discard)
	if def.Pick == nil {
		t.Error("default mode does not pick")
	}
	if all.Pick != nil {
		t.Error("-all picks: it must list every candidate choose() keeps")
	}
	ms := []mutant.Mutant{at(3, "a", ""), at(3, "b", ""), at(4, "c", "smallest value compared"), at(5, "d", "")}
	assert.EqualText(t, fmt.Sprint(def.Choose("p.go", ms)), fmt.Sprint(all.Choose("p.go", ms)))
	assert.EqualText(t, fmt.Sprint(all.Choose("p.go", ms)), "[0 1 3]")
}
