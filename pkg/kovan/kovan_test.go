package kovan_test

import (
	"fmt"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/claudehook"
	"github.com/ibrhmkoz/alel/pkg/kovan"
)

func TestAgentCommandLines(t *testing.T) {
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Claude("-fix item 4", "")), `["claude" "--permission-mode" "bypassPermissions" "--" "-fix item 4"]`)
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Claude("", "")), `["claude" "--permission-mode" "bypassPermissions"]`)
	argv := kovan.Claude("fix item 4", ".kovan/turns/A1.ndjson")
	assert.EqualText(t, fmt.Sprintf("%q", argv[:4]), `["claude" "--permission-mode" "bypassPermissions" "--settings"]`)
	assert.EqualText(t, argv[4], claudehook.Settings(".kovan/turns/A1.ndjson"))
	assert.EqualText(t, fmt.Sprintf("%q", argv[5:]), `["--" "fix item 4"]`)
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Agy("review PR 18")), `["agy" "--dangerously-skip-permissions" "-i" "review PR 18"]`)
	assert.EqualText(t, fmt.Sprintf("%q", kovan.Agy("")), `["agy" "--dangerously-skip-permissions"]`)
}

func TestCheckAgent(t *testing.T) {
	assert.EqualText(t, fmt.Sprint(kovan.CheckAgent("claude"), kovan.CheckAgent("agy")), "<nil> <nil>")
	assert.EqualText(t, fmt.Sprint(kovan.CheckAgent("vim")), `no agent "vim"; claude or agy`)
}
