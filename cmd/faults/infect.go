package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/tools/go/packages"

	"github.com/ibrhmkoz/alel/pkg/gotest"
	"github.com/ibrhmkoz/alel/pkg/matrix"
	"github.com/ibrhmkoz/alel/pkg/mutant"
	"github.com/ibrhmkoz/alel/pkg/schemata"
)

// schemaEnv is the zero Env: faults needs no names of its own.
var schemaEnv schemata.Env

// infections returns two counts for each mutant of the package in dir. They
// are how many top-level tests of the old suite reach its site and how many
// infect it. Counts are keyed by mutantKey. A schema binary runs once per test with the
// reach file set.
func infections(ctx context.Context, dir string, revealing []string) (map[string][2]int, error) {
	// go's -overlay matches absolute paths only.
	dir, err := filepath.Abs(dir)
	if err != nil { //alel:ignore Abs fails only without a working directory
		return nil, err //alel:ignore Abs fails only without a working directory
	}
	cfg := &packages.Config{Context: ctx, Dir: dir, Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo}
	pkgs, err := packages.Load(cfg, ".")
	if err != nil { //alel:ignore a bad package shows as no package below
		return nil, err //alel:ignore go list failing outright
	}
	if len(pkgs) != 1 || len(pkgs[0].Syntax) == 0 {
		return nil, fmt.Errorf("%s: %d packages", dir, len(pkgs))
	}
	p := pkgs[0]
	tmp, err := os.MkdirTemp("", "faults-infect")
	if err != nil { //alel:ignore the OS refusing a temp dir
		return nil, err //alel:ignore the OS refusing a temp dir
	}
	defer func() { _ = os.RemoveAll(tmp) }() //alel:ignore a leaked temp dir changes no count
	keys := map[int]string{}
	counts := map[string][2]int{}
	var files [][2]string // name, embedded source path
	srcs := map[string][]byte{}
	id := 1
	for i, f := range p.Syntax {
		name := p.CompiledGoFiles[i]
		src, _ := os.ReadFile(name)
		ms := mutant.Find(p.Fset, f, src, p.TypesInfo)
		ids := make([]int, len(ms))
		for k := range ms {
			ids[k] = id
			id++
		}
		emb, embedded := schemata.Embed(p.Fset, f, src, p.TypesInfo, ids)
		for k, m := range ms {
			if embedded[k] { //alel:ignore a site Embed skips adds only a zero count
				key := mutantKey(filepath.Base(name), m.Pos.Line, m.Pos.Column, string(m.Operator), m.Original, m.Mutated)
				keys[ids[k]] = key
				counts[key] = [2]int{}
			}
		}
		srcs[name] = emb
		files = append(files, [2]string{name, filepath.Join(tmp, filepath.Base(name))})
	}
	bin := filepath.Join(tmp, "p.test")
	build := func(go121 bool) error {
		replace := map[string]string{}
		for _, f := range files {
			src := srcs[f[0]]
			if go121 { //alel:ignore the shim matters only for modules older than the toolchain
				src = schemata.WithGo121(src, f[0]) //alel:ignore the shim matters only for modules older than the toolchain
			}
			if err := os.WriteFile(f[1], src, 0o600); err != nil {
				return err //alel:ignore the OS refusing a temp file
			}
			replace[f[0]] = f[1]
		}
		rt := filepath.Join(tmp, "zz_mutant_runtime.go")
		if err := os.WriteFile(rt, schemata.Runtime(p.Name, schemaEnv), 0o600); err != nil { //alel:ignore the OS refusing a temp file
			return err //alel:ignore the OS refusing a temp file
		}
		replace[filepath.Join(dir, "zz_mutant_runtime.go")] = rt
		ov, _ := json.Marshal(map[string]any{"Replace": replace})
		ovPath := filepath.Join(tmp, "overlay.json")
		if err := os.WriteFile(ovPath, ov, 0o600); err != nil {
			return err //alel:ignore the OS refusing a temp file
		}
		if out, err := gotest.Build(ctx, dir, bin, ovPath); err != nil { //alel:ignore a failed build fails the -test.list run after it
			return fmt.Errorf("%w: %s", err, out) //alel:ignore a failed build fails the -test.list run after it
		}
		return nil
	}
	if err := build(true); err != nil { //alel:ignore only a module that the shim breaks falls back
		if err := build(false); err != nil { //alel:ignore a failed build fails the -test.list run after it
			return nil, err
		}
	}
	list, err := gotest.List(ctx, dir, bin)
	if err != nil { //alel:ignore a binary that built lists its tests
		return nil, err //alel:ignore a binary that built lists its tests
	}
	for _, test := range list {
		run, skip := oldSuite(test, revealing)
		if !runnable(test) || !run {
			continue
		}
		reach := filepath.Join(tmp, "reach")
		_ = os.Remove(reach)
		gotest.Run(ctx, bin, gotest.Options{Dir: dir, Tests: []string{test}, Skip: skip, Limit: 2 * time.Minute, Env: schemaEnv.Vars(0, reach)}) //alel:ignore the limit only stops a test that hangs
		data, _ := os.ReadFile(reach)
		s := bufio.NewScanner(bytes.NewReader(data))
		for s.Scan() {
			n, err := strconv.Atoi(s.Text())
			if err != nil { //alel:ignore a non-number line parses as 0, no id
				continue
			}
			i := 0
			if n < 0 {
				n, i = -n, 1
			}
			// Every id the binary writes is in keys. ok guards a stale file.
			if key, ok := keys[n]; ok { //alel:ignore every id written is in keys
				c := counts[key]
				c[i]++
				counts[key] = c
			}
		}
	}
	return counts, nil
}

