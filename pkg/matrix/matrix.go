// Package matrix holds the kill matrix of Go packages as data: which test
// kills which mutant. It has three tables, mutants, tests and results, and
// reads and writes them as ndjson. It computes no scores.
package matrix

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Matrix has one slice per table.
type Matrix struct {
	Mutants []Mutant
	Tests   []Test
	Results []Result
	Skipped []string
	// Candidates counts the mutants before Pick kept one per line. 0 is unknown.
	Candidates int
	// Ignored lists lines left out by alel:ignore, with reasons.
	Ignored []Ignored
	// TimeoutBudget is 0 for none. Unrechecked counts timeouts taken as final
	// once the budget was spent.
	TimeoutBudget time.Duration
	Unrechecked   int
}

// Ignored is a line a //alel:ignore comment kept out of the run.
type Ignored struct {
	Path   string
	Line   int
	Reason string
}

// Mutant is a mutant of one package. A mutant that did not build has no results.
type Mutant struct {
	ID   int    `json:"id"`
	Pkg  string `json:"pkg"`
	File string `json:"file"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
	// Operator is a string. Reading the tables then needs no mutant package.
	Operator   string `json:"operator"`
	Node       string `json:"node"`
	Original   string `json:"original"`
	Mutated    string `json:"mutated"`
	Equivalent string `json:"equivalent"`
	// Always is "true" or "false" when the mutant makes a comparison constant.
	Always    string `json:"always"`
	ErrorPath bool   `json:"error_path"`
	Repaired  bool   `json:"repaired"`
	Arid      string `json:"arid"`
	Compiled  bool   `json:"compiled"`
	// Schema is set when the mutant ran in the schema binary. BuildMS is then
	// its share of that build.
	Schema  bool    `json:"schema"`
	BuildMS float64 `json:"build_ms"`
	// Path is absolute. It stays out of the tables, which are shared.
	Path string `json:"-"`
	// Passed is set on a verdict reused from the cache. It counts the tests
	// that passed in the run that found it. That run's results are gone.
	Passed int `json:"-"`
	// PassedBy names those tests, in test order.
	PassedBy []string `json:"-"`
	// Verdict, if set, is the outcome before any result is read. The cache
	// sets it. Verdict, Passed and PassedBy stay out of the tables.
	Verdict Verdict `json:"-"`
}

// TestState says whether a test counts. A flaky or failing test says nothing
// about a mutant it fails on.
type TestState string

const (
	OK      TestState = "ok"
	Flaky   TestState = "flaky"
	Failing TestState = "failing"
)

// Test is a leaf test: one with no subtests. Leaves keep a table-driven test
// from collapsing into one column.
//
// Leaves of one top-level test share a process. BaselineMS is the median time
// of that process on the unmutated package.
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
	// Timeout is not a kill. A mutant that only slows a test may be equivalent.
	Timeout Status = "timeout"
	// FlakyKill is a failure that Confirm could not reproduce. It is not a kill.
	// A rerun passed against the mutant, or failed against the original code.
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

// Verdicts returns each mutant's verdict by ID. Killed beats timeout, and
// timeout beats survived. A mutant that every run skipped is not covered.
// A mutant with a Verdict starts from it, and the results go on top.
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
		case r.Status == Timeout && v[r.MutantID] != VerdictKilled: //alel:ignore no status sorts after "timeout"
			v[r.MutantID] = VerdictTimeout
		case !r.Skipped && v[r.MutantID] == VerdictNotCovered:
			v[r.MutantID] = VerdictSurvived
		}
	}
	return v
}

// Passed returns, by mutant ID, how many tests reached it and passed.
// It adds to Mutant.Passed.
func (m *Matrix) Passed() map[int]int {
	n := map[int]int{}
	for _, mu := range m.Mutants {
		n[mu.ID] = mu.Passed
	}
	for _, r := range m.Results {
		if r.Status == Survived && !r.Skipped {
			n[r.MutantID]++
		}
	}
	return n
}

// PassedBy returns, by mutant ID, the names of the tests Passed counts, in
// test order. Mutant.PassedBy names come first.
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

// Result is how one leaf test did against one mutant. MS is the time of the
// process that ran its top-level test. Sibling leaves share it.
type Result struct {
	MutantID int     `json:"mutant_id"`
	TestID   int     `json:"test_id"`
	Status   Status  `json:"status"`
	MS       float64 `json:"ms"`
	// Skipped means the test did not run. In the baseline, its top-level test
	// never reached the mutant's site.
	Skipped bool `json:"skipped,omitempty"`
}

// Append merges sub into m and shifts sub's IDs past m's.
// Ignored lines stay sorted, with one reason per line.
func (m *Matrix) Append(sub *Matrix) {
	if sub == nil {
		return
	}
	// Count from the last ID, not len(m.Mutants). Pick leaves gaps. A reused ID
	// would mix two mutants' results.
	mutantOffset, testOffset := 0, len(m.Tests)
	if n := len(m.Mutants); n > 0 { //alel:ignore a length is never negative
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

// line must match mutant.Mutant.String. A test in package mutate checks that.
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

// String draws one grid per package. K is killed, . survived, T timeout,
// F flaky and B build error. Flaky and failing tests get no column.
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
			if t.State != OK { //alel:ignore no other state sorts at or after "ok"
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

// dedupeIgnored keeps one reason per line. Mutants of a line share it.
func dedupeIgnored(lines []Ignored) []Ignored {
	slices.SortStableFunc(lines, func(a, b Ignored) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
	})
	return slices.CompactFunc(lines, func(a, b Ignored) bool { return a.Path == b.Path && a.Line == b.Line })
}
