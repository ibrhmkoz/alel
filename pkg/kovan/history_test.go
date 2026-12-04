package kovan_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/anishathalye/porcupine"

	"github.com/ibrhmkoz/alel/pkg/kovan"
	"github.com/ibrhmkoz/alel/pkg/load"
)

// A history is what TestLoad records: kovan's commands and what each
// printed, plus faults. Its commands and outputs:
//
//	up NAME                 -
//	run NAME AGENT          the new tab's label
//	ls                      kovan.Fleet
//	rm NAME                 -
//	stop NAME               - (fault: boxd stops the VM)
//	drop-host NAME          - (fault: someone deletes the Rex host)
//	kill-session NAME       - (fault: the VM's Rex sessions die)
//	final                   restState, read after the load and one more ls
//
// The checks below read only the history.

// restState is the Rex hosts and sessions of the load's VMs, read once
// the load is over.
type restState struct {
	Hosts    []string       `json:"hosts"`
	Sessions map[string]int `json:"sessions"` // per running VM
}

// seen is one VM as one ls printed it.
type seen struct {
	Present      bool
	Status, Note string
	Tabs         []string
}

func (s seen) String() string {
	if !s.Present {
		return "absent"
	}
	if s.Note != "" {
		return fmt.Sprintf("%s (%s)", s.Status, s.Note)
	}
	return fmt.Sprintf("%s [%s]", s.Status, strings.Join(s.Tabs, ","))
}

