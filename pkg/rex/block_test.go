package rex

import (
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

func TestBlockPrintsLabelStateAndMsg(t *testing.T) {
	assert.Prints(t, &Block{label: "shell"}, "shell [-]")
	assert.Prints(t, &Block{label: "claude", status: Status{State: "done"}}, "claude [done]")
	assert.Prints(t, &Block{label: "claude", status: Status{State: "done", Msg: "fix item 4"}}, "claude [done]: fix item 4")
}
