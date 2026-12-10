// Command samecode checks that a change to Go files touched only comments.
//
//	go run ./tool/samecode [base]
//
// base defaults to $BASE, else the merge-base of HEAD and origin/main.
// Each Go file that differs from base is compared with its version there. A file may not be added, deleted or renamed.
// The token streams must match. So must the comments that tools read,
// each attached to the same token. These are //go: and //line lines, build
// tags, "Code generated" lines, cgo preambles, Example output and linter
// directives. An alel:ignore marks the same token. Its reason may change.
// It fails when in doubt. A person looks. Untracked files are out of scope.
package main

import (
	"context"
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"slices"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/command"
)

func main() {
	base := os.Getenv("BASE")
	if len(os.Args) > 1 {
		base = os.Args[1]
	}
	if base == "" {
		var err error
		if base, err = command.Text(context.Background(), "git", "merge-base", "HEAD", "origin/main"); err != nil {
			base = "origin/main"
		}
	}
	problems, err := check(base)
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

// check compares the working tree with base. It returns one line for each
// file that changed more than comments.
func check(base string) ([]string, error) {
	out, err := command.Exec(context.Background(), nil, "git", "diff", "--name-status", "-z", "--no-renames", base, "--", "*.go")
	if err != nil {
		return nil, err
	}
	var problems []string
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		status, name := fields[i], fields[i+1]
		if status != "M" {
			problems = append(problems, fmt.Sprintf("%s: file is %s; a comment cleanup only modifies files", name, status))
			continue
		}
		old, err := command.Exec(context.Background(), nil, "git", "show", base+":"+name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err) //alel:ignore git show fails only if git is broken
		}
		now, err := os.ReadFile(name)
		if err != nil {
			return nil, err //alel:ignore the file is in the diff, so it exists
		}
		if err := Same(old, now); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", name, err))
		}
	}
	return problems, nil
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
	if i := firstDifference(before.tokens, after.tokens); i >= 0 {
		return fmt.Errorf("code changed at token %d (line %d now)", i, after.lineOf(i))
	}
	if !slices.Equal(before.kept, after.kept) {
		return fmt.Errorf("a kept comment changed:\nbefore:\n%s\nafter:\n%s", strings.Join(before.kept, "\n"), strings.Join(after.kept, "\n"))
	}
	return nil
}

type item struct {
	tok  token.Token
	lit  string
	line int
}

type scanned struct {
	tokens []item
	// kept has one entry for each comment that must survive. It is the
	// comment and where it attaches, or for alel:ignore only where.
	kept []string
}

func (s scanned) lineOf(i int) int {
	if len(s.tokens) == 0 {
		return 0
	}
	return s.tokens[min(i, len(s.tokens)-1)].line
}

func firstDifference(a, b []item) int {
	for i := range min(len(a), len(b)) {
		if a[i].tok != b[i].tok || a[i].lit != b[i].lit {
			return i
		}
	}
	if len(a) != len(b) {
		return min(len(a), len(b))
	}
	return -1
}

// event is a token or a comment, in source order.
type event struct {
	comment      bool
	tok          token.Token
	lit          string
	startLine    int
	endLine      int
	tokensBefore int // tokens before this event
}

func scan(src []byte) (scanned, error) {
	var s scanner.Scanner
	var errs scanner.ErrorList
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	s.Init(file, src, func(pos token.Position, msg string) { errs.Add(pos, msg) }, scanner.ScanComments)

	var result scanned
	var events []event
	for {
		pos, tok, lit := s.Scan()
		line := fset.PositionFor(pos, false).Line
		if tok == token.COMMENT {
			events = append(events, event{comment: true, lit: lit, startLine: line, endLine: line + strings.Count(lit, "\n"), tokensBefore: len(result.tokens)})
			continue
		}
		if tok == token.EOF {
			break
		}
		events = append(events, event{tok: tok, lit: lit, startLine: line, endLine: line, tokensBefore: len(result.tokens)})
		result.tokens = append(result.tokens, item{tok, lit, line})
	}
	if errs.Len() > 0 {
		return scanned{}, errs.Err()
	}

	inOutput := false
	for i, e := range events {
		if !e.comment {
			inOutput = false
			continue
		}
		next, hasNext := nextToken(events, i)
		prevEndLine := 0
		if i > 0 && !events[i-1].comment {
			prevEndLine = events[i-1].endLine
		}
		kind := "detached"
		switch {
		case prevEndLine == e.startLine:
			kind = "inline"
		case hasNext && next.startLine <= e.endLine+1:
			kind = "before"
		}
		where := fmt.Sprintf("%s %d", kind, e.tokensBefore)
		inOutput = inOutput || isOutputMarker(e.lit)
		switch {
		case strings.Contains(e.lit, "alel:ignore"):
			result.kept = append(result.kept, "alel:ignore "+where)
		case inOutput || mustKeep(e.lit) || beforeCgoImport(result.tokens, e.tokensBefore):
			result.kept = append(result.kept, e.lit+"  ("+where+")")
		}
	}
	return result, nil
}

func nextToken(events []event, i int) (event, bool) {
	for _, e := range events[i+1:] {
		if !e.comment {
			return e, true
		}
	}
	return event{}, false
}

// isOutputMarker reports whether a comment starts the expected output of an
// Example function. go test compares it. Every line after it counts.
func isOutputMarker(comment string) bool {
	text := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(comment, "//")))
	return strings.HasPrefix(text, "output:") || strings.HasPrefix(text, "unordered output:")
}

// mustKeep reports whether a tool or the compiler reads the comment. Go
// takes //go:, //line and //export only with no space after the slashes.
func mustKeep(comment string) bool {
	if strings.HasPrefix(comment, "/*line ") {
		return true
	}
	for _, prefix := range []string{"//go:", "//line ", "//export "} {
		if strings.HasPrefix(comment, prefix) {
			return true
		}
	}
	text := strings.TrimSpace(strings.TrimPrefix(comment, "//"))
	for _, prefix := range []string{"+build", "nolint", "lint:", "Code generated"} {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

// beforeCgoImport reports whether the next token starts import "C". The
// comments before it are C code that cgo compiles.
func beforeCgoImport(tokens []item, next int) bool {
	return next+1 < len(tokens) && tokens[next].tok == token.IMPORT &&
		tokens[next+1].tok == token.STRING && tokens[next+1].lit == `"C"`
}
