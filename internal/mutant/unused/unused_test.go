package unused_test

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"sync"
	"testing"

	"github.com/ibrhmkoz/alel/internal/mutant/unused"
)

var (
	importerMu   sync.Mutex
	importerOnce sync.Once
	stdImporter  types.Importer
)

type lockedImporter struct{}

func (lockedImporter) Import(path string) (*types.Package, error) {
	importerMu.Lock()
	defer importerMu.Unlock()
	importerOnce.Do(func() { stdImporter = importer.Default() })
	return stdImporter.Import(path)
}

// orphans of the piece of src that reads snippet, as a line: the
// expressions, or "none", or "not possible".
func orphans(t *testing.T, src, snippet string) string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	if _, err := (&types.Config{Importer: lockedImporter{}}).Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	from := strings.Index(src, snippet)
	if from < 0 {
		t.Fatalf("no %q in the source", snippet)
	}
	var piece ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		if piece == nil && n != nil && fset.Position(n.Pos()).Offset == from && fset.Position(n.End()).Offset == from+len(snippet) {
			piece = n
		}
		return piece == nil
	})
	if piece == nil {
		t.Fatalf("no node reads %q", snippet)
	}
	exprs, ok := unused.Of(file, info).Orphans(piece)
	switch {
	case !ok:
		return "not possible"
	case len(exprs) == 0:
		return "none"
	}
	return strings.Join(exprs, ", ")
}

func TestRemovingTheOnlyUseOfALocalOrphansIt(t *testing.T) {
	t.Parallel()
	src := "package p\n\nfunc f() {\n\tx := 1\n\tprintln(x)\n}\n"
	if got := orphans(t, src, "println(x)"); got != "x" {
		t.Errorf("got %q, want x", got)
	}
}

func TestALocalUsedOutsideThePieceIsNotOrphaned(t *testing.T) {
	t.Parallel()
	src := "package p\n\nfunc f() {\n\tx := 1\n\tprintln(x)\n\tprintln(x + 1)\n}\n"
	if got := orphans(t, src, "println(x)"); got != "none" {
		t.Errorf("got %q, want none", got)
	}
}

