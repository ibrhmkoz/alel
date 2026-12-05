// Package history checks a history of petek's commands, as petek's load
// test records it. It reads only the history, never boxd or Rex. A
// history's commands and what each prints:
//
//	up NAME                 -
//	run NAME PROGRAM          the new tab's label
//	ls                      petek.Fleet
//	rm NAME                 -
//	send NAME TAB TEXT      -
//	wait NAME TAB           rex.BlockInfo, the program's report once it stopped working
//	stop NAME               - (fault: boxd stops the VM)
//	drop-host NAME          - (fault: someone deletes the Rex host)
//	kill-session NAME       - (fault: the VM's Rex sessions die)
//	pause NAME              - (fault: boxd puts the VM on standby)
//	hibernate NAME          - (fault: boxd saves the VM to disk)
//	final                   RestState, read after the load and one more ls
//
// An up or run whose error starts with "cut after" was cut short on
// purpose, as when petek is killed. A send or wait whose error starts
// with "no tab: " found no such tab. That is an answer, which the model
// checks, not a failure.
//
// [Problems] runs every check: properties, a metamorphic relation over
// quiet stretches, and linearizability against a model of petek.
package history

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/anishathalye/porcupine"

	"github.com/ibrhmkoz/alel/pkg/load"
	"github.com/ibrhmkoz/alel/pkg/petek"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// RestState is the Rex hosts and sessions of the load's VMs, read once
// the load is over.
type RestState struct {
	Hosts    []string       `json:"hosts"`
	Sessions map[string]int `json:"sessions"` // per running VM
}

// Options tunes Problems.
type Options struct {
	// Draw, if set, is a folder. A VM that is not linearizable is drawn
	// there as NAME.html.
	Draw string
	// Timeout bounds the linearizability check of each VM. Zero means
	// no bound.
	Timeout time.Duration
}

// Problems runs every check on records, a history of VMs names. It
// returns what it found wrong, one line per problem. It fails only if
// it can't draw a VM.
func Problems(records []load.Record, names []string, opts Options) ([]string, error) {
	var all []string
	for _, check := range []func([]load.Record, []string) []string{
		uniqueLabels, rmIsFinal, runIsVisible, tabsOnlyGrow, quietStepsFollow, errorsHaveACause, atRest, answersFollowSends,
	} {
		all = append(all, check(records, names)...)
	}
	bad, found := linearizable(records, names, opts.Timeout)
	all = append(all, found...)
	if opts.Draw == "" {
		return all, nil
	}
	for _, name := range slices.Sorted(maps.Keys(bad)) {
		if err := porcupine.VisualizePath(vmModel.ToModel(), bad[name], filepath.Join(opts.Draw, name+".html")); err != nil {
			return all, err
		}
	}
	return all, nil
}

// Coverage counts what a history put to the test. A load can pass every
// check and still test little: a lock makes calls take turns, or faults
// land when nothing runs. Then the checks pass with nothing to check.
type Coverage struct {
	// Concurrent counts pairs of up, run or rm on one VM that ran at
	// the same time.
	Concurrent int
	// FaultsBeside counts faults that worked and ran beside an up, run
	// or rm on their VM.
	FaultsBeside int
	// QuietCalls counts calls whose effect the metamorphic check
	// follows.
	QuietCalls int
	// Cut counts calls cut short, as when petek is killed.
	Cut int
	// Answers counts waits whose report answersFollowSends checks.
	Answers int
}

func (c Coverage) String() string {
	return fmt.Sprintf("%d concurrent pairs, %d faults beside a call, %d quiet calls, %d cut, %d answers", c.Concurrent, c.FaultsBeside, c.QuietCalls, c.Cut, c.Answers)
}

// Covers returns what records put to the test.
func Covers(records []load.Record) Coverage {
	var c Coverage
	beside := func(a load.Record) func(load.Record) bool {
		return func(b load.Record) bool { return changes(b) && on(b, a.Args[0]) && b.Overlaps(a.Start, a.End) }
	}
	for i, a := range records {
		if cut(a) {
			c.Cut++
		}
		switch {
		case changes(a):
			for _, b := range records[i+1:] {
				if beside(a)(b) {
					c.Concurrent++
				}
			}
		case isFault(a) && a.Error == "":
			if slices.ContainsFunc(records, beside(a)) {
				c.FaultsBeside++
			}
		}
	}
	for _, chain := range quietChains(records) {
		c.QuietCalls += len(chain) - 2
	}
	c.Answers = len(answers(records))
	return c
}

