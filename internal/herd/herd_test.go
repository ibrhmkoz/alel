package herd_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/internal/herd"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

// The tests here need no VM: they stop before herd runs a command.
// e2e_test.go runs herd against a real one.

func TestBadNamesAreRefusedBeforeAnythingRuns(t *testing.T) {
	h := &herd.Herd{Snapshot: "allele-base", TTL: "7d", Dir: "/home/boxd/allele"}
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
	for _, h := range []*herd.Herd{
		{TTL: "7d", Dir: "/home/boxd/allele"},
		{TTL: "7d", Snapshot: "allele-base"},
	} {
		_, err := h.Up(t.Context(), "feat-a")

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

func TestEmptyFleet(t *testing.T) {
	assert.Prints(t, herd.Fleet{}, `
		no VMs
	`)
}
