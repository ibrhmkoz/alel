package history

import (
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

// track keeps a call's parts in order. porcupine can't, as they share
// the call's time.
func TestTrack(t *testing.T) {
	s := vmState{}.track(step{Call: 3, Part: 0}, true)
	assert.Prints(t, s, "absent, doing 3:1")

	s = s.track(step{Call: 7, Part: 0}, true)
	assert.Prints(t, s, "absent, doing 3:1,7:1")

	// The last part ends its call.
	s = s.track(step{Call: 3, Part: 1, Last: true}, true)
	assert.Prints(t, s, "absent, doing 7:1")

	// So does a part that was skipped.
	s = s.track(step{Call: 7, Part: 1}, false)
	assert.Prints(t, s, "absent")
}
