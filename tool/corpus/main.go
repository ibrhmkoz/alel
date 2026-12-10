// Command corpus computes the kill matrix of each corpus repository at a
// pinned commit. It writes it to docs/data/<name>/ as gzipped NDJSON.
//
//	go run ./tool/corpus                          all repositories
//	go run ./tool/corpus semver shlex             some
//	go run ./tool/corpus -j 1 -o docs/data-j1 go-version
//	go run ./tool/corpus -schemata -o docs/data-schemata
//	go run ./tool/corpus -schemata -select -o docs/data-select
//	go run ./tool/corpus -schemata -select -failfast -confirm -o docs/data-verdicts
//	go run ./tool/corpus -clone-only              only clone and pin, no matrix (make bench)
//
// Clones live in $CORPUS_CACHE, by default ~/.cache/alel-corpus.
package main

import (
	"compress/gzip"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type repo struct{ name, url, commit string }

// The first ten have fast, hermetic tests and pure logic. Each takes 1-5
// minutes with -j 8, decimal 75. The last three are slow service code. Run
// them with -schemata -select -failfast -confirm. A kill then counts only if
// the test fails twice: their timing tests fail under load.
var corpus = []repo{
	{"go-version", "https://github.com/hashicorp/go-version", "5ca63ba49818bf0b8776df7976f57420f3ac169b"},
	{"semver", "https://github.com/Masterminds/semver", "dd2b995c61c39ddd668b23ac919b04d607be35ab"},
	{"go-humanize", "https://github.com/dustin/go-humanize", "f5b54ae1392365a578bb43ab728e3fcdc291f0cd"},
	{"uuid", "https://github.com/google/uuid", "2d3c2a9cc518326daf99a383f07c4d3c44317e4d"},
	{"glob", "https://github.com/gobwas/glob", "ff0540d668f8280e0be2afab426e9c9598c80aaf"},
	{"shlex", "https://github.com/google/shlex", "e7afc7fbc51079733e9468cdfd1efcd7d196cd1d"},
	{"bloom", "https://github.com/bits-and-blooms/bloom", "c4c57f87f860e2451b2fc3ce3f53c6ba8fa62f6a"},
	{"sjson", "https://github.com/tidwall/sjson", "752368dfbbb11bc8ff0e777a6e1073c3ddd3c622"},
	{"decimal", "https://github.com/shopspring/decimal", "a5eee101f66d97f2d1bde1b6d1ebea3a93897354"},
	{"xstrings", "https://github.com/huandu/xstrings", "01bf78f574429e544c3e334a0574936edef70f25"},
	{"retryablehttp", "https://github.com/hashicorp/go-retryablehttp", "7e8e6f42169e7dc20bf5af008698a6a06997b6e4"},
	{"cron", "https://github.com/robfig/cron", "bc59245fe10efaed9d51b56900192527ed733435"},
	{"yamux", "https://github.com/hashicorp/yamux", "98ba9c9ac60f4c45b2331377b50305798b41f611"},
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	cloneOnly := flag.Bool("clone-only", false, "only clone and pin; compute no matrix")
	jobs := flag.Int("j", 8, "killmatrix workers")
	out := flag.String("o", "docs/data", "output directory, relative to the repository root")
	schemata := flag.Bool("schemata", false, "pass -schemata to killmatrix")
	selectTests := flag.Bool("select", false, "pass -select to killmatrix")
	failfast := flag.Bool("failfast", false, "pass -failfast to killmatrix")
	confirm := flag.Bool("confirm", false, "pass -confirm to killmatrix")
	flag.Parse()
	if err := run(ctx, *cloneOnly, *jobs, *out, flag.Args(), []bool{*schemata, *selectTests, *failfast, *confirm}); err != nil {
		fmt.Fprintln(os.Stderr, "corpus:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cloneOnly bool, jobs int, out string, names []string, modes []bool) error {
	for _, name := range names {
		if !slices.ContainsFunc(corpus, func(r repo) bool { return r.name == name }) {
			return fmt.Errorf("no repository %q in the corpus", name)
		}
	}
	cache, err := cacheDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return err
	}
	root, err := output(ctx, "", "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	outRoot := out
	if !filepath.IsAbs(outRoot) {
		outRoot = filepath.Join(root, out)
	}
	bin := filepath.Join(cache, "killmatrix")
	if !cloneOnly {
		if err := command(ctx, root, "go", "build", "-o", bin, "./cmd/killmatrix"); err != nil {
			return err
		}
	}
	for _, r := range corpus {
		if len(names) > 0 && !slices.Contains(names, r.name) {
			continue
		}
		src := filepath.Join(cache, r.name)
		if err := pin(ctx, src, r); err != nil {
			return fmt.Errorf("%s: %w", r.name, err)
		}
		if cloneOnly {
			continue
		}
		dst := filepath.Join(outRoot, r.name)
		if err := os.RemoveAll(dst); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "%s: computing kill matrix\n", r.name)
		args := []string{"-j", strconv.Itoa(jobs)}
		for i, flag := range []string{"-schemata", "-select", "-failfast", "-confirm"} {
			if modes[i] {
				args = append(args, flag)
			}
		}
		args = append(args, "-o", dst, "./...")
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = src
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: killmatrix: %w", r.name, err)
		}
		if err := gzipAll(dst); err != nil {
			return err
		}
	}
	return nil
}

// cacheDir is $CORPUS_CACHE, else $XDG_CACHE_HOME/alel-corpus, else
// ~/.cache/alel-corpus. Not os.UserCacheDir: on macOS that is
// ~/Library/Caches, and cmd/bench looks in ~/.cache.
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

// pin leaves src a clean checkout of r.commit. A clone already at the pin
// needs no network. A clone left dirty by an earlier run starts clean.
func pin(ctx context.Context, src string, r repo) error {
	if _, err := os.Stat(src); os.IsNotExist(err) {
		if err := command(ctx, "", "git", "init", "-q", src); err != nil {
			return err
		}
		if err := command(ctx, src, "git", "remote", "add", "origin", r.url); err != nil {
			return err
		}
	}
	if head, _ := output(ctx, src, "git", "rev-parse", "-q", "HEAD"); head != r.commit {
		if err := command(ctx, src, "git", "fetch", "-q", "--depth", "1", "origin", r.commit); err != nil {
			return err
		}
		if err := command(ctx, src, "git", "checkout", "-q", "--detach", r.commit); err != nil {
			return err
		}
	}
	if err := command(ctx, src, "git", "reset", "-q", "--hard", r.commit); err != nil {
		return err
	}
	return command(ctx, src, "git", "clean", "-fdxq")
}

func gzipAll(dir string) error {
	files, err := filepath.Glob(filepath.Join(dir, "*.ndjson"))
	if err != nil {
		return err
	}
	for _, name := range files {
		if err := gzipFile(name); err != nil {
			return err
		}
	}
	return nil
}

// gzipFile replaces name with name.gz, as gzip -9 does.
func gzipFile(name string) error {
	in, err := os.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(name + ".gz")
	if err != nil {
		return err
	}
	zw, err := gzip.NewWriterLevel(out, gzip.BestCompression)
	if err != nil {
		return errors.Join(err, out.Close())
	}
	if _, err := io.Copy(zw, in); err != nil {
		return errors.Join(err, out.Close())
	}
	if err := errors.Join(zw.Close(), out.Close()); err != nil {
		return err
	}
	return os.Remove(name)
}

func command(ctx context.Context, dir, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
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
