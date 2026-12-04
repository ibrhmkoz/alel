package kovan

import (
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

func TestFreeLabelNumbersRepeats(t *testing.T) {
	assert.EqualText(t, freeLabel(nil, "claude"), "claude")
	assert.EqualText(t, freeLabel([]string{"shell"}, "claude"), "claude")
	assert.EqualText(t, freeLabel([]string{"shell", "claude"}, "claude"), "claude-2")
	assert.EqualText(t, freeLabel([]string{"claude", "claude-2"}, "claude"), "claude-3")
	assert.EqualText(t, freeLabel([]string{"claude", "claude-3"}, "claude"), "claude-2")
	assert.EqualText(t, freeLabel([]string{"claude-2"}, "claude"), "claude")
}
