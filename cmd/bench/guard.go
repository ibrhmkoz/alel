package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// judge lists what scores a build. The gate reads these from the base commit.
// A PR that changes one cannot be judged by its own change.
// Packages that cmd/bench reaches only through pkg/matrix, such as pkg/mutant,
// are what the gate measures. They are not judge entries.
var judge = []string{
	"cmd/bench/",
	"pkg/adequacy/",
	"pkg/benchmetric/",
	"pkg/matrix/",
	"pkg/ndjson/",
	"docs/data",
	"docs/labels/",
	"docs/corpus.sh",
	"scripts/bench",
	".github/", // workflows run or enforce the gate
	"Makefile",
	".golangci.yml",
	"mise.toml", // can set environment variables for the bench step
	"mise.lock",
	"go.mod",
	"go.sum",
}

func judgeGlob(entry string) string {
	switch {
	case entry == "docs/data":
		return "docs/data*/**"
	case strings.HasSuffix(entry, "/"):
		return entry + "**"
	}
	return entry
}

func judgeChanges(ctx context.Context, dir, base, head string) ([]string, error) {
	if head == "" {
		head = "HEAD"
	}
	cmd := exec.CommandContext(ctx, "git", "diff", "-z", "--name-only", base, head, "--")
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
