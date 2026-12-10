// Command corpus computes the kill matrix of each corpus repository at a
// pinned commit. It writes it to docs/data/<name>/ as gzipped NDJSON.
//
//	go run ./tool/corpus                          all repositories
//	go run ./tool/corpus semver shlex             some
//	go run ./tool/corpus -j 1 -o docs/data-j1 go-version
//	go run ./tool/corpus -schemata -select -failfast -confirm -o docs/data-verdicts
//	go run ./tool/corpus -clone-only              only clone and pin, no matrix (make bench)
//
// Clones live in $CORPUS_CACHE, by default ~/.cache/alel-corpus, as
// cmd/bench expects.
package main

import (
	"cmp"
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

	"github.com/ibrhmkoz/alel/pkg/command"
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
	out := flag.String("o", "docs/data", "output directory")
	var modes []string
	for _, mode := range []string{"schemata", "select", "failfast", "confirm"} {
		flag.BoolFunc(mode, "pass -"+mode+" to killmatrix", func(string) error {
			modes = append(modes, "-"+mode)
			return nil
		})
	}
	flag.Parse()
	if err := run(ctx, *cloneOnly, *jobs, *out, modes, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "corpus:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cloneOnly bool, jobs int, out string, modes, names []string) error {
	for _, name := range names {
		if !slices.ContainsFunc(corpus, func(r repo) bool { return r.name == name }) {
			return fmt.Errorf("no repository %q in the corpus", name)
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cache := cmp.Or(os.Getenv("CORPUS_CACHE"), filepath.Join(home, ".cache", "alel-corpus"))
	if out, err = filepath.Abs(out); err != nil {
		return err
	}
	killmatrix := filepath.Join(cache, "killmatrix")
	if !cloneOnly {
		if err := command.Run(ctx, "go", "build", "-o", killmatrix, "./cmd/killmatrix"); err != nil {
			return err
		}
	}
	for _, r := range corpus {
		if len(names) > 0 && !slices.Contains(names, r.name) {
			continue
		}
		src := filepath.Join(cache, r.name)
		if err := pin(ctx, src, r); err != nil {
			return err
		}
		if cloneOnly {
			continue
		}
		dst := filepath.Join(out, r.name)
		if err := os.RemoveAll(dst); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "%s: computing kill matrix\n", r.name)
		args := append([]string{"-j", strconv.Itoa(jobs)}, modes...)
		cmd := exec.CommandContext(ctx, killmatrix, append(args, "-o", dst, "./...")...)
		cmd.Dir = src
		if err := command.Show(os.Stderr, cmd); err != nil {
			return err
		}
		tables, err := filepath.Glob(filepath.Join(dst, "*.ndjson"))
		if err != nil {
			return err
		}
		for _, table := range tables {
			if err := gzipFile(table); err != nil {
				return err
			}
		}
	}
	return nil
}

// pin leaves src a clean checkout of r.commit. A clone already at the pin
// needs no network. A clone left dirty by an earlier run starts clean.
func pin(ctx context.Context, src string, r repo) error {
	var steps [][]string
	if _, err := os.Stat(src); err != nil {
		steps = append(steps, []string{"init", "-q"}, []string{"remote", "add", "origin", r.url})
	}
	if head, _ := command.Exec(ctx, nil, "git", "-C", src, "rev-parse", "-q", "HEAD"); string(head) != r.commit+"\n" {
		steps = append(steps, []string{"fetch", "-q", "--depth", "1", "origin", r.commit}, []string{"checkout", "-q", "--detach", r.commit})
	}
	steps = append(steps, []string{"reset", "-q", "--hard", r.commit}, []string{"clean", "-fdxq"})
	if err := os.MkdirAll(src, 0o755); err != nil {
		return err
	}
	for _, step := range steps {
		if err := command.Run(ctx, append([]string{"git", "-C", src}, step...)...); err != nil {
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
	zw, _ := gzip.NewWriterLevel(out, gzip.BestCompression) // the level is valid
	_, err = io.Copy(zw, in)
	if err := errors.Join(err, zw.Close(), out.Close()); err != nil {
		return err
	}
	return os.Remove(name)
}
