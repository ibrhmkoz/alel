package main

import (
	"cmp"
	"errors"
	"fmt"
	"hash/fnv"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ibrhmkoz/alel/internal/killmatrix"
	"github.com/ibrhmkoz/alel/internal/mutant"
	"github.com/ibrhmkoz/alel/internal/mutate"
	"github.com/ibrhmkoz/alel/pkg/ndjson"
	"github.com/ibrhmkoz/alel/pkg/unidiff"
)

type options struct {
	all  bool
	arid bool
	// diff, if set, limits mutation to lines touched under diffRoot.
	diff     *unidiff.Diff
	diffRoot string
	noCache  bool
	// timeoutBudget caps the wall time spent on timed-out runs; 0 is no cap.
	timeoutBudget time.Duration
}

// choose returns the indices of the mutants to run and of the lines
// alel:ignore left out. It writes nowhere, so concurrent calls are safe.
func choose(o options, path string, ms []mutant.Mutant) (keep, ignored []int) {
	if o.diff != nil {
		r, err := filepath.Rel(o.diffRoot, path)
		if err != nil { //alel:ignore diffRoot and path are both absolute paths in the repo
			return nil, nil
		}
		path = filepath.ToSlash(r)
	}
	for i, m := range ms {
		inDiff := o.diff == nil || o.diff.Has(path, m.Pos.Line)
		if m.Arid == "alel:ignore" && !o.arid && inDiff {
			ignored = append(ignored, i)
		}
		if m.Equivalent != "" || m.Arid != "" && !o.arid || o.diff != nil && !o.diff.Has(path, m.Pos.Line) {
			continue
		}
		keep = append(keep, i)
	}
	return keep, ignored
}

// pick keeps one of a line's mutants, by what the baseline saw of them
// (measurements §21, rule R2b). Real faults hide where no test looks:
//  1. a mutant whose site no test reaches, while others on the line are
//     (the right side of a short-circuit);
//  2. an if's condition forced true or false that no test infects: a
//     branch no test takes one way, unless it checks nil, which mostly
//     guards defensive paths;
//  3. the one the fewest tests infect, so a weak test's mutant shows.
//
// On 79 real faults it reports a mutant coupled to the fault on 80% of
// the lines holding one, against a hash pick's 73%, with 2% fewer
// survivors; simulated on the corpus it raises D from 0.887 to 0.920. Without the baseline's counts, and
// to break ties, a hash of the file and line picks, so reruns pick the
// same.
func pick(cs []mutate.Candidate) int {
	h := fnv.New32a()
	_, _ = fmt.Fprintf(h, "%s:%d", filepath.Base(cs[0].Path), cs[0].Line) // a hash never fails to write
	hashed := int(h.Sum32() % uint32(len(cs)))
	if slices.ContainsFunc(cs, func(c mutate.Candidate) bool { return c.Reached < 0 }) {
		return hashed
	}
	if i := slices.IndexFunc(cs, func(c mutate.Candidate) bool { return c.Reached == 0 }); i >= 0 {
		return i
	}
	best := -1
	for i, c := range cs {
		if c.Infected == 0 && untakenBranch(c.Mutant) && (best < 0 || c.Reached < cs[best].Reached) {
			best = i
		}
	}
	if best >= 0 {
		return best
	}
	best = hashed
	for i, c := range cs {
		if c.Infected > 0 && (cs[best].Infected == 0 || c.Infected < cs[best].Infected) {
			best = i
		}
	}
	return best
}

func untakenBranch(mu killmatrix.Mutant) bool {
	forced := mu.Mutated == "true" || mu.Mutated == "false" || strings.HasSuffix(mu.Mutated, "return true }()") || strings.HasSuffix(mu.Mutated, "return false }()")
	return mu.Operator == string(mutant.COR) && forced && !strings.Contains(mu.Original, "nil")
}