// cut reports whether r was cut short on purpose.
func cut(r load.Record) bool { return strings.HasPrefix(r.Error, "cut after ") }

// changes reports whether r is a petek command that changes a VM.
func changes(r load.Record) bool { return r.Command == "up" || r.Command == "run" || r.Command == "rm" }

// seen is one VM as one ls printed it.
type seen struct {
	Present      bool
	Status, Note string
	Tabs         []string
	// Asleep holds the tabs of a VM on standby. ls can't read them, but
	// the VM keeps them. Only follow sets it.
	Asleep []string
}

// String prints the VM, with its tabs sorted, so two prints compare.
func (s seen) String() string {
	if !s.Present {
		return "absent"
	}
	if s.Note != "" {
		return fmt.Sprintf("%s (%s)", s.Status, s.Note)
	}
	return fmt.Sprintf("%s [%s]", s.Status, strings.Join(slices.Sorted(slices.Values(s.Tabs)), ","))
}

// see returns how ls record r printed VM name. ok is false if r is not
// an ls that worked.
func see(r load.Record, name string) (s seen, ok bool) {
	if r.Command != "ls" || r.Error != "" {
		return seen{}, false
	}
	var fleet petek.Fleet
	if err := json.Unmarshal(r.Output, &fleet); err != nil {
		return seen{}, false
	}
	for _, vm := range fleet.VMs {
		if vm.Name != name {
			continue
		}
		s := seen{Present: true, Status: vm.Status, Note: vm.Note}
		for _, tab := range vm.Tabs {
			s.Tabs = append(s.Tabs, tab.Label)
		}
		return s, true
	}
	return seen{}, true
}

// readsTabs reports whether ls read s's tabs: the VM runs and no note
// says why its tabs are unknown.
func (s seen) readsTabs() bool { return s.Present && s.Status == "running" && s.Note == "" }

// settled reports whether s is absent, or running or stopped with no
// note. Then what a command does to it is known.
func (s seen) settled() bool {
	return !s.Present || s.Note == "" && (s.Status == "running" || s.Status == "stopped")
}

// on reports whether r acts on VM name.
func on(r load.Record, name string) bool { return len(r.Args) > 0 && r.Args[0] == name }

func label(r load.Record) string {
	var l string
	_ = json.Unmarshal(r.Output, &l)
	return l
}

// at prints a history time: exact under a second, else such as 12.3s.
func at(ns int64) time.Duration {
	if d := time.Duration(ns); d < time.Second {
		return d
	}
	return time.Duration(ns).Round(100 * time.Millisecond)
}

// nextLabel is the label VM.Start gives a tab of program: program, or the
// first free of program-2, program-3 and so on.
func nextLabel(tabs []string, program string) string {
	label := program
	for n := 2; slices.Contains(tabs, label); n++ {
		label = fmt.Sprintf("%s-%d", program, n)
	}
	return label
}

func count(labels []string, l string) int {
	n := 0
	for _, x := range labels {
		if x == l {
			n++
		}
	}
	return n
}

func dropsTabs(r load.Record) bool {
	return r.Command == "rm" || r.Command == "stop" || r.Command == "kill-session"
}

// noTab reports whether r found no such tab.
func noTab(r load.Record) bool { return strings.HasPrefix(r.Error, "no tab: ") }

// talks reports whether r is a send or wait to tab Args[1].
func talks(r load.Record) bool { return r.Command == "send" || r.Command == "wait" }

func isFault(r load.Record) bool {
	switch r.Command {
	case "stop", "drop-host", "kill-session", "pause", "hibernate":
		return true
	}
	return false
}

// Properties. Each returns what it found wrong, one line per problem.

// uniqueLabels: in every ls, a VM's tabs have distinct labels.
// Session.Block finds a tab by its label.
func uniqueLabels(records []load.Record, names []string) []string {
	var problems []string
	for _, r := range records {
		for _, name := range names {
			s, _ := see(r, name)
			for _, l := range slices.Compact(slices.Sorted(slices.Values(s.Tabs))) {
				if n := count(s.Tabs, l); n > 1 {
					problems = append(problems, fmt.Sprintf("ls at %v: %s has %d tabs labeled %s", at(r.Start), name, n, l))
				}
			}
		}
	}
	return problems
}

