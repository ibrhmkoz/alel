package mutate_test

import (
	"go/token"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/internal/mutant"
)

// A matrix row is drawn as mutant.Mutant.String draws the mutant, so a
// report read from tables on disk looks like one made in the run. A tag
// added to one and not to the other fails here.
func TestMatrixDrawsAMutantAsMutantDoes(t *testing.T) {
	t.Parallel()
	found := mutant.Mutant{
		Pos: token.Position{Filename: "/src/p/p.go", Line: 9, Column: 1}, Operator: mutant.COR,
		Original: "if a {\n\tb()\n}", Mutated: "true", Equivalent: "rule", ErrorPath: true, Always: "true", Arid: "logging",
	}
	deleted := mutant.Mutant{Pos: token.Position{Filename: "/src/p/p.go", Line: 7, Column: 2}, Operator: mutant.SDL, Original: "n++"}
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Pkg: "p", File: "p.go", Line: 9, Col: 1, Operator: "COR", Original: found.Original, Mutated: found.Mutated, Equivalent: "rule", ErrorPath: true, Always: "true", Arid: "logging", Compiled: true},
			{ID: 2, Pkg: "p", File: "p.go", Line: 7, Col: 2, Operator: "SDL", Original: "n++", Compiled: true},
		},
		Tests: []killmatrix.Test{{ID: 1, Pkg: "p", Name: "TestP", State: killmatrix.OK}},
	}
	got := m.String()
	if !strings.Contains(got, "  "+found.String()+"\n") {
		t.Errorf("matrix does not draw %q:\n%s", found.String(), got)
	}
	if !strings.Contains(got, "  "+deleted.String()+"\n") {
		t.Errorf("matrix does not draw %q:\n%s", deleted.String(), got)
	}
}
