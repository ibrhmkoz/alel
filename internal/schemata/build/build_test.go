package build_test

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/internal/mutant"
	"github.com/ibrhmkoz/alel/internal/schemata"
	"github.com/ibrhmkoz/alel/internal/schemata/build"
	"github.com/ibrhmkoz/alel/pkg/gotest"
)

// pkg is a Go package on disk with its mutants found, as build wants it.
type pkg struct {
	dir     string
	input   build.Input
	mutants []mutant.Mutant
}

// load writes files into a new module and finds the mutants of each, in file
// name order, keeping those that keep says to.
func load(t *testing.T, files map[string]string, names []string, keep func(mutant.Mutant) bool) pkg {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = "module example.com/p\n\ngo 1.21\n"
	files["z_test.go"] = "package p\n\nimport \"testing\"\n\nfunc TestNothing(t *testing.T) {}\n"
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fset := token.NewFileSet()
	var parsed []*ast.File
	for _, name := range names {
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), files[name], parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	if _, err := (&types.Config{}).Check("p", fset, parsed, info); err != nil {
		t.Fatal(err)
	}
	p := pkg{dir: dir}
	p.input = build.Input{
		Fset: fset, Info: info, Package: "p", Dir: dir, Work: filepath.Join(t.TempDir(), "work"),
		Build: func(ctx context.Context, dir, bin, overlayFile string) ([]byte, error) {
			return gotest.Build(ctx, dir, bin, overlayFile)
		},
	}
	for i, name := range names {
		found := mutant.Find(fset, parsed[i], []byte(files[name]), info)
		file := build.File{Name: filepath.Join(dir, name), Src: []byte(files[name]), AST: parsed[i], Find: make([]int, len(found))}
		for j, m := range found {
			file.Find[j] = -1
			if keep == nil || keep(m) {
				file.Find[j] = len(p.mutants)
				p.mutants = append(p.mutants, m)
				p.input.Mutants = append(p.input.Mutants, build.Mutant{ID: len(p.mutants), File: name, Line: m.Pos.Line})
			}
		}
		p.input.Files = append(p.input.Files, file)
	}
	return p
}

func ror(m mutant.Mutant) bool { return m.Operator == mutant.ROR }

func TestBuildEmbedsEveryMutantInOneAttempt(t *testing.T) {
	t.Parallel()
	p := load(t, map[string]string{
		"a.go": "package p\n\nfunc A(x int) bool { return x > 0 }\n",
		"b.go": "package p\n\nfunc B(x int) bool { return x < 5 }\n",
	}, []string{"a.go", "b.go"}, ror)
	result, err := build.Schema(t.Context(), p.input)
	if err != nil {
		t.Fatal(err)
	}
	if result.Bin == "" || result.Attempts != 1 {
		t.Fatalf("Bin = %q, Attempts = %d; want a binary in 1 attempt (output: %s)", result.Bin, result.Attempts, result.Output)
	}
	if _, err := os.Stat(result.Bin); err != nil {
		t.Errorf("binary: %v", err)
	}
	if len(result.Embedded) != 10 {
		t.Fatalf("Embedded has %d entries, want 10", len(result.Embedded))
	}
	for k, in := range result.Embedded {
		if !in {
			t.Errorf("mutant %d is not in the binary", k)
		}
	}
}

func TestBuildLeavesOutWhatTheCallerSkips(t *testing.T) {
	t.Parallel()
	p := load(t, map[string]string{"a.go": "package p\n\nfunc A(x int) bool { return x > 0 }\n"}, []string{"a.go"}, ror)
	p.input.Mutants[1].Skip = true
	result, err := build.Schema(t.Context(), p.input)
	if err != nil || result.Bin == "" {
		t.Fatalf("Build = %+v, %v", result, err)
	}
	if want := []bool{true, false, true, true, true}; !reflect.DeepEqual(result.Embedded, want) {
		t.Errorf("Embedded = %v, want %v", result.Embedded, want)
	}
	if got := result.Count(); got != 4 {
		t.Errorf("Count() = %d, want 4", got)
	}
}

