// Command bench prints M (ROADMAP, "The metric") of BASE and of HEAD, the
// delta and the noise band. It runs both builds in turns on the corpus.
//
//	BASE=main JUDGE=main NOISE=0.01 BENCH_OUT=rows.ndjson BENCH_FLAGS='-reps 3' go run ./tool/bench
//
// BASE defaults to the merge-base with origin/main, JUDGE to BASE. The
// judge (cmd/bench, docs/data*, docs/labels, tool/corpus) comes from the
// JUDGE tree. A branch that changes it exits 4. It exits 3 when HEAD is
// worse beyond NOISE. make turns both into 2. CI runs this directly.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
)

// The ten libraries with full kill matrices. The three service repositories
// hold verdicts only, and M does not use them.
var libraries = []string{"glob", "go-humanize", "go-version", "semver", "shlex", "uuid", "bloom", "sjson", "decimal", "xstrings"}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	code, err := run(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
	}
	os.Exit(code)
}

func run(ctx context.Context) (int, error) {
	// The workflow builds this command from the base commit and runs it in
	// the branch's checkout. So the root comes from git, not from this file.
	root, err := output(ctx, "", "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return 1, err
	}
	base := os.Getenv("BASE")
	if base == "" {
		base = mergeBase(ctx, root)
	}
	judge := os.Getenv("JUDGE")
	if judge == "" {
		judge = base
	}
	work := filepath.Join(root, ".bench")
	out := os.Getenv("BENCH_OUT")
	if out == "" {
		out = filepath.Join(work, "rows.ndjson")
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		return 1, err
	}

	if err := command(ctx, root, "git", "worktree", "prune"); err != nil {
		return 1, err
	}
	baseTree := filepath.Join(work, "base-tree")
	judgeTree := filepath.Join(work, "judge-tree")
	for tree, commit := range map[string]string{baseTree: base, judgeTree: judge} {
		if err := command(ctx, root, "git", "worktree", "add", "-q", "--force", "--detach", tree, commit); err != nil {
			return 1, err
		}
		defer func() { _ = command(context.WithoutCancel(ctx), root, "git", "worktree", "remove", "--force", tree) }()
	}

	benchBin := filepath.Join(work, "bench")
	if err := command(ctx, judgeTree, "go", "build", "-o", benchBin, "./cmd/bench"); err != nil {
		return 1, err
	}
	if judge == base {
		if code, err := exitCode(command(ctx, root, benchBin, "-guard", base)); code != 0 {
			return code, err
		}
	}
	if err := command(ctx, baseTree, "go", "build", "-o", filepath.Join(work, "base"), "./cmd/alel"); err != nil {
		return 1, err
	}
	if err := command(ctx, root, "go", "build", "-o", filepath.Join(work, "new"), "./cmd/alel"); err != nil {
		return 1, err
	}
	clone := append([]string{"run", "./tool/corpus", "-clone-only"}, libraries...)
	if err := command(ctx, judgeTree, "go", clone...); err != nil {
		return 1, err
	}

	if err := os.WriteFile(out, nil, 0o644); err != nil {
		return 1, err
	}
	args := []string{"-o", out}
	if noise := os.Getenv("NOISE"); noise != "" {
		args = append(args, "-noise", noise)
	}
	args = append(args, strings.Fields(os.Getenv("BENCH_FLAGS"))...)
	args = append(args, "base="+filepath.Join(work, "base"), "new="+filepath.Join(work, "new"))
	// bench reads docs/data and the rest relative to its directory.
	return exitCode(command(ctx, judgeTree, benchBin, args...))
}

// exitCode is the code a failed command exited with, or 1 if it never ran.
func exitCode(err error) (int, error) {
	if err == nil {
		return 0, nil
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() > 0 {
		return exit.ExitCode(), nil
	}
	return 1, err
}

// mergeBase is the branch point with origin/main, not the local main ref.
// A stale main, as on a VM made from an old snapshot, takes in every PR
// merged since.
func mergeBase(ctx context.Context, root string) string {
	base, err := output(ctx, root, "git", "merge-base", "HEAD", "origin/main")
	if err != nil {
		return "main"
	}
	return base
}

// command runs name with its output on this process's own. Its error is
// the *exec.ExitError when name ran and failed.
func command(ctx context.Context, dir, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func output(ctx context.Context, dir, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}
