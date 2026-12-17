package lint_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/inspect"

	"github.com/ibrhmkoz/alel/internal/lint"
	"github.com/ibrhmkoz/alel/pkg/assert"
)

type stubImporter map[string]*types.Package

func (s stubImporter) Import(path string) (*types.Package, error) {
	if pkg, ok := s[path]; ok {
		return pkg, nil
	}
	return nil, fmt.Errorf("unexpected import %q", path)
}

func stubPkg(path, name string, funcs ...string) *types.Package {
	pkg := types.NewPackage(path, name)
	sig := types.NewSignatureType(nil, nil, nil, nil, nil, false)
	for _, fn := range funcs {
		pkg.Scope().Insert(types.NewFunc(token.NoPos, pkg, fn, sig))
	}
	pkg.MarkComplete()
	return pkg
}

func runNoExecOnSource(t *testing.T, src string) string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{
		Defs: make(map[*ast.Ident]types.Object),
		Uses: make(map[*ast.Ident]types.Object),
	}
	cfg := types.Config{
		Importer: stubImporter{
			"os/exec":                 stubPkg("os/exec", "exec", "Command", "CommandContext", "LookPath"),
			"example.com/pkg/command": stubPkg("example.com/pkg/command", "command", "Run", "Command"),
		},
	}
	pkg, err := cfg.Check("example.com/caller", fset, []*ast.File{file}, info)
	if err != nil {
		t.Fatal(err)
	}
	var diags []string
	pass := &analysis.Pass{
		Analyzer:  lint.NoExec,
		Fset:      fset,
		Files:     []*ast.File{file},
		Pkg:       pkg,
		TypesInfo: info,
		ResultOf:  make(map[*analysis.Analyzer]any),
		Report: func(d analysis.Diagnostic) {
			pos := fset.Position(d.Pos)
			diags = append(diags, fmt.Sprintf("%s:%d: %s", pos.Filename, pos.Line, d.Message))
		},
	}
	inspResult, err := inspect.Analyzer.Run(pass)
	if err != nil {
		t.Fatal(err)
	}
	pass.ResultOf[inspect.Analyzer] = inspResult
	if _, err := lint.NoExec.Run(pass); err != nil {
		t.Fatal(err)
	}
	return strings.Join(diags, "\n")
}

func TestNoExecFlagsCallsWhenPkgCommandIsImported(t *testing.T) {
	got := runNoExecOnSource(t, `package caller

import (
	"os/exec"
	osexec "os/exec"

	"example.com/pkg/command"
)

func helper() {}

func bad(err error) {
	helper()
	command.Run()
	command.Command()
	_ = err.Error()
	exec.Command()
	osexec.CommandContext()
	exec.Command() //lint:ignore noexec needs custom pipes
	exec.Command() //lint:ignore noexec2 wrong check name
	exec.LookPath()
}
`)
	assert.EqualText(t, got, `
		sample.go:17: use pkg/command instead of os/exec.Command
		sample.go:18: use pkg/command instead of os/exec.CommandContext
		sample.go:20: use pkg/command instead of os/exec.Command
	`)
}

func TestNoExecAllowsExecWhenPkgCommandIsNotImported(t *testing.T) {
	got := runNoExecOnSource(t, `package caller

import "os/exec"

func ok() {
	exec.Command()
	exec.CommandContext()
}
`)
	assert.EqualText(t, got, "")
}

func TestCrypticName(t *testing.T) {
	testdata := analysistest.TestData()
	analysistest.Run(t, testdata, lint.CrypticName, "example.com/names")
}