// listed returns the mutants a report lists, survived first, then not
// covered, then timed out, each by path and line, and how many mutants
// got each verdict.
func listed(m *killmatrix.Matrix, verdicts map[int]killmatrix.Verdict) ([]killmatrix.Mutant, map[killmatrix.Verdict]int) {
	rank := map[killmatrix.Verdict]int{killmatrix.VerdictSurvived: 0, killmatrix.VerdictNotCovered: 1, killmatrix.VerdictTimeout: 2}
	var out []killmatrix.Mutant
	count := map[killmatrix.Verdict]int{}
	for _, mu := range m.Mutants {
		v := verdicts[mu.ID]
		count[v]++
		if _, ok := rank[v]; ok {
			out = append(out, mu)
		}
	}
	slices.SortStableFunc(out, func(a, b killmatrix.Mutant) int {
		return cmp.Or(rank[verdicts[a.ID]]-rank[verdicts[b.ID]], cmp.Compare(a.Path, b.Path), a.Line-b.Line)
	})
	return out, count
}

func report(m *killmatrix.Matrix, root string, read func(path string) ([]byte, error)) string {
	verdicts := m.Verdicts()
	shown, count := listed(m, verdicts)
	passed, passedBy := m.Passed(), m.PassedBy()
	sources := map[string][]string{}
	var b strings.Builder
	for _, mu := range shown {
		lines, ok := sources[mu.Path]
		if !ok {
			src, err := read(mu.Path)
			if err == nil {
				lines = strings.Split(string(src), "\n")
			}
			sources[mu.Path] = lines
		}
		rel, err := filepath.Rel(root, mu.Path)
		if err != nil {
			rel = mu.Path
		}
		v := verdicts[mu.ID]
		fmt.Fprintf(&b, "%s  %s:%d  %s", v, rel, mu.Line, mu.Operator)
		if v == killmatrix.VerdictSurvived {
			b.WriteString(survivorNote(mu, "  (", ")"))
		}
		n, tests := passed[mu.ID], "tests pass"
		if n == 1 {
			tests = "test passes"
		}
		switch v {
		case killmatrix.VerdictNotCovered:
			b.WriteString("  (no test runs this function)")
		case killmatrix.VerdictSurvived:
			fmt.Fprintf(&b, "  (%d %s with it%s)", n, tests, reachingNames(passedBy[mu.ID]))
		case killmatrix.VerdictTimeout:
			b.WriteString("  (no test failed in time; -strict passes it)")
		}
		before, after := lineChange(lines, mu)
		fmt.Fprintf(&b, "\n  -%s\n  +%s\n\n", before, after)
	}
	of := ""
	if m.Candidates > len(m.Mutants) {
		of = fmt.Sprintf(" (of %d candidates; use -all for all)", m.Candidates)
	}
	fmt.Fprintf(&b, "%d mutants%s: %d killed, %d survived, %d not covered, %d timed out, %d did not build\n",
		len(m.Mutants), of, count[killmatrix.VerdictKilled], count[killmatrix.VerdictSurvived], count[killmatrix.VerdictNotCovered],
		count[killmatrix.VerdictTimeout], count[killmatrix.VerdictNoBuild])
	switch m.Unrechecked {
	case 0:
	case 1:
		fmt.Fprintf(&b, "timeout budget %s spent: 1 timeout was not run again. Raise -timeout-budget to check it.\n", m.TimeoutBudget)
	default:
		fmt.Fprintf(&b, "timeout budget %s spent: %d timeouts were not run again. Raise -timeout-budget to check them.\n", m.TimeoutBudget, m.Unrechecked)
	}
	return b.String()
}

// survivorNote joins the notes a survivor gets, each in before and after.
func survivorNote(survivor killmatrix.Mutant, before, after string) string {
	note := alwaysNote(survivor.Always, before, after)
	if survivor.ErrorPath {
		note += before + "error path: needs a test where the call fails" + after
	}
	return note
}

// alwaysNote says a survivor made a comparison constant, or nothing. It
// speaks of the comparison, which may be one part of a larger condition.
// The constant takes one case away, and the survivor shows no test
// needed it. That is no sign of redundant code: on the corpus most such
// survivors are missing tests (ROADMAP).
func alwaysNote(always, before, after string) string {
	if always == "" {
		return ""
	}
	return before + "comparison always " + always + after
}

