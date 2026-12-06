package arid_test

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"sync"
	"testing"

	"github.com/ibrhmkoz/alel/internal/arid"
)

var (
	importerOnce sync.Once
	stdImporter  types.Importer
	importerMu   sync.Mutex
)

type lockedImporter struct{}

func (lockedImporter) Import(path string) (*types.Package, error) {
	importerOnce.Do(func() { stdImporter = importer.Default() })
	importerMu.Lock()
	defer importerMu.Unlock()
	return stdImporter.Import(path)
}

// fake is a package that can be imported by path: its functions and its
// types, each with methods, take no arguments and return nothing.
func fake(path, name string, funcs []string, typeMethods map[string][]string) *types.Package {
	pkg := types.NewPackage(path, name)
	sig := types.NewSignatureType(nil, nil, nil, nil, nil, false)
	for _, f := range funcs {
		pkg.Scope().Insert(types.NewFunc(token.NoPos, pkg, f, sig))
	}
	for typeName, methods := range typeMethods {
		named := types.NewNamed(types.NewTypeName(token.NoPos, pkg, typeName, nil), types.NewStruct(nil, nil), nil)
		recv := types.NewVar(token.NoPos, pkg, "r", named)
		for _, m := range methods {
			named.AddMethod(types.NewFunc(token.NoPos, pkg, m, types.NewSignatureType(recv, nil, nil, nil, nil, false)))
		}
		pkg.Scope().Insert(named.Obj())
	}
	pkg.MarkComplete()
	return pkg
}

