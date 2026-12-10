// Package mutant finds the mutants of a Go source file. A mutant is a small
// change, such as > to >=, that a good test suite should notice.
//
// Find is exhaustive on purpose. Cheaper strategies are measured against it.
// It does not filter for usefulness.
package mutant

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ibrhmkoz/alel/pkg/arid"
	"github.com/ibrhmkoz/alel/pkg/orphan"
)

type Operator string

const (
	// ROR replaces a relational operator: > becomes <, <=, >=, == or !=.
	ROR Operator = "ROR"
	// COR swaps && and || and replaces an if condition with true or false.
	COR Operator = "COR"
	// AOR replaces an arithmetic operator: - becomes +, *, / or %.
	AOR Operator = "AOR"
	// SDL deletes a statement.
	SDL Operator = "SDL"
	// ERR flips err != nil and returns nil instead of an error.
	ERR Operator = "ERR"
)

type Mutant struct {
	Pos      token.Position
	Operator Operator
	Node     string
	// Original and Mutated are the smallest enclosing expression or
	// statement before and after the change. Mutated is empty for SDL.
	Original string
	Mutated  string
	// Equivalent names the rule proving the mutant cannot change behavior,
	// if one applies. Find keeps it so a kill matrix can catch wrong rules.
	Equivalent string
	// Always is "true" or "false" when a mutated comparison becomes constant
	// for its type. Unsigned x >= 0 is one example. Such a mutant only tests
	// whether both branches run.
	Always string
	// ErrorPath marks mutants in the body of an `if err != nil { ... return }`
	// or turning its condition to false. Only a failing call can kill them.
	// Passing tests kill the other condition mutations. ErrorPath does not
	// mean equivalent: most labeled survivors were missing tests.
	ErrorPath bool
	// Arid names why a mutant sits in untestable code. Reasons include
	// logging, metrics, tracing, capacity hints, and ifs doing only those
	// (Google's arid nodes). It can also hold a MarkIgnored directive. Find
	// keeps arid mutants so the rule can be measured.
	Arid string
	// IgnoreReason is the text after the directive when MarkIgnored set Arid.
	// It is empty when the comment gives none.
	IgnoreReason string
	// Repaired is set when the mutation drops the only use of a local or
	// import, which Go rejects. The mutant keeps it used with _ = x.
	Repaired bool

	start, end int
	text       string
	node       ast.Node
	alt        string
}

// Change returns the syntax node the mutant edits and its replacement.
// The replacement is an operator, true/false for a condition, nil for a
// returned error, or "" for a deleted statement. Package schemata rewrites
// the node from it.
func (m Mutant) Change() (node ast.Node, to string) { return m.node, m.alt }

// Relational returns the relational operators ROR swaps, in mutant order.
func Relational() []token.Token { return slices.Clone(relational) }

func Arithmetic() []token.Token { return slices.Clone(arithmetic) }

// Apply returns a copy of src with the mutant applied. src must be the
// source Find was given.
func (m Mutant) Apply(src []byte) []byte {
	text := Fit(src, m.start, m.text)
	out := make([]byte, 0, len(src)-(m.end-m.start)+len(text))
	out = append(out, src[:m.start]...)
	out = append(out, text...)
	return append(out, src[m.end:]...)
}

// Fit returns text with a space in front if it would run into the word before
// src[from]. Unformatted source can write if(x>0){, and true in place of
// (x>0) must not make iftrue. Only a span's start needs the check. Nothing in
// Go's syntax follows an expression without a separator.
func Fit(src []byte, from int, text string) string {
	if text != "" && from > 0 && word(src[from-1]) && word(text[0]) {
		return " " + text
	}
	return text
}

func word(c byte) bool {
	return c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || c >= utf8.RuneSelf
}

func (m Mutant) String() string {
	mutated := m.Mutated
	if mutated == "" {
		mutated = "(deleted)"
	}
	s := fmt.Sprintf("%s:%d:%d %s %s → %s", filepath.Base(m.Pos.Filename), m.Pos.Line, m.Pos.Column, m.Operator, firstLine(m.Original), firstLine(mutated))
	if m.Equivalent != "" {
		s += " [equivalent: " + m.Equivalent + "]"
	}
	if m.ErrorPath {
		s += " [error path]"
	}
	if m.Always != "" {
		s += " [always " + m.Always + "]"
	}
	if m.Arid != "" {
		s += " [arid: " + m.Arid + "]"
	}
	return s
}