func TestAnAssignmentIsNotAUse(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ src, snippet, want string }{
		"= then a read":          {"package p\n\nfunc f() {\n\tvar x int\n\tx = 2\n\tprintln(x)\n}\n", "println(x)", "x"},
		":= then a read":         {"package p\n\nfunc f() {\n\tx := 1\n\tprintln(x)\n}\n", "println(x)", "x"},
		"the assignment itself":  {"package p\n\nfunc f() {\n\tvar x int\n\tx = 2\n\tprintln(x)\n}\n", "x = 2", "none"},
		"x++ is a use":           {"package p\n\nfunc f() {\n\tvar x int\n\tx++\n}\n", "x++", "x"},
		"x += 1 is a use":        {"package p\n\nfunc f() {\n\tvar x int\n\tx += 1\n}\n", "x += 1", "x"},
		"parenthesized assigned": {"package p\n\nfunc f() {\n\tvar x int\n\t(x) = 2\n\tprintln(x)\n}\n", "println(x)", "x"},
	} {
		if got := orphans(t, c.src, c.snippet); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestParametersFieldsAndPackageVariablesAreNeverOrphaned(t *testing.T) {
	t.Parallel()
	src := `package p

var global int

type T struct{ field int }

func (r T) method(param int) (result int) {
	println(r.field, param, global, result)
	return
}
`
	if got := orphans(t, src, "println(r.field, param, global, result)"); got != "none" {
		t.Errorf("got %q, want none", got)
	}
}

func TestAVariableDeclaredInThePieceGoesWithIt(t *testing.T) {
	t.Parallel()
	src := "package p\n\nfunc f() {\n\t{\n\t\ty := 1\n\t\tprintln(y)\n\t}\n}\n"
	if got := orphans(t, src, "{\n\t\ty := 1\n\t\tprintln(y)\n\t}"); got != "none" {
		t.Errorf("got %q, want none", got)
	}
}

// The uses of a variable are found in map order, so one inside the piece and
// many after it make the test see a use outside whichever way the map goes.
func TestAUseOutsideThePieceAfterOneInsideKeepsTheLocal(t *testing.T) {
	t.Parallel()
	src := "package p\n\nfunc f() {\n\tx := 1\n\tprintln(x)\n" + strings.Repeat("\tprintln(x + 1)\n", 12) + "}\n"
	for range 60 {
		if got := orphans(t, src, "println(x)"); got != "none" {
			t.Fatalf("got %q, want none", got)
		}
	}
	// And the other way round: many inside, one after and one before.
	src = "package p\n\nfunc f() {\n\tx := 1\n\tprintln(x + 2)\n\t{\n" + strings.Repeat("\t\tprintln(x)\n", 12) + "\t}\n\tprintln(x + 3)\n}\n"
	block := "{\n" + strings.Repeat("\t\tprintln(x)\n", 12) + "\t}"
	for range 60 {
		if got := orphans(t, src, block); got != "none" {
			t.Fatalf("a use before and after: got %q, want none", got)
		}
	}
}

func TestSeveralOrphansComeInOrderOfFirstUse(t *testing.T) {
	t.Parallel()
	src := "package p\n\nfunc f() {\n\ta := 1\n\tb := 2\n\tc := 3\n\tprintln(c, a, b, a)\n}\n"
	if got := orphans(t, src, "println(c, a, b, a)"); got != "c, a, b" {
		t.Errorf("got %q, want c, a, b", got)
	}
	long := "package p\n\nfunc f() {\n\ta, b, c, d, e, g := 1, 2, 3, 4, 5, 6\n\tprintln(g, e, d, c, b, a, a, b, c, d, e, g)\n}\n"
	for range 60 {
		if got := orphans(t, long, "println(g, e, d, c, b, a, a, b, c, d, e, g)"); got != "g, e, d, c, b, a" {
			t.Fatalf("got %q, want g, e, d, c, b, a", got)
		}
	}
}

func TestAnImportUsedOnlyInThePieceIsOrphaned(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ src, snippet, want string }{
		"a function":         {"package p\n\nimport \"strings\"\n\nfunc f() {\n\t_ = strings.ToUpper(\"a\")\n}\n", "_ = strings.ToUpper(\"a\")", "strings.ToUpper"},
		"a constant":         {"package p\n\nimport \"math\"\n\nfunc f() {\n\t_ = math.Pi\n}\n", "_ = math.Pi", "math.Pi"},
		"a variable":         {"package p\n\nimport \"os\"\n\nfunc f() {\n\t_ = os.Args\n}\n", "_ = os.Args", "os.Args"},
		"a type":             {"package p\n\nimport \"strings\"\n\nfunc f() {\n\tvar _ strings.Builder\n}\n", "var _ strings.Builder", "(*strings.Builder)(nil)"},
		"a generic function": {"package p\n\nimport \"slices\"\n\nfunc f(s []int) {\n\tslices.Sort(s)\n}\n", "slices.Sort(s)", "not possible"},
		"a generic type":     {"package p\n\nimport \"sync/atomic\"\n\nfunc f() {\n\tvar _ atomic.Pointer[int]\n}\n", "var _ atomic.Pointer[int]", "not possible"},
		"used elsewhere too": {"package p\n\nimport \"strings\"\n\nfunc f() {\n\t_ = strings.ToUpper(\"a\")\n\t_ = strings.ToLower(\"b\")\n}\n", "_ = strings.ToUpper(\"a\")", "none"},
	} {
		if got := orphans(t, c.src, c.snippet); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

// Of two uses of one import, the expression that keeps it used is the first.
func TestTheFirstUseNamesTheExpression(t *testing.T) {
	t.Parallel()
	src := "package p\n\nimport \"strings\"\n\nfunc f() {\n\t{\n\t\t_ = strings.ToUpper(\"a\")\n\t\t_ = strings.ToLower(\"b\")\n\t\t_ = strings.TrimSpace(\"c\")\n\t}\n}\n"
	snippet := "{\n\t\t_ = strings.ToUpper(\"a\")\n\t\t_ = strings.ToLower(\"b\")\n\t\t_ = strings.TrimSpace(\"c\")\n\t}"
	for range 60 {
		if got := orphans(t, src, snippet); got != "strings.ToUpper" {
			t.Fatalf("got %q, want strings.ToUpper", got)
		}
	}
}

// A selector of something that is no name (a field of a field, a call) is no
// use of a package.
func TestASelectorOfASelectorIsNoPackageUse(t *testing.T) {
	t.Parallel()
	src := "package p\n\ntype in struct{ v int }\ntype out struct{ i in }\n\nfunc f(o out) {\n\tx := o.i.v\n\tprintln(x)\n}\n"
	if got := orphans(t, src, "println(x)"); got != "x" {
		t.Errorf("got %q, want x", got)
	}
}

func TestAnImportUsedByAValueAndAGenericFunctionTakesTheValue(t *testing.T) {
	t.Parallel()
	src := "package p\n\nimport \"slices\"\n\nfunc f(s []int) {\n\t{\n\t\t_ = slices.Max(s)\n\t}\n}\n"
	if got := orphans(t, src, "{\n\t\t_ = slices.Max(s)\n\t}"); got != "not possible" {
		t.Errorf("got %q, want not possible", got)
	}
}

func TestAFileWithNoUsesOrphansNothing(t *testing.T) {
	t.Parallel()
	src := "package p\n\nfunc f() {\n\tprintln(1)\n}\n"
	if got := orphans(t, src, "println(1)"); got != "none" {
		t.Errorf("got %q, want none", got)
	}
	var zero unused.Uses
	if exprs, ok := zero.Orphans(&ast.BadStmt{}); len(exprs) != 0 || !ok {
		t.Errorf("zero Uses: %v, %v", exprs, ok)
	}
}

// A use before the piece keeps the local too.
func TestAUseBeforeThePieceKeepsTheLocal(t *testing.T) {
	t.Parallel()
	src := "package p\n\nfunc f() {\n\tx := 1\n\tprintln(x + 2)\n\tprintln(x)\n}\n"
	for range 60 {
		if got := orphans(t, src, "println(x)"); got != "none" {
			t.Fatalf("got %q, want none", got)
		}
	}
}

// A generic use names no expression, so a plain use of the same import
// elsewhere in the piece does. Not possible only when there is none.
func TestAPlainUseOfAnImportMakesUpForAGenericOne(t *testing.T) {
	t.Parallel()
	src := "package p\n\nimport \"sync/atomic\"\n\nfunc f() {\n\t{\n\t\tvar _ atomic.Pointer[int]\n\t\tvar _ atomic.Int64\n\t}\n}\n"
	snippet := "{\n\t\tvar _ atomic.Pointer[int]\n\t\tvar _ atomic.Int64\n\t}"
	for range 60 {
		if got := orphans(t, src, snippet); got != "(*atomic.Int64)(nil)" {
			t.Fatalf("got %q, want (*atomic.Int64)(nil)", got)
		}
	}
}