// rmIsFinal: once rm NAME returns, no later ls lists NAME, until an up
// or run of NAME starts.
func rmIsFinal(records []load.Record, _ []string) []string {
	var problems []string
	for _, rm := range records {
		if rm.Command != "rm" || rm.Error != "" {
			continue
		}
		name := rm.Args[0]
		for _, ls := range records {
			s, ok := see(ls, name)
			if !ok || !rm.Before(ls) || !s.Present {
				continue
			}
			if !slices.ContainsFunc(records, func(o load.Record) bool {
				return (o.Command == "up" || o.Command == "run") && on(o, name) && o.Overlaps(rm.Start, ls.End)
			}) {
				problems = append(problems, fmt.Sprintf("rm %s returned at %v, but ls at %v lists it", name, at(rm.End), at(ls.Start)))
			}
		}
	}
	return problems
}

// runIsVisible: once run NAME returns label L, a later ls shows L on
// NAME, unless something that drops tabs ran in between.
func runIsVisible(records []load.Record, _ []string) []string {
	var problems []string
	for _, run := range records {
		if run.Command != "run" || run.Error != "" {
			continue
		}
		name, l := run.Args[0], label(run)
		for _, ls := range records {
			s, ok := see(ls, name)
			if !ok || !run.Before(ls) || !s.readsTabs() || slices.Contains(s.Tabs, l) {
				continue
			}
			if !slices.ContainsFunc(records, func(o load.Record) bool {
				return dropsTabs(o) && on(o, name) && o.Overlaps(run.Start, ls.End)
			}) {
				problems = append(problems, fmt.Sprintf("run %s returned %s at %v, but ls at %v shows %s", name, l, at(run.End), at(ls.Start), s))
			}
		}
	}
	return problems
}

// tabsOnlyGrow: between two ls, a VM's tabs only grow, unless something
// that drops tabs ran in between. Catches a lost tab even when no run
// returned it.
func tabsOnlyGrow(records []load.Record, names []string) []string {
	var problems []string
	for _, name := range names {
		for _, first := range records {
			// An ls that read no tabs has none to lose.
			a, _ := see(first, name)
			for _, second := range records {
				b, ok := see(second, name)
				if !ok || !first.Before(second) || !b.readsTabs() {
					continue
				}
				lost := slices.DeleteFunc(slices.Clone(a.Tabs), func(l string) bool { return count(b.Tabs, l) >= count(a.Tabs, l) })
				if len(lost) == 0 || slices.ContainsFunc(records, func(o load.Record) bool {
					return dropsTabs(o) && on(o, name) && o.Overlaps(first.Start, second.End)
				}) {
					continue
				}
				problems = append(problems, fmt.Sprintf("%s lost %s between ls at %v and ls at %v", name, strings.Join(lost, ","), at(first.Start), at(second.Start)))
			}
		}
	}
	return problems
}

// quietStepsFollow is a metamorphic relation. Take two ls with only
// calls one after another between them, and nothing beside. Then the
// second ls is the first, with each call's effect applied in turn:
//
//	up N              N runs. A new or restarted N, or one with no session, has [shell]. Else unchanged.
//	run N A -> L      as up, then L is added, and L is the next free label for A
//	rm N              N is gone
//	drop-host N       unchanged: petek heals it unseen
//	kill-session N    N runs with no tabs
//	stop N            N is stopped
//	pause N           a running N is on standby, keeping its tabs. up or run wakes it
//	hibernate N       as pause
//	send N L, wait N L   unchanged, but N must have L. They wake N on standby
//
// Every other VM is unchanged. With no call between, the two ls agree.
// A failed call, or a VM the first ls saw unsettled, is not checked.
func quietStepsFollow(records []load.Record, names []string) []string {
	var problems []string
	for _, chain := range quietChains(records) {
		first, calls, last := chain[0], chain[1:len(chain)-1], chain[len(chain)-1]
		var steps []string
		for _, c := range calls {
			steps = append(steps, strings.Join(append([]string{c.Command}, c.Args...), " "))
		}
		for _, name := range names {
			before, _ := see(first, name)
			after, _ := see(last, name)
			if !before.settled() {
				continue
			}
			want, problem := before, ""
			for _, c := range calls {
				if problem == "" && on(c, name) {
					want, problem = follow(want, c)
				}
			}
			if problem == "" && after.String() != want.String() {
				problem = fmt.Sprintf("%s is %s, want %s", name, after, want)
			}
			if problem != "" {
				path := append(append([]string{fmt.Sprintf("quiet ls at %v", at(first.Start))}, steps...), fmt.Sprintf("ls at %v", at(last.Start)))
				problems = append(problems, fmt.Sprintf("%s: %s", strings.Join(path, ", "), problem))
			}
		}
	}
	return problems
}