// see returns how ls record r printed VM name. ok is false if ls failed.
func see(r load.Record, name string) (s seen, ok bool) {
	if r.Command != "ls" || r.Error != "" {
		return seen{}, false
	}
	var fleet kovan.Fleet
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

// on reports whether r acts on VM name.
func on(r load.Record, name string) bool { return len(r.Args) > 0 && r.Args[0] == name }

// overlaps reports whether r runs at some point in [start, end].
func overlaps(r load.Record, start, end int64) bool { return r.Start <= end && r.End >= start }

func label(r load.Record) string {
	var l string
	_ = json.Unmarshal(r.Output, &l)
	return l
}

// The model. vmState is one VM as kovan should keep it. Tabs joins the
// tab labels with ",", so states compare with ==.
type vmState struct {
	Exists, Running, Session bool
	Tabs                     string
}

func (s vmState) tabs() []string {
	if s.Tabs == "" {
		return nil
	}
	return strings.Split(s.Tabs, ",")
}

func (s vmState) String() string {
	switch {
	case !s.Exists:
		return "absent"
	case !s.Running:
		return "stopped"
	case !s.Session:
		return "running, no session"
	}
	return "running [" + s.Tabs + "]"
}

// step is one transition of one VM. A command can make several, all
// within its call: run makes create, session, start. A failed command
// may or may not have made each.
type step struct {
	Op           string // create, session, start, rm, stop, kill-session, ls
	Ok           bool
	Agent, Label string // start. Label is empty if run failed
	Seen         seen   // ls
}

func (st step) String() string {
	switch {
	case st.Op == "start" && st.Ok:
		return fmt.Sprintf("start %s -> %s", st.Agent, st.Label)
	case st.Op == "start":
		return fmt.Sprintf("start %s -> failed", st.Agent)
	case st.Op == "ls":
		return "ls -> " + st.Seen.String()
	case !st.Ok:
		return st.Op + " -> failed"
	}
	return st.Op
}

// nextLabel is the label VM.Start gives a tab of agent: agent, or the
// first free of agent-2, agent-3 and so on.
func nextLabel(tabs []string, agent string) string {
	label := agent
	for n := 2; slices.Contains(tabs, label); n++ {
		label = fmt.Sprintf("%s-%d", agent, n)
	}
	return label
}

// effect is the state after st, and false if st can't happen in s.
func (s vmState) effect(st step) (vmState, bool) {
	switch st.Op {
	case "create":
		if !s.Exists {
			return vmState{Exists: true, Running: true}, true
		}
		s.Running = true
		return s, true
	case "session":
		if !s.Exists || !s.Running {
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
		want := nextLabel(s.tabs(), st.Agent)
		if st.Ok && st.Label != want {
			return s, false
		}
		s.Tabs = strings.Join(append(s.tabs(), want), ",")
		return s, true
	case "rm":
		return vmState{}, true
	case "stop":
		if !s.Exists {
			return s, false
		}
		return vmState{Exists: true}, true
	case "kill-session":
		if !s.Running {
			return s, false
		}
		s.Session, s.Tabs = false, ""
		return s, true
	case "ls":
		return s, s.matches(st.Seen)
	}
	panic("model: unknown step " + st.Op)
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
		if !s.Running {
			return false
		}
		if seen.Note != "" {
			return true
		}
		return slices.Equal(slices.Sorted(slices.Values(seen.Tabs)), slices.Sorted(slices.Values(s.tabs())))
	case "stopped":
		return !s.Running
	}
	// boxd's passing states, such as starting.
	return true
}

var vmModel = porcupine.NondeterministicModel{
	Init: func() []any { return []any{vmState{}} },
	Step: func(state, input, _ any) []any {
		s, st := state.(vmState), input.(step)
		var next []any
		if !st.Ok {
			next = append(next, s)
		}
		if after, ok := s.effect(st); ok {
			next = append(next, after)
		}
		return next
	},
	DescribeOperation: func(input, _ any) string { return input.(step).String() },
	DescribeState:     func(state any) string { return state.(vmState).String() },
}

// steps turns the history into the model's steps for VM name.
func steps(records []load.Record, name string) []porcupine.Operation {
	var ops []porcupine.Operation
	add := func(r load.Record, st step) {
		ops = append(ops, porcupine.Operation{ClientId: r.Process, Input: st, Call: r.Start, Return: r.End})
	}
	for _, r := range records {
		ok := r.Error == ""
		if r.Command == "ls" {
			if s, read := see(r, name); read {
				add(r, step{Op: "ls", Ok: true, Seen: s})
			}
			continue
		}
		if !on(r, name) {
			continue
		}
		switch r.Command {
		case "up":
			add(r, step{Op: "create", Ok: ok})
			add(r, step{Op: "session", Ok: ok})
		case "run":
			add(r, step{Op: "create", Ok: ok})
			add(r, step{Op: "session", Ok: ok})
			add(r, step{Op: "start", Ok: ok, Agent: r.Args[1], Label: label(r)})
		case "rm", "stop", "kill-session":
			add(r, step{Op: r.Command, Ok: ok})
		}
	}
	return ops
}

// linearizable checks each VM's history against the model. On a
// failure it returns porcupine's info, to draw the history.
func linearizable(records []load.Record, names []string) (map[string]porcupine.LinearizationInfo, []string) {
	model := vmModel.ToModel()
	bad := map[string]porcupine.LinearizationInfo{}
	var problems []string
	for _, name := range names {
		result, info := porcupine.CheckOperationsVerbose(model, steps(records, name), time.Minute)
		switch result {
		case porcupine.Illegal:
			bad[name] = info
			problems = append(problems, fmt.Sprintf("%s: not linearizable", name))
		case porcupine.Unknown:
			problems = append(problems, fmt.Sprintf("%s: linearizability unknown after a minute", name))
		}
	}
	return bad, problems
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

func count(labels []string, l string) int {
	n := 0
	for _, x := range labels {
		if x == l {
			n++
		}
	}
	return n
}

// at prints a history time, such as 12.3s.
func at(ns int64) time.Duration {
	if d := time.Duration(ns); d < time.Second {
		return d
	}
	return time.Duration(ns).Round(100 * time.Millisecond)
}

// rmIsFinal: once rm NAME returns, no later ls lists NAME, until an up
// or run of NAME starts.
func rmIsFinal(records []load.Record, names []string) []string {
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
				return (o.Command == "up" || o.Command == "run") && on(o, name) && overlaps(o, rm.Start, ls.End)
			}) {
				problems = append(problems, fmt.Sprintf("rm %s returned at %v, but ls at %v lists it", name, at(rm.End), at(ls.Start)))
			}
		}
	}
	return problems
}

// runIsVisible: once run NAME returns label L, a later ls shows L on
// NAME, unless something that drops tabs ran in between.
func runIsVisible(records []load.Record, names []string) []string {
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
				return dropsTabs(o) && on(o, name) && overlaps(o, run.Start, ls.End)
			}) {
				problems = append(problems, fmt.Sprintf("run %s returned %s at %v, but ls at %v shows %s", name, l, at(run.End), at(ls.Start), s))
			}
		}
	}
	return problems
}

