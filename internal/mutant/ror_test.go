package mutant_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/internal/mutant"
	"github.com/ibrhmkoz/alel/pkg/assert"
)

// rors lists only the ROR mutants, so each case shows the operators a
// comparison gets without the COR and SDL mutants around it.
func rors(ms []mutant.Mutant) string {
	var b strings.Builder
	for _, m := range ms {
		if m.Operator == mutant.ROR {
			fmt.Fprintln(&b, m)
		}
	}
	return b.String()
}

func TestRangeIndexComparedWithZero(t *testing.T) {
	src := `package p

func f(xs []int) {
	for i := range xs {
		_ = i > 0
		_ = i == 0
	}
}
`
	assert.EqualText(t, rors(find(t, "r.go", src)), `
		r.go:5:9 ROR i > 0 → i < 0 [always false]
		r.go:5:9 ROR i > 0 → i <= 0
		r.go:5:9 ROR i > 0 → i >= 0 [always true]
		r.go:5:9 ROR i > 0 → i == 0
		r.go:5:9 ROR i > 0 → i != 0 [equivalent: smallest value compared]
		r.go:6:9 ROR i == 0 → i < 0 [always false]
		r.go:6:9 ROR i == 0 → i <= 0 [equivalent: smallest value compared]
		r.go:6:9 ROR i == 0 → i > 0
		r.go:6:9 ROR i == 0 → i >= 0 [always true]
		r.go:6:9 ROR i == 0 → i != 0
	`)
}

func TestRangeIndexOfEveryIndexedKind(t *testing.T) {
	src := `package p

func f(s string, a *[4]int, arr [4]int, n int) {
	for i := range s {
		_ = i != 0
	}
	for i := range a {
		_ = i != 0
	}
	for i, v := range arr {
		_ = i != 0
		_ = v != 0
	}
	for i := range n {
		_ = 0 != i
	}
	for i := range s {
		_ = ^i // reads i, as -i or !b would; only &i can lead to a write
		_ = i != 0
	}
}
`
	var got []string
	for _, m := range find(t, "r.go", src) {
		if m.Operator == mutant.ROR && (m.Mutated == "i > 0" || m.Mutated == "v > 0" || m.Mutated == "0 < i") {
			got = append(got, m.String())
		}
	}
	assert.EqualText(t, strings.Join(got, "\n"), `
		r.go:5:9 ROR i != 0 → i > 0 [equivalent: smallest value compared]
		r.go:8:9 ROR i != 0 → i > 0 [equivalent: smallest value compared]
		r.go:11:9 ROR i != 0 → i > 0 [equivalent: smallest value compared]
		r.go:12:9 ROR v != 0 → v > 0
		r.go:15:9 ROR 0 != i → 0 < i [equivalent: smallest value compared]
		r.go:19:9 ROR i != 0 → i > 0 [equivalent: smallest value compared]
	`)
}

// A range index can go negative only when the loop writes to it, and a map
// key is no index at all: their mutants stay killable.
func TestRangeVariableThatCanBeNegative(t *testing.T) {
	src := `package p

func f(xs []int, m map[int]bool, keys chan int) {
	for i := range xs {
		i -= 2
		_ = i != 0
	}
	for i := range xs {
		i--
		_ = i != 0
	}
	for i := range xs {
		i, _ = -1, 0
		_ = i != 0
	}
	for i := range xs {
		p := &i
		*p = -1
		_ = i != 0
	}
	for i := range xs {
		func() { i = -1 }()
		_ = i != 0
	}
	var j int
	for j = range xs {
		_ = j != 0
	}
	for k := range m {
		_ = k != 0
	}
	for k := range keys {
		_ = k != 0
	}
}
`
	var got []string
	for _, m := range find(t, "r.go", src) {
		if m.Operator == mutant.ROR && strings.HasSuffix(m.Mutated, "> 0") {
			got = append(got, m.String())
		}
	}
	assert.EqualText(t, strings.Join(got, "\n"), `
		r.go:6:9 ROR i != 0 → i > 0
		r.go:10:9 ROR i != 0 → i > 0
		r.go:14:9 ROR i != 0 → i > 0
		r.go:19:9 ROR i != 0 → i > 0
		r.go:23:9 ROR i != 0 → i > 0
		r.go:27:9 ROR j != 0 → j > 0
		r.go:30:9 ROR k != 0 → k > 0
		r.go:33:9 ROR k != 0 → k > 0
	`)
}

