package ignores_test

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/ignores"
	"github.com/ibrhmkoz/alel/pkg/mutant"
)

func TestHarvestAndFormat(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/sample\n\ngo 1.27\n",
		"sample.go": `package sample

import "time"

type Kind int
type Label string

func Demo(k Kind, l Label, d time.Duration, n int, s []int, m map[string]int, p *int, a any, fn func(), err error) error {
	if k == 0 { //alel:ignore closed enum
		return nil
	}
	if l == "x" && d > time.Second { //alel:ignore label and duration
		n = n + 1 //alel:ignore
		n += 2 //alel:ignore assign aor
	}
	if s != nil || m != nil || p != nil || a != nil || fn != nil { //alel:ignore nil checks
		_ = n
	}
	if err != nil { //alel:ignore error guard
		return err //alel:ignore error return
	}
	// Unignored code should not appear in Harvest.
	if n > 10 {
		return nil
	}
	return nil
}
`,
		"sub/sub.go": `package sub

func OnlySub(x int) bool {
	return x > 0 //alel:ignore sub ignore
}
`,
	}
	for name, content := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	entries, err := ignores.Harvest(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.IsSortedFunc(entries, func(a, b ignores.Entry) int {
		return cmp.Or(
			cmp.Compare(a.File, b.File),
			cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Shape, b.Shape),
			cmp.Compare(a.Mutated, b.Mutated),
		)
	}) {
		t.Fatal("entries are not sorted deterministically")
	}

	origToShape := map[string]map[string]bool{}
	hasSub := false
	for _, e := range entries {
		if origToShape[e.Original] == nil {
			origToShape[e.Original] = map[string]bool{}
		}
		origToShape[e.Original][e.Shape] = true
		if e.File == "sub/sub.go" {
			hasSub = true
		}
		if e.File == "sample.go" && e.Line >= 22 {
			t.Errorf("unignored line %d appeared in harvest: %+v", e.Line, e)
		}
	}
	if !hasSub {
		t.Error("default patterns did not include sub/sub.go")
	}

	wantPairs := [][2]string{
		{"k == 0", "ROR ==->!= (named-int)"},
		{`l == "x"`, "ROR ==->!= (named)"},
		{"d > time.Second", "ROR >->!= (time.Duration)"},
		{"n + 1", "AOR +->- (int)"},
		{"n += 2", "AOR AssignStmt"},
		{`l == "x" && d > time.Second`, "COR &&->||"},
		{"s != nil || m != nil", "COR ||->&&"},
		{"k == 0", "COR cond->false"},
		{"n = n + 1", "SDL AssignStmt"},
		{"err != nil", "ERR BinaryExpr->=="},
		{"return err", "ERR ReturnStmt->nil"},
		{"s != nil", "ROR !=->== (slice)"},
		{"m != nil", "ROR !=->== (map)"},
		{"p != nil", "ROR !=->== (pointer)"},
		{"a != nil", "ROR !=->== (interface)"},
		{"fn != nil", "ROR !=->== (func)"},
	}
	for _, pair := range wantPairs {
		if !origToShape[pair[0]][pair[1]] {
			t.Errorf("missing (%q, %q); got %v", pair[0], pair[1], origToShape[pair[0]])
		}
	}
	if !slices.ContainsFunc(entries, func(e ignores.Entry) bool { return e.Reason == "closed enum" }) {
		t.Error("missing ignore reason from //alel:ignore comment")
	}
	if !slices.ContainsFunc(entries, func(e ignores.Entry) bool { return e.Reason == "" }) {
		t.Error("expected an entry with empty reason")
	}

	// Explicit pattern limits harvest to that package only.
	subOnly, err := ignores.Harvest(t.Context(), dir, "./sub")
	if err != nil {
		t.Fatal(err)
	}
	if len(subOnly) == 0 {
		t.Fatal("expected entries for ./sub")
	}
	for _, e := range subOnly {
		if e.File != "sub/sub.go" {
			t.Errorf("unexpected file %q in ./sub harvest", e.File)
		}
	}

	// Harvesting a parent package from a subdirectory keeps the absolute path.
	parentEntries, err := ignores.Harvest(t.Context(), filepath.Join(dir, "sub"), "example.com/sample")
	if err != nil {
		t.Fatal(err)
	}
	if len(parentEntries) == 0 || strings.HasPrefix(parentEntries[0].File, "..") {
		t.Errorf("expected non-relative path outside dir, got %+v", parentEntries[:min(1, len(parentEntries))])
	}
}

func TestHarvestErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/bad\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.go"), []byte("package bad\nfunc {\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ignores.Harvest(t.Context(), dir, "./..."); err == nil {
		t.Fatal("expected error on invalid Go syntax")
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ignores.Harvest(ctx, dir, "./..."); err == nil {
		t.Fatal("expected error on cancelled context")
	}
}

func TestGroupByShapeAndFormatReport(t *testing.T) {
	t.Parallel()
	assert.EqualText(t, ignores.FormatReport(nil), "0 ignored mutants\n")

	entries := []ignores.Entry{
		{File: "a.go", Line: 10, Operator: mutant.SDL, Shape: "SDL AssignStmt", Original: "_ = f()", Mutated: "", Reason: "cleanup"},
		{File: "b.go", Line: 20, Operator: mutant.ROR, Shape: "ROR ==->!= (int)", Original: "x == 0", Mutated: "x != 0", Reason: ""},
		{File: "b.go", Line: 25, Operator: mutant.SDL, Shape: "SDL AssignStmt", Original: "_ = g()", Mutated: "", Reason: "cleanup"},
		{File: "c.go", Line: 30, Operator: mutant.COR, Shape: "COR &&->||", Original: "a && b", Mutated: "a || b", Reason: "fast path"},
	}

	groups := ignores.GroupByShape(entries)
	if len(groups) != 3 {
		t.Fatalf("got %d groups, want 3", len(groups))
	}
	if groups[0].Shape != "SDL AssignStmt" || len(groups[0].Entries) != 2 {
		t.Errorf("unexpected top group: %+v", groups[0])
	}
	if groups[1].Shape != "COR &&->||" || groups[2].Shape != "ROR ==->!= (int)" {
		t.Errorf("tie-break order wrong: %q then %q", groups[1].Shape, groups[2].Shape)
	}

	assert.EqualText(t, ignores.FormatReport(entries), `
		4 ignored mutants across 3 shapes

		  2  SDL AssignStmt
		     e.g. a.go:10  _ = f() ->   (cleanup)

		  1  COR &&->||
		     e.g. c.go:30  a && b -> a || b  (fast path)

		  1  ROR ==->!= (int)
		     e.g. b.go:20  x == 0 -> x != 0
	`)
}
