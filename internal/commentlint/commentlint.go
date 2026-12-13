// Package commentlint checks the shape of Go comments against ADR-0017.
package commentlint

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strings"
)

// Limits from ADR-0017.
const (
	maxSentenceWords = 22
	maxIgnoreWords   = 10

	maxPackageDocLines     = 12
	maxMainPackageDocLines = 8
	maxExportedDocLines    = 8
	maxUnexportedDocLines  = 4
)

// Finding is one comment that breaks a rule.
type Finding struct {
	File    string
	Line    int
	Check   string
	Message string
}

func (f Finding) String() string {
	return fmt.Sprintf("%s:%d: [%s] %s", f.File, f.Line, f.Check, f.Message)
}

// Check returns the findings for one Go file, ordered by line.
// Generated files have none.
func Check(name string, src []byte) ([]Finding, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	if ast.IsGenerated(file) {
		return nil, nil
	}
	c := checker{fset: fset, name: name, isTest: strings.HasSuffix(name, "_test.go")}
	docs := c.collectDocs(file)
	escapedAt := map[int]bool{}
	for _, group := range file.Comments {
		if escaped(group) {
			escapedAt[c.fset.PositionFor(group.End(), false).Line] = true
		}
	}
	for _, group := range file.Comments {
		// An escape on the line above also covers a trailing comment. Editing
		// that line would put its code into the mutation diff.
		if escapedAt[c.fset.PositionFor(group.Pos(), false).Line-1] {
			continue
		}
		limit, isDoc := docs[group]
		c.group(group, limit, isDoc)
	}
	c.testDocs(file)
	slices.SortStableFunc(c.findings, func(a, b Finding) int { return cmp.Compare(a.Line, b.Line) })
	return c.findings, nil
}

type checker struct {
	fset     *token.FileSet
	name     string
	isTest   bool
	findings []Finding
}

func (c *checker) add(line int, check, message string) {
	c.findings = append(c.findings, Finding{File: c.name, Line: line, Check: check, Message: message})
}

// collectDocs maps each doc comment of the file to its line cap. A nil doc
// is added too. Nothing looks it up.
func (c *checker) collectDocs(file *ast.File) map[*ast.CommentGroup]int {
	docs := map[*ast.CommentGroup]int{file.Doc: maxPackageDocLines}
	if file.Name.Name == "main" {
		docs[file.Doc] = maxMainPackageDocLines
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			docs[n.Doc] = capFor(n.Name.Name)
		case *ast.GenDecl:
			docs[n.Doc] = capFor(declName(n))
		case *ast.TypeSpec:
			docs[n.Doc] = capFor(n.Name.Name)
		case *ast.ValueSpec:
			docs[n.Doc] = capFor(n.Names[0].Name)
		case *ast.Field:
			docs[n.Doc] = capFor(fieldName(n))
		}
		return true
	})
	return docs
}

func capFor(name string) int {
	if ast.IsExported(name) {
		return maxExportedDocLines
	}
	return maxUnexportedDocLines
}

// fieldName is the name of a struct field or interface method. An embedded
// type counts by its own name.
func fieldName(field *ast.Field) string {
	if len(field.Names) > 0 {
		return field.Names[0].Name
	}
	switch t := field.Type.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return fieldName(&ast.Field{Type: t.X})
	case *ast.SelectorExpr:
		return t.Sel.Name
	}
	return ""
}

// declName is the name of the first spec of a declaration, if it has one.
func declName(decl *ast.GenDecl) string {
	for _, spec := range decl.Specs {
		return specName(spec)
	}
	return ""
}

func specName(spec ast.Spec) string {
	switch spec := spec.(type) {
	case *ast.TypeSpec:
		return spec.Name.Name
	case *ast.ValueSpec:
		return spec.Names[0].Name
	}
	return ""
}

// testDocs flags a doc comment on a Test, Benchmark or Fuzz function.
func (c *checker) testDocs(file *ast.File) {
	if !c.isTest {
		return
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Doc == nil || fn.Recv != nil {
			continue
		}
		name := fn.Name.Name
		if !strings.HasPrefix(name, "Test") && !strings.HasPrefix(name, "Benchmark") && !strings.HasPrefix(name, "Fuzz") {
			continue
		}
		lines := c.lines(fn.Doc)
		if len(lines) == 0 || escaped(fn.Doc) {
			continue
		}
		c.add(lines[0].number, "test-doc", fmt.Sprintf("remove the doc comment on %s; put the behavior in the name or inline", name))
	}
}

type line struct {
	text   string
	number int
}

var directivePrefixes = []string{"go:", "line ", "export ", "alel:", "nolint", "lint:", "commentlint:", "+build"}

// lines returns the text lines of a comment group, without the comment
// markers and without directive lines.
func (c *checker) lines(group *ast.CommentGroup) []line {
	var out []line
	for _, comment := range group.List {
		start := c.fset.PositionFor(comment.Pos(), false).Line
		text := comment.Text
		if rest, ok := strings.CutPrefix(text, "//"); ok {
			if isDirective(rest) {
				continue
			}
			out = append(out, line{strings.TrimPrefix(rest, " "), start})
			continue
		}
		text = strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(text, "/*"), "*/"), " ")
		for i, l := range strings.Split(text, "\n") {
			out = append(out, line{l, start + i})
		}
	}
	return out
}

func isDirective(afterSlashes string) bool {
	for _, prefix := range directivePrefixes {
		if strings.HasPrefix(afterSlashes, prefix) {
			return true
		}
	}
	return false
}