// follow is s after call c on it. problem says why c's output is wrong.
func follow(s seen, c load.Record) (after seen, problem string) {
	switch c.Command {
	case "up", "run":
		if s.Status == "standby" {
			s = seen{Present: true, Status: "running", Tabs: s.Asleep}
		}
		if !s.Present || s.Status == "stopped" || len(s.Tabs) == 0 {
			s = seen{Present: true, Status: "running", Tabs: []string{"shell"}}
		}
		if c.Command == "run" {
			want := nextLabel(s.Tabs, c.Args[1])
			if got := label(c); got != want {
				return s, fmt.Sprintf("%s gave %s, want %s", strings.Join(append([]string{c.Command}, c.Args...), " "), got, want)
			}
			s.Tabs = append(slices.Clone(s.Tabs), want)
		}
	case "send", "wait":
		if s.Status == "standby" {
			s = seen{Present: true, Status: "running", Tabs: s.Asleep}
		}
		if s.Status != "running" || !slices.Contains(s.Tabs, c.Args[1]) {
			return s, fmt.Sprintf("%s %s %s worked, but %s has no tab %s", c.Command, c.Args[0], c.Args[1], c.Args[0], c.Args[1])
		}
	case "rm":
		s = seen{}
	case "kill-session":
		s = seen{Present: true, Status: "running"}
	case "stop":
		s = seen{Present: true, Status: "stopped"}
	case "pause", "hibernate":
		if s.Status == "running" {
			s = seen{Present: true, Status: "standby", Asleep: s.Tabs}
		}
	}
	// drop-host: unchanged. A VM on standby stays so: no ssh wakes it.
	return s, ""
}

// quietChains returns each stretch ls, calls..., ls where each record
// returns before the next starts, no record but these runs beside them,
// and no ls is between the two.
func quietChains(records []load.Record) [][]load.Record {
	sorted := slices.SortedFunc(slices.Values(records), func(a, b load.Record) int { return cmp.Compare(a.Start, b.Start) })
	var chains [][]load.Record
	for i, first := range sorted {
		if first.Command != "ls" {
			continue
		}
		for j := i + 1; j < len(sorted); j++ {
			if !sorted[j-1].Before(sorted[j]) {
				break
			}
			if sorted[j].Command != "ls" {
				continue
			}
			last := sorted[j]
			// No record outside the chain runs beside it.
			if slices.ContainsFunc(sorted[:i], func(o load.Record) bool { return o.Overlaps(first.Start, last.End) }) ||
				j+1 < len(sorted) && sorted[j+1].Overlaps(first.Start, last.End) {
				break
			}
			// A failed call may have done any part of its work. So its
			// effect is not known.
			if !slices.ContainsFunc(sorted[i:j+1], func(r load.Record) bool { return r.Error != "" }) {
				chains = append(chains, sorted[i:j+1])
			}
			break
		}
	}
	return chains
}

// answer is a wait whose report answersFollowSends checks.
type answer struct {
	index int // of the wait in the history
	call  load.Record
	sends []load.Record // the sends made on its tab since the wait before it
}

// answers returns what answersFollowSends checks: each wait that has
// sends on its tab since the successful wait before it. The wait may see
// the answer to any of them, as Rex's status has no turn id (ADR-0005).
// It is not checked if the report is not known: a send that failed or
// ran beside another or beside the wait, or something that drops tabs,
// which may put a new program under the label.
func answers(records []load.Record) []answer {
	var found []answer
	for i, r := range records {
		if r.Command != "wait" || r.Error != "" {
			continue
		}
		tab := func(o load.Record) bool { return talks(o) && o.Args[0] == r.Args[0] && o.Args[1] == r.Args[1] }
		// The round starts when the last successful wait before this one
		// ended.
		var since int64
		for _, o := range records {
			if o.Command == "wait" && o.Error == "" && tab(o) && o.Before(r) && o.End > since {
				since = o.End
			}
		}
		var sends []load.Record
		known := true
		for _, o := range records {
			if o.Command != "send" || !tab(o) || !o.Overlaps(since, r.End) {
				continue
			}
			if o.Error != "" || !o.Before(r) || o.Start < since || slices.ContainsFunc(sends, func(p load.Record) bool { return p.Overlaps(o.Start, o.End) }) {
				known = false
			}
			sends = append(sends, o)
		}
		if len(sends) == 0 || !known {
			continue
		}
		first := slices.MinFunc(sends, func(a, b load.Record) int { return cmp.Compare(a.Start, b.Start) })
		if slices.ContainsFunc(records, func(o load.Record) bool {
			return dropsTabs(o) && on(o, r.Args[0]) && o.Overlaps(first.Start, r.End)
		}) {
			continue
		}
		found = append(found, answer{index: i, call: r, sends: sends})
	}
	return found
}