func firstLine(s string) string {
	if line, _, more := strings.Cut(s, "\n"); more {
		return strings.TrimSpace(line) + " …"
	}
	return s
}

// Find returns the mutants of file, ordered by position. src is the file's
// source and info must hold the Types, Defs and Uses of file.
func Find(fset *token.FileSet, file *ast.File, src []byte, info *types.Info) []Mutant {
	f := finder{fset: fset, src: src, info: info}
	f.indexFacts(file)
	f.uses = orphan.Of(file, info)
	ast.Inspect(file, f.visit)
	slices.SortStableFunc(f.found, func(a, b Mutant) int { return a.Pos.Offset - b.Pos.Offset })
	f.markArid(file)
	f.markErrorPaths(file)
	return f.found
}

// markErrorPaths sets ErrorPath on each mutant inside an error path's body
// and on the one turning its condition to false. An if with an else is
// normal flow, not an error path.
func (f *finder) markErrorPaths(file *ast.File) {
	ast.Inspect(file, func(n ast.Node) bool {
		stmt, ok := n.(*ast.IfStmt)
		if !ok || stmt.Else != nil {
			return true
		}
		cond, ok := stmt.Cond.(*ast.BinaryExpr)
		if !ok || cond.Op == token.EQL { //alel:ignore no other operator compares an error with nil
			return true
		}
		checksErr := f.isErr(cond.X) && f.isNil(cond.Y) || f.isNil(cond.X) && f.isErr(cond.Y)
		if !checksErr {
			return true
		}
		returns := false
		for _, s := range stmt.Body.List {
			_, returns = s.(*ast.ReturnStmt)
		}
		if !returns {
			return true
		}
		from, to := f.offset(stmt.Body.Pos()), f.offset(stmt.Body.End())
		for i := range f.found {
			m := &f.found[i]
			inBody := from <= m.start && m.end <= to                    //alel:ignore no mutant ends at the closing brace
			if inBody || m.node == ast.Node(stmt) && m.alt == "false" { //alel:ignore alt is true or false here, so <= is ==
				m.ErrorPath = true
			}
		}
		return true
	})
}

func (f *finder) markArid(file *ast.File) {
	spans := arid.Find(f.fset, file, f.info)
	for i := range f.found {
		m := &f.found[i]
		m.Arid = spans.Why(m.start, m.end)
	}
}

// MarkIgnored tags each mutant whose line carries a comment holding directive.
// The mutants must be as Find returned them for file and src.
// Arid becomes directive and IgnoreReason the text after it, replacing any
// Arid tag Find gave. A comment alone on its line marks the line after it.
// An empty directive marks nothing.
func MarkIgnored(fset *token.FileSet, file *ast.File, src []byte, mutants []Mutant, directive string) {
	if directive == "" {
		return
	}
	ignored := map[int]string{}
	for _, g := range file.Comments {
		for _, c := range g.List {
			_, text, found := strings.Cut(c.Text, directive)
			if !found {
				continue
			}
			pos, end := fset.Position(c.Pos()), fset.Position(c.End())
			line := pos.Line
			// A comment alone on its lines marks the line after it. A block
			// comment with code after it on the same line marks that line.
			before := string(src[pos.Offset-pos.Column+1 : pos.Offset])
			after, _, _ := strings.Cut(string(src[end.Offset:]), "\n")
			if strings.TrimSpace(before) == "" && strings.TrimSpace(after) == "" {
				line = end.Line + 1
			}
			// Reasons print on one line. Collapse block comment line breaks.
			ignored[line] = strings.Join(strings.Fields(strings.TrimSuffix(text, "*/")), " ")
		}
	}
	for i := range mutants {
		m := &mutants[i]
		if reason, ok := ignored[m.Pos.Line]; ok {
			m.Arid = directive
			m.IgnoreReason = reason
		}
	}
}

type finder struct {
	fset  *token.FileSet
	src   []byte
	info  *types.Info
	found []Mutant
	// uses holds where each local variable and import is used. A mutant
	// that removes the last use can then keep it.
	uses    orphan.Uses
	parents map[ast.Expr]*ast.BinaryExpr
	// indices holds the index variables of range loops over a slice, array,
	// string or integer. Nothing else writes to them, which keeps them
	// non-negative.
	indices map[types.Object]bool
}

