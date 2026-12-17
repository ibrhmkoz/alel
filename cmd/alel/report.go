package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ibrhmkoz/alel/pkg/matrix"
	"github.com/ibrhmkoz/alel/pkg/mutant"
	"github.com/ibrhmkoz/alel/pkg/ndjson"
)

// listed returns the mutants a report lists and the count of each verdict.
// Survived come first, then not covered, then timed out, each by path and line.
func listed(m *matrix.Matrix, verdicts map[int]matrix.Verdict) ([]matrix.Mutant, map[matrix.Verdict]int) {
	rank := map[matrix.Verdict]int{matrix.VerdictSurvived: 0, matrix.VerdictNotCovered: 1, matrix.VerdictTimeout: 2}
	var out []matrix.Mutant
	count := map[matrix.Verdict]int{}
	for _, mu := range m.Mutants {
		v := verdicts[mu.ID]
		count[v]++
		if _, ok := rank[v]; ok {
			out = append(out, mu)
		}
	}
	slices.SortStableFunc(out, func(a, b matrix.Mutant) int {
		return cmp.Or(rank[verdicts[a.ID]]-rank[verdicts[b.ID]], cmp.Compare(a.Path, b.Path), a.Line-b.Line)
	})
	return out, count
}

func report(m *matrix.Matrix, root string, read func(path string) ([]byte, error)) string {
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
		if v == matrix.VerdictSurvived {
			b.WriteString(survivorNote(mu, "  (", ")"))
		}
		n, tests := passed[mu.ID], "tests pass"
		if n == 1 {
			tests = "test passes"
		}
		switch v {
		case matrix.VerdictNotCovered:
			b.WriteString("  (no test runs this function)")
		case matrix.VerdictSurvived:
			fmt.Fprintf(&b, "  (%d %s with it%s)", n, tests, reachingNames(passedBy[mu.ID]))
		case matrix.VerdictTimeout:
			b.WriteString("  (no test failed in time; -strict passes it)")
		}
		before, after := lineChange(lines, mu)
		fmt.Fprintf(&b, "\n  -%s\n  +%s\n\n", before, after)
	}
	writeFooter(&b, m, count)
	return b.String()
}

func survivorNote(survivor matrix.Mutant, before, after string) string {
	note := alwaysNote(survivor.Always, before, after)
	if survivor.ErrorPath {
		note += before + "error path: needs a test where the call fails" + after
	}
	return note
}

// alwaysNote explains that a survivor made a comparison constant, which
// may be part of a larger condition. Dropping that case went unnoticed,
// usually a missing test rather than redundant code (docs/dropped.md).
func alwaysNote(always, before, after string) string {
	if always == "" {
		return ""
	}
	return before + "comparison always " + always + " (not equivalent; surviving usually means missing test)" + after
}

func skippedLine(m *matrix.Matrix) string {
	switch len(m.Skipped) {
	case 0:
		return ""
	case 1:
		return "skipped: 1 generated file"
	}
	return fmt.Sprintf("skipped: %d generated files", len(m.Skipped))
}

