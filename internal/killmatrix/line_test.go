package killmatrix

import (
	"go/token"
	"path/filepath"
	"testing"

	"github.com/ibrhmkoz/alel/internal/mutant"
)

// A matrix row draws a mutant as mutant.Mutant.String does, so a report that
// reads tables from disk looks like one made in the run. A tag added to one
// and not to the other fails here.
func TestLineIsMutantString(t *testing.T) {
	t.Parallel()
	cases := []mutant.Mutant{
		{Pos: token.Position{Filename: "/src/p/p.go", Line: 3, Column: 5}, Operator: mutant.ROR, Original: "x > 1", Mutated: "x >= 1"},
		{Pos: token.Position{Filename: "/src/p/p.go", Line: 7, Column: 2}, Operator: mutant.SDL, Original: "n++"},
		{Pos: token.Position{Filename: "p.go", Line: 9, Column: 1}, Operator: mutant.COR, Original: "if a {\n\tb()\n}", Mutated: "true\nfalse"},
		{Pos: token.Position{Filename: "p.go", Line: 1, Column: 1}, Operator: mutant.ROR, Original: "a", Mutated: "b", Equivalent: "rule", ErrorPath: true, Always: "true", Arid: "logging"},
	}
	for _, want := range cases {
		row := Mutant{
			File: filepath.Base(want.Pos.Filename), Line: want.Pos.Line, Col: want.Pos.Column, Operator: string(want.Operator),
			Original: want.Original, Mutated: want.Mutated, Equivalent: want.Equivalent, ErrorPath: want.ErrorPath, Always: want.Always, Arid: want.Arid,
		}
		if got := row.line(); got != want.String() {
			t.Errorf("row draws %q, mutant draws %q", got, want.String())
		}
	}
}