// Shadowing _mutOrd makes the ROR line of b.go fail the schema build. The
// next attempt leaves that line out and b.go stays in.
func TestBuildDropsTheMutantsOnTheLinesTheCompilerNames(t *testing.T) {
	t.Parallel()
	p := load(t, map[string]string{
		"a.go": "package p\n\nfunc Good(x int) bool { return x < 5 }\n",
		"b.go": "package p\n\nfunc Bad(x int) bool { _mutOrd := 0; _ = _mutOrd; return x > 0 }\n",
	}, []string{"a.go", "b.go"}, func(m mutant.Mutant) bool {
		return m.Operator == mutant.ROR && m.Mutated == "x > 5" || m.Operator == mutant.ROR && m.Mutated == "x < 0"
	})
	result, err := build.Schema(t.Context(), p.input)
	if err != nil {
		t.Fatal(err)
	}
	if result.Bin == "" || result.Attempts != 2 {
		t.Fatalf("Bin = %q, Attempts = %d; want a binary in 2 attempts (output: %s)", result.Bin, result.Attempts, result.Output)
	}
	if want := []bool{true, false}; !reflect.DeepEqual(result.Embedded, want) {
		t.Errorf("Embedded = %v, want %v", result.Embedded, want)
	}
}

// Declaring _mutActive collides with the runtime, on a line with no mutant:
// dropping mutants cannot help, so Build gives up on the first attempt.
func TestBuildGivesUpWhenNoMutantIsToBlame(t *testing.T) {
	t.Parallel()
	p := load(t, map[string]string{
		"f.go": "package p\n\nvar _mutActive = 0\n\nfunc F(x int) bool { return x > _mutActive }\n",
	}, []string{"f.go"}, ror)
	result, err := build.Schema(t.Context(), p.input)
	if err != nil {
		t.Fatal(err)
	}
	if result.Bin != "" || result.Attempts != 1 || len(result.Output) == 0 {
		t.Errorf("Bin = %q, Attempts = %d, Output = %q; want no binary, 1 attempt and the compiler's words", result.Bin, result.Attempts, result.Output)
	}
	if len(result.Embedded) != len(p.input.Mutants) {
		t.Errorf("len(Embedded) = %d, want %d", len(result.Embedded), len(p.input.Mutants))
	}
	for k, in := range result.Embedded {
		if in {
			t.Errorf("mutant %d is in a binary that does not exist", k)
		}
	}
}

func TestBuildGivesUpAfterFiveAttempts(t *testing.T) {
	t.Parallel()
	src := "package p\n"
	for _, name := range []string{"A", "B", "C", "D", "E", "F", "G"} {
		src += "\nfunc " + name + "(x int) bool { return x > 0 }\n"
	}
	p := load(t, map[string]string{"a.go": src}, []string{"a.go"}, func(m mutant.Mutant) bool { return m.Mutated == "x < 0" })
	builds := 0
	p.input.Build = func(_ context.Context, _, _, _ string) ([]byte, error) {
		builds++
		// Blames one more line each time: the functions start on line 3 and
		// every other line after it, so each attempt drops one mutant.
		return []byte(fmt.Sprintf("./a.go:%d:1: boom\n", 1+2*builds)), os.ErrInvalid
	}
	result, err := build.Schema(t.Context(), p.input)
	if err != nil {
		t.Fatal(err)
	}
	if result.Bin != "" || builds != 5 || result.Attempts != 5 {
		t.Errorf("Bin = %q, builds = %d, Attempts = %d; want no binary after 5 builds", result.Bin, builds, result.Attempts)
	}
	for k, in := range result.Embedded {
		if in {
			t.Errorf("mutant %d is in a binary that does not exist", k)
		}
	}
}

