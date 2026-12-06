package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// judge lists what scores a build: this command and the repo packages it
// imports, the reference matrices and held-out faults (docs/data*), the
// labels, the corpus pins, the scripts and workflows that run them or
// enforce them (bench, ci, judge-guard), and the module files. The gate reads them from the base commit. A pull request
// that changes one cannot be judged by its own change.
//
// Packages that cmd/bench reaches only through internal/killmatrix, such as
// internal/mutant, are what the gate measures, not part of the judge.
var judge = []string{
	"cmd/bench/",
	"internal/killmatrix/",
	"pkg/adequacy/",
	"pkg/ndjson/",
	"docs/data",
	"docs/labels/",
	"docs/corpus.sh",
	"scripts/bench",
	".github/workflows/bench.yml",
	".github/workflows/ci.yml",
	".github/workflows/judge-guard.yml",
	".github/actions/toolchain/",
	"go.mod",
	"go.sum",
}

// judgeGlob is a judge entry as a path filter of a GitHub workflow.
func judgeGlob(entry string) string {
	switch {
	case entry == "docs/data":
		return "docs/data*/**"
	case strings.HasSuffix(entry, "/"):
		return entry + "**"
	}
	return entry
}

// judgeChanges returns the files that HEAD changes against base, in dir,
// which are part of the judge.
func judgeChanges(ctx context.Context, dir, base string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", "diff", "-z", "--name-only", base, "HEAD", "--")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git diff %s: %w: %s", base, err, strings.TrimSpace(stderr.String()))
	}
	var changed []string
	// -z: names are NUL-separated and never quoted.
	for name := range strings.SplitSeq(string(out), "\x00") {
		for _, prefix := range judge {
			if strings.HasPrefix(name, prefix) {
				changed = append(changed, name)
				break
			}
		}
	}
	return changed, nil
}

func guardMessage(changed []string) string {
	return "the judge changed: " + strings.Join(changed, ", ") +
		"\nA change to what scores a build cannot be scored by itself; a human must merge this pull request.\n"
}
