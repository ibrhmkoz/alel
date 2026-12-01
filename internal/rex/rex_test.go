package rex_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/internal/rex"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

// fake records each command and answers it from outs, keyed by the
// command line; an unknown command fails.
type fake struct {
	cmds []string
	outs map[string]string
	err  error
}

func (f *fake) run(_ context.Context, _ io.Reader, argv ...string) ([]byte, error) {
	cmd := strings.Join(argv, " ")
	f.cmds = append(f.cmds, cmd)
	if f.err != nil {
		return nil, f.err
	}
	out, ok := f.outs[cmd]
	if !ok {
		return nil, fmt.Errorf("%s: block not found", cmd)
	}
	return []byte(out), nil
}

func (f *fake) String() string { return strings.Join(f.cmds, "\n") }

func TestHosts(t *testing.T) {
	f := &fake{outs: map[string]string{
		"rex hosts list --json": `{"home": {"label": ""}, "hosts": [
			{"host": {"label": "feat-a.boxd", "endpoints": ["ssh://feat-a.boxd"]}, "from": "home"},
			{"host": {"label": "studio"}}
		]}`,
	}}

	hosts, err := rex.New(f.run).Hosts(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, fmt.Sprint(hosts), "[feat-a.boxd studio]")
}

func TestSessions(t *testing.T) {
	f := &fake{outs: map[string]string{
		"rex -S feat-a.boxd ls --json": `{"sessions": [{"session_id": "session:1", "label": "feat-a"}, {"session_id": "session:2", "label": "scratch"}]}`,
	}}

	sessions, err := rex.New(f.run).Sessions(t.Context(), "feat-a.boxd")
	if err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, fmt.Sprint(sessions), "[feat-a scratch]")
}

func TestCommandsThatOnlyChangeState(t *testing.T) {
	f := &fake{outs: map[string]string{
		"rex hosts add feat-a.boxd ssh://feat-a.boxd":        "",
		"rex -S feat-a.boxd new feat-a -c /home/boxd/allele": "",
		"rex hosts remove feat-a.boxd":                       "",
	}}
	c := rex.New(f.run)

	if err := c.AddHost(t.Context(), "feat-a.boxd"); err != nil {
		t.Fatal(err)
	}
	if err := c.NewSession(t.Context(), "feat-a.boxd", "feat-a", "/home/boxd/allele"); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveHost(t.Context(), "feat-a.boxd"); err != nil {
		t.Fatal(err)
	}

	assert.Prints(t, f, `
		rex hosts add feat-a.boxd ssh://feat-a.boxd
		rex -S feat-a.boxd new feat-a -c /home/boxd/allele
		rex hosts remove feat-a.boxd
	`)
}

func TestStart(t *testing.T) {
	f := &fake{outs: map[string]string{
		"rex -S feat-a.boxd run -s feat-a -c /home/boxd/allele --label claude --focus=false --json -- claude -- fix it": `{"window_id": "window:1", "block_ids": ["block:7"], "revision": 2}`,
	}}

	p, err := rex.New(f.run).Start(t.Context(), "feat-a.boxd", "feat-a", "/home/boxd/allele", "claude", []string{"claude", "--", "fix it"})
	if err != nil {
		t.Fatal(err)
	}

	assert.EqualText(t, fmt.Sprintf("%+v", p), "{Block:block:7 Label:claude Status:{State: Msg:}}")
}

func TestStartWithNoBlockInTheResult(t *testing.T) {
	f := &fake{outs: map[string]string{
		"rex -S h run -s s -c d --label l --focus=false --json -- x": `{"window_id": "window:1"}`,
	}}

	_, err := rex.New(f.run).Start(t.Context(), "h", "s", "d", "l", []string{"x"})

	assert.EqualText(t, fmt.Sprint(err), "rex run: no block in the result")
}

func TestPanesCarryEachProgramsStatus(t *testing.T) {
	f := &fake{outs: map[string]string{
		"rex -S feat-a.boxd block ls -s feat-a --short=false --json": `{"blocks": [
			{"block_id": "block:1", "label": "claude", "window_id": "window:1"},
			{"block_id": "block:2", "label": "shell", "window_id": "window:2"},
			{"block_id": "block:3", "label": "agy", "window_id": "window:3"}
		]}`,
		"rex -S feat-a.boxd block call -b block:1 program_status": `{"records": [{"state": "working", "app": "claude-code", "msg": "Fetching https://adr.github.io/madr/"}]}`,
		"rex -S feat-a.boxd block call -b block:2 program_status": `{"records": []}`,
	}}

	ps, err := rex.New(f.run).Panes(t.Context(), "feat-a.boxd", "feat-a")
	if err != nil {
		t.Fatal(err)
	}

	var b strings.Builder
	for _, p := range ps {
		fmt.Fprintf(&b, "%+v\n", p)
	}
	assert.EqualText(t, b.String(), `
		{Block:block:1 Label:claude Status:{State:working Msg:Fetching https://adr.github.io/madr/}}
		{Block:block:2 Label:shell Status:{State: Msg:}}
		{Block:block:3 Label:agy Status:{State: Msg:}}
	`)
}

func TestErrorsPassOn(t *testing.T) {
	boom := errors.New("boom")
	c := rex.New((&fake{err: boom}).run)
	ctx := t.Context()

	_, err1 := c.Hosts(ctx)
	_, err2 := c.Sessions(ctx, "h")
	_, err3 := c.Start(ctx, "h", "s", "d", "l", []string{"x"})
	_, err4 := c.Panes(ctx, "h", "s")
	for i, err := range []error{err1, err2, err3, err4, c.AddHost(ctx, "h"), c.RemoveHost(ctx, "h"), c.NewSession(ctx, "h", "s", "d")} {
		if !errors.Is(err, boom) {
			t.Errorf("call %d: err = %v", i, err)
		}
	}
}

func TestOutputThatIsNotJSONFails(t *testing.T) {
	f := &fake{outs: map[string]string{"rex hosts list --json": "Error: no server"}}

	_, err := rex.New(f.run).Hosts(t.Context())

	if err == nil || !strings.HasPrefix(err.Error(), "rex hosts: ") {
		t.Errorf("err = %v", err)
	}
}

func TestNewDefaultsToTheRealCLI(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	_, err := rex.New(nil).Hosts(t.Context())

	if err == nil || !strings.Contains(err.Error(), "executable file not found") {
		t.Errorf("err = %v, want rex not found", err)
	}
}
