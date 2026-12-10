// Command ci runs the repository's checks and test suites.
//
//	go run ./tool/ci [step ...]
//
// With no step it runs check, then mutate. Steps:
//
//	check        vet golangci commentlint repolint test, side by side
//	lint         vet golangci, side by side
//	vet golangci commentlint repolint test
//	mutate       alel on the lines changed since BASE
//	e2e          pkg/rex, pkg/boxd, pkg/petek and pkg/kovan against real Rex and boxd
//	load         petek's commands from several workers, with faults, on real VMs
//	aa           the DuckDB scripts under docs/ against their tests (needs uv)
//
// The steps given run side by side. Each one's output prints whole when it
// ends. mutate, e2e, load and aa run after the rest, one at a time, and
// stream their output. Their timings break under load.
//
// mutate reads BASE and FLAGS (extra alel flags) from the environment.
// BASE defaults to the merge-base of HEAD and origin/main.
package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

type step struct {
	alone bool
	run   func(ctx context.Context, out io.Writer) error
}

var steps = map[string]step{
	"vet":         {run: command("go", "vet", "./...")},
	"golangci":    {run: command("golangci-lint", "run", "./...")},
	"commentlint": {run: command("go", "run", "./tool/commentlint", "cmd", "internal", "pkg", "tool")},
	"repolint":    {run: command("go", "run", "./tool/repolint")},
	"test":        {run: test},
	"mutate":      {alone: true, run: mutate},
	"e2e": {alone: true, run: withEnv(
		[]string{"REX_E2E=1", "BOXD_E2E=1", "PETEK_E2E=1", "KOVAN_E2E=1"},
		// -p 1: each package makes a VM, and a no-payment org has two slots.
		"go", "test", "-count=1", "-race", "-p", "1", "./pkg/rex", "./pkg/boxd", "./pkg/petek", "./pkg/kovan")},
	"load": {alone: true, run: withEnv(
		[]string{"PETEK_LOAD=1"},
		"go", "test", "-count=1", "-race", "-timeout", "40m", "-run", "TestLoad$", "-v", "./pkg/petek")},
	"aa": {alone: true, run: withEnv(
		[]string{"AA_REQUIRE_UV=1"},
		"go", "test", "-count=1", "-run", "TestAANoiseTable|TestMetricMarginUsesMeasuredTimeNoise", "./cmd/bench")},
}

var groups = map[string][]string{
	"check": {"vet", "golangci", "commentlint", "repolint", "test"},
	"lint":  {"vet", "golangci"},
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	names := os.Args[1:]
	if len(names) == 0 {
		names = []string{"check", "mutate"}
	}
	var together, alone []string
	for _, name := range names {
		expanded := groups[name]
		if expanded == nil {
			expanded = []string{name}
		}
		for _, name := range expanded {
			s, ok := steps[name]
			switch {
			case !ok:
				fmt.Fprintf(os.Stderr, "ci: no step %q\n", name)
				os.Exit(2)
			case s.alone:
				alone = append(alone, name)
			default:
				together = append(together, name)
			}
		}
	}
	slices.Sort(together)
	together = slices.Compact(together)
	if !runTogether(ctx, together) {
		os.Exit(1)
	}
	for _, name := range alone {
		fmt.Printf("== %s\n", name)
		if err := steps[name].run(ctx, os.Stdout); err != nil {
			fmt.Printf("ci: %s: %v\n", name, err)
			os.Exit(1)
		}
	}
}

func runTogether(ctx context.Context, names []string) bool {
	var mu sync.Mutex
	var wg sync.WaitGroup
	ok := true
	for _, name := range names {
		wg.Go(func() {
			var out bytes.Buffer
			err := steps[name].run(ctx, &out)
			mu.Lock()
			defer mu.Unlock()
			fmt.Printf("== %s\n%s", name, out.Bytes())
			if err != nil {
				fmt.Printf("ci: %s: %v\n", name, err)
				ok = false
			}
		})
	}
	wg.Wait()
	return ok
}

func command(name string, args ...string) func(context.Context, io.Writer) error {
	return withEnv(nil, name, args...)
}

