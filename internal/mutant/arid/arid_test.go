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

	"github.com/ibrhmkoz/alel/internal/mutant/arid"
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
	bare := fake("barelog", "barelog", nil, map[string][]string{"Sink": {"Info"}})
	src := `package p

import (
	"barelog"
	"example.com/catalog/foo"
	"example.com/mylog"
)

func f(b barelog.Sink, s mylog.Sink, c foo.Client) {
	b.Info()
	mylog.Debug()
	mylog.Open()
	s.Info()
	foo.Info()
	c.Info()
}
`
	// "log" in a parent segment of the path does not make foo a logging package.
	check(t, whys(find(t, src, mylog, foo, bare), src, "b.Info()", "mylog.Debug()", "mylog.Open()", "s.Info()", "foo.Info()", "c.Info()"), `b.Info(): logging
mylog.Debug(): logging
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

// The smallest span wins whatever the order of the spans in the file.
func TestWhyPicksTheSmallestOfNestedSpans(t *testing.T) {
	t.Parallel()
	src := `package p

import "log"

func f(x int) {
	if x > 1 {
		if x > 2 {
			log.Println("deep")
		}
		log.Println("shallow")
	}
	switch x {
	case 1:
		log.Println("a")
	}
}
`
	check(t, whys(find(t, src), src,
		`log.Println("deep")`,
		"if x > 2 {\n\t\t\tlog.Println(\"deep\")\n\t\t}",
		"if x > 1 {\n\t\tif x > 2 {\n\t\t\tlog.Println(\"deep\")\n\t\t}\n\t\tlog.Println(\"shallow\")\n\t}",
		"x > 1"),
		`log.Println("deep"): logging
if x > 2 {
			log.Println("deep")
		}: only arid statements
if x > 1 {
		if x > 2 {
			log.Println("deep")
		}
		log.Println("shallow")
	}: only arid statements
x > 1: only arid statements
`)
}

func TestWhyOfAFileWithNothingAridIsEmpty(t *testing.T) {
	t.Parallel()
	src := "package p\n\nfunc f(x int) int { return x + 1 }\n"
	var none arid.Spans
	for name, spans := range map[string]arid.Spans{"zero value": none, "found nothing": find(t, src)} {
		if got := spans.Why(0, len(src)); got != "" {
			t.Errorf("%s: Why = %q, want empty", name, got)
		}
	}
}

func TestAnErrorValueIsNoLogger(t *testing.T) {
	t.Parallel()
	src := `package p

func f(err error) {
	err.Error()
}
`
	check(t, whys(find(t, src), src, "err.Error()"), "err.Error(): -\n")
}

func TestOtherStandardCallsAreNotArid(t *testing.T) {
	t.Parallel()
	pr := fake("example.com/pr", "pr", []string{"Print"}, map[string][]string{"Printer": {"Print"}})
	src := `package p

import (
	"example.com/pr"
	"fmt"
)

func f(m map[int]int, s []int, p pr.Printer, c chan int) {
	pr.Print()
	p.Print()
	delete(m, 1)
	s = append(s, 1, 2)
	(fmt.Println)("parenthesized")
	<-c
}
`
	check(t, whys(find(t, src, pr), src, "pr.Print()", "p.Print()", "delete(m, 1)", "append(s, 1, 2)", `(fmt.Println)("parenthesized")`, "<-c"), `pr.Print(): -
p.Print(): -
delete(m, 1): -
append(s, 1, 2): -
(fmt.Println)("parenthesized"): logging
<-c: -
`)
}

func TestMetricsOfAPrometheusTypeAndTracingByPath(t *testing.T) {
	t.Parallel()
	prom := fake("example.com/x/prometheus", "prometheus", nil, map[string][]string{"Gauge": {"Set", "Reset"}})
	otel := fake("example.com/otel", "otel", nil, map[string][]string{"Tracer": {"AddEvent"}})
	trace := fake("example.com/x/trace", "trace", nil, map[string][]string{"Tracer": {"AddEvent"}})
	plain := fake("example.com/plain", "plain", nil, map[string][]string{"Tracer": {"AddEvent"}})
	src := `package p

import (
	"example.com/otel"
	"example.com/plain"
	"example.com/x/prometheus"
	"example.com/x/trace"
)

func f(g prometheus.Gauge, o otel.Tracer, t trace.Tracer, p plain.Tracer) {
	g.Set()
	g.Reset()
	o.AddEvent()
	t.AddEvent()
	p.AddEvent()
}
`
	check(t, whys(find(t, src, prom, otel, trace, plain), src, "g.Set()", "g.Reset()", "o.AddEvent()", "t.AddEvent()", "p.AddEvent()"), `g.Set(): metrics
g.Reset(): -
o.AddEvent(): tracing
t.AddEvent(): tracing
p.AddEvent(): -
`)
}

func TestOnlyFuncMainOfPackageMainIsProcessWiring(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ src, snippet, want string }{
		"a func sorting before main":    {"package main\n\nfunc aaa() {\n\tprintln(1)\n}\n", "{\n\tprintln(1)\n}", "-"},
		"a func sorting after main":     {"package main\n\nfunc zzz() {\n\tprintln(1)\n}\n", "{\n\tprintln(1)\n}", "-"},
		"main of a package before main": {"package aaa\n\nfunc main() {\n\tprintln(1)\n}\n", "{\n\tprintln(1)\n}", "-"},
		"main of a package after main":  {"package zzz\n\nfunc main() {\n\tprintln(1)\n}\n", "{\n\tprintln(1)\n}", "-"},
		"main of package main":          {"package main\n\nfunc main() {\n\tprintln(1)\n}\n", "{\n\tprintln(1)\n}", "process wiring"},
	} {
		got := strings.TrimSuffix(whys(find(t, c.src), c.src, c.snippet), "\n")
		if want := c.snippet + ": " + c.want; got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestAnElseIfChainAndAnEmptySwitch(t *testing.T) {
	t.Parallel()
	src := `package p

import "log"

func f(x int) {
	if x > 1 {
		log.Println("a")
	} else if x > 2 {
		log.Println("b")
	} else {
		log.Println("c")
	}
	switch x {
	}
	switch {
	case x > 0:
		log.Println("d")
		log.Println("e")
	}
}
`
	check(t, whys(find(t, src), src,
		"if x > 1 {\n\t\tlog.Println(\"a\")\n\t} else if x > 2 {\n\t\tlog.Println(\"b\")\n\t} else {\n\t\tlog.Println(\"c\")\n\t}",
		"switch x {\n\t}",
		"switch {\n\tcase x > 0:\n\t\tlog.Println(\"d\")\n\t\tlog.Println(\"e\")\n\t}"),
		`if x > 1 {
		log.Println("a")
	} else if x > 2 {
		log.Println("b")
	} else {
		log.Println("c")
	}: only arid statements
switch x {
	}: -
switch {
	case x > 0:
		log.Println("d")
		log.Println("e")
	}: only arid statements
`)
}

// func main whose body only logs is both process wiring and only arid
// statements, in one and the same span: the first reason wins.
func TestOfTwoReasonsForOneSpanTheFirstWins(t *testing.T) {
	t.Parallel()
	src := `package main

import "log"

func main() {
	log.Println("only")
}
`
	check(t, whys(find(t, src), src, "{\n\tlog.Println(\"only\")\n}", `log.Println("only")`), `{
	log.Println("only")
}: process wiring
log.Println("only"): logging
`)
}

func TestFprintToAFieldNamedStderrIsNotLogging(t *testing.T) {
	t.Parallel()
	src := `package p

import (
	"fmt"
	"io"
)

type config struct{ Stderr io.Writer }

func f(cfg config, ptr *config) {
	fmt.Fprintln(cfg.Stderr, "a")
	fmt.Fprintln(ptr.Stderr, "b")
}
`
	check(t, whys(find(t, src), src, `fmt.Fprintln(cfg.Stderr, "a")`, `fmt.Fprintln(ptr.Stderr, "b")`), `fmt.Fprintln(cfg.Stderr, "a"): -
fmt.Fprintln(ptr.Stderr, "b"): -
`)
}
