package rex_test

import (
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

func TestStatusPrintsStateAndMsg(t *testing.T) {
	assert.Prints(t, rex.Status{}, "[-]")
	assert.Prints(t, rex.Status{State: "done"}, "[done]")
	assert.Prints(t, rex.Status{State: "done", Msg: "fix item 4"}, "[done]: fix item 4")
}

func TestBlockInfoPrintsLabelThenStatus(t *testing.T) {
	assert.Prints(t, rex.BlockInfo{Label: "shell"}, "shell [-]")
	assert.Prints(t, rex.BlockInfo{Label: "claude", Status: rex.Status{State: "done", Msg: "fix item 4"}}, "claude [done]: fix item 4")
}

func TestSessionInfoPrintsLabelThenBlocks(t *testing.T) {
	assert.Prints(t, rex.SessionInfo{Label: "feat-a"}, "feat-a")
	assert.Prints(t, rex.SessionInfo{Label: "feat-a", Blocks: []rex.BlockInfo{
		{Label: "shell"},
		{Label: "claude", Status: rex.Status{State: "done", Msg: "fix item 4"}},
	}}, `
		feat-a
		  shell [-]
		  claude [done]: fix item 4
	`)
}