// runnable skips the benchmarks and the "ok" line that -test.list also prints.
func runnable(name string) bool {
	return strings.HasPrefix(name, "Test") || strings.HasPrefix(name, "Example") || strings.HasPrefix(name, "Fuzz")
}

// oldSuite says how to run top-level test top as part of the old suite. A
// revealing top does not run. Else -test.skip leaves out its revealing
// subtests. Their siblings stay, since coupling counts at the subtest level.
// A deeper revealing subtest skips the whole first-level subtest holding it.
func oldSuite(top string, revealing []string) (run bool, skip string) {
	var subs []string
	for _, t := range revealing {
		first, rest, nested := strings.Cut(t, "/")
		if first != top {
			continue
		}
		if !nested {
			return false, ""
		}
		sub, _, _ := strings.Cut(rest, "/")
		if q := "^" + regexp.QuoteMeta(sub) + "$"; !slices.Contains(subs, q) {
			subs = append(subs, q)
		}
	}
	if len(subs) == 0 {
		return true, ""
	}
	return true, "^" + regexp.QuoteMeta(top) + "$/" + strings.Join(subs, "|")
}

func countOf(counts map[string][2]int, mu matrix.Mutant) [2]int {
	if c, ok := counts[mutantKey(mu.File, mu.Line, mu.Col, mu.Operator, mu.Original, mu.Mutated)]; ok {
		return c
	}
	return [2]int{-1, -1}
}

func mutantKey(file string, line, col int, op, original, mutated string) string {
	return fmt.Sprintf("%s:%d:%d %s %q→%q", file, line, col, op, original, mutated)
}

type detail struct {
	Repo       string `json:"repo"`
	Commit     string `json:"commit"`
	Pkg        string `json:"pkg"`
	File       string `json:"file"`
	Line       int    `json:"line"`
	Col        int    `json:"col"`
	Operator   string `json:"operator"`
	Original   string `json:"original"`
	Mutated    string `json:"mutated"`
	Equivalent string `json:"equivalent"`
	Arid       string `json:"arid"`
	Killable   bool   `json:"killable"`
	Coupled    bool   `json:"coupled"`
	OnFix      bool   `json:"on_fix"`
	Reached    int    `json:"reached"`  // old tests reaching the site, -1 unknown
	Infected   int    `json:"infected"` // old tests infecting the mutant, -1 unknown
}