// answersFollowSends: in the load the program is a fake that reports done
// with the last line it read. A wait after sends, with nothing else
// sent beside them, sees the answer to one of the sends made since the
// wait before it, not an older answer. And wait never returns while the
// program works.
func answersFollowSends(records []load.Record, _ []string) []string {
	checked := map[int]answer{}
	for _, a := range answers(records) {
		checked[a.index] = a
	}
	var problems []string
	for i, r := range records {
		if r.Command != "wait" {
			continue
		}
		if report(r).State == "working" {
			problems = append(problems, fmt.Sprintf("wait %s %s at %v returned while working", r.Args[0], r.Args[1], at(r.Start)))
		}
		a, ok := checked[i]
		if !ok {
			continue
		}
		var want, times []string
		for _, send := range a.sends {
			want = append(want, fmt.Sprintf("%q", lastLine(send.Args[2])))
			times = append(times, at(send.Start).String())
		}
		if !slices.Contains(want, fmt.Sprintf("%q", report(r).Msg)) {
			problems = append(problems, fmt.Sprintf("wait %s %s at %v saw %q, want %s, the answer to a send at %s", r.Args[0], r.Args[1], at(r.Start), report(r).Msg, strings.Join(want, " or "), strings.Join(times, ", ")))
		}
	}
	return problems
}

// report is the status a send or wait printed.
func report(r load.Record) rex.Status {
	var info rex.BlockInfo
	_ = json.Unmarshal(r.Output, &info)
	return info.Status
}

func lastLine(text string) string {
	lines := strings.Split(text, "\n")
	return lines[len(lines)-1]
}

// errorsHaveACause: a call fails only if a fault, or rm, on the same VM
// ran beside it. A call on no VM, such as ls, reads every VM. So it may
// fail beside any of them.
func errorsHaveACause(records []load.Record, _ []string) []string {
	var problems []string
	for i, r := range records {
		if r.Error == "" || isFault(r) || cut(r) || noTab(r) {
			continue
		}
		cause := false
		for j, o := range records {
			if j != i && (isFault(o) || o.Command == "rm") && (len(r.Args) == 0 || on(o, r.Args[0])) && o.Overlaps(r.Start, r.End) {
				cause = true
			}
		}
		if cause {
			continue
		}
		call := strings.Join(append([]string{r.Command}, r.Args...), " ")
		problems = append(problems, fmt.Sprintf("%s at %v failed with no fault beside it: %s", call, at(r.Start), r.Error))
	}
	return problems
}

// atRest: after the load and one more ls, every listed VM has its Rex
// host and no other host is left. Each running VM has one session. A
// history with no final record is not checked.
func atRest(records []load.Record, names []string) []string {
	i := slices.IndexFunc(records, func(r load.Record) bool { return r.Command == "final" })
	if i < 0 {
		return nil
	}
	if i == 0 || records[i-1].Command != "ls" || records[i-1].Error != "" {
		return []string{"final record does not follow an ls"}
	}
	var rest RestState
	if err := json.Unmarshal(records[i].Output, &rest); err != nil {
		return []string{fmt.Sprintf("final record: %v", err)}
	}
	var problems []string
	want := []string{}
	for _, name := range names {
		if s, _ := see(records[i-1], name); s.Present {
			want = append(want, name+".petek")
			if s.Note != "" {
				problems = append(problems, fmt.Sprintf("at rest, ls notes %s: %s", name, s.Note))
			}
		}
	}
	slices.Sort(want)
	if got := slices.Sorted(slices.Values(rest.Hosts)); !slices.Equal(got, want) {
		problems = append(problems, fmt.Sprintf("at rest, Rex hosts are %q, want %q", got, want))
	}
	for _, name := range slices.Sorted(maps.Keys(rest.Sessions)) {
		if n := rest.Sessions[name]; n > 1 {
			problems = append(problems, fmt.Sprintf("at rest, %s has %d sessions", name, n))
		}
	}
	return problems
}