func (f *finder) indexFacts(file *ast.File) {
	f.parents = map[ast.Expr]*ast.BinaryExpr{}
	f.indices = map[types.Object]bool{}
	// keys are the keys of loops ranging over indices. Only a key the loop
	// declares is in Defs. for i = range sets a variable declared elsewhere.
	keys := map[ast.Expr]bool{}
	written := map[types.Object]bool{}
	// write notes that e may change, if it names a variable declared
	// elsewhere. A name declared here is in Defs, not Uses. For *p or a[i]
	// the nil key matches no variable.
	write := func(e ast.Expr) {
		id, _ := ast.Unparen(e).(*ast.Ident)
		written[f.info.Uses[id]] = true
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BinaryExpr:
			f.parents[n.X], f.parents[n.Y] = n, n
		case *ast.RangeStmt:
			if f.indexes(n.X) {
				keys[n.Key] = true
			}
			// for i = range and for _, i = range set i. for i := range
			// declares it. A key set from indices stays >= 0. The rule stays
			// simple: any range that sets i may make it negative.
			write(n.Key)
			write(n.Value)
		case *ast.Ident:
			// for _ = range records _ with no object.
			if obj := f.info.Defs[n]; obj != nil && keys[n] {
				f.indices[obj] = true
			}
		case *ast.IncDecStmt:
			write(n.X)
		case *ast.UnaryExpr:
			// &i lets a write through the pointer go unseen.
			if n.Op == token.AND {
				write(n.X)
			}
		case *ast.AssignStmt:
			for _, l := range n.Lhs {
				write(l)
			}
		case *ast.SelectorExpr:
			// i.dec() with func (i *idx) dec() is (&i).dec(), which can write i.
			if fn, ok := f.info.Uses[n.Sel].(*types.Func); ok {
				if recv := fn.Signature().Recv(); recv != nil {
					if _, ptr := recv.Type().(*types.Pointer); ptr {
						write(n.X)
					}
				}
			}
		}
		return true
	})
	for obj := range written {
		delete(f.indices, obj)
	}
}

func (f *finder) repair(n ast.Node, typ, text string) (string, bool) {
	exprs, ok := f.uses.Orphans(n)
	if !ok || len(exprs) == 0 {
		return text, false
	}
	return "func() " + typ + " { " + blank(exprs) + "; return " + text + " }()", true
}

func blank(exprs []string) string {
	return strings.Repeat("_, ", len(exprs)-1) + "_ = " + strings.Join(exprs, ", ")
}

var repaired = regexp.MustCompile(`func\(\) (?:bool|error) \{ _(?:, _)* = [^;]*; return (true|false|nil) \}\(\)`)

// Readable strips variable-keeping closures from mutated so reports show
// what a human reads (such as `if false`) rather than the compiler closure.
func Readable(mutated string) string { return repaired.ReplaceAllString(mutated, "$1") }

var (
	relational = []token.Token{token.LSS, token.LEQ, token.GTR, token.GEQ, token.EQL, token.NEQ}
	arithmetic = []token.Token{token.ADD, token.SUB, token.MUL, token.QUO, token.REM}
	errorType  = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
)

func (f *finder) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.IfStmt:
		for _, lit := range []string{"true", "false"} {
			text, repaired := f.repair(n.Cond, "bool", lit)
			m := f.add(COR, n, n.Cond, n.Cond.Pos(), n.Cond.End(), text)
			m.Repaired, m.alt = repaired, lit
		}
	case *ast.BinaryExpr:
		f.binary(n)
	case *ast.AssignStmt:
		f.assign(n)
	case *ast.ReturnStmt:
		if len(n.Results) == 0 {
			break
		}
		last := n.Results[len(n.Results)-1]
		if tv := f.info.Types[last]; !tv.IsNil() && implementsError(tv.Type) {
			text, repaired := f.repair(last, "error", "nil")
			m := f.add(ERR, n, n, last.Pos(), last.End(), text)
			m.Repaired, m.alt = repaired, "nil"
		}
	// Delete statements only from statement lists. Deleting a for post or
	// select receive breaks the syntax.
	case *ast.BlockStmt:
		f.deleteEach(n.List)
	case *ast.CaseClause:
		f.deleteEach(n.Body)
	case *ast.CommClause:
		f.deleteEach(n.Body)
	}
	return true
}

