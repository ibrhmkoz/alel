// Command faulttrees prepares one source tree per real fault for
// cmd/bench's R. A tree holds the fix commit's code. Its tests are the
// package's tests from before the fix: the suite that missed the fault.
// A tree whose old tests do not build against the fixed code is dropped.
//
//	go run ./tool/faulttrees docs/data-faults/*.ndjson > trees.txt
//
// It writes "<name> <pkg> <tree>" lines to stdout. The trees live in
// $CORPUS_CACHE/faults, beside the clones tool/corpus makes.
package main

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/command"
	"github.com/ibrhmkoz/alel/pkg/ndjson"
)

type fault struct {
	Commit  string `json:"commit"`
	Pkg     string `json:"pkg"`
	Status  string `json:"status"`
	Coupled int    `json:"coupled"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "faulttrees:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, files []string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cache := cmp.Or(os.Getenv("CORPUS_CACHE"), filepath.Join(home, ".cache", "alel-corpus"))
	for _, file := range files {
		faults, err := ndjson.ReadFile[fault](file)
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(filepath.Base(file), ".ndjson")
		repo := filepath.Join(cache, name)
		if _, err := os.Stat(filepath.Join(repo, ".git")); err != nil {
			repo = filepath.Join(cache, "heldout", name)
		}
		for _, f := range faults {
			if f.Status != "ok" || f.Coupled == 0 {
				continue
			}
			tree, err := makeTree(ctx, cache, repo, name, f)
			if err != nil {
				return err
			}
			if command.Run(ctx, "go", "-C", tree, "test", "-count=1", "-run", "^$", "./"+f.Pkg) == nil {
				fmt.Println(name, f.Pkg, tree)
			} else {
				fmt.Fprintf(os.Stderr, "%s %s: old tests do not build\n", name, f.Commit[:12])
			}
		}
	}
	return nil
}

// makeTree returns the fix commit's tree with f.Pkg's tests from before
// the fix. A tree serves every package of its commit. Each call restores
// this package's tests. A second package of the commit gets its own.
func makeTree(ctx context.Context, cache, repo, name string, f fault) (string, error) {
	git := func(args ...string) (string, error) {
		out, err := command.Exec(ctx, nil, append([]string{"git", "-C", repo}, args...)...)
		return string(out), err
	}
	tree := filepath.Join(cache, "faults", name+"-"+f.Commit[:12])
	if _, err := os.Stat(tree); err != nil {
		if _, err := git("worktree", "add", "-q", "--detach", tree, f.Commit); err != nil {
			return "", err
		}
		if err := ensureGoMod(tree, git); err != nil {
			return "", err
		}
	}
	parent := f.Commit + "^"
	diff, err := git("diff", "--name-status", "--no-renames", parent, f.Commit, "--", f.Pkg)
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(diff) {
		status, file, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if !strings.HasSuffix(file, "_test.go") || path.Dir(file) != f.Pkg {
			continue
		}
		dst := filepath.Join(tree, file)
		if status == "A" {
			if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
				return "", err
			}
			continue
		}
		old, err := git("show", parent+":"+file)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(dst, []byte(old), 0o644); err != nil {
			return "", err
		}
	}
	return tree, nil
}

var module = regexp.MustCompile(`(?m)^module\s+(\S+?)(/v[0-9]+)?\s*$`)

// ensureGoMod gives a commit from before go.mod one, as cmd/faults does:
// the module at HEAD without its major version suffix, Go 1.16.
func ensureGoMod(tree string, git func(...string) (string, error)) error {
	if _, err := os.Stat(filepath.Join(tree, "go.mod")); err == nil {
		return nil
	}
	head, err := git("show", "HEAD:go.mod")
	if err != nil {
		return err
	}
	m := module.FindStringSubmatch(head)
	if m == nil {
		return fmt.Errorf("%s: no module line in HEAD's go.mod", tree)
	}
	return os.WriteFile(filepath.Join(tree, "go.mod"), fmt.Appendf(nil, "module %s\n\ngo 1.16\n", m[1]), 0o644)
}
