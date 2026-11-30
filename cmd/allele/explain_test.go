package main

import (
	"fmt"
	"testing"

	"github.com/ibrhmkoz/allele/internal/killmatrix"
	"github.com/ibrhmkoz/allele/internal/mutant"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

func explainMatrix() *killmatrix.Matrix {
	return &killmatrix.Matrix{
		Mutants: []killmatrix.Mutant{
			{ID: 1, Path: "/src/p/version.go", Line: 4, Col: 12, Operator: mutant.ROR, Original: "len(v) > 128", Mutated: "len(v) >= 128", Compiled: true},
			{ID: 2, Path: "/src/p/version.go", Line: 4, Col: 12, Operator: mutant.ROR, Original: "len(v) > 128", Mutated: "len(v) < 128", Compiled: true},
			{ID: 3, Path: "/src/p/version.go", Line: 5, Col: 3, Operator: mutant.SDL, Original: "return true", Compiled: true},
			{ID: 4, Path: "/src/p/version.go", Line: 7, Col: 9, Operator: mutant.COR, Original: "false", Mutated: "true", Compiled: true},
		},
		Tests: []killmatrix.Test{
			{ID: 1, Name: "TestShort"},
			{ID: 2, Name: "TestLong"},
			{ID: 3, Name: "TestEmpty"},
		},
		Results: []killmatrix.Result{
			{MutantID: 1, TestID: 1, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 2, Status: killmatrix.Survived},
			{MutantID: 1, TestID: 3, Status: killmatrix.Survived, Skipped: true},
			{MutantID: 2, TestID: 1, Status: killmatrix.Killed},
			{MutantID: 2, TestID: 2, Status: killmatrix.Survived, Skipped: true},
			{MutantID: 2, TestID: 3, Status: killmatrix.Survived, Skipped: true},
			{MutantID: 3, TestID: 1, Status: killmatrix.Survived, Skipped: true},
			{MutantID: 3, TestID: 3, Status: killmatrix.Survived},
			{MutantID: 4, TestID: 1, Status: killmatrix.Survived, Skipped: true},
		},
	}
}

func TestExplain(t *testing.T) {
	src := "package p\n\nfunc tooLong(v string) bool {\n\tif len(v) > 128 {\n\t\treturn true\n\t}\n\treturn false\n}\n"
	read := func(string) ([]byte, error) { return []byte(src), nil }

	assert.EqualText(t, explain(explainMatrix(), "/src", read, "/src/p/version.go", 4), `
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
	read := func(string) ([]byte, error) {
		return []byte("package p\n\nfunc tooLong(v string) bool {\n\tif len(v) > 128 {\n\t\treturn true\n"), nil
	}
	assert.EqualText(t, explain(explainMatrix(), "/src", read, "/src/p/version.go", 5), `
		p/version.go:5  reached by 1 test: TestEmpty

		survived  SDL
		  -		return true
		  +		(deleted)
		  TestEmpty  survived
	`)
}

func TestExplainNoTestReachesLine(t *testing.T) {
	read := func(string) ([]byte, error) { return []byte("a\nb\nc\nd\ne\nf\n\treturn false\n"), nil }
	assert.EqualText(t, explain(explainMatrix(), "/src", read, "/src/p/version.go", 7), `
		p/version.go:7  reached by no test

		not covered  COR
		  -	return false
		  +	return true
	`)
}

func TestExplainLineWithoutMutants(t *testing.T) {
	read := func(string) ([]byte, error) { return nil, nil }
	assert.EqualText(t, explain(explainMatrix(), "/src", read, "/src/p/version.go", 9), `
		p/version.go:9  no mutants
	`)
}

func TestParseExplainTarget(t *testing.T) {
	file, line, err := parseExplainTarget("/src", "p/version.go:4")
	assert.EqualText(t, file, "/src/p/version.go")
	if line != 4 || err != nil {
		t.Errorf("line, err = %d, %v; want 4, nil", line, err)
	}

	file, _, _ = parseExplainTarget("/src", "/abs/x.go:12")
	assert.EqualText(t, file, "/abs/x.go")

	for _, bad := range []string{"version.go", "version.go:x", "version.go:0", ":3"} {
		if _, _, err := parseExplainTarget("/src", bad); err == nil {
			t.Errorf("parseExplainTarget(%q) accepted", bad)
		}
	}
}

func TestPackageOf(t *testing.T) {
	assert.EqualText(t, packageOf("/src", "/src/p/version.go"), "./p")
	assert.EqualText(t, packageOf("/src", "/src/main.go"), "./.")
}

func TestExplainRunnerKeepsEveryMutantOfOneLine(t *testing.T) {
	base := killmatrix.Runner{
		FailFast: true,
		CacheDir: "/cache",
		Pick:     func([]killmatrix.Candidate) int { return 0 },
	}
	r := explainRunner(base, "/src/p.go", 4)
	if r.FailFast || r.CacheDir != "" || r.Pick != nil {
		t.Errorf("FailFast, CacheDir, Pick = %v, %q, set=%v; want false, empty, unset", r.FailFast, r.CacheDir, r.Pick != nil)
	}
	ms := []mutant.Mutant{at(3, "a", ""), at(4, "b", ""), at(4, "c", "same value"), at(4, "d", "")}
	assert.EqualText(t, fmt.Sprint(r.Choose("/src/p.go", ms)), "[1 3]")
	assert.EqualText(t, fmt.Sprint(r.Choose("/src/q.go", ms)), "[]")
}
