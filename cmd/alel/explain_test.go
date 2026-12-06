package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/internal/mutant"
	"github.com/ibrhmkoz/alel/internal/mutate"
	"github.com/ibrhmkoz/alel/pkg/assert"
)

func TestExplain(t *testing.T) {
	src := "package p\n\nfunc tooLong(v string) bool {\n\tif len(v) > 128 {\n\t\treturn true\n\t}\n\treturn false\n}\n"
	read := func(string) ([]byte, error) { return []byte(src), nil }
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p/version.go", Line: 4, Col: 5, Operator: "ROR", Original: "len(v) > 128", Mutated: "len(v) >= 128", Compiled: true, Schema: true},
			{ID: 2, Path: "/src/p/version.go", Line: 4, Col: 5, Operator: "ROR", Original: "len(v) > 128", Mutated: "len(v) < 128", Compiled: true, Schema: true},
			{ID: 3, Path: "/src/p/other.go", Line: 4, Col: 5, Operator: "ROR", Original: "x", Mutated: "y", Compiled: true, Schema: true},
		},
		Tests: []killmatrix.Test{{ID: 1, Name: "TestShort"}, {ID: 2, Name: "TestLong"}, {ID: 3, Name: "TestWithAVeryLongName"}},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 2, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 3, Status: killmatrix.Survived, Skipped: true},
			{MutantID: 2, TestID: 1, Status: killmatrix.Killed},
			{MutantID: 2, TestID: 2, Status: killmatrix.Survived, Skipped: true},
			{MutantID: 2, TestID: 3, Status: killmatrix.Survived, Skipped: true},
			{MutantID: 3, TestID: 3, Status: killmatrix.Killed},
		},
	}

	assert.EqualText(t, explain(m, "/src", read, "/src/p/version.go", 4), `
		p/version.go:4  reached by 2 tests: TestShort, TestLong

		survived  ROR
		  -	if len(v) > 128 {
		  +	if len(v) >= 128 {
		  TestShort  survived
		  TestLong   survived

		killed  ROR
		  -	if len(v) > 128 {
		  +	if len(v) < 128 {
		  TestShort  killed
	`)
}

func TestExplainLineReachedByOneTest(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p.go", Line: 2, Col: 3, Operator: "SDL", Original: "return true", Compiled: true, Schema: true},
		},
		Tests: []killmatrix.Test{{ID: 1, Name: "TestA"}, {ID: 2, Name: "TestB"}},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived, Skipped: true},
			{MutantID: 1, TestID: 2, Status: killmatrix.Survived},
		},
	}
	read := func(string) ([]byte, error) { return []byte("package p\n\treturn true\n"), nil }
	assert.EqualText(t, explain(m, "/src", read, "/src/p.go", 2), `
		p.go:2  reached by 1 test: TestB

		survived  SDL
		  -	return true
		  +	(deleted)
		  TestB  survived
	`)
}

func TestExplainNoTestReachesLine(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p.go", Line: 2, Col: 2, Operator: "COR", Original: "false", Mutated: "true", Compiled: true, Schema: true},
		},
		Tests:   []killmatrix.Test{{ID: 1, Name: "TestA"}},
		Results: []killmatrix.Result{{MutantID: 1, TestID: 1, Status: killmatrix.Survived, Skipped: true}},
	}
	read := func(string) ([]byte, error) { return []byte("package p\n\tfalse\n"), nil }
	assert.EqualText(t, explain(m, "/src", read, "/src/p.go", 2), `
		p.go:2  reached by no test

		not covered  COR
		  -	false
		  +	true
	`)
}

// A mutant built on its own runs every test, so the tests that ran say
// nothing about who reaches the line.
func TestExplainMutantBuiltOnItsOwn(t *testing.T) {
	m := &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p.go", Line: 2, Col: 2, Operator: "SDL", Original: "panic(x)", Compiled: true},
		},
		Tests: []killmatrix.Test{{ID: 1, Name: "TestA"}, {ID: 2, Name: "TestB"}},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 2, Status: killmatrix.Killed},
		},
	}
	read := func(string) ([]byte, error) { return []byte("package p\n\tpanic(x)\n"), nil }
	assert.EqualText(t, explain(m, "/src", read, "/src/p.go", 2), `
		p.go:2  reach unknown: the mutants were built on their own, so every test ran

		killed  SDL
		  -	panic(x)
		  +	(deleted)
		  TestA  survived
		  TestB  killed
	`)
}

func TestExplainLineWithoutMutants(t *testing.T) {
	m := &killmatrix.Matrix{}
	read := func(string) ([]byte, error) { return nil, nil }
	assert.EqualText(t, explain(m, "/src", read, "/src/p/version.go", 9), `
		p/version.go:9  no mutants
	`)
}

func TestParseExplainTargetCleansPaths(t *testing.T) {
	file, line, err := parseExplainTarget("/src", "p/version.go:4")
	assert.EqualText(t, fmtTarget(file, line, err), "/src/p/version.go 4")

	file, line, err = parseExplainTarget("/src", "/abs/x//y/../z.go:12")
	assert.EqualText(t, fmtTarget(file, line, err), "/abs/x/z.go 12")
}