func TestUnsignedNamedTypeComparedWithZero(t *testing.T) {
	src := `package p

import "reflect"

type Stream uint8

func f(k reflect.Kind, s Stream) {
	_ = k == 0
	_ = s != 0
}
`
	var got []string
	for _, m := range find(t, "r.go", src) {
		if m.Equivalent != "" {
			got = append(got, m.String())
		}
	}
	assert.EqualText(t, strings.Join(got, "\n"), `
		r.go:8:8 ROR k == 0 → k <= 0 [equivalent: smallest value compared]
		r.go:9:8 ROR s != 0 → s > 0 [equivalent: smallest value compared]
	`)
}

// Only != 0 → > 0 and == 0 → <= 0 are equivalent; every other boundary
// mutant still runs.
func TestBoundaryMutantsStillGenerated(t *testing.T) {
	src := `package p

func f(x int, u uint, n uint, dst, src []byte) {
	_ = x > 0
	_ = u == 5
	_ = n == 0
	_ = copy(dst, src) > 0
	_ = cap(dst) > 0
}
`
	assert.EqualText(t, rors(find(t, "r.go", src)), `
		r.go:4:8 ROR x > 0 → x < 0
		r.go:4:8 ROR x > 0 → x <= 0
		r.go:4:8 ROR x > 0 → x >= 0
		r.go:4:8 ROR x > 0 → x == 0
		r.go:4:8 ROR x > 0 → x != 0
		r.go:5:8 ROR u == 5 → u < 5
		r.go:5:8 ROR u == 5 → u <= 5
		r.go:5:8 ROR u == 5 → u > 5
		r.go:5:8 ROR u == 5 → u >= 5
		r.go:5:8 ROR u == 5 → u != 5
		r.go:6:8 ROR n == 0 → n < 0 [always false]
		r.go:6:8 ROR n == 0 → n <= 0 [equivalent: smallest value compared]
		r.go:6:8 ROR n == 0 → n > 0
		r.go:6:8 ROR n == 0 → n >= 0 [always true]
		r.go:6:8 ROR n == 0 → n != 0
		r.go:7:21 ROR copy(dst, src) > 0 → copy(dst, src) < 0
		r.go:7:21 ROR copy(dst, src) > 0 → copy(dst, src) <= 0
		r.go:7:21 ROR copy(dst, src) > 0 → copy(dst, src) >= 0
		r.go:7:21 ROR copy(dst, src) > 0 → copy(dst, src) == 0
		r.go:7:21 ROR copy(dst, src) > 0 → copy(dst, src) != 0
		r.go:8:15 ROR cap(dst) > 0 → cap(dst) < 0 [always false]
		r.go:8:15 ROR cap(dst) > 0 → cap(dst) <= 0
		r.go:8:15 ROR cap(dst) > 0 → cap(dst) >= 0 [always true]
		r.go:8:15 ROR cap(dst) > 0 → cap(dst) == 0
		r.go:8:15 ROR cap(dst) > 0 → cap(dst) != 0 [equivalent: smallest value compared]
	`)
}

