// Command release prints the tag the next release takes, or nothing
// when the commits since the last tag need none.
//
// Each commit since the last v* tag asks for a level. It is the highest of
// its "Release:" lines (major, minor, patch or none), anywhere in the message.
// A squash merge keeps each commit's line in the body, not as a trailer.
// A commit with no line asks for patch if it touches more than docs/ and
// Markdown, else none. The release bumps by the highest level asked for.
//
//	go run ./tool/release
package main

import (
	"context"
	"fmt"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/command"
)

type commit struct {
	releases []string
	files    []string
}

const (
	none = iota
	patch
	minor
	major
)

func (c commit) level() int {
	if len(c.releases) == 0 {
		for _, f := range c.files {
			if !strings.HasPrefix(f, "docs/") && path.Ext(f) != ".md" {
				return patch
			}
		}
		return none
	}
	lvl := none
	for _, r := range c.releases {
		lvl = max(lvl, levelOf(r))
	}
	return lvl
}

func levelOf(release string) int {
	switch strings.ToLower(strings.TrimSpace(release)) {
	case "major":
		return major
	case "minor":
		return minor
	case "none":
		return none
	}
	return patch
}

func releases(msg string) []string {
	var rs []string
	for line := range strings.Lines(msg) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "Release:"); ok {
			rs = append(rs, strings.TrimSpace(v))
		}
	}
	return rs
}

// next returns the tag after last, or false when commits need no release
// or last is no vMAJOR.MINOR.PATCH tag. An empty last means v0.0.0.
func next(last string, commits []commit) (string, bool) {
	if last == "" {
		last = "v0.0.0"
	}
	parts := strings.Split(strings.TrimPrefix(last, "v"), ".")
	if len(parts) != 3 || !strings.HasPrefix(last, "v") {
		return "", false
	}
	var v [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return "", false
		}
		v[i] = n
	}
	bump := none
	for _, c := range commits {
		bump = max(bump, c.level())
	}
	switch bump {
	case none:
		return "", false
	case major:
		v = [3]int{v[0] + 1, 0, 0}
	case minor:
		v = [3]int{v[0], v[1] + 1, 0}
	default:
		v[2]++
	}
	return fmt.Sprintf("v%d.%d.%d", v[0], v[1], v[2]), true
}

type run func(args ...string) (string, error)

func gitIn(dir string) run {
	return func(args ...string) (string, error) {
		return command.Text(context.Background(), append([]string{"git", "-C", dir}, args...)...)
	}
}

func plan(git run) (string, bool, error) {
	// With no tag yet, describe fails and prints nothing, leaving last "".
	last, _ := git("describe", "--tags", "--abbrev=0", "--match", "v[0-9]*")
	rng := "HEAD"
	if last != "" {
		rng = last + "..HEAD"
	}
	ids, err := git("rev-list", rng)
	if err != nil {
		return "", false, err
	}
	var commits []commit
	for id := range strings.FieldsSeq(ids) {
		msg, _ := git("log", "-1", "--format=%B", id)
		files, _ := git("diff-tree", "--no-commit-id", "--name-only", "-r", "--root", id)
		commits = append(commits, commit{releases: releases(msg), files: strings.Fields(files)})
	}
	tag, ok := next(last, commits)
	return tag, ok, nil
}

func main() {
	tag, ok, err := plan(gitIn("."))
	if err != nil { //alel:ignore main only reports plan's error, covered by TestPlan
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1) //alel:ignore
	}
	if ok {
		fmt.Println(tag)
	}
}