func TestParseExplainTargetRejectsWhatIsNotFileColonLine(t *testing.T) {
	file, line, err := parseExplainTarget("/src", "version.go")
	assert.EqualText(t, fmtTarget(file, line, err), `error: -explain wants file:line, got "version.go"`)

	file, line, err = parseExplainTarget("/src", "version.go:x")
	assert.EqualText(t, fmtTarget(file, line, err), `error: -explain wants file:line, got "version.go:x"`)

	file, line, err = parseExplainTarget("/src", "version.go:0")
	assert.EqualText(t, fmtTarget(file, line, err), `error: -explain wants file:line, got "version.go:0"`)

	file, line, err = parseExplainTarget("/src", ":3")
	assert.EqualText(t, fmtTarget(file, line, err), `error: -explain wants file:line, got ":3"`)
}

func fmtTarget(file string, line int, err error) string {
	if err != nil {
		return "error: " + err.Error()
	}
	return file + " " + strconv.Itoa(line)
}

func TestPackageOf(t *testing.T) {
	assert.EqualText(t, packageOf("/src", "/src/p/version.go"), "./p")
	assert.EqualText(t, packageOf("/src", "/src/main.go"), "./.")
}

func discountModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/disc\n\ngo 1.21\n",
		"sub/discount.go": `package disc

func Discount(price int, vip bool) int {
	if price > 100 {
		return price - 20
	}
	return price
}
`,
		"sub/discount_test.go": `package disc

import "testing"

func TestOver100(t *testing.T) {
	if got := Discount(200, true); got != 180 {
		t.Fatalf("got %d, want 180", got)
	}
}

func TestUnder100(t *testing.T) {
	if got := Discount(50, true); got != 50 {
		t.Fatalf("got %d, want 50", got)
	}
}
`,
	}
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestExplainAtRunsEveryMutantOfTheLineAndLeavesTheTreeAlone(t *testing.T) {
	dir := discountModule(t)
	before, err := os.ReadFile(filepath.Join(dir, "sub", "discount.go"))
	if err != nil {
		t.Fatal(err)
	}

	got, err := explainAt(t.Context(), runner(options{}, 2, io.Discard), dir, dir+"//sub/discount.go:4", nil)
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, got, `
		sub/discount.go:4  reached by 2 tests: TestOver100, TestUnder100

		killed  COR
		  -	if price > 100 {
		  +	if true {
		  TestOver100   survived
		  TestUnder100  killed

		killed  COR
		  -	if price > 100 {
		  +	if false {
		  TestOver100   killed
		  TestUnder100  survived

		killed  ROR
		  -	if price > 100 {
		  +	if price < 100 {
		  TestOver100   killed
		  TestUnder100  killed

		killed  ROR
		  -	if price > 100 {
		  +	if price <= 100 {
		  TestOver100   killed
		  TestUnder100  killed

		survived  ROR
		  -	if price > 100 {
		  +	if price >= 100 {
		  TestOver100   survived
		  TestUnder100  survived

		killed  ROR
		  -	if price > 100 {
		  +	if price == 100 {
		  TestOver100   killed
		  TestUnder100  survived

		killed  ROR
		  -	if price > 100 {
		  +	if price != 100 {
		  TestOver100   survived
		  TestUnder100  killed
	`)

	after, err := os.ReadFile(filepath.Join(dir, "sub", "discount.go"))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, string(after), string(before))
}

func TestExplainAtRejectsAFileThatIsNotThere(t *testing.T) {
	dir := discountModule(t)
	_, err := explainAt(t.Context(), runner(options{}, 2, io.Discard), dir, "sub/doesnotexist.go:4", nil)
	if err == nil {
		t.Fatal("a typo in the file name was accepted")
	}
}

func TestExplainAtReportsWhatItCannotRun(t *testing.T) {
	dir := discountModule(t)
	_, err := explainAt(t.Context(), runner(options{}, 2, io.Discard), dir, "sub/discount.go", nil)
	assert.EqualText(t, err.Error(), `-explain wants file:line, got "sub/discount.go"`)

	_, err = explainAt(t.Context(), runner(options{}, 2, io.Discard), dir, "sub/discount.go:4", []string{"./nope"})
	if err == nil {
		t.Fatal("a package that is not there was accepted")
	}
}

func TestExplainRunnerKeepsOnlyTheLinesMutantsInTheFile(t *testing.T) {
	base := mutate.Runner{
		Choose: func(path string, ms []mutant.Mutant) ([]int, []int) { return []int{0, 1, 2}, []int{3} },
	}
	ms := []mutant.Mutant{at(3, "a", ""), at(4, "b", ""), at(4, "c", "")}
	r := explainRunner(base, "/src/p.go", 4)
	assert.EqualText(t, fmt.Sprint(r.Choose("/src/p.go", ms)), "[1 2] []")
	assert.EqualText(t, fmt.Sprint(r.Choose("/src/q.go", ms)), "[] []")
}
