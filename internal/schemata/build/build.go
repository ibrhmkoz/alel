// Package build compiles a Go package's test binary with many mutants
// embedded (package schemata), whatever the compiler thinks of them.
//
// Some mutants cannot be embedded in a way that compiles: a name that the
// runtime also declares, a type that a helper cannot take. The compiler
// says which lines. Schema leaves the mutants on those lines out and tries
// again, a few times. When that stops helping it gives up and builds no
// binary, and the caller builds each mutant on its own.
package build

import (
	"context"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/ibrhmkoz/alel/internal/schemata"
	"github.com/ibrhmkoz/alel/pkg/overlay"
)

// maxAttempts is how many builds Schema makes before it gives up.
const maxAttempts = 5

// File is a source file of the package and where its mutants sit in the
// caller's list.
type File struct {
	Name string // the file's path on disk
	Src  []byte
	AST  *ast.File
	// Find has, for each mutant mutant.Find returns for the file, its index in
	// Input.Mutants, or -1 if the caller left it out.
	Find []int
}

// Mutant is what Schema needs to know of one mutant: the id its helpers are
// switched on by, the base name (not the path) and line of the file it is in,
// as the compiler names them, and Skip to
// leave it out of the binary (it may still be in a file that is embedded).
type Mutant struct {
	ID   int
	File string
	Line int
	Skip bool
}

// Input is a package and the mutants to embed in it.
type Input struct {
	Fset    *token.FileSet
	Info    *types.Info
	Package string // the package's name, for the runtime file
	Dir     string // the package's directory
	Work    string // a directory for the files Schema writes
	// OldGo is set for a module that declares a Go version older than 1.21:
	// the generic helpers need a build constraint to be callable.
	OldGo bool
	// Env names the variables the built binary reads. The caller runs it with
	// the same Env's Vars.
	Env     schemata.Env
	Files   []File
	Mutants []Mutant
	// Build builds the test binary of Dir at bin, with the overlay file,
	// and returns the compiler's output. The caller's gate sits inside it.
	Build func(ctx context.Context, dir, bin, overlayFile string) ([]byte, error)
}

// Result is the outcome of Schema.
type Result struct {
	// Bin is the test binary, or "" when no attempt compiled.
	Bin string
	// Embedded says, for each of Input.Mutants, whether it is in Bin.
	Embedded []bool
	// Attempts is how many builds ran.
	Attempts int
	// Output is the compiler's output of the last build, when Bin is "".
	Output []byte
}

// Count is how many of the mutants are in the binary.
func (r Result) Count() int {
	n := 0
	for _, in := range r.Embedded {
		if in {
			n++
		}
	}
	return n
}

// Schema embeds the mutants and builds the binary. It returns an error only
// when a file cannot be written or ctx ends.
func Schema(ctx context.Context, in Input) (Result, error) {
	dropped := map[int]bool{}
	embedded := make([]bool, len(in.Mutants))
	for attempt := 1; ; attempt++ {
		replace := map[string][]byte{}
		for _, f := range in.Files {
			ids := make([]int, len(f.Find))
			for j, k := range f.Find {
				if k >= 0 && !dropped[k] && !in.Mutants[k].Skip {
					ids[j] = in.Mutants[k].ID
				}
			}
			out, embeds := schemata.Embed(in.Fset, f.AST, f.Src, in.Info, ids)
			changed := false
			for j, k := range f.Find {
				if k >= 0 {
					embedded[k] = embeds[j]
					changed = changed || embeds[j]
				}
			}
			if !changed {
				continue
			}
			if in.OldGo {
				out = schemata.WithGo121(out, f.Name)
			}
			replace[f.Name] = out
		}
		replace[filepath.Join(in.Dir, "zz_mutant_runtime.go")] = schemata.Runtime(in.Package, in.Env)
		overlayFile, err := overlay.Write(in.Work, replace)
		if err != nil {
			return Result{}, err
		}
		bin := filepath.Join(in.Work, "schema.test")
		out, err := in.Build(ctx, in.Dir, bin, overlayFile)
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		if err == nil {
			return Result{Bin: bin, Embedded: embedded, Attempts: attempt}, nil
		}
		more := false
		for _, at := range compileErrors(out) {
			for k, m := range in.Mutants {
				if embedded[k] && m.File == at.file && m.Line == at.line && !dropped[k] {
					dropped[k], more = true, true
				}
			}
		}
		if !more || attempt == maxAttempts {
			return Result{Embedded: make([]bool, len(in.Mutants)), Attempts: attempt, Output: out}, nil
		}
	}
}

type position struct {
	file string
	line int
}

var compileError = regexp.MustCompile(`(?m)^(?:.*/)?([^/:\s]+\.go):(\d+):\d+: `)

func compileErrors(out []byte) []position {
	var at []position
	for _, m := range compileError.FindAllSubmatch(out, -1) {
		line, _ := strconv.Atoi(string(m[2]))
		at = append(at, position{string(m[1]), line})
	}
	return at
}
