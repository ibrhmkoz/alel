// Package arid finds the spans of a Go file that no one writes a test for:
// logging, metrics, tracing, a capacity hint, a block or an if that does
// only such things (Google's arid nodes), and the body of func main of a
// main package.
//
// A mutant inside one of these spans changes speed, output or telemetry,
// not what the program computes. Find says where they are. What to do with
// a mutant in one is for the caller.
package arid

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// span is a stretch of source, as byte offsets, and why it is arid.
type span struct {
	from, to int
	why      string
}

// Spans are the arid spans of one file.
type Spans struct {
	spans []span
}

// Why returns the reason of the smallest span that holds the source from
// offset from to offset to, or "" when none does.
func (s Spans) Why(from, to int) string {
	best := -1
	for i, candidate := range s.spans {
		if candidate.from > from || to > candidate.to {
			continue
		}
		// Spans nest as the syntax does, so a span that holds the range and is
		// not the same as the best so far lies inside it. The first of two
		// equal spans wins.
		if best < 0 || candidate.from > s.spans[best].from || candidate.to < s.spans[best].to {
			best = i
		}
	}
	if best < 0 {
		return ""
	}
	return s.spans[best].why
}

// Find returns the arid spans of file. info must hold the Uses and Types of
// file.
func Find(fset *token.FileSet, file *ast.File, info *types.Info) Spans {
	f := &finder{fset: fset, info: info}
	var found []span
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			// A test cannot call main without ending the process. The
			// logic worth testing sits in a function main calls.
			if n.Name.Name == "main" && n.Recv == nil && n.Body != nil && file.Name.Name == "main" {
				found = append(found, span{f.offset(n.Body.Pos()), f.offset(n.Body.End()), "process wiring"})
			}
		case ast.Stmt:
			if why := f.stmt(n); why != "" {
				found = append(found, span{f.offset(n.Pos()), f.offset(n.End()), why})
			}
		case *ast.CallExpr:
			if arg := f.capacityArg(n); arg != nil {
				found = append(found, span{f.offset(arg.Pos()), f.offset(arg.End()), "capacity hint"})
			}
		}
		return true
	})
	return Spans{found}
}

type finder struct {
	fset *token.FileSet
	info *types.Info
}

func (f *finder) offset(p token.Pos) int { return f.fset.Position(p).Offset }

func (f *finder) stmt(s ast.Stmt) string {
	switch s := s.(type) {
	case *ast.ExprStmt:
		if call, ok := s.X.(*ast.CallExpr); ok {
			return f.call(call)
		}
	case *ast.BlockStmt:
		if len(s.List) == 0 {
			return ""
		}
		for _, inner := range s.List {
			if f.stmt(inner) == "" {
				return ""
			}
		}
		return "only arid statements"
	case *ast.IfStmt:
		if f.stmt(s.Body) != "" && (s.Else == nil || f.stmt(s.Else) != "") {
			return "only arid statements"
		}
	case *ast.SwitchStmt:
		return f.cases(s.Body)
	case *ast.TypeSwitchStmt:
		return f.cases(s.Body)
	}
	return ""
}

func (f *finder) cases(body *ast.BlockStmt) string {
	n := 0
	for _, c := range body.List {
		for _, inner := range c.(*ast.CaseClause).Body {
			if f.stmt(inner) == "" {
				return ""
			}
			n++
		}
	}
	if n == 0 {
		return ""
	}
	return "only arid statements"
}

var (
	logMethods    = setOf("Print", "Printf", "Println", "Debug", "Debugf", "Debugw", "Info", "Infof", "Infow", "Warn", "Warnf", "Warnw", "Warning", "Warningf", "Error", "Errorf", "Errorw", "Trace", "Tracef", "Log", "Logf", "LogAttrs", "DebugContext", "InfoContext", "WarnContext", "ErrorContext")
	metricMethods = setOf("Inc", "Dec", "Add", "Sub", "Set", "Observe", "Record", "IncrCounter", "AddSample", "SetGauge", "MeasureSince", "EmitKey")
	traceMethods  = setOf("End", "SetAttributes", "AddEvent", "RecordError", "SetStatus", "SetName", "SetTag", "Finish", "LogFields", "LogKV")
)

func setOf(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

// call returns why a call made for its effect is arid: it logs
// (package log, slog or another logging package, fmt.Print, or a method of
// a type named like a logger; never Fatal or Panic, which stop the
// program), records a metric, or touches a trace.
func (f *finder) call(call *ast.CallExpr) string {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	name := sel.Sel.Name
	// A selector of something that is no name (a call, an index) has no use to
	// look up: x is nil, and the lookup finds no package.
	x, _ := sel.X.(*ast.Ident)
	if pkg, ok := f.info.Uses[x].(*types.PkgName); ok {
		path := pkg.Imported().Path()
		last := path[strings.LastIndex(path, "/")+1:]
		switch {
		case path == "fmt":
			if strings.HasPrefix(name, "Print") || strings.HasPrefix(name, "Fprint") && len(call.Args) > 0 && f.isStdStream(call.Args[0]) {
				return "logging"
			}
		case strings.Contains(last, "log") && logMethods[name]:
			return "logging"
		case strings.Contains(path, "metrics") || strings.Contains(path, "prometheus"):
			return "metrics"
		}
		return ""
	}
	t := f.info.TypeOf(sel.X)
	if t == nil {
		return ""
	}
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return ""
	}
	typeName, path := strings.ToLower(named.Obj().Name()), named.Obj().Pkg().Path()
	last := path[strings.LastIndex(path, "/")+1:]
	switch {
	case logMethods[name] && (strings.Contains(typeName, "logger") || strings.Contains(last, "log")):
		return "logging"
	case metricMethods[name] && (strings.Contains(path, "metric") || strings.Contains(path, "prometheus")):
		return "metrics"
	case traceMethods[name] && (strings.Contains(path, "trace") || strings.Contains(path, "otel") || strings.Contains(typeName, "span")):
		return "tracing"
	}
	return ""
}

func (f *finder) isStdStream(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, _ := sel.X.(*ast.Ident) // nil for a call or an index: no package
	pkg, ok := f.info.Uses[x].(*types.PkgName)
	return ok && pkg.Imported().Path() == "os" && (sel.Sel.Name == "Stdout" || sel.Sel.Name == "Stderr")
}

// capacityArg returns the capacity of make([]T, len, cap) or the size hint
// of make(map[K]V, n): they change speed and memory, not results. A
// channel's buffer size changes behavior and is not one.
func (f *finder) capacityArg(call *ast.CallExpr) ast.Expr {
	id, ok := ast.Unparen(call.Fun).(*ast.Ident)
	if !ok {
		return nil
	}
	if b, ok := f.info.Uses[id].(*types.Builtin); !ok || b.Name() != "make" || len(call.Args) < 2 {
		return nil
	}
	t := f.info.TypeOf(call.Args[0])
	if t == nil {
		return nil
	}
	switch t.Underlying().(type) {
	case *types.Slice:
		if len(call.Args) == 3 {
			return call.Args[2]
		}
	case *types.Map:
		return call.Args[1]
	}
	return nil
}