// The model. vmState is one VM as petek should keep it. Tabs joins the
// tab labels with ",", so states compare with ==.
type vmState struct {
	Exists, Running, Session bool
	// Asleep is a running VM on standby. It keeps its tabs. ssh wakes
	// it, ls does not.
	Asleep bool
	Tabs   string
	// Doing holds how many parts each call in flight has done, as
	// "call:parts" joined with ",". porcupine may try a call's parts in
	// any order. This keeps them in order.
	Doing string
}

func (s vmState) doing() map[int]int {
	doing := map[int]int{}
	for _, entry := range strings.FieldsFunc(s.Doing, func(r rune) bool { return r == ',' }) {
		var call, parts int
		// Doing is written by track only, so it parses.
		_, _ = fmt.Sscanf(entry, "%d:%d", &call, &parts)
		doing[call] = parts
	}
	return doing
}

// track notes that st was done, or skipped. The last part, or a skipped
// one, ends its call: no later part can run.
func (s vmState) track(st step, done bool) vmState {
	doing := s.doing()
	delete(doing, st.Call)
	if done && !st.Last {
		doing[st.Call] = st.Part + 1
	}
	var entries []string
	for _, call := range slices.Sorted(maps.Keys(doing)) {
		entries = append(entries, fmt.Sprintf("%d:%d", call, doing[call]))
	}
	s.Doing = strings.Join(entries, ",")
	return s
}

func (s vmState) tabs() []string {
	if s.Tabs == "" {
		return nil
	}
	return strings.Split(s.Tabs, ",")
}

func (s vmState) String() string {
	if s.Doing == "" {
		return s.vm()
	}
	return s.vm() + ", doing " + s.Doing
}

func (s vmState) vm() string {
	switch {
	case !s.Exists:
		return "absent"
	case !s.Running:
		return "stopped"
	case s.Asleep:
		return "asleep [" + s.Tabs + "]"
	case !s.Session:
		return "running, no session"
	}
	return "running [" + s.Tabs + "]"
}

// step is one part of a call on one VM. up and run do their parts in
// order: create, session, then start for run. A failed call did some
// first parts: maybe none, maybe all.
type step struct {
	Op             string // create, session, start, rm, stop, kill-session, pause, hibernate, send, wait, ls
	Ok             bool
	Program, Label string // start: Label is empty if run failed. send, wait: the tab
	NoTab          bool   // send, wait: it found no such tab
	Seen           seen   // ls
	// Call is the call's index in the history. Part counts from 0.
	Call, Part int
	Last       bool
}

func (st step) String() string {
	switch {
	case st.Op == "start" && st.Ok:
		return fmt.Sprintf("start %s -> %s", st.Program, st.Label)
	case st.Op == "ls":
		return "ls -> " + st.Seen.String()
	case st.NoTab:
		return fmt.Sprintf("%s %s -> no tab", st.Op, st.Label)
	case st.Op == "send" || st.Op == "wait":
		return fmt.Sprintf("%s %s -> %s", st.Op, st.Label, map[bool]string{true: "ok", false: "failed"}[st.Ok])
	case !st.Ok:
		return st.Op + " -> failed"
	}
	return st.Op
}

