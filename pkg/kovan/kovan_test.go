package kovan_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kovan"
)

func TestBadNamesAreRefusedBeforeAnythingRuns(t *testing.T) {
	h := &kovan.Kovan{Snapshot: "alel-base", TTL: "7d", Dir: "/home/boxd/alel"}
	for _, name := range []string{"", "-rf", "Feat", "feat_a", "feat.a", "a-", "feat a", strings.Repeat("a", 64)} {
		vm, errUp := h.Up(t.Context(), name)
		errRm := h.Remove(t.Context(), name)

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
	for _, h := range []*kovan.Kovan{
		{TTL: "7d", Dir: "/home/boxd/alel"},
		{TTL: "7d", Snapshot: "alel-base"},
	} {
		_, err := h.Up(t.Context(), "feat-a")

		assert.EqualText(t, fmt.Sprint(err), "no snapshot or repo dir: run kovan in a repo, or pass -snapshot and -dir")
	}
}

func TestAgentCommandLines(t *testing.T) {
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Claude("-fix item 4")), `["claude" "--permission-mode" "bypassPermissions" "--" "-fix item 4"]`)
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Claude("")), `["claude" "--permission-mode" "bypassPermissions"]`)
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Agy("review PR 18")), `["agy" "--dangerously-skip-permissions" "-i" "review PR 18"]`)
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Agy("")), `["agy" "--dangerously-skip-permissions"]`)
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