func (c *checker) group(group *ast.CommentGroup, limit int, isDoc bool) {
	c.ignoreShape(group)
	if escaped(group) {
		return
	}
	lines := untilOutput(c.lines(group))
	if isDoc {
		count := 0
		for _, l := range lines {
			if strings.TrimSpace(l.text) != "" && !isCode(l.text) {
				count++
			}
		}
		if count > limit {
			c.add(lines[0].number, "doc-length", fmt.Sprintf("doc comment is %d lines (max %d); keep the contract, move the essay to docs/adr/", count, limit))
		}
	}
	for _, p := range paragraphs(lines) {
		for _, s := range sentences(p) {
			c.sentence(s)
		}
	}
}

// escaped reports whether the group carries //commentlint:ok. It needs a
// reason. Without one the group is checked as usual.
func escaped(group *ast.CommentGroup) bool {
	for _, comment := range group.List {
		if rest, ok := strings.CutPrefix(comment.Text, "//commentlint:ok"); ok && strings.HasPrefix(rest, " ") && strings.TrimSpace(rest) != "" {
			return true
		}
	}
	return false
}

// untilOutput cuts the lines at the expected output of an Example. It is
// program output, not prose.
func untilOutput(lines []line) []line {
	for i, l := range lines {
		text := strings.ToLower(l.text)
		if strings.HasPrefix(text, "output:") || strings.HasPrefix(text, "unordered output:") {
			return lines[:i]
		}
	}
	return lines
}

func (c *checker) ignoreShape(group *ast.CommentGroup) {
	for _, comment := range group.List {
		text := strings.Replace(comment.Text, "// alel:ignore", "//alel:ignore", 1)
		reason, ok := strings.CutPrefix(text, "//alel:ignore")
		if !ok {
			continue
		}
		reason = strings.TrimSpace(reason)
		line := c.fset.PositionFor(comment.Pos(), false).Line
		if slices.Contains([]string{"as above", "same", "see above"}, strings.ToLower(strings.TrimRight(reason, "."))) {
			c.add(line, "ignore-shape", fmt.Sprintf("drop the filler reason %q; say why or leave the directive bare", reason))
		} else if len(strings.Fields(reason)) > maxIgnoreWords {
			c.add(line, "ignore-shape", "shorten the //alel:ignore reason to 10 words or less, or drop it")
		}
	}
}

type paragraph struct {
	text string
	line int
}

var listMarker = regexp.MustCompile(`^\s+([-*]|\d+[.)])\s+`)

// isCode reports whether a comment line is indented code or a table row.
// A list item is not code.
func isCode(text string) bool {
	return strings.ContainsRune(" \t|", rune(text[0])) && !listMarker.MatchString(text)
}

// paragraphs splits comment lines into prose. A blank line ends a
// paragraph. An indented line is code, except a list item and its wrapped
// lines. A table row is skipped.
func paragraphs(lines []line) []paragraph {
	var out []paragraph
	var current []string
	start := 0
	inItem := false
	flush := func() {
		out = append(out, paragraph{strings.Join(current, " "), start})
		current = nil
		inItem = false
	}
	for _, l := range lines {
		switch {
		case listMarker.MatchString(l.text):
			flush()
			start = l.number
			current = append(current, listMarker.ReplaceAllString(l.text, ""))
			inItem = true
		case strings.TrimSpace(l.text) == "":
			flush()
		case isCode(l.text):
			if inItem {
				current = append(current, strings.TrimSpace(l.text))
			} else {
				flush()
			}
		default:
			if inItem {
				flush()
			}
			if len(current) == 0 {
				start = l.number
			}
			current = append(current, l.text)
		}
	}
	flush()
	return out
}

var (
	quoted  = regexp.MustCompile("`[^`]*`|\"[^\"]*\"")
	url     = regexp.MustCompile(`https?://\S+`)
	abbrevs = []string{"e.g.", "i.e.", "etc.", "vs.", "cf."}
)

// sentences splits a paragraph at ". ", "? " and "! ". A quoted string, a code
// span and a URL each count as one word.
func sentences(p paragraph) []paragraph {
	text := url.ReplaceAllString(quoted.ReplaceAllString(p.text, "X"), "X")
	var out []paragraph
	start := 0
	for i := 0; i < len(text); i++ {
		if !strings.ContainsRune(".?!", rune(text[i])) {
			continue
		}
		if i+1 < len(text) && text[i+1] != ' ' {
			continue
		}
		if slices.ContainsFunc(abbrevs, func(a string) bool { return strings.HasSuffix(text[:i+1], a) }) {
			continue
		}
		out = append(out, paragraph{strings.TrimSpace(text[start : i+1]), p.line})
		start = i + 1
	}
	if rest := strings.TrimSpace(text[start:]); rest != "" {
		out = append(out, paragraph{rest, p.line})
	}
	return out
}

func (c *checker) sentence(s paragraph) {
	if words := len(strings.Fields(s.text)); words > maxSentenceWords {
		c.add(s.line, "long-sentence", fmt.Sprintf("sentence has %d words (max %d); split it: %q", words, maxSentenceWords, excerpt(s.text)))
	}
	switch {
	case strings.Contains(s.text, ";"):
		c.add(s.line, "chained-clause", fmt.Sprintf("avoid ';'; split into short sentences: %q", excerpt(s.text)))
	case strings.Contains(s.text, ", so "):
		c.add(s.line, "chained-clause", fmt.Sprintf("avoid ', so'; split into short sentences: %q", excerpt(s.text)))
	case strings.Count(s.text, ": ") >= 2:
		c.add(s.line, "chained-clause", fmt.Sprintf("avoid two ':' in one sentence; split it: %q", excerpt(s.text)))
	}
}

func excerpt(text string) string {
	const max = 40
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	return string(runes[:max]) + "..."
}