// Integer enums keep every ordering mutant: ranges such as
// k >= reflect.Int && k <= reflect.Int64 make order part of their meaning,
// and code == connect.CodeUnavailable → code <= CodeUnavailable survives
// only when no test sends a smaller code down that path, which is a real gap.
func TestIntegerEnumEqualityKeepsOrder(t *testing.T) {
	src := `package p

import "reflect"

func f(k reflect.Kind) {
	_ = k == reflect.Pointer
}
`
	assert.EqualText(t, rors(find(t, "r.go", src)), `
		r.go:6:8 ROR k == reflect.Pointer → k < reflect.Pointer
		r.go:6:8 ROR k == reflect.Pointer → k <= reflect.Pointer
		r.go:6:8 ROR k == reflect.Pointer → k > reflect.Pointer
		r.go:6:8 ROR k == reflect.Pointer → k >= reflect.Pointer
		r.go:6:8 ROR k == reflect.Pointer → k != reflect.Pointer
	`)
}

// x & mask is never negative when mask is not: the result keeps only bits
// mask has, and mask's sign bit is clear.
func TestMaskComparedWithZero(t *testing.T) {
	src := `package p

func f(flags, y int, xs []int) {
	_ = flags&4 != 0
	_ = flags&0 != 0
	_ = len(xs)&flags != 0
	_ = flags&-4 != 0
	_ = flags&y != 0
	_ = flags|4 != 0
}
`
	var got []string
	for _, m := range find(t, "r.go", src) {
		if m.Operator == mutant.ROR && strings.HasSuffix(m.Mutated, "> 0") {
			got = append(got, m.String())
		}
	}
	assert.EqualText(t, strings.Join(got, "\n"), `
		r.go:4:14 ROR flags&4 != 0 → flags&4 > 0 [equivalent: smallest value compared]
		r.go:5:14 ROR flags&0 != 0 → flags&0 > 0 [equivalent: smallest value compared]
		r.go:6:20 ROR len(xs)&flags != 0 → len(xs)&flags > 0 [equivalent: smallest value compared]
		r.go:7:15 ROR flags&-4 != 0 → flags&-4 > 0
		r.go:8:14 ROR flags&y != 0 → flags&y > 0
		r.go:9:14 ROR flags|4 != 0 → flags|4 > 0
	`)
}

// for _ = range declares nothing, so it marks no expression as an index.
func TestBlankRangeKeyMarksNothing(t *testing.T) {
	src := `package p

func f(xs []int) {
	for _ = range xs {
	}
	_ = len(xs)-1 != 0
}
`
	var got []string
	for _, m := range find(t, "r.go", src) {
		if m.Operator == mutant.ROR && strings.HasSuffix(m.Mutated, "> 0") {
			got = append(got, m.String())
		}
	}
	assert.EqualText(t, strings.Join(got, "\n"), `
		r.go:6:16 ROR len(xs)-1 != 0 → len(xs)-1 > 0
	`)
}

// for i = range and for _, i = range set i on every iteration, just as
// i = v does: to a map's key or a slice's value, which can be negative.
func TestRangeIndexReassignedByAnotherRange(t *testing.T) {
	src := `package p

func f(xs, ys []int, m map[int]bool) {
	for i := range xs {
		for i = range m {
		}
		_ = i != 0
	}
	for i := range xs {
		for _, i = range ys {
		}
		_ = i != 0
	}
}
`
	var got []string
	for _, m := range find(t, "r.go", src) {
		if m.Operator == mutant.ROR && strings.HasSuffix(m.Mutated, "> 0") {
			got = append(got, m.String())
		}
	}
	assert.EqualText(t, strings.Join(got, "\n"), `
		r.go:7:9 ROR i != 0 → i > 0
		r.go:12:9 ROR i != 0 → i > 0
	`)
}

// i.dec() on a method with a pointer receiver is (&i).dec(): it can write i.
// A value receiver gets a copy.
func TestRangeIndexWithPointerMethod(t *testing.T) {
	src := `package p

type idx int

func (i *idx) dec()     { *i -= 2 }
func (i idx) next() idx { return i + 1 }

func f(n idx) {
	for i := range n {
		i.dec()
		_ = i != 0
	}
	for i := range n {
		_ = i.next()
		_ = i != 0
	}
	for i := range n {
		dec := i.dec
		dec()
		_ = i != 0
	}
}
`
	var got []string
	for _, m := range find(t, "r.go", src) {
		if m.Operator == mutant.ROR && strings.HasSuffix(m.Mutated, "> 0") {
			got = append(got, m.String())
		}
	}
	assert.EqualText(t, strings.Join(got, "\n"), `
		r.go:11:9 ROR i != 0 → i > 0
		r.go:15:9 ROR i != 0 → i > 0 [equivalent: smallest value compared]
		r.go:20:9 ROR i != 0 → i > 0
	`)
}

