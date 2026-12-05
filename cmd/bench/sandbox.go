package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// sandbox is the environment of one run of the build under test: its own
// HOME, XDG_CACHE_HOME, TMPDIR and GOCACHE, so that nothing a run keeps on
// disk reaches the next. The Go cache starts as a copy of one warmed by
// bench itself, so a run pays no more to compile the standard library
// than the one before it. The repository is copied in too. The module
// cache and the toolchain are shared and not protected: Go makes the
// modules it extracts read-only, but cache/download stays writable.
type sandbox struct {
	root string
	env  []string
}

// toolchain is what a run keeps from the invoking environment.
type toolchain struct {
	goroot, modcache string
	// warm is a Go cache that a bench of the corpus filled; each run gets a copy.
	warm string
}

// findToolchain reads where the Go toolchain and module cache are and
// warms a Go cache on the corpus. Failures to build a repository there
// are not errors: the run on it reports them.
func findToolchain(ctx context.Context, corpus string, repos []string) (toolchain, func(), error) {
	out, err := exec.CommandContext(ctx, "go", "env", "GOROOT", "GOMODCACHE").Output()
	if err != nil {
		return toolchain{}, nil, err
	}
	goroot, modcache, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	warm, err := os.MkdirTemp("", "bench-warm-")
	if err != nil {
		return toolchain{}, nil, err
	}
	tc := toolchain{goroot: goroot, modcache: modcache, warm: warm}
	for _, repo := range repos {
		cmd := exec.CommandContext(ctx, filepath.Join(goroot, "bin", "go"), "test", "-count=1", "-run", "^$", "./...")
		cmd.Dir = filepath.Join(corpus, repo)
		cmd.Env = tc.env("", warm)
		_ = cmd.Run() // best effort, see above
	}
	return tc, func() { _ = os.RemoveAll(warm) }, nil //alel:ignore a leftover temp dir changes no result
}

func (tc toolchain) env(home, gocache string) []string {
	var env []string
	for _, kv := range os.Environ() {
		switch name, _, _ := strings.Cut(kv, "="); name {
		case "HOME", "XDG_CACHE_HOME", "TMPDIR", "GOCACHE", "GOMODCACHE", "GOROOT", "GOTOOLCHAIN", "PATH":
		default:
			env = append(env, kv)
		}
	}
	path := filepath.Join(tc.goroot, "bin") + ":/usr/local/bin:/usr/bin:/bin"
	env = append(env, "GOROOT="+tc.goroot, "GOMODCACHE="+tc.modcache, "GOTOOLCHAIN=local", "PATH="+path, "GOCACHE="+gocache)
	if home != "" {
		env = append(env, "HOME="+home, "XDG_CACHE_HOME="+filepath.Join(home, ".cache"), "TMPDIR="+filepath.Join(home, "tmp"))
	}
	return env
}

func (tc toolchain) newSandbox() (sandbox, error) {
	root, err := os.MkdirTemp("", "bench-run-")
	if err != nil {
		return sandbox{}, err
	}
	home, gocache := filepath.Join(root, "home"), filepath.Join(root, "gocache")
	for _, dir := range []string{home, filepath.Join(home, ".cache"), filepath.Join(home, "tmp")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return sandbox{}, err //alel:ignore fails only where the temp dir just made is unwritable
		}
	}
	if err := os.CopyFS(gocache, os.DirFS(tc.warm)); err != nil {
		return sandbox{}, err
	}
	return sandbox{root, tc.env(home, gocache)}, nil
}

// copyRepo copies the repository at src into the sandbox and returns the
// copy's directory. cp -a keeps symbolic links and modes.
func (s sandbox) copyRepo(ctx context.Context, src string) (string, error) {
	dst := filepath.Join(s.root, "repo")
	if err := os.Mkdir(dst, 0o700); err != nil {
		return "", err //alel:ignore fails only where the temp dir just made is unwritable
	}
	if out, err := exec.CommandContext(ctx, "cp", "-a", src+"/.", dst).CombinedOutput(); err != nil {
		return "", fmt.Errorf("copying %s: %w: %s", src, err, strings.TrimSpace(string(out)))
	}
	return dst, nil
}

func (s sandbox) remove() {
	_ = os.RemoveAll(s.root) //alel:ignore a leftover temp dir changes no result
}
