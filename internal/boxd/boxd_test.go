package boxd_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/internal/boxd"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

// fake records each command and answers with out.
type fake struct {
	cmds []string
	out  string
	err  error
}

func (f *fake) run(_ context.Context, _ io.Reader, argv ...string) ([]byte, error) {
	f.cmds = append(f.cmds, strings.Join(argv, " "))
	return []byte(f.out), f.err
}

func (f *fake) String() string { return strings.Join(f.cmds, "\n") }

func TestList(t *testing.T) {
	f := &fake{out: `[
		{"name": "spike-ui", "status": "running", "size": "2x8G", "ttl": "1h 49m", "labels": {}},
		{"name": "feat-a", "status": "stopped", "ttl": "6d 23h"}
	]`}
	c := boxd.New(f.run)

	ms, err := c.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, fmt.Sprint(ms), "[{spike-ui running 1h 49m} {feat-a stopped 6d 23h}]")
	assert.Prints(t, f, `
		boxd machine list --json
	`)
}

func TestListRejectsOutputThatIsNotJSON(t *testing.T) {
	c := boxd.New((&fake{out: "Sign in at https://boxd.sh/login"}).run)

	_, err := c.List(t.Context())

	if err == nil || !strings.HasPrefix(err.Error(), "boxd machine list: ") {
		t.Errorf("err = %v", err)
	}
}

func TestListPassesOnTheCommandError(t *testing.T) {
	boom := errors.New("boom")
	c := boxd.New((&fake{err: boom}).run)

	_, err := c.List(t.Context())

	if !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
}

func TestCreateAndRemove(t *testing.T) {
	f := &fake{}
	c := boxd.New(f.run)

	if err := c.Create(t.Context(), "feat-a", "allele-base", "7d"); err != nil {
		t.Fatal(err)
	}
	if err := c.Remove(t.Context(), "feat-a"); err != nil {
		t.Fatal(err)
	}

	assert.Prints(t, f, `
		boxd machine new feat-a --from-snapshot allele-base --delete-after 7d
		boxd machine rm -y feat-a
	`)
}

func TestCreateAndRemovePassOnErrors(t *testing.T) {
	boom := errors.New("boom")
	c := boxd.New((&fake{err: boom}).run)

	if err := c.Create(t.Context(), "feat-a", "allele-base", "7d"); !errors.Is(err, boom) {
		t.Errorf("Create err = %v", err)
	}
	if err := c.Remove(t.Context(), "feat-a"); !errors.Is(err, boom) {
		t.Errorf("Remove err = %v", err)
	}
}

func TestNewDefaultsToTheRealCLI(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := boxd.New(nil).List(t.Context())

	if err == nil || !strings.Contains(err.Error(), "executable file not found") {
		t.Errorf("err = %v, want boxd not found", err)
	}
}
