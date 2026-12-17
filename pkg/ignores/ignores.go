// Package ignores harvests //alel:ignore comments from Go packages with their
// exact mutant operator, AST node and type shape.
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

const directive = "alel:ignore"

// Entry is one ignored mutant found in source code.
type Entry struct {
	File      string          `json:"file"`
	Line      int             `json:"line"`
	Operator  mutant.Operator `json:"operator"`
	Shape     string          `json:"shape"`
	Original  string          `json:"original"`
	Mutated   string          `json:"mutated"`
	Reason    string          `json:"reason"`
	ErrorPath bool            `json:"error_path,omitempty"`
}

// Group collects entries that share the same deterministic shape.
type Group struct {
	Shape   string
	Entries []Entry
}

// Harvest loads the Go packages matching patterns under dir and returns every
// non-equivalent mutant marked with //alel:ignore.
func Harvest(ctx context.Context, dir string, patterns ...string) ([]Entry, error) {
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err //alel:ignore os.Getwd fails only when the working directory is removed
	}
	cfg := &packages.Config{
		Context: ctx,
		Dir:     absDir,
		Mode: packages.NeedName |
			packages.NeedFiles |
			packages.NeedCompiledGoFiles |
			packages.NeedSyntax |
			packages.NeedTypes |
			packages.NeedTypesInfo,
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			return nil, fmt.Errorf("%s: %s", pkg.PkgPath, pkg.Errors[0].Msg)
		}
		for i, file := range pkg.Syntax {
			filename := pkg.CompiledGoFiles[i]
			src, err := os.ReadFile(filename)
			if err != nil {
				return nil, err //alel:ignore packages.Load just read this file
			}
			mutants := mutant.Find(pkg.Fset, file, src, pkg.TypesInfo)
			mutant.MarkIgnored(pkg.Fset, file, src, mutants, directive)
			rel := relativePath(absDir, filename)
			for _, m := range mutants {
				if m.Arid != directive || m.Equivalent != "" {
					continue
				}
				entries = append(entries, Entry{
					File:      rel,
					Line:      m.Pos.Line,
					Operator:  m.Operator,
					Shape:     shapeOf(m, pkg.TypesInfo),
					Original:  m.Original,
					Mutated:   mutant.Readable(m.Mutated),
					Reason:    m.IgnoreReason,
					ErrorPath: m.ErrorPath,
				})
			}
		}
	}
	slices.SortFunc(entries, func(a, b Entry) int {
		return cmp.Or(
			cmp.Compare(a.File, b.File),
			cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Shape, b.Shape),
			cmp.Compare(a.Mutated, b.Mutated),
		)
	})
	return entries, nil
}

// GroupByShape aggregates entries by Shape, largest group first.
func GroupByShape(entries []Entry) []Group {
	byShape := map[string][]Entry{}
	for _, e := range entries {
		byShape[e.Shape] = append(byShape[e.Shape], e)
	}
	groups := make([]Group, 0, len(byShape))
	for shape, list := range byShape {
		groups = append(groups, Group{Shape: shape, Entries: list})
	}
	slices.SortFunc(groups, func(a, b Group) int {
		return cmp.Or(
			cmp.Compare(len(b.Entries), len(a.Entries)),
			cmp.Compare(a.Shape, b.Shape),
		)
	})
	return groups
}

// FormatReport renders grouped ignore shapes and a sample entry per group.
func FormatReport(entries []Entry) string {
	if len(entries) == 0 {
		return "0 ignored mutants\n"
	}
	groups := GroupByShape(entries)
	var b strings.Builder
	fmt.Fprintf(&b, "%d ignored mutants across %d shapes\n", len(entries), len(groups))
	for _, g := range groups {
		sample := g.Entries[0]
		fmt.Fprintf(&b, "\n%3d  %s\n", len(g.Entries), g.Shape)
		fmt.Fprintf(&b, "     e.g. %s:%d  %s -> %s", sample.File, sample.Line, sample.Original, sample.Mutated)
		if sample.Reason != "" {
			fmt.Fprintf(&b, "  (%s)", sample.Reason)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func relativePath(base, path string) string {
	rel, err := filepath.Rel(base, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

func shapeOf(m mutant.Mutant, info *types.Info) string {
	node, to := m.Change()
	switch m.Operator {
	case mutant.ROR, mutant.AOR:
		if bin, ok := node.(*ast.BinaryExpr); ok {
			return fmt.Sprintf("%s %s->%s (%s)", m.Operator, bin.Op, to, typeShape(info.TypeOf(bin.X)))
		}
	case mutant.COR:
		if bin, ok := node.(*ast.BinaryExpr); ok {
			return fmt.Sprintf("COR %s->%s", bin.Op, to)
		}
		return fmt.Sprintf("COR cond->%s", to)
	case mutant.SDL:
		return fmt.Sprintf("SDL %s", m.Node)
	case mutant.ERR:
		return fmt.Sprintf("ERR %s->%s", m.Node, to)
	}
	return fmt.Sprintf("%s %s", m.Operator, m.Node)
}

func typeShape(t types.Type) string {
	switch typ := types.Unalias(t).(type) {
	case *types.Named:
		if pkg := typ.Obj().Pkg(); pkg != nil && pkg.Path() == "time" && typ.Obj().Name() == "Duration" {
			return "time.Duration"
		}
		if basic, ok := typ.Underlying().(*types.Basic); ok && basic.Info()&types.IsInteger != 0 {
			return "named-int"
		}
		return "named"
	case *types.Basic:
		return typ.Name()
	case *types.Slice:
		return "slice"
	case *types.Map:
		return "map"
	case *types.Pointer:
		return "pointer"
	case *types.Interface:
		return "interface"
	case *types.Signature:
		return "func"
	default:
		return typ.String()
	}
}