func TestBuildStopsOnceNothingIsLeftToDrop(t *testing.T) {
	t.Parallel()
	p := load(t, map[string]string{"a.go": "package p\n\nfunc A(x int) bool { return x > 0 }\n"}, []string{"a.go"}, ror)
	builds := 0
	p.input.Build = func(_ context.Context, _, _, _ string) ([]byte, error) {
		builds++
		return []byte("./a.go:3:1: boom\n"), os.ErrInvalid
	}
	result, err := build.Schema(t.Context(), p.input)
	if err != nil {
		t.Fatal(err)
	}
	if result.Bin != "" || builds != 2 || result.Attempts != 2 {
		t.Errorf("Bin = %q, builds = %d, Attempts = %d; want no binary after 2 builds", result.Bin, builds, result.Attempts)
	}
}

func TestBuildStopsWhenTheContextEnds(t *testing.T) {
	t.Parallel()
	p := load(t, map[string]string{"a.go": "package p\n\nfunc A(x int) bool { return x > 0 }\n"}, []string{"a.go"}, ror)
	ctx, cancel := context.WithCancel(t.Context())
	p.input.Build = func(_ context.Context, _, _, _ string) ([]byte, error) {
		cancel()
		return nil, context.Canceled
	}
	if _, err := build.Schema(ctx, p.input); err == nil {
		t.Error("no error after the context ended")
	}
}

