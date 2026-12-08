package boxd

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/command"
)

func TestReadLineExitsWithMissingCodeForAMissingFile(t *testing.T) {
	assert.EqualText(t, readLine(".petek/sent/claude"),
		`test -e '.petek/sent/claude' || exit 66; cat '.petek/sent/claude'`)
	assert.EqualText(t, readLine("/tmp/it's.md"),
		`test -e '/tmp/it'\''s.md' || exit 66; cat '/tmp/it'\''s.md'`)
}

func TestMissingFileIsErrNotExist(t *testing.T) {
	_, err := command.Exec(context.Background(), nil, "sh", "-c", readLine("/nonexistent/alel-read-test"))
	if got := asMissing(err); !errors.Is(got, os.ErrNotExist) {
		t.Errorf("asMissing(%v) = %v, want ErrNotExist", err, got)
	}
}

func TestOtherFailuresAreNotMissing(t *testing.T) {
	_, err := command.Exec(context.Background(), nil, "sh", "-c", "exit 255")
	if got := asMissing(err); errors.Is(got, os.ErrNotExist) {
		t.Errorf("asMissing(%v) = %v, want the original error", err, got)
	}
	if got := asMissing(nil); got != nil {
		t.Errorf("asMissing(nil) = %v", got)
	}
}
