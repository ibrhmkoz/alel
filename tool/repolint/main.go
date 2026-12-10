// Command repolint checks two rules of the repository layout.
//
//	go run ./tool/repolint
//
// No shell scripts: a tracked file may not end in .sh, .bash or .zsh, or
// start with a shell #! line. Code that runs things is Go, under tool/.
//
// A thin Makefile: each recipe line runs one tool, as go run ./tool/NAME,
// and tool/NAME exists. Besides recipes it holds only comments, .PHONY
// and target lines without prerequisites. Knobs such as BASE reach the
// tools through the environment: make exports command-line variables.
//
// It prints one line per problem and exits 1 if there is one.
package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/command"
)

func main() {
	problems, err := check(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, problem := range problems {
		fmt.Println(problem)
	}
	if len(problems) > 0 {
		os.Exit(1)
	}
}

// check returns the problems of the git repository at dir.
func check(dir string) ([]string, error) {
	out, err := command.Exec(context.Background(), nil, "git", "-C", dir, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	var problems []string
	for name := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		// A tracked file deleted in the work tree has nothing to check.
		head, err := firstLine(filepath.Join(dir, name))
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if isShellScript(name, head) {
			problems = append(problems, name+": a shell script; write it in Go under tool/")
		}
	}
	makefile, err := os.ReadFile(filepath.Join(dir, "Makefile"))
	if err != nil {
		return nil, err
	}
	isDir := func(path string) bool {
		info, err := os.Stat(filepath.Join(dir, path))
		return err == nil && info.IsDir()
	}
	return append(problems, checkMakefile(string(makefile), isDir)...), nil
}

func firstLine(name string) (string, error) {
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }() //alel:ignore a leaked descriptor changes no result
	line, _ := bufio.NewReader(f).ReadSlice('\n')
	return string(bytes.TrimSpace(line)), nil
}

var shebang = regexp.MustCompile(`^#!\S*/(env\s+)?(ba|z|k|da|fi)?sh(\s|$)`)

func isShellScript(name, firstLine string) bool {
	switch filepath.Ext(name) {
	case ".sh", ".bash", ".zsh":
		return true
	}
	return shebang.MatchString(firstLine)
}

var (
	recipe = regexp.MustCompile(`^\t@?go run \./tool/([a-z][a-z0-9-]*)(\s.*)?$`)
	target = regexp.MustCompile(`^[a-z][a-z0-9-]*:$`)
)

// checkMakefile returns one problem per line that breaks the thin-Makefile
// rule. toolExists reports whether a path such as tool/ci is a directory.
// A recipe may pass make variables as arguments, never shell syntax: no
// operators, quotes or $$ that would hide a second command.
func checkMakefile(text string, toolExists func(string) bool) []string {
	var problems []string
	for i, line := range strings.Split(text, "\n") {
		at := fmt.Sprintf("Makefile:%d: ", i+1)
		switch {
		case strings.TrimSpace(line) == "", strings.HasPrefix(line, "#"), strings.HasPrefix(line, ".PHONY:"):
		case strings.HasPrefix(line, "\t"):
			m := recipe.FindStringSubmatch(line)
			switch {
			case m == nil, strings.ContainsAny(m[2], ";&|<>`'\"\\"), strings.Contains(m[2], "$$"):
				problems = append(problems, at+"a recipe line runs one tool: go run ./tool/NAME")
			case !toolExists("tool/" + m[1]):
				problems = append(problems, at+"no tool/"+m[1])
			}
		case target.MatchString(line):
		default:
			problems = append(problems, at+"only targets, comments and go run ./tool/NAME lines")
		}
	}
	return problems
}