func TestBuildFailsWhenTheWorkDirectoryIsAFile(t *testing.T) {
	t.Parallel()
	p := load(t, map[string]string{"a.go": "package p\n\nfunc A(x int) bool { return x > 0 }\n"}, []string{"a.go"}, ror)
	if err := os.MkdirAll(filepath.Dir(p.input.Work), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.input.Work, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	p.input.Build = func(_ context.Context, _, _, _ string) ([]byte, error) {
		t.Error("built although the files could not be written")
		return nil, nil
	}
	if _, err := build.Schema(t.Context(), p.input); err == nil {
		t.Error("no error with a file as work")
	}
}

// Two files: the compiler blames b.go line 3, a.go also has a mutant on line 3
// and another on an earlier line of b.go.
func TestBuildDropsOnlyTheFileAndLineTheCompilerNames(t *testing.T) {
	t.Parallel()
	p := load(t, map[string]string{
		"a.go": "package p\n\nfunc A(x int) bool { return x < 5 }\n",
		"b.go": "package p\n\nfunc Good(x int) bool { return x < 7 }\n\nfunc Bad(x int) bool { _mutOrd := 0; _ = _mutOrd; return x > 0 }\n",
	}, []string{"a.go", "b.go"}, func(m mutant.Mutant) bool {
		return m.Mutated == "x > 5" || m.Mutated == "x > 7" || m.Mutated == "x < 0"
	})
	result, err := build.Schema(t.Context(), p.input)
	if err != nil {
		t.Fatal(err)
	}
	if want := []bool{true, true, false}; !reflect.DeepEqual(result.Embedded, want) {
		t.Errorf("Embedded = %v, want %v (attempts %d, output %s)", result.Embedded, want, result.Attempts, result.Output)
	}
}

// A mutant the caller skipped is not to blame, even on the line the compiler
// names: dropping it would waste an attempt.
func TestBuildDoesNotRetryForAMutantThatIsNotInTheBinary(t *testing.T) {
	t.Parallel()
	p := load(t, map[string]string{"a.go": "package p\n\nfunc A(x int) bool { return x > 0 }\n"}, []string{"a.go"}, ror)
	for k := range p.input.Mutants {
		p.input.Mutants[k].Skip = true
	}
	builds := 0
	p.input.Build = func(_ context.Context, _, _, _ string) ([]byte, error) {
		builds++
		return []byte("./a.go:3:1: boom\n"), os.ErrInvalid
	}
	result, err := build.Schema(t.Context(), p.input)
	if err != nil || builds != 1 || result.Attempts != 1 || len(result.Embedded) != len(p.input.Mutants) {
		t.Errorf("builds = %d, Attempts = %d, len(Embedded) = %d, err = %v; want 1, 1, %d, nil", builds, result.Attempts, len(result.Embedded), err, len(p.input.Mutants))
	}
}

// The id a mutant is given is the one that switches it on.
func TestBuildSwitchesAMutantOnByItsId(t *testing.T) {
	t.Parallel()
	p := load(t, map[string]string{
		"a.go":      "package p\n\nfunc A(x int) bool { return x > 0 }\n",
		"a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif !A(1) {\n\t\tt.Fatal(\"A(1) is false\")\n\t}\n}\n",
	}, []string{"a.go"}, func(m mutant.Mutant) bool { return m.Mutated == "x < 0" })
	p.input.Mutants[0].ID = 41
	result, err := build.Schema(t.Context(), p.input)
	if err != nil || result.Bin == "" {
		t.Fatalf("Build = %+v, %v", result, err)
	}
	for id, wantOK := range map[int]bool{0: true, 41: false, 1: true} {
		report := gotest.Run(t.Context(), result.Bin, gotest.Options{Dir: p.dir, Tests: []string{"TestA"}, Env: schemata.Env{}.Vars(id, "")})
		if report.OK != wantOK {
			t.Errorf("SCHEMATA_ACTIVE=%d: OK = %v, want %v", id, report.OK, wantOK)
		}
	}
}

// The names the binary reads are the names of Input.Env.
func TestBuildReadsTheMutantFromTheNamesOfEnv(t *testing.T) {
	t.Parallel()
	p := load(t, map[string]string{
		"a.go":      "package p\n\nfunc A(x int) bool { return x > 0 }\n",
		"a_test.go": "package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif !A(1) {\n\t\tt.Fatal(\"A(1) is false\")\n\t}\n}\n",
	}, []string{"a.go"}, func(m mutant.Mutant) bool { return m.Mutated == "x < 0" })
	p.input.Env = schemata.Env{Active: "TOOL_MUTANT"}
	result, err := build.Schema(t.Context(), p.input)
	if err != nil || result.Bin == "" {
		t.Fatalf("Build = %+v, %v", result, err)
	}

	named := gotest.Run(t.Context(), result.Bin, gotest.Options{Dir: p.dir, Tests: []string{"TestA"}, Env: []string{"TOOL_MUTANT=1"}})
	if named.OK {
		t.Error("TOOL_MUTANT=1: the mutant is not on")
	}
	defaulted := gotest.Run(t.Context(), result.Bin, gotest.Options{Dir: p.dir, Tests: []string{"TestA"}, Env: []string{"SCHEMATA_ACTIVE=1"}})
	if !defaulted.OK {
		t.Error("SCHEMATA_ACTIVE=1: the binary reads a name it was not built with")
	}
}

func TestBuildShimsOnlyOldModules(t *testing.T) {
	t.Parallel()
	for _, old := range []bool{true, false} {
		p := load(t, map[string]string{"a.go": "package p\n\nfunc A(x int) bool { return x > 0 }\n"}, []string{"a.go"}, ror)
		p.input.OldGo = old
		result, err := build.Schema(t.Context(), p.input)
		if err != nil || result.Bin == "" {
			t.Fatalf("OldGo=%v: Build = %+v, %v", old, result, err)
		}
		data, err := os.ReadFile(filepath.Join(p.input.Work, "a.go"))
		if err != nil {
			t.Fatal(err)
		}
		if has := strings.Contains(string(data), "//go:build go1.21"); has != old {
			t.Errorf("OldGo=%v: //go:build go1.21 present = %v", old, has)
		}
	}
}

// A file with no mutant in the binary is not replaced: the compiler reads it
// from disk.
func TestBuildReplacesOnlyTheFilesThatHoldAMutant(t *testing.T) {
	t.Parallel()
	p := load(t, map[string]string{
		"a.go": "package p\n\nfunc A(x int) bool { return x > 0 }\n",
		"b.go": "package p\n\nfunc B(x int) bool { return x < 5 }\n",
	}, []string{"a.go", "b.go"}, ror)
	for k, m := range p.input.Mutants {
		if m.File == "b.go" {
			p.input.Mutants[k].Skip = true
		}
	}
	if _, err := build.Schema(t.Context(), p.input); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p.input.Work, "a.go")); err != nil {
		t.Errorf("a.go holds mutants and was not replaced: %v", err)
	}
	if _, err := os.Stat(filepath.Join(p.input.Work, "b.go")); err == nil {
		t.Error("b.go holds no mutant and was replaced")
	}
}
