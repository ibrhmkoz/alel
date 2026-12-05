package petek

import (
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

func TestRexHostLabels(t *testing.T) {
	assert.EqualText(t, rexHost("feat-a"), "feat-a.petek")

	name, ok := vmName("feat-a.petek")
	if !ok || name != "feat-a" {
		t.Errorf(`vmName("feat-a.petek") = %q, %v`, name, ok)
	}
	// A boxd machine added to Rex by hand is not petek's.
	if name, ok := vmName("feat-a.boxd"); ok {
		t.Errorf(`vmName("feat-a.boxd") = %q, found a VM`, name)
	}
	if name, ok := vmName("studio"); ok {
		t.Errorf(`vmName("studio") = %q, found a VM`, name)
	}
}
