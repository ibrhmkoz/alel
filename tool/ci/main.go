// Command ci runs the repository's checks and test suites.
//
//	go run ./tool/ci [step ...]
//
// With no step it runs check, then mutate. The steps given run one by one:
//
//	check        vet golangci commentlint repolint test, side by side
//	vet golangci commentlint repolint test
//	mutate       alel on the lines changed since BASE, with FLAGS added
//	e2e          pkg/rex, pkg/boxd, pkg/petek and pkg/kovan against real Rex and boxd
//	load         petek's commands from several workers, with faults, on real VMs
//	aa           the DuckDB scripts under docs/ against their tests (needs uv)
//
// check prints each step's output whole when it ends. The rest stream.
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

	checks := []task.Task{
		task.Cmd("vet", "go", "vet", "./..."),
		task.Cmd("golangci", "golangci-lint", "run", "./..."),
		{Name: "commentlint", Run: lintComments},
		{Name: "repolint", Run: lintRepo},
		{Name: "test", Run: test},
	}
	check := task.Parallel(checks...)
	check.Name = "check"
	steps := append(checks, check,
		task.Task{Name: "mutate", Run: mutate},
		// -p 1: each package makes a VM, and a no-payment org has two slots.
		goTest("e2e", []string{"REX_E2E=1", "BOXD_E2E=1", "PETEK_E2E=1", "KOVAN_E2E=1"},
			"-count=1", "-race", "-p", "1", "./pkg/rex", "./pkg/boxd", "./pkg/petek", "./pkg/kovan"),
		goTest("load", []string{"PETEK_LOAD=1"},
			"-count=1", "-race", "-timeout", "40m", "-run", "TestLoad$", "-v", "./pkg/petek"),
		goTest("aa", []string{"AA_REQUIRE_UV=1"},
			"-count=1", "-run", "TestAANoiseTable", "./cmd/bench"),
	)

	names := os.Args[1:]
	if len(names) == 0 {
		names = []string{"check", "mutate"}
	}
	var picked []task.Task
	for _, name := range names {
		i := slices.IndexFunc(steps, func(s task.Task) bool { return s.Name == name })
		if i < 0 {
			fmt.Fprintf(os.Stderr, "ci: no step %q\n", name)
			os.Exit(2)
		}
		picked = append(picked, steps[i])
	}
	if err := task.Sequence(picked...).Run(ctx, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "ci:", err)
		os.Exit(1)
	}
}

// goTest runs go test with args and env added to the environment.
func goTest(name string, env []string, args ...string) task.Task {
	return task.Task{Name: name, Run: func(ctx context.Context, w io.Writer) error {
		cmd := exec.CommandContext(ctx, "go", append([]string{"test"}, args...)...)
		cmd.Env = append(os.Environ(), env...)
		return command.Show(w, cmd)
	}}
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
	cmd := exec.CommandContext(ctx, filepath.Join(goBin, "go"), "test", "./...")
	// Go's test cache keys on every env var a test reads. Ours read PATH and
	// GODEBUG, and shells disagree on both. A fixed environment lets results
	// carry across shells and from a boxd snapshot to its VMs.
	cmd.Env = []string{
		"HOME=" + os.Getenv("HOME"),
		"TMPDIR=" + os.TempDir(),
		"PATH=" + goBin + ":" + filepath.Dir(git) + ":/usr/bin:/bin",
		"GOCACHE=" + gocache,
		"GOMODCACHE=" + gomodcache,
		"GOPATH=" + gopath,
		"GOTOOLCHAIN=local",
		"ASSERT_COLOR=1",
	}
	return command.Show(w, cmd)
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
	args := append([]string{"run", "./cmd/alel"}, strings.Fields(os.Getenv("FLAGS"))...)
	args = append(args, "-strict", "-diff", base)
	for line := range strings.Lines(list) {
		pkg, tests, _ := strings.Cut(strings.TrimSpace(line), " ")
		dir := strings.TrimPrefix(pkg, "github.com/ibrhmkoz/alel/")
		if !slices.Contains(excluded, dir) && (!strings.HasPrefix(dir, "tool/") || tests != "00") {
			args = append(args, pkg)
		}
	}
	return command.Show(w, exec.CommandContext(ctx, "go", args...))
}
