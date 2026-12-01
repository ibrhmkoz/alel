package herd_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/internal/herd"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

// The tests here need no VM: they stop before herd runs a command, or
// print data. e2e_test.go runs herd against a real one.

func TestBadNamesAreRefusedBeforeAnythingRuns(t *testing.T) {
	h := &herd.Herd{Snapshot: "allele-base", TTL: "7d", Dir: "/home/boxd/allele"}
	for _, name := range []string{"", "-rf", "Feat", "feat_a", "feat.a", "a-", "feat a", strings.Repeat("a", 64)} {
		errUp := h.Up(t.Context(), name)
		_, errRun := h.Run(t.Context(), name, herd.Claude, "")
		errRm := h.Remove(t.Context(), name)

		want := fmt.Sprintf("bad VM name %q: lowercase letters, digits and inner dashes, at most 63", name)
		for _, err := range []error{errUp, errRun, errRm} {
			if fmt.Sprint(err) != want {
				t.Errorf("%q: err = %v", name, err)
			}
		}
	}
}

func TestUpNeedsASnapshotAndADir(t *testing.T) {
	for _, h := range []*herd.Herd{
		{TTL: "7d", Dir: "/home/boxd/allele"},
		{TTL: "7d", Snapshot: "allele-base"},
	} {
		err := h.Up(t.Context(), "feat-a")

		assert.EqualText(t, fmt.Sprint(err), "no snapshot or repo dir: run herd in a repo, or pass -snapshot and -dir")
	}
}

func TestAgentNamed(t *testing.T) {
	for _, name := range []string{"claude", "agy"} {
		a, ok := herd.AgentNamed(name)
		if !ok || a.Name != name {
			t.Errorf("AgentNamed(%q) = %v, %v", name, a.Name, ok)
		}
	}
	if _, ok := herd.AgentNamed("vim"); ok {
		t.Error(`AgentNamed("vim") found an agent`)
	}
}

func TestFleetPrintsOneLinePerVMAndAgent(t *testing.T) {
	f := herd.Fleet{
		VMs: []herd.VM{
			{Name: "feat-a", Status: "running", TTL: "6d 23h", Panes: []herd.Pane{
				{Label: "claude", Status: herd.Status{State: "working", Msg: "Running make ci"}},
				{Label: "agy", Status: herd.Status{State: "waiting"}},
				{Label: "shell"},
			}},
			{Name: "docs-backlog", Status: "running", TTL: "2h", Note: "unreachable: connection refused"},
			{Name: "old-b", Status: "suspended", TTL: "1d"},
		},
		Orphans: []string{"feat-x.boxd"},
	}

	assert.Prints(t, f, `
		feat-a        running    ttl 6d 23h
		  claude  working  Running make ci
		  agy     waiting
		  shell   -
		docs-backlog  running    ttl 2h
		  unreachable: connection refused
		old-b         suspended  ttl 1d
		feat-x.boxd: Rex host without a VM; herd rm feat-x
	`)
}

func TestEmptyFleet(t *testing.T) {
	assert.Prints(t, herd.Fleet{}, `
		no VMs
	`)
}

func TestLaunchPrintsWhereTheAgentRuns(t *testing.T) {
	l := herd.Launch{Host: "feat-a.boxd", Session: "feat-a", Block: "block:7", Label: "claude"}

	assert.Prints(t, l, `
		claude in feat-a.boxd/feat-a (block:7)
	`)
}
