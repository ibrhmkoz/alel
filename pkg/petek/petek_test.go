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
	for _, name := range []string{"", "-rf", "Feat", "feat_a", "feat.a", "a-", "feat a", strings.Repeat("a", 64), "a"} {
		vm, errUp := petek.Up(t.Context(), name, cfg)
		errRm := petek.Remove(t.Context(), name)

		if vm != nil {
			t.Errorf("%q: Up gave a VM", name)
		}
		want := fmt.Sprintf("bad VM name %q: start with a lowercase letter, then lowercase letters, digits and dashes; do not end with a dash; 2 to 63 characters", name)
		if fmt.Sprint(errUp) != want || fmt.Sprint(errRm) != want {
			t.Errorf("%q: Up err = %v, Remove err = %v", name, errUp, errRm)
		}
	}
}

// boxd refuses these with "name must start with a lowercase letter".
// kovan says so at once, and hints a name that works.
func TestNameStartingWithADigitIsRefusedWithAHint(t *testing.T) {
	cfg := petek.Config{Snapshot: "alel-base", TTL: "7d", Dir: "/home/boxd/alel"}

	vm, err := petek.Up(t.Context(), "13-timeout-budget-flag", cfg)

	if vm != nil {
		t.Error("Up gave a VM")
	}
	want := `bad VM name "13-timeout-budget-flag": start with a lowercase letter, then lowercase letters, digits and dashes; do not end with a dash; 2 to 63 characters; try "item-13-timeout-budget-flag"`
	assert.EqualText(t, fmt.Sprint(err), want)
}

// A name boxd accepts passes the name check and reaches the next one.
func TestNamesBoxdAcceptsPassTheNameCheck(t *testing.T) {
	for _, name := range []string{"ab", "a0", "a--b", "item-13-x", strings.Repeat("a", 63)} {
		_, err := petek.Up(t.Context(), name, petek.Config{})

		assert.EqualText(t, fmt.Sprint(err), "no snapshot or repo dir")
	}
}

// The hint must name something boxd accepts, so it is left out when
// "item-" plus the name is still bad.
func TestNoHintWhenTheHintedNameWouldBeBad(t *testing.T) {
	for _, name := range []string{"13-Foo", "13-x-", "13_x", "1" + strings.Repeat("a", 58)} {
		_, err := petek.Up(t.Context(), name, petek.Config{})

		if strings.Contains(fmt.Sprint(err), "try") {
			t.Errorf("%q: %v", name, err)
		}
	}
	_, err := petek.Up(t.Context(), "1"+strings.Repeat("a", 57), petek.Config{})
	if !strings.Contains(fmt.Sprint(err), `try "item-1`) {
		t.Errorf("longest hintable name: %v", err)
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

	assert.EqualText(t, fmt.Sprint(err), `bad VM name "Feat": start with a lowercase letter, then lowercase letters, digits and dashes; do not end with a dash; 2 to 63 characters`)
	if asked {
		t.Error("choose was asked about a VM with a bad name")
	}
}
