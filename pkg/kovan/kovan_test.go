package kovan_test

import (
	"fmt"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kovan"
)

func TestAgentCommandLines(t *testing.T) {
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Claude("-fix item 4")), `["claude" "--permission-mode" "bypassPermissions" "--" "-fix item 4"]`)
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Claude("")), `["claude" "--permission-mode" "bypassPermissions"]`)
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Agy("review PR 18")), `["agy" "--dangerously-skip-permissions" "-i" "review PR 18"]`)
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Agy("")), `["agy" "--dangerously-skip-permissions"]`)
}