// diffSkipped keeps the skipped files a -diff run touches, so the count
// agrees with what the run could mutate.
func diffSkipped(o options, skipped []string) []string {
	if o.diff == nil {
		return skipped
	}
	var keep []string
	for _, path := range skipped {
		rel, err := filepath.Rel(o.diffRoot, path)
		if err == nil && len(o.diff.Lines(filepath.ToSlash(rel))) > 0 {
			keep = append(keep, path)
		}
	}
	return keep
}

func skippedLine(m *killmatrix.Matrix) string {
	switch len(m.Skipped) {
	case 0:
		return ""
	case 1:
		return "skipped: 1 generated file"
	}
	return fmt.Sprintf("skipped: %d generated files", len(m.Skipped))
}

// ignoredLines prints each ignored line with its reason, by path and
// line.
func ignoredLines(m *killmatrix.Matrix, root string) string {
	var b strings.Builder
	for _, ig := range m.Ignored {
		rel, err := filepath.Rel(root, ig.Path)
		if err != nil {
			rel = ig.Path
		}
		fmt.Fprintf(&b, "ignored  %s:%d  %s\n", rel, ig.Line, cmp.Or(ig.Reason, "(no reason given)"))
	}
	return b.String()
}

// fileLines prints each mutated file's killed and total mutants, by path.
func fileLines(m *killmatrix.Matrix, root string) string {
	verdicts := m.Verdicts()
	type tally struct{ killed, total int }
	files := map[string]*tally{}
	for _, mu := range m.Mutants {
		rel, err := filepath.Rel(root, mu.Path)
		if err != nil {
			rel = mu.Path
		}
		t := files[rel]
		if t == nil {
			t = &tally{}
			files[rel] = t
		}
		t.total++
		if verdicts[mu.ID] == killmatrix.VerdictKilled {
			t.killed++
		}
	}
	var b strings.Builder
	for _, rel := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(&b, "%s %d/%d\n", rel, files[rel].killed, files[rel].total)
	}
	return b.String()
}

type jsonMutant struct {
	File     string             `json:"file"`
	Line     int                `json:"line"`
	Col      int                `json:"col"`
	Operator string             `json:"operator"`
	Original string             `json:"original"`
	Mutated  string             `json:"mutated"`
	Verdict  killmatrix.Verdict `json:"verdict"`
}

func reportJSON(m *killmatrix.Matrix, root string) string {
	verdicts := m.Verdicts()
	rows := make([]jsonMutant, len(m.Mutants))
	for i, mu := range m.Mutants {
		rel, err := filepath.Rel(root, mu.Path)
		if err != nil {
			rel = mu.Path
		}
		rows[i] = jsonMutant{rel, mu.Line, mu.Col, mu.Operator, mu.Original, mu.Mutated, verdicts[mu.ID]}
	}
	var b strings.Builder
	_ = ndjson.Encode(&b, rows) // a Builder never fails to write
	return b.String()
}

type output int

const (
	outputReport output = iota
	outputJSON
	outputGitHub
)

func (o output) String() string {
	return [...]string{"report", "json", "github"}[o]
}

func outputOf(asJSON, asGitHub bool) (output, error) {
	switch {
	case asJSON && asGitHub:
		return outputReport, errors.New("-json and -github cannot be used together")
	case asJSON:
		return outputJSON, nil
	case asGitHub:
		return outputGitHub, nil
	}
	return outputReport, nil
}

// render prints the run's result as out asks.
func render(out output, m *killmatrix.Matrix, root string, read func(path string) ([]byte, error), took time.Duration, verbose bool) string {
	if out == outputJSON {
		return reportJSON(m, root)
	}
	var b strings.Builder
	// Actions hides workflow commands from the log, so the report still
	// shows there.
	if out == outputGitHub {
		b.WriteString(reportGitHub(m, root))
	}
	b.WriteString(report(m, root, read))
	if verbose {
		b.WriteString(fileLines(m, root))
		b.WriteString(ignoredLines(m, root))
	}
	switch {
	case len(m.Ignored) == 0:
	case verbose:
		fmt.Fprintf(&b, "%d ignored\n", len(m.Ignored))
	default:
		fmt.Fprintf(&b, "%d ignored (-v lists them)\n", len(m.Ignored))
	}
	if line := skippedLine(m); line != "" {
		b.WriteString(line + "\n")
	}
	fmt.Fprintf(&b, "in %s\n", took.Round(100*time.Millisecond))
	return b.String()
}

