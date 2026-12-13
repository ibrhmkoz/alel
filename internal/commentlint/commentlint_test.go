package commentlint

import (
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

type findings []Finding

func (f findings) String() string {
	lines := make([]string, len(f))
	for i, finding := range f {
		lines[i] = finding.String()
	}
	return strings.Join(lines, "\n")
}

func TestLongSentence(t *testing.T) {
	t.Parallel()
	src := `package p

// Up makes a VM ready for programs and returns it, running, with files copied and the repo synced and a session in place.
// Short one.
func Up() {}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:3: [long-sentence] sentence has 23 words (max 22); split it: "Up makes a VM ready for programs and ret..."
	`)
}

func TestSentenceSplitting(t *testing.T) {
	t.Parallel()
	src := `package p

// One two three four five six seven eight nine ten. One two three four five six seven eight nine ten.
// Use a cache for the rows here, e.g. a map or a list, i.e. a slice, and keep it small and fast for every call.
// A code span ` + "`one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen`" + ` is one word.
// See https://example.com/a/very/long/path/that/is/one/word/only/yes and then stop.
// Is it? Yes! It is.
func Up() {}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:3: [long-sentence] sentence has 25 words (max 22); split it: "Use a cache for the rows here, e.g. a ma..."
	`)
}

func TestChainedClause(t *testing.T) {
	t.Parallel()
	src := `package p

// A short turn can end between two polls; we never see it.
//
// It waits, so it is slow.
//
// Notes: first: second.
//
// Known limit: one colon is fine.
//
// It reads file:line and 10:30 fine.
//
// A code span ` + "`a; b`" + ` is fine.
func Up() {}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:3: [chained-clause] avoid ';'; split into short sentences: "A short turn can end between two polls; ..."
		p.go:5: [chained-clause] avoid ', so'; split into short sentences: "It waits, so it is slow."
		p.go:7: [chained-clause] avoid two ':' in one sentence; split it: "Notes: first: second."
	`)
}

func TestIndentedCodeTablesAndDirectivesAreNotProse(t *testing.T) {
	t.Parallel()
	src := `package p

// Run it:
//
//	go run ./x; go run ./y, so there
//
// | a; b | c, so d |
//
//go:noinline
func Up() {}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), "")
}

func TestListItemsAreOwnSentences(t *testing.T) {
	t.Parallel()
	src := `package p

// Rules:
//   - One two three four five six seven eight nine ten
//     eleven twelve thirteen.
//   - Short.
//   - A thing; another thing.
//
// 1. Numbered; item.
func Up() {}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:7: [chained-clause] avoid ';'; split into short sentences: "A thing; another thing."
		p.go:9: [chained-clause] avoid ';'; split into short sentences: "Numbered; item."
	`)
}

func TestInlineAndBlockCommentsAreProse(t *testing.T) {
	t.Parallel()
	src := `package p

func f() {
	x := 1 // one; two
	/* three
four, so five */
	_ = x
}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:4: [chained-clause] avoid ';'; split into short sentences: "one; two"
		p.go:5: [chained-clause] avoid ', so'; split into short sentences: "three four, so five"
	`)
}

func TestDocLength(t *testing.T) {
	t.Parallel()
	src := `package p

// Exported is long.
// Two.
// Three.
// Four.
// Five.
// Six.
// Seven.
// Eight.
// Nine.
func Exported() {}

// unexported is long.
// Two.
// Three.
// Four.
// Five.
func unexported() {}

// Fine has a blank line.
//
// Two.
// Three.
// Four.
func Fine() {}

type T struct {
	// A is long.
	// Two.
	// Three.
	// Four.
	// Five.
	A int
	// b is long.
	// Two.
	// Three.
	// Four.
	// Five.
	b int
}

func f() {
	// Inline comments have no length cap.
	// Two.
	// Three.
	// Four.
	// Five.
	// Six.
	// Seven.
	// Eight.
	// Nine.
	// Ten.
	_ = 1
}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:3: [doc-length] doc comment is 9 lines (max 8); keep the contract, move the essay to docs/adr/
		p.go:14: [doc-length] doc comment is 5 lines (max 4); keep the contract, move the essay to docs/adr/
		p.go:35: [doc-length] doc comment is 5 lines (max 4); keep the contract, move the essay to docs/adr/
	`)
}

func TestPackageDocCaps(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("// Line.\n", 9)
	lib, err := Check("p.go", []byte(body+"package p\n"))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(lib).String(), "")

	body = strings.Repeat("// Line.\n", 13)
	lib, err = Check("p.go", []byte(body+"package p\n"))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(lib).String(), `
		p.go:1: [doc-length] doc comment is 13 lines (max 12); keep the contract, move the essay to docs/adr/
	`)

	body = strings.Repeat("// Line.\n", 9)
	cmd, err := Check("main.go", []byte(body+"package main\n"))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(cmd).String(), `
		main.go:1: [doc-length] doc comment is 9 lines (max 8); keep the contract, move the essay to docs/adr/
	`)
}

func TestTestDoc(t *testing.T) {
	t.Parallel()
	src := `package p

import "testing"

// A drop makes the call fail.
func TestRide(t *testing.T) {}

// BenchmarkX says what it does.
func BenchmarkX(b *testing.B) {}

// Helper builds a value.
func helper() {}

//go:noinline
func TestOnlyDirective(t *testing.T) {}

// Kept for a reason.
//commentlint:ok an issue link
func TestEscaped(t *testing.T) {}
`
	got, err := Check("p_test.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p_test.go:5: [test-doc] remove the doc comment on TestRide; put the behavior in the name or inline
		p_test.go:8: [test-doc] remove the doc comment on BenchmarkX; put the behavior in the name or inline
	`)

	notTest, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(notTest).String(), "")
}

