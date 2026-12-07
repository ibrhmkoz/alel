package mutate_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/mutate"
)

func TestCgoGeneratedFilesAreNotReported(t *testing.T) {
	// cgo output is in the loaded files, not in GoFiles. Plain .go files are
	// still mutated.
	t.Parallel()
	if out, err := exec.Command("go", "env", "CGO_ENABLED").Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("cgo disabled")
	}
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip("no C compiler")
	}
	dir := writeModule(t, map[string]string{
		"go.mod": "module cgomod\n\ngo 1.21\n",
		"c.go": `package cgomod

// static int one(void) { return 1; }
import "C"

func One() int { return int(C.one()) }
`,
		"pure.go": `package cgomod

func Pos(x int) bool { return x > 0 }
`,
		"pure_test.go": `package cgomod
import "testing"
func TestPos(t *testing.T) { if !Pos(5) || One() != 1 { t.Fatal() } }
`,
	})
	r := mutate.Runner{Workers: 1, BaselineRuns: 1}
	m, err := r.Run(t.Context(), dir, "./...")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Mutants) == 0 {
		t.Fatal("no mutants: plain .go file next to cgo file was dropped")
	}
	for _, mu := range m.Mutants {
		if !strings.HasSuffix(mu.File, "pure.go") {
			t.Errorf("mutant in %s, want only pure.go", mu.File)
		}
	}
	assert.EqualText(t, strings.Join(m.Skipped, "\n"), "")
}