// Info whose Types misses an expression, as a caller that records only
// some of them gives, marks no range over it as indices rather than panic.
func TestRangeOverExpressionWithoutType(t *testing.T) {
	src := `package p

func f(xs []int) {
	for i := range xs[1:] {
		_ = i != 0
	}
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "r.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	if _, err := (&types.Config{}).Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	for e := range info.Types {
		if _, ok := e.(*ast.SliceExpr); ok {
			delete(info.Types, e)
		}
	}
	var got []string
	for _, m := range mutant.Find(fset, file, []byte(src), info) {
		if m.Mutated == "i > 0" {
			got = append(got, m.String())
		}
	}
	assert.EqualText(t, strings.Join(got, "\n"), `
		r.go:5:9 ROR i != 0 → i > 0
	`)
}

// A comparison with the smallest value of x's type can be true or false for
// every x. The mutant then turns the condition into a constant, which tests
// can only tell from the original by running the branch both ways.
func TestComparisonThatIsAlwaysTrueOrFalse(t *testing.T) {
	src := `package p

func f(s string, n uint, k int, xs []int) {
	_ = s == ""
	_ = n > 0
	_ = k > 0
	_ = len(xs) != 0
	_ = 0 == n
}
`
	var got []string
	for _, m := range find(t, "r.go", src) {
		if m.Operator == mutant.ROR && m.Always != "" {
			got = append(got, m.String())
		}
	}
	assert.EqualText(t, strings.Join(got, "\n"), `
		r.go:4:8 ROR s == "" → s < "" [always false]
		r.go:4:8 ROR s == "" → s >= "" [always true]
		r.go:5:8 ROR n > 0 → n < 0 [always false]
		r.go:5:8 ROR n > 0 → n >= 0 [always true]
		r.go:7:14 ROR len(xs) != 0 → len(xs) < 0 [always false]
		r.go:7:14 ROR len(xs) != 0 → len(xs) >= 0 [always true]
		r.go:8:8 ROR 0 == n → 0 <= n [always true]
		r.go:8:8 ROR 0 == n → 0 > n [always false]
	`)
}

// A mutant in the body of `if err != nil { ...; return }` changes how the
// code fails. So does the condition turned to false.
// A test must make the call fail to see it. The mutant is marked so the
// report can say so. A mutant elsewhere is not marked. Nor is one in an if
// with an else, in an if that does not end in return, or in a check
// of err == nil.
func TestMutantsOfAnErrorPathAreMarked(t *testing.T) {
	src := `package p

import "os"

func f(name string, n int, p *int) error {
	file, err := os.Open(name)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if err := file.Close(); err != nil {
		n++
		return err
	} else {
		n--
	}
	if err == nil {
		return nil
	}
	if err != nil {
		n++
	}
	if err != nil {
		n++
		return err
	}
	if nil != err {
		return err
	}
	if nil != p {
		return nil
	}
	return file.Close()
}
`
	var got []string
	for _, m := range find(t, "e.go", src) {
		if m.ErrorPath {
			got = append(got, m.String())
		}
	}
	assert.EqualText(t, strings.Join(got, "\n"), `
		e.go:7:5 COR err != nil → false [error path]
		e.go:8:10 ERR return err → return nil [error path]
		e.go:25:5 COR err != nil → false [error path]
		e.go:26:3 SDL n++ → (deleted) [error path]
		e.go:27:10 ERR return err → return nil [error path]
		e.go:29:5 COR nil != err → false [error path]
		e.go:30:10 ERR return err → return nil [error path]
	`)
}
