package boxd_test

import (
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/boxd"
)

func TestInfoPrintsNameThenStatus(t *testing.T) {
	assert.Prints(t, boxd.Info{Name: "feat-a", Status: "running"}, "feat-a  running")
	assert.Prints(t, boxd.Info{Name: "feat-a", Status: "stopped"}, "feat-a  stopped")
}