func ignoredLines(m *matrix.Matrix, root string) string {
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

func fileLines(m *matrix.Matrix, root string) string {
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
		if verdicts[mu.ID] == matrix.VerdictKilled {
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
	File     string         `json:"file"`
	Line     int            `json:"line"`
	Col      int            `json:"col"`
	Operator string         `json:"operator"`
	Original string         `json:"original"`
	Mutated  string         `json:"mutated"`
	Verdict  matrix.Verdict `json:"verdict"`
}

func reportJSON(m *matrix.Matrix, root string) string {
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
	outputSummary
)

func (o output) String() string {
	return [...]string{"report", "json", "github", "summary"}[o]
}

func outputOf(asJSON, asGitHub, asSummary bool) (output, error) {
	selected := 0
	for _, on := range []bool{asJSON, asGitHub, asSummary} {
		if on {
			selected++
		}
	}
	if selected > 1 {
		return outputReport, errors.New("-json, -github and -summary cannot be used together")
	}
	switch {
	case asJSON:
		return outputJSON, nil
	case asGitHub:
		return outputGitHub, nil
	case asSummary:
		return outputSummary, nil
	}
	return outputReport, nil
}

func render(out output, m *matrix.Matrix, root string, read func(path string) ([]byte, error), took time.Duration, verbose bool) string {
	if out == outputJSON {
		return reportJSON(m, root)
	}
	var b strings.Builder
	// Actions hides workflow commands from the log. The plain report follows.
	switch out {
	case outputGitHub:
		b.WriteString(reportGitHub(m, root))
		b.WriteString(report(m, root, read))
	case outputSummary:
		b.WriteString(reportSummary(m, root))
	default:
		b.WriteString(report(m, root, read))
	}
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

// reportGitHub prints a GitHub Actions warning for each mutant that report
// lists, in the same order.
func reportGitHub(m *matrix.Matrix, root string) string {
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
		case matrix.VerdictSurvived:
			msg += survivorNote(mu, " (", ")")
		case matrix.VerdictNotCovered:
			msg += " (no test runs this function)"
		case matrix.VerdictTimeout:
			msg += " (no test failed in time; -strict passes it)"
		}
		fmt.Fprintf(&b, "::warning file=%s,line=%d,col=%d,title=%s::%s\n",
			ghProperty.Replace(filepath.ToSlash(rel)), mu.Line, mu.Col,
			ghProperty.Replace(fmt.Sprintf("%s (%s)", v, mu.Operator)), ghData.Replace(msg))
	}
	return b.String()
}

// Workflow commands end at a newline and split properties at ':' and ','.
// Percent-encode those, as GitHub's toolkit does.
var (
	ghData     = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	ghProperty = strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")
)

// lineChange returns the mutant's line before and after the change.
// When the change spans lines or cannot be placed, it falls back to the
// expression before and after.
func lineChange(lines []string, mu matrix.Mutant) (before, after string) {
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

// reachingNames formats the tests that passed against a survivor, as
// ": TestA (3 cases), TestB, +1 more". It returns "" when none is known by name.
// Subtests count under their top-level test. One table then fills one slot.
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

func baselineWarnings(m *matrix.Matrix) string {
	var failing, flaky []string
	for _, test := range m.Tests {
		switch test.State {
		case matrix.Failing:
			failing = append(failing, test.Name)
		case matrix.Flaky:
			flaky = append(flaky, test.Name)
		}
	}
	var b strings.Builder
	writeBaselineWarning(&b, failing, "failed and was excluded", "failed and were excluded")
	writeBaselineWarning(&b, flaky, "was flaky and excluded", "were flaky and excluded")
	return b.String()
}

func writeBaselineWarning(b *strings.Builder, names []string, singular, plural string) {
	switch len(names) {
	case 0:
		return
	case 1:
		fmt.Fprintf(b, "warning: 1 baseline test %s%s (mutants it reached may look survived)\n", singular, reachingNames(names))
	default:
		fmt.Fprintf(b, "warning: %d baseline tests %s%s (mutants they reached may look survived)\n", len(names), plural, reachingNames(names))
	}
}

func writeFooter(b *strings.Builder, m *matrix.Matrix, count map[matrix.Verdict]int) {
	of := ""
	if m.Candidates > len(m.Mutants) {
		of = fmt.Sprintf(" (of %d candidates; use -all for all)", m.Candidates)
	}
	fmt.Fprintf(b, "%d mutants%s: %d killed, %d survived, %d not covered, %d timed out, %d did not build\n",
		len(m.Mutants), of, count[matrix.VerdictKilled], count[matrix.VerdictSurvived], count[matrix.VerdictNotCovered],
		count[matrix.VerdictTimeout], count[matrix.VerdictNoBuild])
	b.WriteString(baselineWarnings(m))
	switch m.Unrechecked {
	case 0:
	case 1:
		fmt.Fprintf(b, "timeout budget %s spent: 1 timeout was not run again. Raise -timeout-budget to check it.\n", m.TimeoutBudget)
	default:
		fmt.Fprintf(b, "timeout budget %s spent: %d timeouts were not run again. Raise -timeout-budget to check them.\n", m.TimeoutBudget, m.Unrechecked)
	}
}

func reportSummary(m *matrix.Matrix, root string) string {
	verdicts := m.Verdicts()
	count := map[matrix.Verdict]int{}
	type dirRow struct {
		dir        string
		killed     int
		survived   int
		notCovered int
		timedOut   int
		noBuild    int
		total      int
	}
	byDir := map[string]*dirRow{}
	for _, mu := range m.Mutants {
		v := verdicts[mu.ID]
		count[v]++
		rel, err := filepath.Rel(root, mu.Path)
		if err != nil {
			rel = mu.Path
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		row := byDir[dir]
		if row == nil {
			row = &dirRow{dir: dir}
			byDir[dir] = row
		}
		row.total++
		switch v {
		case matrix.VerdictKilled:
			row.killed++
		case matrix.VerdictSurvived:
			row.survived++
		case matrix.VerdictNotCovered:
			row.notCovered++
		case matrix.VerdictTimeout:
			row.timedOut++
		case matrix.VerdictNoBuild:
			row.noBuild++
		}
	}
	rows := make([]*dirRow, 0, len(byDir))
	width := 0
	for _, row := range byDir {
		rows = append(rows, row)
		width = max(width, len(row.dir))
	}
	// Timeouts pass -strict. Sort by actionable gaps first.
	slices.SortFunc(rows, func(a, b *dirRow) int {
		aOpen := a.survived + a.notCovered
		bOpen := b.survived + b.notCovered
		return cmp.Or(bOpen-aOpen, cmp.Compare(a.dir, b.dir))
	})
	var b strings.Builder
	for _, row := range rows {
		var details []string
		if row.survived > 0 {
			details = append(details, fmt.Sprintf("%d survived", row.survived))
		}
		if row.notCovered > 0 {
			details = append(details, fmt.Sprintf("%d not covered", row.notCovered))
		}
		if row.timedOut > 0 {
			details = append(details, fmt.Sprintf("%d timed out", row.timedOut))
		}
		if row.noBuild > 0 {
			details = append(details, fmt.Sprintf("%d did not build", row.noBuild))
		}
		suffix := ""
		if len(details) > 0 {
			suffix = "  (" + strings.Join(details, ", ") + ")"
		}
		fmt.Fprintf(&b, "%-*s  %d/%d%s\n", width, row.dir, row.killed, row.total, suffix)
	}
	if len(rows) > 0 {
		b.WriteByte('\n')
	}
	writeFooter(&b, m, count)
	return b.String()
}