func withEnv(env []string, name string, args ...string) func(context.Context, io.Writer) error {
	return func(ctx context.Context, out io.Writer) error {
		cmd := exec.CommandContext(ctx, name, args...)
		if env != nil {
			cmd.Env = append(os.Environ(), env...)
		}
		return run(cmd, out)
	}
}

func run(cmd *exec.Cmd, out io.Writer) error {
	_, _ = fmt.Fprintf(out, "+ %s\n", strings.Join(cmd.Args, " "))
	cmd.Stdout = out
	cmd.Stderr = out
	return cmd.Run()
}

func test(ctx context.Context, out io.Writer) error {
	goEnv, err := exec.CommandContext(ctx, "go", "env", "GOROOT", "GOCACHE", "GOMODCACHE", "GOPATH").Output()
	if err != nil {
		return fmt.Errorf("go env: %w", err)
	}
	values := strings.Split(strings.TrimSpace(string(goEnv)), "\n")
	if len(values) != 4 {
		return fmt.Errorf("go env printed %q", goEnv)
	}
	goroot := values[0]
	git, err := exec.LookPath("git")
	if err != nil {
		return err
	}
	// Go's test cache keys on every env var a test reads. Ours read PATH and
	// GODEBUG, and shells disagree on both. A fixed environment lets results
	// carry across shells and from a boxd snapshot to its VMs.
	tmp := os.Getenv("TMPDIR")
	if tmp == "" {
		tmp = "/tmp"
	}
	goBin := filepath.Join(goroot, "bin")
	cmd := exec.CommandContext(ctx, filepath.Join(goBin, "go"), "test", "./...")
	cmd.Env = []string{
		"HOME=" + os.Getenv("HOME"),
		"TMPDIR=" + tmp,
		"PATH=" + goBin + ":" + filepath.Dir(git) + ":/usr/bin:/bin",
		"GOCACHE=" + values[1],
		"GOMODCACHE=" + values[2],
		"GOPATH=" + values[3],
		"GOTOOLCHAIN=local",
		"ASSERT_COLOR=1",
	}
	return run(cmd, out)
}

// mutate runs alel on itself over the lines changed since BASE. It fails
// when a mutant survives or no test reaches it.
func mutate(ctx context.Context, out io.Writer) error {
	base := os.Getenv("BASE")
	if base == "" {
		base = mergeBase(ctx)
	}
	list, err := exec.CommandContext(ctx, "go", "list", "-f", "{{.ImportPath}} {{len .TestGoFiles}} {{len .XTestGoFiles}}", "./...").Output()
	if err != nil {
		return fmt.Errorf("go list: %w", err)
	}
	const module = "github.com/ibrhmkoz/alel/"
	// These run real Rex, boxd or ssh. A VM per mutant is too slow.
	// pkg/petek/history stays: it reads only a history. cmd/kovan is out: a
	// mutant of its dispatch turns the usage test "up a b" into a real "up a".
	// A tool without tests only composes commands. No test kills its mutants.
	excluded := []string{"pkg/rex", "pkg/boxd", "pkg/petek", "pkg/kovan", "cmd/kovan", "tool/devbox"}
	var pkgs []string
	for line := range strings.Lines(string(list)) {
		fields := strings.Fields(line)
		dir := strings.TrimPrefix(fields[0], module)
		untested := fields[1] == "0" && fields[2] == "0"
		if slices.Contains(excluded, dir) || strings.HasPrefix(dir, "tool/") && untested {
			continue
		}
		pkgs = append(pkgs, fields[0])
	}
	args := []string{"run", "./cmd/alel"}
	args = append(args, strings.Fields(os.Getenv("FLAGS"))...)
	args = append(args, "-strict", "-diff", base)
	args = append(args, pkgs...)
	return run(exec.CommandContext(ctx, "go", args...), out)
}

// mergeBase is the branch point with origin/main, not the local main ref.
// A VM from an old snapshot has a stale main. Its diff took in every PR
// merged since, and mutate ran minutes instead of a second.
func mergeBase(ctx context.Context) string {
	out, err := exec.CommandContext(ctx, "git", "merge-base", "HEAD", "origin/main").Output()
	if err != nil {
		return "main"
	}
	return strings.TrimSpace(string(out))
}