func (f *finder) binary(n *ast.BinaryExpr) {
	switch {
	case n.Op == token.LAND:
		f.swap(COR, n, token.LOR)
	case n.Op == token.LOR:
		f.swap(COR, n, token.LAND)
	case (n.Op == token.EQL || n.Op == token.NEQ) && (f.isErr(n.X) && f.isNil(n.Y) || f.isNil(n.X) && f.isErr(n.Y)):
		f.swap(ERR, n, Negate(n.Op))
	case n.Op == token.EQL || n.Op == token.NEQ:
		if !f.ordered(n.X) {
			f.swap(ROR, n, Negate(n.Op))
			break
		}
		f.replaceOp(ROR, n, relational)
	case slices.Contains(relational, n.Op):
		f.replaceOp(ROR, n, relational)
	case slices.Contains(arithmetic, n.Op):
		if f.isDurationLiteral(n) {
			break
		}
		if ops := f.arithmeticFor(n); ops != nil {
			f.replaceOp(AOR, n, ops)
		}
	}
}

// swap records the mutant that puts alt in place of n's operator.
// An operator of the same precedence replaces the token alone.
// Another precedence rewrites the node whole, with parentheses where needed.
func (f *finder) swap(o Operator, n *ast.BinaryExpr, alt token.Token) *Mutant {
	if alt.Precedence() == n.Op.Precedence() {
		return f.add(o, n, n, n.OpPos, n.OpPos+token.Pos(len(n.Op.String())), alt.String())
	}
	// Swapping the first && of a && b && c would give a || b && c.
	// That reads as a || (b && c), a different tree.
	x, y := f.source(n.X), f.source(n.Y)
	if b, ok := n.X.(*ast.BinaryExpr); ok && b.Op.Precedence() < alt.Precedence() {
		x = "(" + x + ")"
	}
	if b, ok := n.Y.(*ast.BinaryExpr); ok && b.Op.Precedence() <= alt.Precedence() {
		y = "(" + y + ")"
	}
	// Keep original whitespace between operands so no line moves.
	before := string(f.src[f.offset(n.X.End()):f.offset(n.OpPos)])
	after := string(f.src[f.offset(n.OpPos)+len(n.Op.String()) : f.offset(n.Y.Pos())])
	text := x + before + alt.String() + after + y
	if p, ok := f.parents[n]; ok && (p.X == n && alt.Precedence() < p.Op.Precedence() || p.Y == n && alt.Precedence() <= p.Op.Precedence()) {
		text = "(" + text + ")"
	}
	m := f.add(o, n, n, n.Pos(), n.End(), text)
	m.Pos, m.alt = f.fset.Position(n.OpPos), alt.String()
	return m
}

func (f *finder) source(n ast.Node) string { return string(f.src[f.offset(n.Pos()):f.offset(n.End())]) }

func (f *finder) assign(n *ast.AssignStmt) {
	op, ok := assignOps[n.Tok]
	if !ok {
		return
	}
	ops := f.arithmeticFor(n.Lhs[0])
	for _, alt := range ops {
		if alt != op {
			f.add(AOR, n, n, n.TokPos, n.TokPos+token.Pos(len(n.Tok.String())), alt.String()+"=")
		}
	}
}

var assignOps = map[token.Token]token.Token{
	token.ADD_ASSIGN: token.ADD,
	token.SUB_ASSIGN: token.SUB,
	token.MUL_ASSIGN: token.MUL,
	token.QUO_ASSIGN: token.QUO,
	token.REM_ASSIGN: token.REM,
}

// arithmeticFor returns the operators that keep an expression of e's type
// compiling. Strings get none, and floats get no %.
func (f *finder) arithmeticFor(e ast.Expr) []token.Token {
	b, ok := f.basic(e)
	switch {
	case !ok || b.Info()&types.IsNumeric == 0:
		return nil
	case b.Info()&types.IsInteger == 0:
		return arithmetic[:4]
	default:
		return arithmetic
	}
}

func (f *finder) replaceOp(o Operator, n *ast.BinaryExpr, alts []token.Token) {
	for _, alt := range alts {
		if alt != n.Op {
			m := f.swap(o, n, alt)
			if o == ROR {
				m.Equivalent = f.equivalent(n, n.Op, alt)
				m.Always = f.always(n, alt)
			}
		}
	}
}

