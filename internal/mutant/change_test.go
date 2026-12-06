package mutant_test

import (
	"go/ast"
	"go/token"
	"slices"
	"testing"

	"github.com/ibrhmkoz/alel/internal/mutant"
)

func TestChangeNamesTheNodeAndWhatItBecomes(t *testing.T) {
	t.Parallel()
	ms := find(t, "p.go", `package p

func f(a, b int) bool {
	if a > b {
		return true
	}
	return false
}
`)
	var got []string
	for _, m := range ms {
		node, to := m.Change()
		switch node.(type) {
		case *ast.BinaryExpr:
			got = append(got, "binary "+to)
		case *ast.IfStmt:
			got = append(got, "if "+to)
		case *ast.ReturnStmt:
			got = append(got, "return "+to)
		default:
			got = append(got, "other")
		}
	}
	want := map[string]bool{"binary <": true, "binary <=": true, "binary >=": true, "binary ==": true, "binary !=": true, "if true": true, "if false": true}
	for _, g := range got {
		if !want[g] && g != "other" {
			t.Errorf("unexpected change %q", g)
		}
		delete(want, g)
	}
	if len(want) != 0 {
		t.Errorf("changes not seen: %v (got %v)", want, got)
	}
}

func TestRelationalAndArithmeticAreCopies(t *testing.T) {
	t.Parallel()
	rel := mutant.Relational()
	if want := []token.Token{token.LSS, token.LEQ, token.GTR, token.GEQ, token.EQL, token.NEQ}; !slices.Equal(rel, want) {
		t.Errorf("Relational() = %v, want %v", rel, want)
	}
	rel[0] = token.ADD
	if mutant.Relational()[0] != token.LSS {
		t.Error("changing the result of Relational() changed the next one")
	}
	ar := mutant.Arithmetic()
	if want := []token.Token{token.ADD, token.SUB, token.MUL, token.QUO, token.REM}; !slices.Equal(ar, want) {
		t.Errorf("Arithmetic() = %v, want %v", ar, want)
	}
	ar[0] = token.SUB
	if mutant.Arithmetic()[0] != token.ADD {
		t.Error("changing the result of Arithmetic() changed the next one")
	}
}

func TestNegateFlipsEqualityAndMapsTheRestToEqual(t *testing.T) {
	t.Parallel()
	if got := mutant.Negate(token.EQL); got != token.NEQ {
		t.Errorf("Negate(==) = %v, want !=", got)
	}
	if got := mutant.Negate(token.NEQ); got != token.EQL {
		t.Errorf("Negate(!=) = %v, want ==", got)
	}
	if got := mutant.Negate(token.LSS); got != token.EQL {
		t.Errorf("Negate(<) = %v, want ==", got)
	}
}

func TestFitSpacesAKeywordFromTheWordBefore(t *testing.T) {
	t.Parallel()
	src := []byte("if(x>0){")
	if got := mutant.Fit(src, 3, "true"); got != "true" {
		t.Errorf("after ( = %q, want true", got)
	}
	src = []byte("if x>0 {")
	if got := mutant.Fit(src, 3, "true"); got != "true" {
		t.Errorf("after a space = %q, want true", got)
	}
	if got := mutant.Fit([]byte("iffy"), 2, "true"); got != " true" {
		t.Errorf("after a word = %q, want a space in front", got)
	}
	if got := mutant.Fit([]byte("if"), 2, "(x)"); got != "(x)" {
		t.Errorf("a bracket after a word = %q, want no space", got)
	}
	if got := mutant.Fit([]byte("a+"), 2, "b"); got != "b" {
		t.Errorf("a letter after a symbol = %q, want no space", got)
	}
	if got := mutant.Fit([]byte("a"), 1, ""); got != "" {
		t.Errorf("empty text = %q, want empty", got)
	}
	if got := mutant.Fit([]byte("a"), 0, "true"); got != "true" {
		t.Errorf("at the start = %q, want true", got)
	}
}
