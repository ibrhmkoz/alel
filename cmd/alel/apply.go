package main

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/ibrhmkoz/alel/internal/alel"
	"github.com/ibrhmkoz/alel/internal/mutant"
)

// apply writes one mutant of target, "file:line" or "file:line:n" for the
// nth (from 1) candidate on the line, into the file under dir, and returns
// what it did and the command that undoes it. Candidates are the line's
// mutants in position order, equivalent ones left out. A file with
// uncommitted changes is refused unless force is set, since the undo
// would lose them; a forced one is backed up first. A mutant that does
// not compile is not left in the tree.
func apply(ctx context.Context, dir, target string, force bool) (string, error) {
	file, line, n, err := parseTarget(target)
	if err != nil {
		return "", err
	}
	// Rel fails for a relative file, which is already what we want.
	if rel, err := filepath.Rel(dir, file); err == nil {
		file = rel
	}
	abs := filepath.Join(dir, file)
	pkg, f, err := load(ctx, dir, file)
	if err != nil {
		return "", err
	}
	src, err := os.ReadFile(abs)
	if err != nil { //alel:ignore load found the file a moment ago
		return "", err //alel:ignore as above
	}
	found := mutant.Find(pkg.Fset, f, src, pkg.TypesInfo)
	mutant.MarkIgnored(pkg.Fset, f, src, found, alel.IgnoreDirective)
	var cands []mutant.Mutant
	for _, m := range found {
		if m.Pos.Line == line && m.Equivalent == "" {
			cands = append(cands, m)
		}
	}
	switch {
	case len(cands) == 0:
		return "", fmt.Errorf("no mutant on %s:%d", file, line)
	case n > len(cands):
		return "", fmt.Errorf("%s:%d has %d mutants, not %d", file, line, len(cands), n)
	}
	m := cands[n-1]

	status, err := git(ctx, dir, "status", "--porcelain", "--ignored", "--", file)
	if err != nil {
		return "", err
	}
	undo := fmt.Sprintf("git -C %s checkout -- %s", shellQuote(dir), shellQuote(file))
	backup := ""
	if len(status) > 0 {
		if !force {
			return "", fmt.Errorf("%s has uncommitted changes; commit or stash them, or add -force", file)
		}
		b, err := os.CreateTemp("", "alel-"+filepath.Base(file)+".*.orig")
		if err != nil { //alel:ignore
			return "", err //alel:ignore
		}
		backup = b.Name()
		_, werr := b.Write(src)
		if err := errors.Join(werr, b.Close()); err != nil { //alel:ignore
			_ = os.Remove(backup) //alel:ignore
			return "", err        //alel:ignore
		}
		undo = fmt.Sprintf("cp %s %s", shellQuote(backup), shellQuote(abs))
	}

	if err := os.WriteFile(abs, m.Apply(src), 0o644); err != nil { //alel:ignore the file was just read
		return "", err //alel:ignore
	}
	build := exec.CommandContext(ctx, "go", "build", "-o", os.DevNull, "./"+filepath.ToSlash(filepath.Dir(file)))
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		_ = os.WriteFile(abs, src, 0o644)
		if backup != "" {
			_ = os.Remove(backup)
		}
		return "", fmt.Errorf("%s does not compile:\n%s", m, strings.TrimSpace(string(out)))
	}
	return fmt.Sprintf("applied %s (%d of %d on the line)\nundo: %s\n", m, n, len(cands), undo), nil
}

func parseTarget(target string) (file string, line, n int, err error) {
	bad := fmt.Errorf("want file:line[:n], got %q", target)
	parts := strings.Split(target, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return "", 0, 0, bad
	}
	line, err = strconv.Atoi(parts[1])
	if parts[0] == "" || err != nil || line < 1 {
		return "", 0, 0, bad
	}
	n = 1
	if len(parts) == 3 {
		if n, err = strconv.Atoi(parts[2]); err != nil || n < 1 {
			return "", 0, 0, bad
		}
	}
	return parts[0], line, n, nil
}

func load(ctx context.Context, dir, file string) (*packages.Package, *ast.File, error) {
	abs := filepath.Join(dir, file)
	cfg := &packages.Config{
		Context: ctx,
		Dir:     dir,
		Mode:    packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
	}
	pkgs, err := packages.Load(cfg, "./"+filepath.ToSlash(filepath.Dir(file)))
	if err != nil { //alel:ignore
		return nil, nil, err //alel:ignore
	}
	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			return nil, nil, fmt.Errorf("%s does not build before the mutant: %w", pkg.PkgPath, pkg.Errors[0])
		}
	}
	for _, pkg := range pkgs {
		for _, f := range pkg.Syntax {
			if pkg.Fset.File(f.Pos()).Name() == abs {
				return pkg, f, nil
			}
		}
	}
	return nil, nil, fmt.Errorf("%s is not in a package of this module", file)
}

var plainPath = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

func shellQuote(s string) string {
	if plainPath.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// applyCommand is -apply: it prints apply's report to stdout, or its error
// to stderr, and returns the exit status.
func applyCommand(ctx context.Context, dir, target string, force bool, stdout, stderr io.Writer) int {
	msg, err := apply(ctx, dir, target, force)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "alel:", err)
		return 2
	}
	_, _ = fmt.Fprint(stdout, msg)
	return 0
}