func (f *finder) equivalent(n *ast.BinaryExpr, op, alt token.Token) string {
	var x, min ast.Expr
	switch {
	case f.isSmallest(n.Y):
		x, min = n.X, n.Y
	case f.isSmallest(n.X):
		x, min, op, alt = n.Y, n.X, mirror(op), mirror(alt)
	default:
		return ""
	}
	if !f.atLeast(x, min) {
		return ""
	}
	// x >= min always. Then x != min is x > min and x == min is x <= min.
	switch [2]token.Token{op, alt} {
	case [2]token.Token{token.NEQ, token.GTR}, [2]token.Token{token.GTR, token.NEQ},
		[2]token.Token{token.EQL, token.LEQ}, [2]token.Token{token.LEQ, token.EQL}:
		return "smallest value compared"
	}
	return ""
}

// always returns "true" or "false" when comparing x with min is constant.
// With x >= min, x >= min is always true and x < min is always false.
func (f *finder) always(n *ast.BinaryExpr, alt token.Token) string {
	var x, min ast.Expr
	switch {
	case f.isSmallest(n.Y):
		x, min = n.X, n.Y
	case f.isSmallest(n.X):
		x, min, alt = n.Y, n.X, mirror(alt)
	default:
		return ""
	}
	if !f.atLeast(x, min) {
		return ""
	}
	switch alt {
	case token.GEQ:
		return "true"
	case token.LSS:
		return "false"
	}
	return ""
}

func (f *finder) isSmallest(e ast.Expr) bool {
	v := f.info.Types[e].Value
	switch {
	case v == nil:
		return false
	case v.Kind() == constant.String:
		return constant.StringVal(v) == ""
	case v.Kind() == constant.Int || v.Kind() == constant.Float:
		return constant.Sign(v) == 0
	}
	return false
}

// atLeast reports whether x can never be below min, a constant 0 or "".
func (f *finder) atLeast(x, min ast.Expr) bool {
	if f.info.Types[min].Value.Kind() == constant.String {
		return f.isString(x)
	}
	return f.nonnegative(x)
}

func (f *finder) nonnegative(e ast.Expr) bool {
	if v := f.info.Types[e].Value; v != nil {
		return constant.Sign(v) >= 0
	}
	if b, ok := f.basic(e); ok && b.Info()&types.IsUnsigned != 0 {
		return true
	}
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		return f.indices[f.info.Uses[e]]
	case *ast.BinaryExpr:
		// The sign bit of x & y is set only when both operands have it.
		// For mask >= 0, flags&mask != 0 equals flags&mask > 0.
		return e.Op == token.AND && (f.nonnegative(e.X) || f.nonnegative(e.Y))
	case *ast.CallExpr:
		id, _ := ast.Unparen(e.Fun).(*ast.Ident)
		b, ok := f.info.Uses[id].(*types.Builtin)
		return ok && (b.Name() == "len" || b.Name() == "cap")
	}
	return false
}

// indexes reports whether ranging over x yields indices from 0 up. That holds
// for a slice, an array or a pointer to one, a string, or an integer.
// A map's keys, a channel's values and an iterator's can be anything.
func (f *finder) indexes(x ast.Expr) bool {
	t := f.info.TypeOf(x)
	if t == nil {
		return false
	}
	if p, ok := t.Underlying().(*types.Pointer); ok {
		t = p.Elem()
	}
	// Of the basic types, only strings and integers can be ranged over.
	switch t.Underlying().(type) {
	case *types.Slice, *types.Array, *types.Basic:
		return true
	}
	return false
}

func mirror(op token.Token) token.Token {
	switch op {
	case token.LSS:
		return token.GTR
	case token.LEQ:
		return token.GEQ
	case token.GTR:
		return token.LSS
	case token.GEQ:
		return token.LEQ
	}
	return op
}

// deleteEach skips :=. Deleting it leaves the names it declares undefined.
func (f *finder) deleteEach(list []ast.Stmt) {
	for _, s := range list {
		switch s := s.(type) {
		case *ast.ExprStmt, *ast.IncDecStmt:
			f.delete(s)
		case *ast.AssignStmt:
			if s.Tok != token.DEFINE {
				f.delete(s)
			}
		}
	}
}

func (f *finder) delete(s ast.Stmt) {
	if f.blankAndSafe(s) {
		f.add(SDL, s, s, s.Pos(), s.End(), "").Equivalent = "blank assignment that cannot panic"
		return
	}
	if exprs, ok := f.uses.Orphans(s); ok && len(exprs) > 0 {
		m := f.add(SDL, s, s, s.Pos(), s.End(), blank(exprs))
		m.Repaired, m.alt = true, ""
		return
	}
	f.add(SDL, s, s, s.Pos(), s.End(), "")
}