// effect is the state after st, and false if st can't happen in s.
func (s vmState) effect(st step) (vmState, bool) {
	switch st.Op {
	case "create":
		if !s.Exists {
			return vmState{Exists: true, Running: true}, true
		}
		s.Running, s.Asleep = true, false
		return s, true
	case "session":
		// ssh does not wake a stopped VM.
		if !s.Running {
			return s, false
		}
		if !s.Session {
			s.Session, s.Tabs = true, "shell"
		}
		return s, true
	case "start":
		if !s.Session {
			return s, false
		}
		want := nextLabel(s.tabs(), st.Program)
		if st.Ok && st.Label != want {
			return s, false
		}
		s.Tabs = strings.Join(append(s.tabs(), want), ",")
		return s, true
	case "rm":
		return vmState{Doing: s.Doing}, true
	case "stop":
		if !s.Exists {
			return s, false
		}
		return vmState{Exists: true, Doing: s.Doing}, true
	case "kill-session":
		if !s.Running {
			return s, false
		}
		s.Session, s.Tabs, s.Asleep = false, "", false
		return s, true
	case "pause", "hibernate":
		if !s.Exists {
			return s, false
		}
		s.Asleep = s.Running
		return s, true
	case "send", "wait":
		has := s.Running && s.Session && slices.Contains(s.tabs(), st.Label)
		// They reach a running VM over ssh, which wakes it. Only a
		// running VM can be asleep.
		s.Asleep = false
		if st.NoTab {
			return s, !has
		}
		return s, has || !st.Ok
	}
	// ls reads.
	return s, s.matches(st.Seen)
}

// matches reports whether ls could print seen for a VM in s.
func (s vmState) matches(seen seen) bool {
	if !seen.Present {
		return !s.Exists
	}
	if !s.Exists {
		return false
	}
	switch seen.Status {
	case "running":
		if !s.Running || s.Asleep {
			return false
		}
		if seen.Note != "" {
			return true
		}
		return slices.Equal(slices.Sorted(slices.Values(seen.Tabs)), slices.Sorted(slices.Values(s.tabs())))
	case "stopped":
		return !s.Running
	case "standby":
		// boxd may also put an idle VM on standby on its own.
		return s.Running
	}
	// boxd's passing states, such as pending or starting.
	return true
}

var vmModel = porcupine.NondeterministicModel{
	Init: func() []any { return []any{vmState{}} },
	Step: func(state, input, _ any) []any {
		s, st := state.(vmState), input.(step)
		var next []any
		if !st.Ok {
			next = append(next, s.track(st, false))
		}
		if st.Part != s.doing()[st.Call] {
			return next
		}
		if after, ok := s.effect(st); ok {
			next = append(next, after.track(st, true))
		}
		return next
	},
	DescribeOperation: func(input, _ any) string { return input.(step).String() },
	DescribeState:     func(state any) string { return state.(vmState).String() },
}

// steps turns the history into the model's steps for VM name.
func steps(records []load.Record, name string) []porcupine.Operation {
	var ops []porcupine.Operation
	add := func(r load.Record, parts ...step) {
		for i, st := range parts {
			st.Part, st.Last = i, i == len(parts)-1
			ops = append(ops, porcupine.Operation{ClientId: r.Process, Input: st, Call: r.Start, Return: r.End})
		}
	}
	for call, r := range records {
		ok := r.Error == ""
		if s, read := see(r, name); read {
			// No call has index -1, so ls is never kept waiting.
			add(r, step{Op: "ls", Ok: true, Seen: s, Call: -1})
			continue
		}
		if !on(r, name) {
			continue
		}
		switch r.Command {
		case "up":
			add(r, step{Op: "create", Ok: ok, Call: call}, step{Op: "session", Ok: ok, Call: call})
		case "run":
			add(r, step{Op: "create", Ok: ok, Call: call}, step{Op: "session", Ok: ok, Call: call},
				step{Op: "start", Ok: ok, Program: r.Args[1], Label: label(r), Call: call})
		case "rm", "stop", "kill-session", "pause", "hibernate":
			add(r, step{Op: r.Command, Ok: ok, Call: call})
		case "send", "wait":
			// "no tab" is an answer. So it is Ok: the model must explain it.
			add(r, step{Op: r.Command, Ok: ok || noTab(r), Label: r.Args[1], NoTab: noTab(r), Call: call})
		}
	}
	return ops
}

// linearizable checks each VM's history against the model. For a VM
// that is not, it returns porcupine's info, to draw it.
func linearizable(records []load.Record, names []string, timeout time.Duration) (map[string]porcupine.LinearizationInfo, []string) {
	model := vmModel.ToModel()
	bad := map[string]porcupine.LinearizationInfo{}
	var problems []string
	for _, name := range names {
		switch result, info := porcupine.CheckOperationsVerbose(model, steps(records, name), timeout); result {
		case porcupine.Illegal:
			bad[name] = info
			problems = append(problems, name+": not linearizable")
		case porcupine.Unknown:
			problems = append(problems, fmt.Sprintf("%s: linearizability unknown after %v", name, timeout))
		}
	}
	return bad, problems
}
