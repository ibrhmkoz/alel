// Command papers downloads the papers of docs/papers/README.md into
// docs/papers/. It fetches only those missing.
//
//	go run ./tool/papers
//
// Only the CC-licensed ones are committed. git ignores the rest: their
// licenses do not let a public repo redistribute them.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

var papers = []struct{ file, url string }{
	{"skalse-2022-reward-hacking.pdf", "https://arxiv.org/pdf/2209.13085"},
	{"zhuang-2020-misaligned-ai.pdf", "https://arxiv.org/pdf/2102.03896"},
	{"manheim-2018-goodhart.pdf", "https://arxiv.org/pdf/1803.04585"},
	{"blum-hardt-2015-ladder.pdf", "https://arxiv.org/pdf/1502.04585"},
	{"dwork-2015-adaptive-data-analysis.pdf", "https://arxiv.org/pdf/1411.2664"},
	{"hardt-ullman-2014-adaptive-hardness.pdf", "https://arxiv.org/pdf/1408.1655"},
	{"sikdar-2021-sequential-mechanisms.pdf", "https://arxiv.org/pdf/2101.12522"},
	{"gneiting-raftery-2007-proper-scoring.pdf", "https://sites.stat.washington.edu/raftery/Research/PDF/Gneiting2007jasa.pdf"},
	{"holmstrom-milgrom-1991-multitask.pdf", "https://people.duke.edu/~qc2/BA532/1991%20JLEO%20Holmstrom%20Milgrom.pdf"},
	{"keeney-raiffa-1975-iiasa-wp-75-053.pdf", "https://pure.iiasa.ac.at/id/eprint/375/1/WP-75-053.pdf"},
	{"just-2014-mutants-real-faults.pdf", "https://homes.cs.washington.edu/~rjust/publ/mutants_real_faults_fse_2014.pdf"},
	{"petrovic-2021-mutation-at-google.pdf", "https://arxiv.org/pdf/2102.11378"},
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	root, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "papers: git rev-parse:", err)
		os.Exit(1)
	}
	dir := filepath.Join(strings.TrimSpace(string(root)), "docs", "papers")
	failed := false
	for _, paper := range papers {
		dst := filepath.Join(dir, paper.file)
		if info, err := os.Stat(dst); err == nil && info.Size() > 0 {
			continue
		}
		fmt.Println("fetch", paper.file)
		// One paper that fails leaves the others to fetch.
		if err := fetch(ctx, paper.url, dst); err != nil {
			fmt.Fprintf(os.Stderr, "  failed: %s: %v\n", paper.url, err)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}

// fetch writes url to dst through a temporary file. A failed download
// leaves no partial dst behind.
func fetch(ctx context.Context, url, dst string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s", resp.Status)
	}
	tmp := dst + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, resp.Body)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	return os.Rename(tmp, dst)
}
