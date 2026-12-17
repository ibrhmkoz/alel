// Command ci runs vet, golangci, commentlint, repolint and the tests side by
// side. Then it runs alel on the lines changed since BASE, with FLAGS added.
//
//	go run ./tool/ci
//
// The checks print each one's output whole when it ends. mutate streams.
package main

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ibrhmkoz/alel/internal/commentlint"
	"github.com/ibrhmkoz/alel/internal/repolint"
	"github.com/ibrhmkoz/alel/pkg/command"
	"github.com/ibrhmkoz/alel/pkg/task"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	ci := task.Sequence("ci",
		task.Parallel("check",
			task.Cmd("vet", "go", "vet", "./..."),
			task.Cmd("golangci", "golangci-lint", "run", "./..."),
			task.Task{Name: "commentlint", Run: lintComments},
			task.Task{Name: "repolint", Run: lintRepo},
			task.Task{Name: "lint", Run: lintAnalyzers},
			task.Task{Name: "test", Run: test},
		),
		task.Task{Name: "mutate", Run: mutate},
	)
	if err := ci.Run(ctx, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "ci:", err)
		os.Exit(1)
	}
}

func lintComments(_ context.Context, w io.Writer) error {
	found := 0
	for _, root := range []string{"cmd", "internal", "pkg", "tool"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "testdata" || (strings.HasPrefix(entry.Name(), ".") && path != root) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			findings, err := commentlint.Check(filepath.ToSlash(path), src)
			for _, finding := range findings {
				_, _ = fmt.Fprintln(w, finding)
			}
			found += len(findings)
			return err
		})
		if err != nil {
			return err
		}
	}
	if found > 0 {
		return fmt.Errorf("%d comments break ADR-0017", found)
	}
	return nil
}

func lintAnalyzers(ctx context.Context, w io.Writer) error {
	dir, err := os.MkdirTemp("", "alel-lint-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	bin := filepath.Join(dir, "lint")
	if err := command.Run(ctx, "go", "build", "-o", bin, "./tool/lint"); err != nil {
		return err
	}
	return command.Show(ctx, w, "go", "vet", "-vettool="+bin, "./...")
}

func lintRepo(ctx context.Context, w io.Writer) error {
	problems, err := repolint.Check(ctx, ".")
	if err != nil {
		return err
	}
	for _, problem := range problems {
		_, _ = fmt.Fprintln(w, problem)
	}
	if len(problems) > 0 {
		return fmt.Errorf("%d layout problems", len(problems))
	}
	return nil
}

func test(ctx context.Context, w io.Writer) error {
	out, err := command.Text(ctx, "go", "env", "GOROOT", "GOCACHE", "GOMODCACHE", "GOPATH")
	if err != nil {
		return err
	}
	var goroot, gocache, gomodcache, gopath string
	if _, err := fmt.Sscan(out, &goroot, &gocache, &gomodcache, &gopath); err != nil {
		return fmt.Errorf("go env: %w", err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return err
	}
	goBin := filepath.Join(goroot, "bin")
	// Go's test cache keys on every env var a test reads. Ours read PATH and
	// GODEBUG, and shells disagree on both. A fixed environment lets results
	// carry across shells and from a boxd snapshot to its VMs.
	return command.Show(ctx, w, "env", "-i",
		"HOME="+os.Getenv("HOME"),
		"TMPDIR="+os.TempDir(),
		"PATH="+goBin+":"+filepath.Dir(git)+":/usr/bin:/bin",
		"GOCACHE="+gocache,
		"GOMODCACHE="+gomodcache,
		"GOPATH="+gopath,
		"GOTOOLCHAIN=local",
		"ASSERT_COLOR=1",
		filepath.Join(goBin, "go"), "test", "./...",
	)
}

// mutate fails when a mutant survives or no test reaches it.
func mutate(ctx context.Context, w io.Writer) error {
	base := os.Getenv("BASE")
	if base == "" {
		// Not the local main ref. A VM from an old snapshot has a stale main.
		// Its diff took in every PR merged since.
		var err error
		if base, err = command.Text(ctx, "git", "merge-base", "HEAD", "origin/main"); err != nil {
			base = "main"
		}
	}
	list, err := command.Text(ctx, "go", "list", "-f", "{{.ImportPath}} {{len .TestGoFiles}}{{len .XTestGoFiles}}", "./...")
	if err != nil {
		return err
	}
	// These run real Rex, boxd or ssh. A VM per mutant is too slow.
	// pkg/petek/history stays: it reads only a history. cmd/kovan is out: a
	// mutant of its dispatch turns the usage test "up a b" into a real "up a".
	// A tool without tests only composes commands. No test kills its mutants.
	excluded := []string{"pkg/rex", "pkg/boxd", "pkg/petek", "pkg/kovan", "cmd/kovan", "tool/devbox"}
	args := append([]string{"go", "run", "./cmd/alel"}, strings.Fields(os.Getenv("FLAGS"))...)
	args = append(args, "-strict", "-diff", base)
	for line := range strings.Lines(list) {
		pkg, tests, _ := strings.Cut(strings.TrimSpace(line), " ")
		dir := strings.TrimPrefix(pkg, "github.com/ibrhmkoz/alel/")
		if !slices.Contains(excluded, dir) && (!strings.HasPrefix(dir, "tool/") || tests != "00") {
			args = append(args, pkg)
		}
	}
	return command.Show(ctx, w, args...)
}
