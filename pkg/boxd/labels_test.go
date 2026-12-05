package boxd

import (
	"fmt"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

func TestLabelFlagsAreSortedByKey(t *testing.T) {
	assert.EqualText(t, fmt.Sprintf("%q", labelFlags(nil)), `[]`)
	assert.EqualText(t, fmt.Sprintf("%q", labelFlags(map[string]string{"round": "2", "managed-by": "petek", "note": ""})),
		`["--label" "managed-by=petek" "--label" "note=" "--label" "round=2"]`)
}
