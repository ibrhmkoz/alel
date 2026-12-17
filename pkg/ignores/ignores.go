// Package ignores harvests ignore-directive comments from Go packages and
// groups unique ignore sites by operator, AST node and type shape.
package ignores

import (
	"cmp"
	"context"
	"fmt"
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/ibrhmkoz/alel/pkg/mutant"
)

// Site is one unique ignored mutation site in source code.
type Site struct {
	File      string          `json:"file"`
	Line      int             `json:"line"`
	Column    int             `json:"column"`
	Operator  mutant.Operator `json:"operator"`
	Shape     string          `json:"shape"`
	Original  string          `json:"original"`
	Sample    string          `json:"sample"`
	Mutants   int             `json:"mutants"`
	Reason    string          `json:"reason"`
	ErrorPath bool            `json:"error_path,omitempty"`
}

// Group collects unique ignore sites that share the same deterministic shape.
type Group struct {
	Shape string
	Sites []Site
}

// Report holds harvested ignore sites and formats them by shape.
type Report struct {
	Sites []Site
}

// Groups aggregates sites by Shape, largest group first.
func (r Report) Groups() []Group {
	byShape := map[string][]Site{}
	for _, s := range r.Sites {
		byShape[s.Shape] = append(byShape[s.Shape], s)
	}
	groups := make([]Group, 0, len(byShape))
	for shape, list := range byShape {
		groups = append(groups, Group{Shape: shape, Sites: list})
	}
	slices.SortFunc(groups, func(a, b Group) int {
		return cmp.Or(
			cmp.Compare(len(b.Sites), len(a.Sites)),
			cmp.Compare(a.Shape, b.Shape),
		)
	})
	return groups
}

func (r Report) String() string {
	if len(r.Sites) == 0 {
		return "0 ignored sites\n"
	}
	groups := r.Groups()
	var b strings.Builder
	fmt.Fprintf(&b, "%d ignored sites across %d shapes\n", len(r.Sites), len(groups))
	for _, g := range groups {
		sample := g.Sites[0]
		mutated := firstLine(sample.Sample)
		if mutated == "" {
			mutated = "(deleted)"
		}
		fmt.Fprintf(&b, "\n%3d  %s\n", len(g.Sites), g.Shape)
		fmt.Fprintf(&b, "     e.g. %s:%d  %s -> %s", sample.File, sample.Line, firstLine(sample.Original), mutated)
		if sample.Reason != "" {
			fmt.Fprintf(&b, "  (%s)", sample.Reason)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func firstLine(s string) string {
	line, _, cut := strings.Cut(s, "\n")
	if cut {
		return strings.TrimSpace(line) + " ..."
	}
	return strings.TrimSpace(line)
}

// Harvest loads the Go packages matching patterns under dir and returns every
// unique non-arid, non-equivalent mutation site marked with directive.
func Harvest(ctx context.Context, dir, directive string, patterns ...string) (Report, error) {
	if directive == "" {
		return Report{}, nil
	}
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	absDir, err := filepath.Abs(dir)
	if err != nil { //alel:ignore os.Getwd fails only when the working directory is removed
		return Report{}, err //alel:ignore os.Getwd fails only when the working directory is removed
	}
	cfg := &packages.Config{
		Context: ctx,
		Dir:     absDir,
		Mode: packages.NeedName |
			packages.NeedFiles |
			packages.NeedSyntax |
			packages.NeedTypes |
			packages.NeedTypesInfo,
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return Report{}, err
	}
	type siteKey struct {
		file     string
		offset   int
		operator mutant.Operator
	}
	byKey := map[siteKey]int{}
	var sites []Site
	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			return Report{}, fmt.Errorf("%s: %s", pkg.PkgPath, pkg.Errors[0].Msg)
		}
		for _, file := range pkg.Syntax {
			filename := pkg.Fset.File(file.Pos()).Name()
			if !slices.Contains(pkg.GoFiles, filename) || ast.IsGenerated(file) {
				continue
			}
			src, err := os.ReadFile(filename)
			if err != nil { //alel:ignore packages.Load just read this file
				return Report{}, err //alel:ignore packages.Load just read this file
			}
			found := mutant.Find(pkg.Fset, file, src, pkg.TypesInfo)
			// Filter out already-arid and equivalent mutants before MarkIgnored
			// overwrites Arid with directive.
			eligible := make([]mutant.Mutant, 0, len(found))
			for _, m := range found {
				if m.Arid == "" && m.Equivalent == "" {
					eligible = append(eligible, m)
				}
			}
			mutant.MarkIgnored(pkg.Fset, file, src, eligible, directive)
			rel := relativePath(absDir, filename)
			for _, m := range eligible {
				if m.Arid != directive {
					continue
				}
				key := siteKey{file: rel, offset: m.Pos.Offset, operator: m.Operator}
				if idx, ok := byKey[key]; ok {
					sites[idx].Mutants++
					continue
				}
				byKey[key] = len(sites)
				sites = append(sites, Site{
					File:      rel,
					Line:      m.Pos.Line,
					Column:    m.Pos.Column,
					Operator:  m.Operator,
					Shape:     shapeOf(m, pkg.TypesInfo),
					Original:  m.Original,
					Sample:    mutant.Readable(m.Mutated),
					Mutants:   1,
					Reason:    m.IgnoreReason,
					ErrorPath: m.ErrorPath,
				})
			}
		}
	}
	slices.SortFunc(sites, func(a, b Site) int {
		return cmp.Or(
			cmp.Compare(a.File, b.File),
			cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Column, b.Column),
			cmp.Compare(a.Shape, b.Shape),
		)
	})
	return Report{Sites: sites}, nil
}

