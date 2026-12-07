// Package matrix holds the kill matrix of Go packages as data: which
// test kills which mutant. It has three tables, mutants, tests and results,
// ready for SQL, and reads and writes them as ndjson.
//
// It computes nothing. The matrix is made by package mutate, and read by
// the tools that score it.
package matrix

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Matrix holds one row per mutant, one per test and one per mutant and test
// that ran. Its three slices map to three tables, ready for SQL.
type Matrix struct {
	Mutants []Mutant
	Tests   []Test
	Results []Result
	// Skipped lists the generated files left unmutated.
	Skipped []string
	// Candidates is how many mutants were on offer before Pick kept one
	// per line; 0 when unknown.
	Candidates int
	// Ignored lists the lines left out by alel:ignore, with their reasons.
	Ignored []Ignored
	// TimeoutBudget is the budget the run had, 0 for none. Unrechecked
	// counts the timeouts taken as final once it was spent.
	TimeoutBudget time.Duration
	Unrechecked   int
}

// Ignored is a line a //alel:ignore comment kept out of the run.
type Ignored struct {
	Path   string
	Line   int
	Reason string
}

// Mutant is a mutant of one package. Compiled is false when the mutant did
// not build; it then has no results.
type Mutant struct {
	ID   int    `json:"id"`
	Pkg  string `json:"pkg"`
	File string `json:"file"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
	// Operator is a mutant.Operator, held as a string so that reading the
	// tables needs nothing of the package that finds mutants.
	Operator   string `json:"operator"`
	Node       string `json:"node"`
	Original   string `json:"original"`
	Mutated    string `json:"mutated"`
	Equivalent string `json:"equivalent"`
	// Always is "true" or "false" when the mutant makes a comparison
	// constant (mutant.Mutant.Always).
	Always string `json:"always"`
	// ErrorPath is set when the mutant is in an error path
	// (mutant.Mutant.ErrorPath).
	ErrorPath bool   `json:"error_path"`
	Repaired  bool   `json:"repaired"`
	Arid      string `json:"arid"`
	Compiled  bool   `json:"compiled"`
	// Schema is set when the mutant ran in its package's schema binary
	// rather than in a build of its own; BuildMS is then its share of the
	// schema build.
	Schema  bool    `json:"schema"`
	BuildMS float64 `json:"build_ms"`
	// Path is the file's absolute path; it stays out of the tables, which
	// are meant to be shared.
	Path string `json:"-"`
	// Passed, on a verdict reused from the cache, is how many tests passed
	// against the mutant in the run that found it, whose results the
	// matrix does not hold. It stays out of the tables too.
	Passed int `json:"-"`
	// PassedBy, likewise, names those tests, in test order.
	PassedBy []string `json:"-"`
	// Verdict, if set, is what the mutant's outcome is before any result
	// is read. A verdict reused from the cache sets it, because the
	// results of the run that found it are gone. Verdict, Passed and
	// PassedBy are not written to or read from the tables.
	Verdict Verdict `json:"-"`
}

// TestState says whether a test is in the matrix. Flaky and failing tests
// are not: a mutant they fail on says nothing about the mutant.
type TestState string

const (
	OK      TestState = "ok"
	Flaky   TestState = "flaky"
	Failing TestState = "failing"
)

// Test is a leaf test: a subtest with no subtests of its own, or a
// top-level test, example or fuzz target with none. Table-driven tests put
// many cases in one top-level test, so leaves keep the matrix from
// collapsing them into one column.
//
// Leaves of one top-level test run in one process. BaselineMS is the median
// time of that process on the unmutated package.
type Test struct {
	ID         int       `json:"id"`
	Pkg        string    `json:"pkg"`
	Name       string    `json:"name"`
	BaselineMS float64   `json:"baseline_ms"`
	State      TestState `json:"state"`
}

type Status string

const (
	Killed   Status = "killed"
	Survived Status = "survived"
	// Timeout is not a kill: a mutant that only slows a test down may
	// still be equivalent.
	Timeout Status = "timeout"
	// FlakyKill is a test that, with Confirm, failed against the mutant
	// but passed when run against it again, or passed against it or
	// failed against the original code once run alone. It is not a kill.
	FlakyKill Status = "flaky"
)

type Verdict string

const (
	VerdictKilled     Verdict = "killed"
	VerdictSurvived   Verdict = "survived"
	VerdictTimeout    Verdict = "timeout"
	VerdictNotCovered Verdict = "not covered"
	VerdictNoBuild    Verdict = "build error"
)

// Verdicts returns each mutant's verdict, by id: killed if a test killed
// it, else timeout if a run timed out, else survived, or not covered when
// no test reached it in the baseline (every run skipped). A mutant with a
// Verdict starts from it, and the results go on top.
func (m *Matrix) Verdicts() map[int]Verdict {
	v := map[int]Verdict{}
	for _, mu := range m.Mutants {
		switch {
		case mu.Verdict != "":
			v[mu.ID] = mu.Verdict
		case !mu.Compiled:
			v[mu.ID] = VerdictNoBuild
		default:
			v[mu.ID] = VerdictNotCovered
		}
	}
	for _, r := range m.Results {
		switch {
		case r.Status == Killed:
			v[r.MutantID] = VerdictKilled
		case r.Status == Timeout && v[r.MutantID] != VerdictKilled: //alel:ignore >= is the same: no status sorts after "timeout"; > is the same: a mutant that did not build has no results
			v[r.MutantID] = VerdictTimeout
		case !r.Skipped && v[r.MutantID] == VerdictNotCovered:
			v[r.MutantID] = VerdictSurvived
		}
	}
	return v
}

// Passed returns, by mutant id, how many tests reached each mutant and
// passed against it. A verdict reused from the cache brings its count
// along (Mutant.Passed).
func (m *Matrix) Passed() map[int]int {
	n := map[int]int{}
	for _, mu := range m.Mutants {
		n[mu.ID] = mu.Passed
	}
	for _, r := range m.Results {
		// TestID 0 is the one result a cached verdict comes back as.
		if r.Status == Survived && !r.Skipped && r.TestID != 0 { //alel:ignore > 0 is the same: test ids start at 1
			n[r.MutantID]++
		}
	}
	return n
}

// PassedBy returns, by mutant id, the names of the tests that reached
// each mutant and passed against it, in test order: the ones Passed
// counts. A verdict reused from the cache brings its names along
// (Mutant.PassedBy).
func (m *Matrix) PassedBy() map[int][]string {
	rank := map[int]int{}
	names := map[int]string{}
	for i, t := range m.Tests {
		rank[t.ID], names[t.ID] = i, t.Name
	}
	by := map[int][]Result{}
	for _, r := range m.Results {
		if _, known := names[r.TestID]; known && r.Status == Survived && !r.Skipped {
			by[r.MutantID] = append(by[r.MutantID], r)
		}
	}
	out := map[int][]string{}
	for _, mu := range m.Mutants {
		rs := by[mu.ID]
		slices.SortStableFunc(rs, func(a, b Result) int { return rank[a.TestID] - rank[b.TestID] })
		out[mu.ID] = slices.Clone(mu.PassedBy)
		for _, r := range rs {
			out[mu.ID] = append(out[mu.ID], names[r.TestID])
		}
	}
	return out
}

// Result is how one leaf test did against one mutant. MS is the time of
// the process that ran its top-level test, shared by its sibling leaves.
type Result struct {
	MutantID int     `json:"mutant_id"`
	TestID   int     `json:"test_id"`
	Status   Status  `json:"status"`
	MS       float64 `json:"ms"`
	// Skipped is set when the test did not run: in the baseline, its
	// top-level test never reached the mutant's site, so it survives.
	Skipped bool `json:"skipped,omitempty"`
}

// Append adds the rows of sub to m. Ids in sub start at 1, as a matrix of
// one package does; they continue from the ids already in m. A mutant id
// continues from the last mutant's, not from the count: Pick leaves
// candidates out, and a reused id would mix two mutants' results. Ignored
// lines stay sorted, one reason per line.
func (m *Matrix) Append(sub *Matrix) {
	if sub == nil {
		return
	}
	mutantOffset, testOffset := 0, len(m.Tests)
	if n := len(m.Mutants); n > 0 { //alel:ignore n != 0 is the same: a length is never negative
		mutantOffset = m.Mutants[n-1].ID
	}
	for _, mu := range sub.Mutants {
		mu.ID += mutantOffset
		m.Mutants = append(m.Mutants, mu)
	}
	for _, t := range sub.Tests {
		t.ID += testOffset
		m.Tests = append(m.Tests, t)
	}
	for _, res := range sub.Results {
		res.MutantID += mutantOffset
		res.TestID += testOffset
		m.Results = append(m.Results, res)
	}
	m.Skipped = append(m.Skipped, sub.Skipped...)
	m.Ignored = dedupeIgnored(append(m.Ignored, sub.Ignored...))
	m.Candidates += sub.Candidates
}

// line is the mutant as String draws it. It is what mutant.Mutant.String
// prints for the same mutant; a test in package mutate checks that.
func (mu Mutant) line() string {
	mutated := mu.Mutated
	if mutated == "" {
		mutated = "(deleted)"
	}
	s := fmt.Sprintf("%s:%d:%d %s %s → %s", mu.File, mu.Line, mu.Col, mu.Operator, firstLine(mu.Original), firstLine(mutated))
	if mu.Equivalent != "" {
		s += " [equivalent: " + mu.Equivalent + "]"
	}
	if mu.ErrorPath {
		s += " [error path]"
	}
	if mu.Always != "" {
		s += " [always " + mu.Always + "]"
	}
	if mu.Arid != "" {
		s += " [arid: " + mu.Arid + "]"
	}
	return s
}

func firstLine(s string) string {
	if line, _, more := strings.Cut(s, "\n"); more {
		return strings.TrimSpace(line) + " …"
	}
	return s
}

// String draws the matrix a package at a time: K killed, . survived,
// T timeout, F flaky, B build error. Flaky and failing tests get no column.
func (m *Matrix) String() string {
	status := map[[2]int]Status{}
	for _, r := range m.Results {
		status[[2]int{r.MutantID, r.TestID}] = r.Status
	}
	glyph := map[Status]string{Killed: "K", Survived: ".", Timeout: "T", FlakyKill: "F"}

	var b strings.Builder
	var pkgs []string
	for _, t := range m.Tests {
		if !slices.Contains(pkgs, t.Pkg) {
			pkgs = append(pkgs, t.Pkg)
		}
	}
	for i, pkg := range pkgs {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintln(&b, pkg)
		var cols []Test
		for _, t := range m.Tests {
			if t.Pkg != pkg {
				continue
			}
			if t.State != OK { //alel:ignore < is the same: no other state sorts at or after "ok"
				fmt.Fprintf(&b, "  T%d %s (%s)\n", t.ID, t.Name, t.State)
				continue
			}
			fmt.Fprintf(&b, "  T%d %s\n", t.ID, t.Name)
			cols = append(cols, t)
		}

		var rows []Mutant
		width := 0
		for _, mu := range m.Mutants {
			if mu.Pkg == pkg {
				rows = append(rows, mu)
				width = max(width, len(fmt.Sprint("M", mu.ID)))
			}
		}
		if len(rows) == 0 {
			continue
		}
		labels := make([]string, len(cols))
		for j, t := range cols {
			labels[j] = fmt.Sprint("T", t.ID)
		}
		fmt.Fprintf(&b, "\n  %*s %s\n", width, "", strings.Join(labels, " "))
		for _, mu := range rows {
			fmt.Fprintf(&b, "  %-*s ", width, fmt.Sprint("M", mu.ID))
			for j, t := range cols {
				if j > 0 {
					b.WriteString(" ")
				}
				g := "B"
				if mu.Compiled {
					g = glyph[status[[2]int{mu.ID, t.ID}]]
				}
				fmt.Fprintf(&b, "%-*s", len(fmt.Sprint("T", t.ID)), g)
			}
			fmt.Fprintf(&b, "  %s\n", mu.line())
		}
	}
	return b.String()
}

// dedupeIgnored sorts lines by path and line and keeps the first reason
// of each line. Mutants of one line all carry the same comment.
func dedupeIgnored(lines []Ignored) []Ignored {
	slices.SortStableFunc(lines, func(a, b Ignored) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
	})
	return slices.CompactFunc(lines, func(a, b Ignored) bool { return a.Path == b.Path && a.Line == b.Line })
}
