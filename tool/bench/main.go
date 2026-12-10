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
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/command"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err := run(ctx)
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() > 0 {
		os.Exit(exit.ExitCode())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	base := os.Getenv("BASE")
	if base == "" {
		out, err := command.Exec(ctx, nil, "git", "merge-base", "HEAD", "origin/main")
		if err != nil {
			return err
		}
		base = strings.TrimSpace(string(out))
	}
	judge := cmp.Or(os.Getenv("JUDGE"), base)
	work, err := filepath.Abs(".bench")
	if err != nil {
		return err
	}
	out := cmp.Or(os.Getenv("BENCH_OUT"), filepath.Join(work, "rows.ndjson"))
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}

	baseTree, judgeTree := filepath.Join(work, "base-tree"), filepath.Join(work, "judge-tree")
	if err := command.Run(ctx, "git", "worktree", "prune"); err != nil {
		return err
	}
	for tree, commit := range map[string]string{baseTree: base, judgeTree: judge} {
		if err := command.Run(ctx, "git", "worktree", "add", "-q", "--force", "--detach", tree, commit); err != nil {
			return err
		}
		defer func() { _ = command.Run(context.WithoutCancel(ctx), "git", "worktree", "remove", "--force", tree) }()
	}

	bench := filepath.Join(work, "bench")
	if err := command.Run(ctx, "go", "-C", judgeTree, "build", "-o", bench, "./cmd/bench"); err != nil {
		return err
	}
	if judge == base {
		if err := command.Show(os.Stdout, exec.CommandContext(ctx, bench, "-guard", base)); err != nil {
			return err
		}
	}
	for _, build := range [][]string{
		{"go", "-C", baseTree, "build", "-o", filepath.Join(work, "base"), "./cmd/alel"},
		{"go", "build", "-o", filepath.Join(work, "new"), "./cmd/alel"},
		{"go", "-C", judgeTree, "run", "./tool/corpus", "-clone-only",
			"glob", "go-humanize", "go-version", "semver", "shlex", "uuid", "bloom", "sjson", "decimal", "xstrings"},
	} {
		if err := command.Run(ctx, build...); err != nil {
			return err
		}
	}
	if err := os.WriteFile(out, nil, 0o644); err != nil {
		return err
	}
	args := []string{"-o", out}
	if noise := os.Getenv("NOISE"); noise != "" {
		args = append(args, "-noise", noise)
	}
	args = append(args, strings.Fields(os.Getenv("BENCH_FLAGS"))...)
	args = append(args, "base="+filepath.Join(work, "base"), "new="+filepath.Join(work, "new"))
	cmd := exec.CommandContext(ctx, bench, args...)
	// bench reads docs/data and the rest relative to its directory.
	cmd.Dir = judgeTree
	return command.Show(os.Stdout, cmd)
}