func relativePath(base, path string) string {
	rel, err := filepath.Rel(base, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

func shapeOf(m mutant.Mutant, info *types.Info) string {
	node, _ := m.Change()
	switch m.Operator {
	case mutant.ROR, mutant.AOR:
		switch expr := node.(type) {
		case *ast.BinaryExpr:
			return fmt.Sprintf("%s %s (%s)", m.Operator, expr.Op, binaryTypeShape(expr, info))
		case *ast.AssignStmt:
			return fmt.Sprintf("%s %s (%s)", m.Operator, expr.Tok, typeShape(info.TypeOf(expr.Lhs[0])))
		}
	case mutant.COR:
		if bin, ok := node.(*ast.BinaryExpr); ok {
			return fmt.Sprintf("COR %s", bin.Op)
		}
		return "COR if-cond"
	}
	return fmt.Sprintf("%s %s", m.Operator, m.Node)
}

func binaryTypeShape(expr *ast.BinaryExpr, info *types.Info) string {
	t := info.TypeOf(expr.X)
	if t == types.Typ[types.UntypedNil] {
		t = info.TypeOf(expr.Y)
	}
	return typeShape(t)
}

func typeShape(t types.Type) string {
	if t == nil { //alel:ignore go/packages loads typed ASTs so TypeOf is non-nil
		return "unknown"
	}
	switch typ := types.Unalias(t).(type) {
	case *types.Named:
		if pkg := typ.Obj().Pkg(); pkg != nil && pkg.Path() == "time" && typ.Obj().Name() == "Duration" {
			return "time.Duration"
		}
		switch under := typ.Underlying().(type) {
		case *types.Basic:
			if under.Info()&types.IsInteger != 0 {
				return "named-int"
			}
			if under.Info()&types.IsString != 0 {
				return "named-string"
			}
		case *types.Interface:
			return "interface"
		case *types.Slice:
			return "slice"
		case *types.Map:
			return "map"
		}
		return "named"
	case *types.Basic:
		return typ.Name()
	case *types.Slice:
		return "slice"
	case *types.Array:
		return "array"
	case *types.Map:
		return "map"
	case *types.Chan:
		return "chan"
	case *types.Struct:
		return "struct"
	case *types.Pointer:
		return "pointer"
	case *types.Interface:
		return "interface"
	case *types.Signature:
		return "func"
	default:
		return "other"
	}
}