// reportGitHub prints a GitHub Actions warning for each mutant report
// lists, in its order, so a workflow shows them on the pull request's
// lines.
func reportGitHub(m *killmatrix.Matrix, root string) string {
	verdicts := m.Verdicts()
	shown, _ := listed(m, verdicts)
	var b strings.Builder
	for _, mu := range shown {
		rel, err := filepath.Rel(root, mu.Path)
		if err != nil {
			rel = mu.Path
		}
		v := verdicts[mu.ID]
		mutated := mutant.Readable(mu.Mutated)
		if mutated == "" {
			mutated = "(deleted)"
		}
		msg := mu.Original + " -> " + mutated
		switch v {
		case killmatrix.VerdictSurvived:
			msg += survivorNote(mu, " (", ")")
		case killmatrix.VerdictNotCovered:
			msg += " (no test runs this function)"
		case killmatrix.VerdictTimeout:
			msg += " (no test failed in time; -strict passes it)"
		}
		fmt.Fprintf(&b, "::warning file=%s,line=%d,col=%d,title=%s::%s\n",
			ghProperty.Replace(filepath.ToSlash(rel)), mu.Line, mu.Col,
			ghProperty.Replace(fmt.Sprintf("%s (%s)", v, mu.Operator)), ghData.Replace(msg))
	}
	return b.String()
}

// Workflow commands end at a newline and split properties at ':' and ','
// so those must be percent-encoded, as GitHub's toolkit does.
var (
	ghData     = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	ghProperty = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")
)

// lineChange returns the mutant's line before and after it, without the
// closures that only keep variables used (mutant.Readable). When the
// change spans lines or cannot be placed, it falls back to the expression
// before and after.
func lineChange(lines []string, mu killmatrix.Mutant) (before, after string) {
	mutated := mutant.Readable(mu.Mutated)
	if mutated == "" {
		mutated = "(deleted)"
	}
	if mu.Line < 1 || mu.Line > len(lines) || strings.Contains(mu.Original, "\n") {
		return mu.Original, mutated
	}
	line, col := lines[mu.Line-1], mu.Col-1
	for at := 0; ; at++ {
		i := strings.Index(line[at:], mu.Original)
		if i < 0 {
			return mu.Original, mutated
		}
		i += at
		if i <= col && col <= i+len(mu.Original) {
			return line, line[:i] + mutated + line[i+len(mu.Original):]
		}
		at = i
	}
}

// reachingNames is ": TestA (3 cases), TestB, +1 more" for the tests that
// passed against a survivor, or nothing when none is known by name.
// Subtests count under their top-level test, so one table does not fill
// every slot. A test without subtests shows no count.
func reachingNames(names []string) string {
	var order []string
	cases := map[string]int{}
	plain := map[string]bool{}
	for _, name := range names {
		top, _, isSub := strings.Cut(name, "/")
		if _, seen := cases[top]; !seen {
			order = append(order, top)
		}
		cases[top]++
		plain[top] = !isSub && cases[top] == 1
	}
	if len(order) == 0 {
		return ""
	}
	const shown = 3
	var parts []string
	for _, top := range order[:min(len(order), shown)] {
		switch {
		case plain[top]:
			parts = append(parts, top)
		case cases[top] == 1:
			parts = append(parts, top+" (1 case)")
		default:
			parts = append(parts, fmt.Sprintf("%s (%d cases)", top, cases[top]))
		}
	}
	if len(order) > shown {
		parts = append(parts, fmt.Sprintf("+%d more", len(order)-shown))
	}
	return ": " + strings.Join(parts, ", ")
}
