package kovan_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kovan"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

func TestBadNamesAreRefusedBeforeAnythingRuns(t *testing.T) {
	cfg := kovan.Config{Snapshot: "alel-base", TTL: "7d", Dir: "/home/boxd/alel"}
	for _, name := range []string{"", "-rf", "Feat", "feat_a", "feat.a", "a-", "feat a", strings.Repeat("a", 64)} {
		vm, errUp := kovan.Up(t.Context(), name, cfg)
		errRm := kovan.Remove(t.Context(), name)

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
	for _, cfg := range []kovan.Config{
		{TTL: "7d", Dir: "/home/boxd/alel"},
		{TTL: "7d", Snapshot: "alel-base"},
	} {
		_, err := kovan.Up(t.Context(), "feat-a", cfg)

		assert.EqualText(t, fmt.Sprint(err), "no snapshot or repo dir: run kovan in a repo, or pass -snapshot and -dir")
	}
}

func TestAgentCommandLines(t *testing.T) {
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Claude("-fix item 4")), `["claude" "--permission-mode" "bypassPermissions" "--" "-fix item 4"]`)
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Claude("")), `["claude" "--permission-mode" "bypassPermissions"]`)
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Agy("review PR 18")), `["agy" "--dangerously-skip-permissions" "-i" "review PR 18"]`)
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Agy("")), `["agy" "--dangerously-skip-permissions"]`)
}

func TestVMInfoPrintsNameStatusNoteAndTabs(t *testing.T) {
	assert.Prints(t, kovan.VMInfo{Name: "feat-a", Status: "stopped"}, `
		feat-a  stopped
	`)
	assert.Prints(t, kovan.VMInfo{Name: "feat-a", Status: "running", Note: "no Rex host; kovan up feat-a"}, `
		feat-a  running
		  no Rex host; kovan up feat-a
	`)
	assert.Prints(t, kovan.VMInfo{Name: "feat-a", Status: "running", Tabs: []rex.BlockInfo{
		{Label: "shell"},
		{Label: "claude", Status: rex.Status{State: "done", Msg: "fix item 4"}},
	}}, `
		feat-a  running
		  shell [-]
		  claude [done]: fix item 4
	`)
}

func TestFleetPrintsVMsThenOrphans(t *testing.T) {
	assert.Prints(t, kovan.Fleet{
		VMs: []kovan.VMInfo{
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
				Note:   "no Rex host; kovan up feat-b",
			},
			{
				Name:   "feat-c",
				Status: "stopped",
			},
		},
		Orphans: []string{"feat-d.kovan"},
	}, `
		feat-a  running
		  shell [-]
		  claude [working]: running make ci
		  agy [done]: reviewed PR 18
		feat-b  running
		  no Rex host; kovan up feat-b
		feat-c  stopped
		feat-d.kovan: Rex host without a VM; kovan rm feat-d
	`)
}

func TestEmptyFleet(t *testing.T) {
	assert.Prints(t, kovan.Fleet{}, `
		no VMs
	`)
}

func TestFleetOrphans(t *testing.T) {
	assert.Prints(t, kovan.Fleet{Orphans: []string{"feat-a.kovan", "feat-b.kovan"}}, `
		feat-a.kovan: Rex host without a VM; kovan rm feat-a
		feat-b.kovan: Rex host without a VM; kovan rm feat-b
	`)
}