func dropsTabs(r load.Record) bool {
	return r.Command == "rm" || r.Command == "stop" || r.Command == "kill-session"
}

// tabsOnlyGrow: between two ls, a VM's tabs only grow, unless something
// that drops tabs ran in between. Catches a lost tab even when no run
// returned it.
func tabsOnlyGrow(records []load.Record, names []string) []string {
	var problems []string
	for _, name := range names {
		for _, first := range records {
			a, ok := see(first, name)
			if !ok || !a.readsTabs() {
				continue
			}
			for _, second := range records {
				b, ok := see(second, name)
				if !ok || !first.Before(second) || !b.readsTabs() {
					continue
				}
				lost := slices.DeleteFunc(slices.Clone(a.Tabs), func(l string) bool { return count(b.Tabs, l) >= count(a.Tabs, l) })
				if len(lost) == 0 || slices.ContainsFunc(records, func(o load.Record) bool {
					return dropsTabs(o) && on(o, name) && overlaps(o, first.Start, second.End)
				}) {
					continue
				}
				problems = append(problems, fmt.Sprintf("%s lost %s between ls at %v and ls at %v", name, strings.Join(lost, ","), at(first.Start), at(second.Start)))
			}
		}
	}
	return problems
}

// quietLsAgree: two ls with no other call between or beside them print
// the same. A metamorphic relation: ls is a pure read once kovan is at
// rest.
func quietLsAgree(records []load.Record, names []string) []string {
	var problems []string
	for i, first := range records {
		for _, second := range records[i+1:] {
			if first.Command != "ls" || second.Command != "ls" || first.Error != "" || second.Error != "" || !first.Before(second) {
				continue
			}
			if slices.ContainsFunc(records, func(o load.Record) bool {
				return o.Command != "ls" && o.Command != "final" && overlaps(o, first.Start, second.End)
			}) {
				continue
			}
			for _, name := range names {
				a, _ := see(first, name)
				b, _ := see(second, name)
				if a.String() != b.String() {
					problems = append(problems, fmt.Sprintf("quiet ls at %v and %v disagree on %s: %s, then %s", at(first.Start), at(second.Start), name, a, b))
				}
			}
		}
	}
	return problems
}

// errorsHaveACause: a call fails only if a fault, or rm, on the same VM
// ran beside it. A call on no VM, such as ls, reads every VM. So it may
// fail beside any of them.
func errorsHaveACause(records []load.Record, names []string) []string {
	var problems []string
	for i, r := range records {
		if r.Error == "" || isFault(r) {
			continue
		}
		cause := false
		for j, o := range records {
			if j != i && (isFault(o) || o.Command == "rm") && (len(r.Args) == 0 || on(o, r.Args[0])) && overlaps(o, r.Start, r.End) {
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

func isFault(r load.Record) bool {
	return r.Command == "stop" || r.Command == "drop-host" || r.Command == "kill-session"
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
	var rest restState
	if err := json.Unmarshal(records[i].Output, &rest); err != nil {
		return []string{fmt.Sprintf("final record: %v", err)}
	}
	var problems []string
	var want []string
	for _, name := range names {
		if s, _ := see(records[i-1], name); s.Present {
			want = append(want, name+".kovan")
			if s.Note != "" {
				problems = append(problems, fmt.Sprintf("at rest, ls notes %s: %s", name, s.Note))
			}
		}
	}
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

// checks are the properties checkHistory runs, besides linearizability.
var checks = []func(records []load.Record, names []string) []string{
	uniqueLabels, rmIsFinal, runIsVisible, tabsOnlyGrow, quietLsAgree, errorsHaveACause, atRest,
}

// problems runs every check on records. For a VM that is not
// linearizable, it draws the history to dir/NAME.html.
func problems(records []load.Record, names []string, dir string) ([]string, error) {
	var all []string
	for _, check := range checks {
		all = append(all, check(records, names)...)
	}
	bad, found := linearizable(records, names)
	all = append(all, found...)
	for _, name := range slices.Sorted(maps.Keys(bad)) {
		if dir == "" {
			continue
		}
		if err := porcupine.VisualizePath(vmModel.ToModel(), bad[name], filepath.Join(dir, name+".html")); err != nil {
			return all, err
		}
	}
	return all, nil
}
