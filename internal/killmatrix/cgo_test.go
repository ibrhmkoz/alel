package killmatrix_test

import (
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/internal/killmatrix"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

// cgo compiles a package into generated files that the loader parses but
// that are not among the package's own GoFiles. They are build output, so
// they are neither mutated nor reported as skipped.
func TestCgoGeneratedFilesAreNotReported(t *testing.T) {
	t.Parallel()
	dir := writeModule(t, map[string]string{
		"go.mod": "module cgomod\n\ngo 1.21\n",
		"c.go": `package cgomod

// static int one(void) { return 1; }
import "C"

func Pos(x int) bool { return x > int(C.one())-1 }
`,
		"c_test.go": `package cgomod
import "testing"
func TestPos(t *testing.T) { if !Pos(5) { t.Fatal() } }
`,
	})
	r := killmatrix.Runner{Workers: 1, BaselineRuns: 1}
	m, err := r.Run(t.Context(), dir, "./...")
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, mu := range m.Mutants {
		files = append(files, mu.File)
	}
	for _, f := range files {
		if !strings.HasSuffix(f, "c.go") {
			t.Errorf("mutant in %s, want only c.go", f)
		}
	}
	assert.EqualText(t, strings.Join(m.Skipped, "\n"), "")
}
