// Package unused finds the variables and imports that removing a piece of Go
// code would leave unused, which Go rejects: "declared and not used",
// "imported and not used".
//
// A caller that deletes or replaces a node asks Orphans what to write
// instead to keep them used, such as _ = x.
package unused

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// Uses holds where each local variable and each import of a file is used, in
// the compiler's sense: x = v is not a use of x, x++ and x += v are.
type Uses struct {
	uses map[types.Object][]use
}

// use is one use of a local or an import. expr is an expression that uses it
// the same way: the variable's name, pkg.Name for an import used for a
// value, (*pkg.T)(nil) for one used for a type; "" for a generic function or
// type, which needs type arguments to be named.
type use struct {
	pos  token.Pos
	expr string
}

// Of finds the uses in file. info must hold the Defs, Uses and Types of file.
func Of(file *ast.File, info *types.Info) Uses {
	assigned := map[*ast.Ident]bool{}
	params := map[*types.Var]bool{}
	selected := map[*ast.Ident]string{} // package ident of pkg.Name → "pkg.Name" when Name is a value
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			// x = v and x := v do not use x; x += v and x++ do.
			if n.Tok != token.ASSIGN && n.Tok != token.DEFINE {
				break
			}
			for _, l := range n.Lhs {
				id, _ := ast.Unparen(l).(*ast.Ident) // nil for *p or a[i]: no name
				assigned[id] = true
			}
		case *ast.FuncDecl:
			if n.Recv != nil {
				for _, field := range n.Recv.List {
					for _, id := range field.Names {
						v, _ := info.Defs[id].(*types.Var) // nil for _
						params[v] = true
					}
				}
			}
		case *ast.FuncType:
			// Go allows unused receivers, parameters and results.
			for _, fields := range []*ast.FieldList{n.Params, n.Results} {
				if fields == nil {
					continue
				}
				for _, field := range fields.List {
					for _, id := range field.Names {
						v, _ := info.Defs[id].(*types.Var) // nil for _
						params[v] = true
					}
				}
			}
		case *ast.SelectorExpr:
			if x, ok := n.X.(*ast.Ident); ok {
				switch obj := info.Uses[n.Sel].(type) {
				case *types.Func:
					// A generic function cannot be used without its type
					// arguments, so it is left out.
					if sig, ok := obj.Type().(*types.Signature); ok && sig.TypeParams().Len() == 0 {
						selected[x] = x.Name + "." + n.Sel.Name
					}
				case *types.Var, *types.Const:
					selected[x] = x.Name + "." + n.Sel.Name
				case *types.TypeName:
					// A type is used through a nil pointer to it; a generic
					// type would need its type arguments, so it is left out.
					if named, ok := obj.Type().(*types.Named); !ok || named.TypeParams().Len() == 0 {
						selected[x] = "(*" + x.Name + "." + n.Sel.Name + ")(nil)"
					}
				}
			}
		}
		return true
	})
	u := Uses{uses: map[types.Object][]use{}}
	for id, obj := range info.Uses {
		if id.Pos() < file.Pos() || id.Pos() >= file.End() {
			continue
		}
		switch o := obj.(type) {
		case *types.PkgName:
			u.uses[o] = append(u.uses[o], use{id.Pos(), selected[id]})
		case *types.Var:
			if assigned[id] || params[o] || o.IsField() || o.Pkg() == nil || o.Parent() == o.Pkg().Scope() {
				continue
			}
			u.uses[o] = append(u.uses[o], use{id.Pos(), o.Name()})
		}
	}
	return u
}

// Orphans returns expressions that keep used, in order of first use, the
// locals and imports declared outside n whose every use lies in n: removing
// n would leave them unused. ok is false when one is an import used in n
// only through generic functions or types, which no simple expression can
// use.
func (u Uses) Orphans(n ast.Node) (exprs []string, ok bool) {
	type orphan struct {
		expr  string
		first token.Pos
	}
	var found []orphan
	for obj, uses := range u.uses {
		if obj.Pos() >= n.Pos() && obj.Pos() < n.End() {
			continue // declared in n, removed with it
		}
		// uses come in map order: take the first expression in the source,
		// so that a mutant reads the same every run.
		first, expr, exprAt := token.NoPos, "", token.NoPos
		for _, x := range uses {
			if x.pos < n.Pos() || x.pos >= n.End() {
				first = token.NoPos
				break
			}
			if first == token.NoPos || x.pos < first {
				first = x.pos
			}
			if x.expr != "" && (exprAt == token.NoPos || x.pos < exprAt) {
				expr, exprAt = x.expr, x.pos
			}
		}
		if first == token.NoPos {
			continue
		}
		if expr == "" {
			return nil, false
		}
		found = append(found, orphan{expr, first})
	}
	slices.SortFunc(found, func(a, b orphan) int { return int(a.first - b.first) })
	for _, o := range found {
		exprs = append(exprs, o.expr)
	}
	return exprs, true
}
