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
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	cache, err := cacheDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "faulttrees:", err)
		os.Exit(1)
	}
	for _, rows := range os.Args[1:] {
		if err := prepare(ctx, cache, rows); err != nil {
			fmt.Fprintln(os.Stderr, "faulttrees:", err)
			os.Exit(1)
		}
	}
}

type fault struct {
	Commit  string `json:"commit"`
	Pkg     string `json:"pkg"`
	Status  string `json:"status"`
	Coupled int    `json:"coupled"`
}

func prepare(ctx context.Context, cache, rows string) error {
	name := strings.TrimSuffix(filepath.Base(rows), ".ndjson")
	repo := filepath.Join(cache, name)
	if _, err := os.Stat(filepath.Join(repo, ".git")); err != nil {
		repo = filepath.Join(cache, "heldout", name)
	}
	f, err := os.Open(rows)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 64<<20)
	for scanner.Scan() {
		var row fault
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			return fmt.Errorf("%s: %w", rows, err)
		}
		if row.Status != "ok" || row.Coupled == 0 {
			continue
		}
		tree, err := makeTree(ctx, cache, repo, name, row)
		if err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-run", "^$", "./"+row.Pkg)
		cmd.Dir = tree
		if cmd.Run() == nil {
			fmt.Println(name, row.Pkg, tree)
		} else {
			fmt.Fprintf(os.Stderr, "%s %s: old tests do not build\n", name, row.Commit[:12])
		}
	}
	return scanner.Err()
}

// makeTree returns the fix commit's tree with row.Pkg's tests from before
// the fix. A tree serves every package of its commit. Each call restores
// this package's tests. A second package of the commit gets its own.
func makeTree(ctx context.Context, cache, repo, name string, row fault) (string, error) {
	tree := filepath.Join(cache, "faults", name+"-"+row.Commit[:12])
	if _, err := os.Stat(tree); os.IsNotExist(err) {
		if _, err := git(ctx, repo, "worktree", "add", "-q", "--detach", tree, row.Commit); err != nil {
			return "", err
		}
		if err := ensureGoMod(ctx, repo, tree); err != nil {
			return "", err
		}
	}
	parent, err := git(ctx, repo, "rev-parse", row.Commit+"^")
	if err != nil {
		return "", err
	}
	parent = strings.TrimSpace(parent)
	diff, err := git(ctx, repo, "diff", "--name-status", "--no-renames", parent, row.Commit, "--", row.Pkg)
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(diff) {
		status, file, _ := strings.Cut(strings.TrimSpace(line), "\t")
		if !strings.HasSuffix(file, "_test.go") || path.Dir(file) != row.Pkg {
			continue
		}
		dst := filepath.Join(tree, file)
		if status == "A" {
			if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
				return "", err
			}
			continue
		}
		old, err := git(ctx, repo, "show", parent+":"+file)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(dst, []byte(old), 0o644); err != nil {
			return "", err
		}
	}
	return tree, nil
}

var majorSuffix = regexp.MustCompile(`/v[0-9]+$`)

// ensureGoMod gives a commit from before go.mod one, as cmd/faults does:
// the module at HEAD without its major version suffix, Go 1.16.
func ensureGoMod(ctx context.Context, repo, tree string) error {
	if _, err := os.Stat(filepath.Join(tree, "go.mod")); err == nil {
		return nil
	}
	head, err := git(ctx, repo, "show", "HEAD:go.mod")
	if err != nil {
		return err
	}
	var module string
	for line := range strings.Lines(head) {
		if rest, ok := strings.CutPrefix(line, "module"); ok {
			module = majorSuffix.ReplaceAllString(strings.TrimSpace(rest), "")
			break
		}
	}
	return os.WriteFile(filepath.Join(tree, "go.mod"), fmt.Appendf(nil, "module %s\n\ngo 1.16\n", module), 0o644)
}

// cacheDir is where tool/corpus keeps its clones: $CORPUS_CACHE, else
// $XDG_CACHE_HOME/alel-corpus, else ~/.cache/alel-corpus.
func cacheDir() (string, error) {
	if dir := os.Getenv("CORPUS_CACHE"); dir != "" {
		return dir, nil
	}
	if dir := os.Getenv("XDG_CACHE_HOME"); dir != "" {
		return filepath.Join(dir, "alel-corpus"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "alel-corpus"), nil
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}
