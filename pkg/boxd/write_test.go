package boxd

import (
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
)

// A reader must never see a half-written file, or an empty one. So Write
// fills a temp file beside it and moves it into place.
func TestWriteLineMovesATempFileIntoPlace(t *testing.T) {
	assert.EqualText(t, writeLine(".petek/sent/claude"),
		`'mkdir' '-p' '.petek/sent' && cat > '.petek/sent/claude.tmp'"$$" && mv '.petek/sent/claude.tmp'"$$" '.petek/sent/claude'`)
	assert.EqualText(t, writeLine("it's here.txt"),
		`'mkdir' '-p' '.' && cat > 'it'\''s here.txt.tmp'"$$" && mv 'it'\''s here.txt.tmp'"$$" 'it'\''s here.txt'`)
}
