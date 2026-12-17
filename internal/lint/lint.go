// Package lint defines custom go/analysis checks enforced by make ci.
package lint

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// NoExec reports os/exec.Command and os/exec.CommandContext calls in packages
// that already import pkg/command. Add "//lint:ignore noexec <reason>" on the
// call line to exempt an intentional use.
var NoExec = &analysis.Analyzer{
	Name:     "noexec",
	Doc:      "report os/exec.Command calls in packages that already import pkg/command",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      runNoExec,
}

func runNoExec(pass *analysis.Pass) (any, error) {
	if !importsCommand(pass.Pkg) {
		return nil, nil
	}
	ignored := ignoredLines(pass, "noexec")
	insp := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	insp.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(node ast.Node) {
		call := node.(*ast.CallExpr)
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return
		}
		fn, ok := pass.TypesInfo.Uses[sel.Sel].(*types.Func)
		if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "os/exec" {
			return
		}
		if fn.Name() != "Command" && fn.Name() != "CommandContext" {
			return
		}
		pos := pass.Fset.Position(call.Pos())
		if ignored[pos.Filename][pos.Line] {
			return
		}
		pass.Reportf(call.Pos(), "use pkg/command instead of os/exec.%s", fn.Name())
	})
	return nil, nil
}

func importsCommand(pkg *types.Package) bool {
	return slices.ContainsFunc(pkg.Imports(), func(imp *types.Package) bool {
		return strings.HasSuffix(imp.Path(), "/pkg/command")
	})
}

func ignoredLines(pass *analysis.Pass, check string) map[string]map[int]bool {
	prefix := "//lint:ignore " + check
	ignored := make(map[string]map[int]bool)
	for _, file := range pass.Files {
		for _, group := range file.Comments {
			for _, comment := range group.List {
				rest, ok := strings.CutPrefix(comment.Text, prefix)
				if !ok || (rest != "" && rest[0] != ' ') {
					continue
				}
				pos := pass.Fset.Position(comment.Pos())
				if ignored[pos.Filename] == nil {
					ignored[pos.Filename] = make(map[int]bool)
				}
				ignored[pos.Filename][pos.Line] = true
			}
		}
	}
	return ignored
}

// CrypticName reports two-letter variable names that are not universal
// abbreviations or plain words. Add "//lint:ignore crypticname <reason>" on
// the declaration line to exempt an intentional use.
var CrypticName = &analysis.Analyzer{
	Name: "crypticname",
	Doc:  "report cryptic two-letter variable names outside the allowlist",
	Run:  runCrypticName,
}

var allowedTwoLetter = map[string]bool{
	"id": true,
	"ok": true,
	"vm": true,
}

func runCrypticName(pass *analysis.Pass) (any, error) {
	ignored := ignoredLines(pass, "crypticname")
	for ident, obj := range pass.TypesInfo.Defs {
		v, ok := obj.(*types.Var)
		if !ok || v.IsField() {
			continue
		}
		if len(ident.Name) != 2 || allowedTwoLetter[ident.Name] {
			continue
		}
		pos := pass.Fset.Position(ident.Pos())
		if ignored[pos.Filename][pos.Line] {
			continue
		}
		pass.Reportf(ident.Pos(), "spell out %q instead of a cryptic shorthand", ident.Name)
	}
	return nil, nil
}