type importerFunc func(path string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

// find parses and type-checks src and returns its arid spans. Imports
// resolve to the fake packages first, then to the standard library.
func find(t *testing.T, src string, fakes ...*types.Package) arid.Spans {
	t.Helper()
	imp := importerFunc(func(path string) (*types.Package, error) {
		for _, f := range fakes {
			if f.Path() == path {
				return f, nil
			}
		}
		return lockedImporter{}.Import(path)
	})
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	if _, err := (&types.Config{Importer: imp}).Check(file.Name.Name, fset, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	return arid.Find(fset, file, info)
}

// whys returns why each snippet is arid, one line per snippet, "-" for none.
func whys(spans arid.Spans, src string, snippets ...string) string {
	var b strings.Builder
	for _, snippet := range snippets {
		from := strings.Index(src, snippet)
		if from < 0 {
			panic("no " + snippet)
		}
		why := spans.Why(from, from+len(snippet))
		if why == "" {
			why = "-"
		}
		fmt.Fprintf(&b, "%s: %s\n", snippet, why)
	}
	return b.String()
}

func check(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestLoggingCallsAreArid(t *testing.T) {
	t.Parallel()
	src := `package p

import (
	"fmt"
	"log"
	"log/slog"
	"os"
)

func f(x int) {
	log.Printf("a %d", x)
	slog.Info("b")
	fmt.Println("c")
	fmt.Fprintln(os.Stderr, "d")
	fmt.Fprintln(os.Stdout, "e")
	log.Fatal("g")
	fmt.Sprintf("h")
	fmt.Fprintf(os.Stdin, "i")
	log.Panic("j")
	fmt.Sprint(os.Stderr)
}
`
	check(t, whys(find(t, src), src,
		`log.Printf("a %d", x)`, `slog.Info("b")`, `fmt.Println("c")`, `fmt.Fprintln(os.Stderr, "d")`, `fmt.Fprintln(os.Stdout, "e")`,
		`log.Fatal("g")`, `fmt.Sprintf("h")`, `fmt.Fprintf(os.Stdin, "i")`, `log.Panic("j")`, `fmt.Sprint(os.Stderr)`), `log.Printf("a %d", x): logging
slog.Info("b"): logging
fmt.Println("c"): logging
fmt.Fprintln(os.Stderr, "d"): logging
fmt.Fprintln(os.Stdout, "e"): logging
log.Fatal("g"): -
fmt.Sprintf("h"): -
fmt.Fprintf(os.Stdin, "i"): -
log.Panic("j"): -
fmt.Sprint(os.Stderr): -
`)
}

func TestFprintToAWriterThatIsNotAStreamIsNotLogging(t *testing.T) {
	t.Parallel()
	src := `package p

import (
	"fmt"
	"io"
)

func f(w io.Writer) {
	fmt.Fprintln(w, "to a writer")
	fmt.Println("to the process")
}
`
	check(t, whys(find(t, src), src, `fmt.Fprintln(w, "to a writer")`, `fmt.Println("to the process")`), `fmt.Fprintln(w, "to a writer"): -
fmt.Println("to the process"): logging
`)
}

func TestAMethodOfALoggerIsLoggingOnlyForALogMethod(t *testing.T) {
	t.Parallel()
	app := fake("example.com/app", "app", nil, map[string][]string{"Logger": {"Infof", "Save"}, "Store": {"Infof"}})
	src := `package p

import "example.com/app"

func f(l app.Logger, p *app.Logger, s app.Store) {
	l.Infof()
	p.Infof()
	l.Save()
	s.Infof()
}
`
	check(t, whys(find(t, src, app), src, `l.Infof()`, `p.Infof()`, `l.Save()`, `s.Infof()`), `l.Infof(): logging
p.Infof(): logging
l.Save(): -
s.Infof(): -
`)
}

func TestAPackageWithLogInItsNameLogs(t *testing.T) {
	t.Parallel()
	mylog := fake("example.com/mylog", "mylog", []string{"Debug", "Open"}, map[string][]string{"Sink": {"Info"}})
	foo := fake("example.com/catalog/foo", "foo", []string{"Info"}, map[string][]string{"Client": {"Info"}})
	src := `package p

import (
	"example.com/catalog/foo"
	"example.com/mylog"
)

func f(s mylog.Sink, c foo.Client) {
	mylog.Debug()
	mylog.Open()
	s.Info()
	foo.Info()
	c.Info()
}
`
	// "log" in a parent segment of the path does not make foo a logging package.
	check(t, whys(find(t, src, mylog, foo), src, "mylog.Debug()", "mylog.Open()", "s.Info()", "foo.Info()", "c.Info()"), `mylog.Debug(): logging
mylog.Open(): -
s.Info(): logging
foo.Info(): -
c.Info(): -
`)
}

func TestMetricsCallsAreArid(t *testing.T) {
	t.Parallel()
	metrics := fake("example.com/metrics", "metrics", []string{"Inc", "Flush"}, nil)
	prom := fake("example.com/x/prometheus", "prometheus", []string{"Observe"}, nil)
	counters := fake("example.com/metric", "metric", nil, map[string][]string{"Counter": {"Inc", "Reset"}})
	src := `package p

import (
	"example.com/metric"
	"example.com/metrics"
	"example.com/x/prometheus"
)

func f(c metric.Counter) {
	metrics.Inc()
	metrics.Flush()
	prometheus.Observe()
	c.Inc()
	c.Reset()
}
`
	check(t, whys(find(t, src, metrics, prom, counters), src, "metrics.Inc()", "metrics.Flush()", "prometheus.Observe()", "c.Inc()", "c.Reset()"), `metrics.Inc(): metrics
metrics.Flush(): metrics
prometheus.Observe(): metrics
c.Inc(): metrics
c.Reset(): -
`)
}

func TestTracingCallsAreArid(t *testing.T) {
	t.Parallel()
	otel := fake("example.com/otel/trace", "trace", nil, map[string][]string{"Tracer": {"End", "Start"}})
	app := fake("example.com/app", "app", nil, map[string][]string{"SpanRecorder": {"Finish", "Save"}, "Job": {"Finish"}})
	src := `package p

import (
	"example.com/app"
	"example.com/otel/trace"
)

func f(t trace.Tracer, s app.SpanRecorder, j app.Job) {
	t.End()
	t.Start()
	s.Finish()
	s.Save()
	j.Finish()
}
`
	check(t, whys(find(t, src, otel, app), src, "t.End()", "t.Start()", "s.Finish()", "s.Save()", "j.Finish()"), `t.End(): tracing
t.Start(): -
s.Finish(): tracing
s.Save(): -
j.Finish(): -
`)
}

func TestACapacityHintIsArid(t *testing.T) {
	t.Parallel()
	src := `package p

func f(n int) {
	_ = make([]int, 0, n+1)
	_ = make([]int, n+2)
	_ = make(map[string]int, n+3)
	_ = make(chan int, n+4)
	_ = make(map[string]int)
	_ = new(int)
	_ = len("x")
}
`
	check(t, whys(find(t, src), src, "n+1", "n+2", "n+3", "n+4", "make(map[string]int)", "make([]int, 0, n+1)"), `n+1: capacity hint
n+2: -
n+3: capacity hint
n+4: -
make(map[string]int): -
make([]int, 0, n+1): -
`)
}

func TestABlockOrIfOfOnlyAridStatementsIsArid(t *testing.T) {
	t.Parallel()
	src := `package p

import "log"

func work() {}

func f(x int) {
	if x > 1 {
		log.Println("a")
	}
	if x > 2 {
		log.Println("b")
	} else {
		log.Println("c")
	}
	if x > 3 {
		log.Println("d")
	} else {
		work()
	}
	if x > 4 {
		log.Println("e")
		work()
	}
	if x > 5 {
	}
	{
		log.Println("f")
		log.Println("g")
	}
	{
		log.Println("h")
		work()
	}
	{
	}
}
`
	check(t, whys(find(t, src), src,
		"if x > 1 {\n\t\tlog.Println(\"a\")\n\t}",
		"if x > 2 {\n\t\tlog.Println(\"b\")\n\t} else {\n\t\tlog.Println(\"c\")\n\t}",
		"if x > 3 {\n\t\tlog.Println(\"d\")\n\t} else {\n\t\twork()\n\t}",
		"if x > 4 {\n\t\tlog.Println(\"e\")\n\t\twork()\n\t}",
		"if x > 5 {\n\t}",
		"{\n\t\tlog.Println(\"f\")\n\t\tlog.Println(\"g\")\n\t}",
		"{\n\t\tlog.Println(\"h\")\n\t\twork()\n\t}",
		"{\n\t}\n}\n"),
		`if x > 1 {
		log.Println("a")
	}: only arid statements
if x > 2 {
		log.Println("b")
	} else {
		log.Println("c")
	}: only arid statements
if x > 3 {
		log.Println("d")
	} else {
		work()
	}: -
if x > 4 {
		log.Println("e")
		work()
	}: -
if x > 5 {
	}: -
{
		log.Println("f")
		log.Println("g")
	}: only arid statements
{
		log.Println("h")
		work()
	}: -
{
	}
}
: -
`)
}

func TestASwitchOfOnlyAridStatementsIsArid(t *testing.T) {
	t.Parallel()
	src := `package p

import "log"

func work() {}

func f(x int, v any) {
	switch x {
	case 1:
		log.Println("a")
	case 2:
		log.Println("b")
	}
	switch x {
	case 1:
		log.Println("c")
	case 2:
		work()
	}
	switch x {
	case 1:
	}
	switch v.(type) {
	case int:
		log.Println("d")
	}
	switch v.(type) {
	case int:
		work()
	}
}
`
	check(t, whys(find(t, src), src,
		"switch x {\n\tcase 1:\n\t\tlog.Println(\"a\")\n\tcase 2:\n\t\tlog.Println(\"b\")\n\t}",
		"switch x {\n\tcase 1:\n\t\tlog.Println(\"c\")\n\tcase 2:\n\t\twork()\n\t}",
		"switch x {\n\tcase 1:\n\t}",
		"switch v.(type) {\n\tcase int:\n\t\tlog.Println(\"d\")\n\t}",
		"switch v.(type) {\n\tcase int:\n\t\twork()\n\t}"),
		`switch x {
	case 1:
		log.Println("a")
	case 2:
		log.Println("b")
	}: only arid statements
switch x {
	case 1:
		log.Println("c")
	case 2:
		work()
	}: -
switch x {
	case 1:
	}: -
switch v.(type) {
	case int:
		log.Println("d")
	}: only arid statements
switch v.(type) {
	case int:
		work()
	}: -
`)
}

func TestTheBodyOfMainOfAMainPackageIsArid(t *testing.T) {
	t.Parallel()
	src := `package main

func work() int { return 1 }

type T struct{}

func (T) main() { work() }

func main() {
	work()
}
`
	check(t, whys(find(t, src), src, "{ work() }", "{\n\twork()\n}"), `{ work() }: -
{
	work()
}: process wiring
`)
	other := `package p

func main() {
	println(1)
}
`
	check(t, whys(find(t, other), other, "{\n\tprintln(1)\n}"), `{
	println(1)
}: -
`)
}

func TestTheSmallestSpanWins(t *testing.T) {
	t.Parallel()
	src := `package main

import "log"

func main() {
	println(len(log.Prefix()))
	if len(log.Prefix()) > 0 {
		log.Println("inside")
	}
}
`
	check(t, whys(find(t, src), src, `log.Println("inside")`, "len(log.Prefix()) > 0 {\n\t\tlog.Println(\"inside\")\n\t}", "println(len(log.Prefix()))"), `log.Println("inside"): logging
len(log.Prefix()) > 0 {
		log.Println("inside")
	}: only arid statements
println(len(log.Prefix())): process wiring
`)
}

// The smallest span wins even when a wider one comes after it.
func TestWhyPicksTheSmallestOfThreeSpans(t *testing.T) {
	t.Parallel()
	spans := arid.Spans{{From: 0, To: 100, Why: "wide"}, {From: 10, To: 20, Why: "small"}, {From: 0, To: 50, Why: "middle"}}
	if got := spans.Why(12, 15); got != "small" {
		t.Errorf("Why(12, 15) = %q, want small", got)
	}
	if got := spans.Why(30, 40); got != "middle" {
		t.Errorf("Why(30, 40) = %q, want middle", got)
	}
}

func TestWhyOfNothingIsEmpty(t *testing.T) {
	t.Parallel()
	var none arid.Spans
	if got := none.Why(0, 10); got != "" {
		t.Errorf("Why on no spans = %q", got)
	}
	spans := arid.Spans{{From: 10, To: 20, Why: "a"}, {From: 12, To: 15, Why: "b"}}
	for _, c := range []struct {
		from, to int
		want     string
	}{
		{10, 20, "a"}, {12, 15, "b"}, {11, 14, "a"}, {9, 12, ""}, {18, 21, ""}, {13, 13, "b"},
	} {
		if got := spans.Why(c.from, c.to); got != c.want {
			t.Errorf("Why(%d, %d) = %q, want %q", c.from, c.to, got, c.want)
		}
	}
}
