package petek_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/petek"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

func TestBadNamesAreRefusedBeforeAnythingRuns(t *testing.T) {
	cfg := petek.Config{Snapshot: "alel-base", TTL: "7d", Dir: "/home/boxd/alel"}
	for _, name := range []string{"", "-rf", "Feat", "feat_a", "feat.a", "a-", "feat a", strings.Repeat("a", 64)} {
		vm, errUp := petek.Up(t.Context(), name, cfg)
		errRm := petek.Remove(t.Context(), name)

		if vm != nil {
			t.Errorf("%q: Up gave a VM", name)
		}
		want := fmt.Sprintf("bad VM name %q: lowercase letters, digits and inner dashes, at most 63", name)
		if fmt.Sprint(errUp) != want || fmt.Sprint(errRm) != want {
			t.Errorf("%q: Up err = %v, Remove err = %v", name, errUp, errRm)
		}
	}
}

func TestUpNeedsASnapshotAndADir(t *testing.T) {
	for _, cfg := range []petek.Config{
		{TTL: "7d", Dir: "/home/boxd/alel"},
		{TTL: "7d", Snapshot: "alel-base"},
	} {
		_, err := petek.Up(t.Context(), "feat-a", cfg)

		assert.EqualText(t, fmt.Sprint(err), "no snapshot or repo dir")
	}
}

func TestVMInfoPrintsNameStatusNoteAndTabs(t *testing.T) {
	assert.Prints(t, petek.VMInfo{Name: "feat-a", Status: "stopped"}, `
		feat-a  stopped
	`)
	assert.Prints(t, petek.VMInfo{Name: "feat-a", Status: "running", Note: "unreachable: ssh timed out"}, `
		feat-a  running
		  unreachable: ssh timed out
	`)
	assert.Prints(t, petek.VMInfo{Name: "feat-a", Status: "running", Tabs: []rex.BlockInfo{
		{Label: "shell"},
		{Label: "claude", Status: rex.Status{State: "done", Msg: "fix item 4"}},
	}}, `
		feat-a  running
		  shell [-]
		  claude [done]: fix item 4
	`)
}

func TestFleetPrintsEachVM(t *testing.T) {
	assert.Prints(t, petek.Fleet{
		VMs: []petek.VMInfo{
			{
				Name:   "feat-a",
				Status: "running",
				Tabs: []rex.BlockInfo{
					{Label: "shell"},
					{Label: "claude", Status: rex.Status{State: "working", Msg: "running make ci"}},
					{Label: "agy", Status: rex.Status{State: "done", Msg: "reviewed PR 18"}},
				},
			},
			{
				Name:   "feat-b",
				Status: "running",
				Note:   "unreachable: ssh timed out",
			},
			{
				Name:   "feat-c",
				Status: "stopped",
			},
		},
	}, `
		feat-a  running
		  shell [-]
		  claude [working]: running make ci
		  agy [done]: reviewed PR 18
		feat-b  running
		  unreachable: ssh timed out
		feat-c  stopped
	`)
}

func TestEmptyFleet(t *testing.T) {
	assert.Prints(t, petek.Fleet{}, `
		no VMs
	`)
}

// A bad name fails before any lookup, so choose is never asked.
func TestFindTabFuncChecksTheNameBeforeChoosing(t *testing.T) {
	asked := false
	_, err := petek.FindTabFunc(t.Context(), "Feat", func([]rex.BlockInfo) (string, error) {
		asked = true
		return "claude", nil
	})

	assert.EqualText(t, fmt.Sprint(err), `bad VM name "Feat": lowercase letters, digits and inner dashes, at most 63`)
	if asked {
		t.Error("choose was asked about a VM with a bad name")
	}
}
