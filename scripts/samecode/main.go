// Command samecode checks that a change to Go files touched only comments.
//
//	go run ./scripts/samecode [base]
//
// It compares each Go file that differs from base (default origin/main)
// with its version at base. The token streams must match. So must every
// //go: line, //line line and build tag. An //alel:ignore must stay after
// the same token; its reason may change or go.
package main

import (
	"errors"
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"os/exec"
	"strings"
)

func main() {
	base := "origin/main"
	if len(os.Args) > 1 {
		base = os.Args[1]
	}
	out, err := exec.Command("git", "diff", "--name-only", "--diff-filter=M", base, "--", "*.go").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "git diff:", err)
		os.Exit(2)
	}
	failed := false
	for name := range strings.FieldsSeq(string(out)) {
		old, err := exec.Command("git", "show", base+":"+name).Output()
		if err != nil {
			fmt.Fprintln(os.Stderr, name+":", err)
			os.Exit(2)
		}
		now, err := os.ReadFile(name)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if err := Same(old, now); err != nil {
			fmt.Printf("%s: %v\n", name, err)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}

// Same reports nil when old and now differ in comments only.
func Same(old, now []byte) error {
	before, err := scan(old)
	if err != nil {
		return err
	}
	after, err := scan(now)
	if err != nil {
		return err
	}
	if before.tokens != after.tokens {
		return errors.New("code changed")
	}
	if before.directives != after.directives {
		return fmt.Errorf("directives changed:\nbefore:\n%s\nafter:\n%s", before.directives, after.directives)
	}
	return nil
}

type scanned struct {
	tokens     string // one token per line
	directives string // directive lines, each with the number of tokens before it
}

func scan(src []byte) (scanned, error) {
	var s scanner.Scanner
	var errs scanner.ErrorList
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	s.Init(file, src, func(pos token.Position, msg string) { errs.Add(pos, msg) }, scanner.ScanComments)
	var tokens, directives strings.Builder
	count := 0
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.COMMENT {
			if line, ok := directive(lit); ok {
				fmt.Fprintf(&directives, "%d %s\n", count, line)
			}
			continue
		}
		// The scanner makes ";" at a newline; a removed comment line never
		// removes a newline that ends a statement.
		fmt.Fprintf(&tokens, "%s %s\n", tok, lit)
		count++
	}
	if errs.Len() > 0 {
		return scanned{}, errs.Err()
	}
	return scanned{tokens: tokens.String(), directives: directives.String()}, nil
}

// directive returns the part of a comment that must survive a cleanup.
func directive(comment string) (string, bool) {
	text := strings.TrimPrefix(comment, "//")
	if rest, ok := strings.CutPrefix(text, "alel:ignore"); ok && (rest == "" || rest[0] == ' ') {
		return "alel:ignore", true
	}
	for _, prefix := range []string{"go:", "line ", "export ", "+build"} {
		if strings.HasPrefix(text, prefix) {
			return comment, true
		}
	}
	return "", false
}