// add records a mutant that replaces [from, to) with text and returns it
// for the caller to annotate. ctx is the node shown as Original.
func (f *finder) add(o Operator, node ast.Node, ctx ast.Node, from, to token.Pos, text string) *Mutant {
	start, end := f.offset(from), f.offset(to)
	cs, ce := f.offset(ctx.Pos()), f.offset(ctx.End())
	original := string(f.src[cs:ce])
	mutated := original[:start-cs] + text + original[end-cs:]
	f.found = append(f.found, Mutant{
		Pos:      f.fset.Position(from),
		Operator: o,
		Node:     fmt.Sprintf("%T", node)[len("*ast."):],
		Original: original,
		Mutated:  mutated,
		start:    start,
		end:      end,
		text:     text,
		node:     node,
		alt:      text,
	})
	return &f.found[len(f.found)-1]
}

// blankAndSafe reports whether s assigns only to _ from expressions that
// neither call nor can panic. Those are names, literals, and arrays indexed
// by a constant, whose bound the compiler checks. Deleting it changes nothing.
func (f *finder) blankAndSafe(s ast.Stmt) bool {
	a, ok := s.(*ast.AssignStmt)
	if !ok || a.Tok != token.ASSIGN {
		return false
	}
	for _, l := range a.Lhs {
		if id, ok := l.(*ast.Ident); !ok || id.Name != "_" {
			return false
		}
	}
	for _, r := range a.Rhs {
		if !f.safe(r) {
			return false
		}
	}
	return true
}

func (f *finder) safe(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident, *ast.BasicLit:
		return true
	case *ast.IndexExpr:
		t := f.info.TypeOf(e.X)
		if t == nil {
			return false
		}
		_, array := t.Underlying().(*types.Array)
		return array && f.info.Types[e.Index].Value != nil && f.safe(e.X)
	}
	return false
}

func (f *finder) offset(p token.Pos) int { return f.fset.Position(p).Offset }

func (f *finder) basic(e ast.Expr) (*types.Basic, bool) {
	t := f.info.TypeOf(e)
	if t == nil {
		return nil, false
	}
	b, ok := t.Underlying().(*types.Basic)
	return b, ok
}

func (f *finder) ordered(e ast.Expr) bool {
	b, ok := f.basic(e)
	return ok && b.Info()&types.IsOrdered != 0
}

func (f *finder) isString(e ast.Expr) bool {
	b, ok := f.basic(e)
	return ok && b.Info()&types.IsString != 0
}

func (f *finder) isNil(e ast.Expr) bool { return f.info.Types[e].IsNil() }

func (f *finder) isErr(e ast.Expr) bool {
	t := f.info.TypeOf(e)
	return t != nil && types.IsInterface(t) && implementsError(t)
}

func implementsError(t types.Type) bool { return t != nil && types.Implements(t, errorType) }

// Negate returns != for == and == for anything else.
func Negate(op token.Token) token.Token {
	if op == token.EQL {
		return token.NEQ
	}
	return token.EQL
}

// isDurationLiteral reports whether n writes a duration literal such as
// 5 * time.Second. Swapping * to +, - or / mixes raw nanoseconds with units.
func (f *finder) isDurationLiteral(n *ast.BinaryExpr) bool {
	if n.Op != token.MUL {
		return false
	}
	return (isNumLit(n.X) && f.isTimeUnit(n.Y)) || (isNumLit(n.Y) && f.isTimeUnit(n.X))
}

func isNumLit(e ast.Expr) bool {
	e = ast.Unparen(e)
	if u, ok := e.(*ast.UnaryExpr); ok && (u.Op == token.SUB || u.Op == token.ADD) {
		e = ast.Unparen(u.X)
	}
	lit, ok := e.(*ast.BasicLit)
	return ok && lit.Kind == token.INT
}

func (f *finder) isTimeUnit(e ast.Expr) bool {
	var id *ast.Ident
	switch e := ast.Unparen(e).(type) {
	case *ast.SelectorExpr:
		id = e.Sel
	case *ast.Ident:
		id = e
	default:
		return false
	}
	cnst, ok := f.info.Uses[id].(*types.Const)
	if !ok {
		return false
	}
	if cnst.Pkg() == nil || cnst.Pkg().Path() != "time" {
		return false
	}
	named, ok := types.Unalias(cnst.Type()).(*types.Named)
	return ok && named.Obj().Name() == "Duration"
}