func TestIgnoreShape(t *testing.T) {
	t.Parallel()
	src := `package p

func f() {
	_ = 1 //alel:ignore
	_ = 2 //alel:ignore short reason
	_ = 3 //alel:ignore as above
	_ = 4 //alel:ignore Same.
	_ = 5 //alel:ignore one two three four five six seven eight nine ten
	_ = 6 //alel:ignore one two three four five six seven eight nine ten eleven
	_ = 7 // prose that names alel:ignore in passing, one two three four five six seven eight nine ten eleven
}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:6: [ignore-shape] drop the filler reason "as above"; say why or leave the directive bare
		p.go:7: [ignore-shape] drop the filler reason "Same."; say why or leave the directive bare
		p.go:9: [ignore-shape] shorten the //alel:ignore reason to 10 words or less, or drop it
	`)
}

func TestEscapeNeedsAReason(t *testing.T) {
	t.Parallel()
	src := `package p

// A table; with a semicolon.
//commentlint:ok protocol sample
func A() {}

// A table; with a semicolon.
//commentlint:ok
func B() {}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:7: [chained-clause] avoid ';'; split into short sentences: "A table; with a semicolon."
	`)
}

func TestGeneratedFilesAreSkipped(t *testing.T) {
	t.Parallel()
	src := `// Code generated by tool. DO NOT EDIT.

package p

// A; b.
func A() {}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), "")
}

func TestFindingsAreOrderedByLine(t *testing.T) {
	t.Parallel()
	src := `package p

// A; b.
func A() {}

func f() {
	_ = 1 // c; d
}

// E; f.
func E() {}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	lines := []int{}
	for _, finding := range got {
		lines = append(lines, finding.Line)
	}
	if len(lines) != 3 || lines[0] != 3 || lines[1] != 7 || lines[2] != 10 {
		t.Fatalf("got lines %v, want [3 7 10]", lines)
	}
}

func TestSyntaxErrorIsReported(t *testing.T) {
	t.Parallel()
	if _, err := Check("p.go", []byte("package")); err == nil {
		t.Fatal("got no error, want a parse error")
	}
}

func TestExampleOutputIsNotProse(t *testing.T) {
	t.Parallel()
	src := `package p

func ExampleF() {
	f()
	// Output: a; b, so c
	// d: e: f
}
`
	got, err := Check("p_test.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), "")
}

func TestDocLengthByKindOfDeclaration(t *testing.T) {
	t.Parallel()
	src := `package p

// A.
// B.
// C.
// D.
// E.
type lowerType int

// A.
// B.
// C.
// D.
// E.
type UpperType int

// A.
// B.
// C.
// D.
// E.
var lowerVar = 1

// A.
// B.
// C.
// D.
// E.
var (
	lowerGroup = 1
)

// A.
// B.
// C.
// D.
// E.
const (
	UpperGroup = 1
)

const (
	// A.
	// B.
	// C.
	// D.
	// E.
	UpperSpec = 1
	// A.
	// B.
	// C.
	// D.
	// E.
	lowerSpec = 2
)

type (
	// A.
	// B.
	// C.
	// D.
	// E.
	lowerInGroup int
	// A.
	// B.
	// C.
	// D.
	// E.
	UpperInGroup int
)

type I interface {
	// A.
	// B.
	// C.
	// D.
	// E.
	Upper()
	// A.
	// B.
	// C.
	// D.
	// E.
	lower()
}

type S struct {
	// A.
	// B.
	// C.
	// D.
	// E.
	Upper int
	// A.
	// B.
	// C.
	// D.
	// E.
	lower int
	// A.
	// B.
	// C.
	// D.
	// E.
	fmt.Stringer
	// A.
	// B.
	// C.
	// D.
	// E.
	*other
	// A.
	// B.
	// C.
	// D.
	// E.
	UpperEmbedded
	// A.
	// B.
	// C.
	// D.
	// E.
	p.lowerSel
}

const ()
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:3: [doc-length] doc comment is 5 lines (max 4); keep the contract, move the essay to docs/adr/
		p.go:17: [doc-length] doc comment is 5 lines (max 4); keep the contract, move the essay to docs/adr/
		p.go:24: [doc-length] doc comment is 5 lines (max 4); keep the contract, move the essay to docs/adr/
		p.go:49: [doc-length] doc comment is 5 lines (max 4); keep the contract, move the essay to docs/adr/
		p.go:58: [doc-length] doc comment is 5 lines (max 4); keep the contract, move the essay to docs/adr/
		p.go:79: [doc-length] doc comment is 5 lines (max 4); keep the contract, move the essay to docs/adr/
		p.go:94: [doc-length] doc comment is 5 lines (max 4); keep the contract, move the essay to docs/adr/
		p.go:106: [doc-length] doc comment is 5 lines (max 4); keep the contract, move the essay to docs/adr/
		p.go:118: [doc-length] doc comment is 5 lines (max 4); keep the contract, move the essay to docs/adr/
	`)
}

