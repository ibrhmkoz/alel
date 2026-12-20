package turn_test

import (
	"fmt"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/turn"
)

func TestLinesDropsATornLastLine(t *testing.T) {
	log := `{"event":"start"}
{"event":"stop"}
{"event":"st`
	assert.EqualText(t, fmt.Sprintf("%q", turn.Lines(log)), `["{\"event\":\"start\"}" "{\"event\":\"stop\"}"]`)
	assert.EqualText(t, fmt.Sprintf("%q", turn.Lines(log+"art\"}\n")), `["{\"event\":\"start\"}" "{\"event\":\"stop\"}" "{\"event\":\"start\"}"]`)
}

func TestLinesOfAnEmptyLog(t *testing.T) {
	assert.EqualText(t, fmt.Sprintf("%q %q", turn.Lines(""), turn.Lines("{\"ev")), "[] []")
}

func TestLinesKeepsBlankLinesInPlace(t *testing.T) {
	assert.EqualText(t, fmt.Sprintf("%q", turn.Lines("a\n\nb\n")), `["a" "" "b"]`)
}

func TestAReplyPrintsItsText(t *testing.T) {
	assert.Prints(t, turn.Reply{Text: "All tests pass."}, "All tests pass.")
	assert.Prints(t, turn.Reply{Text: "API Error: Rate limit reached", Failed: true}, "API Error: Rate limit reached")
	assert.Prints(t, turn.Reply{Failed: true}, "(the turn failed)")
	assert.Prints(t, turn.Reply{}, "")
}

func TestProgressPrintsItsName(t *testing.T) {
	assert.EqualText(t, fmt.Sprint(turn.Unseen, turn.Running, turn.Queued, turn.Ended), "unseen running queued ended")
	assert.EqualText(t, fmt.Sprint(turn.Progress(-1), " ", turn.Progress(4), " ", turn.Progress(5)), "Progress(-1) Progress(4) Progress(5)")
}
