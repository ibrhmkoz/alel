// Command ci runs the repository's checks and test suites.
//
//	go run ./tool/ci [step ...]
//
// With no step it runs check, then mutate. Steps:
//
//	check        vet golangci commentlint repolint test
//	lint         vet golangci
//	vet golangci commentlint repolint test
//	mutate       alel on the lines changed since BASE, with FLAGS added
//	e2e          pkg/rex, pkg/boxd, pkg/petek and pkg/kovan against real Rex and boxd
//	load         petek's commands from several workers, with faults, on real VMs
//	aa           the DuckDB scripts under docs/ against their tests (needs uv)
//
// The steps given run side by side. Each one's output prints whole when it
// ends. mutate, e2e, load and aa run after the rest, one at a time, and
// stream their output. Their timings break under load.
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

	"github.com/ibrhmkoz/alel/pkg/command"
)

type step struct {
	alone bool
	cmd   func(ctx context.Context) (*exec.Cmd, error)
}

var steps = map[string]step{
	"vet":         {cmd: argv(nil, "go", "vet", "./...")},
	"golangci":    {cmd: argv(nil, "golangci-lint", "run", "./...")},
	"commentlint": {cmd: argv(nil, "go", "run", "./tool/commentlint", "cmd", "internal", "pkg", "tool")},
	"repolint":    {cmd: argv(nil, "go", "run", "./tool/repolint")},
	"test":        {cmd: test},
	"mutate":      {alone: true, cmd: mutate},
	// -p 1: each package makes a VM, and a no-payment org has two slots.
	"e2e": {alone: true, cmd: argv([]string{"REX_E2E=1", "BOXD_E2E=1", "PETEK_E2E=1", "KOVAN_E2E=1"},
		"go", "test", "-count=1", "-race", "-p", "1", "./pkg/rex", "./pkg/boxd", "./pkg/petek", "./pkg/kovan")},
	"load": {alone: true, cmd: argv([]string{"PETEK_LOAD=1"},
		"go", "test", "-count=1", "-race", "-timeout", "40m", "-run", "TestLoad$", "-v", "./pkg/petek")},
	"aa": {alone: true, cmd: argv([]string{"AA_REQUIRE_UV=1"},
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
		group, ok := groups[name]
		if !ok {
			group = []string{name}
		}
		for _, name := range group {
			s, ok := steps[name]
			switch {
			case !ok:
				fmt.Fprintf(os.Stderr, "ci: no step %q\n", name)
				os.Exit(2)
			case s.alone:
				alone = append(alone, name)
			case !slices.Contains(together, name):
				together = append(together, name)
			}
		}
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	failed := false
	for _, name := range together {
		wg.Go(func() {
			var out bytes.Buffer
			err := run(ctx, &out, name)
			mu.Lock()
			defer mu.Unlock()
			fmt.Print(out.String())
			failed = failed || err != nil
		})
	}
	wg.Wait()
	if failed {
		os.Exit(1)
	}
	for _, name := range alone {
		if run(ctx, os.Stdout, name) != nil {
			os.Exit(1)
		}
	}
}

func run(ctx context.Context, w io.Writer, name string) error {
	_, _ = fmt.Fprintf(w, "== %s\n", name)
	cmd, err := steps[name].cmd(ctx)
	if err == nil {
		_, _ = fmt.Fprintf(w, "+ %s\n", strings.Join(cmd.Args, " "))
		err = command.Show(w, cmd)
	}
	if err != nil {
		_, _ = fmt.Fprintf(w, "ci: %s: %v\n", name, err)
	}
	return err
}

func argv(env []string, args ...string) func(context.Context) (*exec.Cmd, error) {
	return func(ctx context.Context) (*exec.Cmd, error) {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		if env != nil {
			cmd.Env = append(os.Environ(), env...)
		}
		return cmd, nil
	}
}

func test(ctx context.Context) (*exec.Cmd, error) {
	out, err := command.Exec(ctx, nil, "go", "env", "GOROOT", "GOCACHE", "GOMODCACHE", "GOPATH")
	if err != nil {
		return nil, err
	}
	var goroot, gocache, gomodcache, gopath string
	if _, err := fmt.Sscan(string(out), &goroot, &gocache, &gomodcache, &gopath); err != nil {
		return nil, fmt.Errorf("go env: %w", err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return nil, err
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
	return cmd, nil
}

// mutate fails when a mutant survives or no test reaches it.
func mutate(ctx context.Context) (*exec.Cmd, error) {
	base := os.Getenv("BASE")
	if base == "" {
		// Not the local main ref. A VM from an old snapshot has a stale main.
		// Its diff took in every PR merged since.
		out, err := command.Exec(ctx, nil, "git", "merge-base", "HEAD", "origin/main")
		base = strings.TrimSpace(string(out))
		if err != nil {
			base = "main"
		}
	}
	list, err := command.Exec(ctx, nil, "go", "list", "-f", "{{.ImportPath}} {{len .TestGoFiles}}{{len .XTestGoFiles}}", "./...")
	if err != nil {
		return nil, err
	}
	// These run real Rex, boxd or ssh. A VM per mutant is too slow.
	// pkg/petek/history stays: it reads only a history. cmd/kovan is out: a
	// mutant of its dispatch turns the usage test "up a b" into a real "up a".
	// A tool without tests only composes commands. No test kills its mutants.
	excluded := []string{"pkg/rex", "pkg/boxd", "pkg/petek", "pkg/kovan", "cmd/kovan", "tool/devbox"}
	args := append([]string{"go", "run", "./cmd/alel"}, strings.Fields(os.Getenv("FLAGS"))...)
	args = append(args, "-strict", "-diff", base)
	for line := range strings.Lines(string(list)) {
		pkg, tests, _ := strings.Cut(strings.TrimSpace(line), " ")
		dir := strings.TrimPrefix(pkg, "github.com/ibrhmkoz/alel/")
		if !slices.Contains(excluded, dir) && (!strings.HasPrefix(dir, "tool/") || tests != "00") {
			args = append(args, pkg)
		}
	}
	return argv(nil, args...)(ctx)
}