func TestParagraphs(t *testing.T) {
	t.Parallel()
	twelve := "one two three four five six seven eight nine ten eleven twelve"
	src := "package p\n\n" +
		"// " + twelve + "\n//\n// " + twelve + "\n" +
		"func A() {}\n\n" +
		"// " + twelve + "\n//\tcode\n// " + twelve + "\n" +
		"func B() {}\n\n" +
		"// " + twelve + "\n//   - " + twelve + "\n" +
		"func C() {}\n\n" +
		"// " + twelve + "\n// | " + twelve + "\n// " + twelve + "\n" +
		"func D() {}\n\n" +
		"// " + twelve + "\n// " + twelve + "\n" +
		"func E() {}\n\n" +
		"// " + twelve + "\n//   - " + twelve + " " + twelve + "\n" +
		"func F() {}\n\n" +
		"// " + twelve + "\n//   - " + twelve + "\n// " + twelve + "\n" +
		"func G() {}\n"
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:22: [long-sentence] sentence has 24 words (max 22); split it: "one two three four five six seven eight ..."
		p.go:27: [long-sentence] sentence has 24 words (max 22); split it: "one two three four five six seven eight ..."
	`)
}

func TestTestDocFindingComesInLineOrder(t *testing.T) {
	t.Parallel()
	src := `package p

// Does it.
func TestX(t *testing.T) {}

// A; b.
func g() {}
`
	got, err := Check("p_test.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p_test.go:3: [test-doc] remove the doc comment on TestX; put the behavior in the name or inline
		p_test.go:6: [chained-clause] avoid ';'; split into short sentences: "A; b."
	`)
}

func TestIndentedCodeIsNotCountedInDocLength(t *testing.T) {
	t.Parallel()
	src := `package p

// Usage:
//
//	go run ./a
//	go run ./b
//	go run ./c
//	go run ./d
//	go run ./e
//
// | a | b |
// | c | d |
//
// One.
// Two.
func Up() {}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), "")
}

func TestWrappedListItemLinesAreChecked(t *testing.T) {
	t.Parallel()
	src := `package p

// Rules:
//   - One two three four five six seven eight nine ten eleven
//     twelve thirteen fourteen fifteen sixteen seventeen
//     eighteen nineteen twenty twenty-one twenty-two twenty-three.
//   - Short.
//     Wrapped; here.
//
// Plain text.
//
//	code
//   - Item
//
//     after a blank line; not part of the item.
func Up() {}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:4: [long-sentence] sentence has 23 words (max 22); split it: "One two three four five six seven eight ..."
		p.go:7: [chained-clause] avoid ';'; split into short sentences: "Wrapped; here."
	`)
}

func TestQuotedStringsAndURLsAreOneWord(t *testing.T) {
	t.Parallel()
	src := `package p

// Examples: "[done]: fix item 4" and "a; b, so c".
//
// See https://example.com/a;b?c=d: e: f for it.
func Up() {}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), "")
}

func TestExcerptCutsRunesNotBytes(t *testing.T) {
	t.Parallel()
	src := `package p

// ` + strings.Repeat("→", 45) + `; end.
func Up() {}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:3: [chained-clause] avoid ';'; split into short sentences: "`+strings.Repeat("→", 40)+`..."
	`)
}

func TestIgnoreFillerHasItsOwnMessage(t *testing.T) {
	t.Parallel()
	src := `package p

func f() {
	_ = 1 // alel:ignore as above
	_ = 2 //alel:ignore one two three four five six seven eight nine ten eleven
	_ = 3 //alel:ignorex
}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:4: [ignore-shape] drop the filler reason "as above"; say why or leave the directive bare
		p.go:5: [ignore-shape] shorten the //alel:ignore reason to 10 words or less, or drop it
	`)
}

func TestEscapeNeedsASpaceBeforeTheReason(t *testing.T) {
	t.Parallel()
	src := `package p

// A; b.
//commentlint:okay reason
func A() {}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:3: [chained-clause] avoid ';'; split into short sentences: "A; b."
	`)
}

func TestEscapeAboveCoversATrailingComment(t *testing.T) {
	t.Parallel()
	src := `package p

func f() {
	//commentlint:ok pinned by the mutation gate
	g() // one; two
	h() // three; four
}
`
	got, err := Check("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, findings(got).String(), `
		p.go:6: [chained-clause] avoid ';'; split into short sentences: "three; four"
	`)
}
