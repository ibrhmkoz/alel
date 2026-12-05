package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// judge lists what scores a build: this command, the reference matrices
// and held-out faults (docs/data*), the labels, the corpus pins, and the
// scripts that run them. The gate reads all of them from the base commit.
// A pull request that changes one cannot be judged by its own change.
var judge = []string{
	"cmd/bench/",
	"docs/data",
	"docs/labels/",
	"docs/corpus.sh",
	"scripts/bench",
	".github/workflows/bench.yml",
}

// judgeChanges returns the files that HEAD changes against base, in dir,
// which are part of the judge.
func judgeChanges(ctx context.Context, dir, base string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", "diff", "--name-only", base, "HEAD", "--")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git diff %s: %w: %s", base, err, strings.TrimSpace(stderr.String()))
	}
	var changed []string
	for name := range strings.Lines(string(out)) {
		name = strings.TrimSpace(name)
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
