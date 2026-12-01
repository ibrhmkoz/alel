package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/internal/herd"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

// spy records the calls a command makes, and the settings it got.
type spy struct {
	settings settings
	calls    []string
	err      error
}

func (s *spy) newFleet(st settings) fleet {
	s.settings = st
	return s
}

func (s *spy) Up(_ context.Context, name string) error {
	s.calls = append(s.calls, "up "+name)
	return s.err
}

func (s *spy) Run(_ context.Context, name string, a herd.Agent, task string) (herd.Launch, error) {
	s.calls = append(s.calls, fmt.Sprintf("run %s %s %q", name, a.Name, task))
	return herd.Launch{Host: name + ".boxd", Session: name, Block: "block:7", Label: a.Name}, s.err
}

func (s *spy) List(context.Context) (herd.Fleet, error) {
	s.calls = append(s.calls, "ls")
	return herd.Fleet{VMs: []herd.VM{{Name: "feat-a", Status: "running", TTL: "7d"}}}, s.err
}

func (s *spy) Remove(_ context.Context, name string) error {
	s.calls = append(s.calls, "rm "+name)
	return s.err
}

func herdCmd(t *testing.T, sp *spy, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut strings.Builder
	s := settings{snapshot: "allele-base", ttl: "7d", dir: "/home/boxd/allele"}
	code = run(t.Context(), args, s, sp.newFleet, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestCommands(t *testing.T) {
	tests := []struct {
		args      []string
		call, out string
	}{
		{[]string{"up", "feat-a"}, `up feat-a`, "feat-a ready: Rex host feat-a.boxd, session feat-a\n"},
		{[]string{"run", "feat-a", "claude", "fix item 4"}, `run feat-a claude "fix item 4"`, "claude in feat-a.boxd/feat-a (block:7)\nwatch it: Rex app, Switch Host, feat-a.boxd\n"},
		{[]string{"run", "feat-a", "agy"}, `run feat-a agy ""`, "agy in feat-a.boxd/feat-a (block:7)\nwatch it: Rex app, Switch Host, feat-a.boxd\n"},
		{[]string{"ls"}, `ls`, "feat-a  running  ttl 7d\n"},
		{[]string{"rm", "feat-a"}, `rm feat-a`, "feat-a gone\n"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			sp := &spy{}

			code, out, errOut := herdCmd(t, sp, tt.args...)

			if code != 0 || errOut != "" {
				t.Fatalf("exit %d: %s", code, errOut)
			}
			assert.EqualText(t, strings.Join(sp.calls, "\n"), tt.call)
			assert.EqualText(t, out, tt.out)
		})
	}
}

func TestFlagsChangeTheSettings(t *testing.T) {
	sp := &spy{}

	code, _, _ := herdCmd(t, sp, "-snapshot", "go-kit-base", "-ttl", "2d", "-dir", "/home/boxd/go-kit", "ls")

	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	assert.EqualText(t, fmt.Sprintf("%+v", sp.settings), "{snapshot:go-kit-base ttl:2d dir:/home/boxd/go-kit files:[]}")
}

func TestBadUsageShowsHelp(t *testing.T) {
	for _, args := range [][]string{
		{}, {"up"}, {"up", "a", "b"}, {"run", "a"}, {"run", "a", "claude", "task", "x"},
		{"ls", "x"}, {"rm"}, {"rm", "a", "b"}, {"deploy"}, {"deploy", "x"}, {"deploy", "x", "y"}, {"-nope"},
	} {
		sp := &spy{}

		code, out, errOut := herdCmd(t, sp, args...)

		if code != 2 || out != "" || strings.Count(errOut, "usage: herd") != 1 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
		if len(sp.calls) != 0 {
			t.Errorf("%q: called %v", args, sp.calls)
		}
	}
}

func TestUsageListsFlags(t *testing.T) {
	_, _, errOut := herdCmd(t, &spy{})

	for _, want := range []string{"herd run NAME AGENT [TASK]", "-snapshot string", "(default \"allele-base\")", "-ttl string", "-dir string"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("usage lacks %q:\n%s", want, errOut)
		}
	}
}

func TestUnknownAgent(t *testing.T) {
	sp := &spy{}

	code, _, errOut := herdCmd(t, sp, "run", "feat-a", "vim")

	if code != 1 || len(sp.calls) != 0 {
		t.Errorf("exit %d, calls %v", code, sp.calls)
	}
	assert.EqualText(t, errOut, `herd: no agent "vim"; claude or agy`+"\n")
}

func TestFailuresExitOne(t *testing.T) {
	for _, args := range [][]string{{"up", "a"}, {"run", "a", "claude"}, {"ls"}, {"rm", "a"}} {
		sp := &spy{err: errors.New("boom")}

		code, out, errOut := herdCmd(t, sp, args...)

		if code != 1 || out != "" || errOut != "herd: boom\n" {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
}

func TestDefaults(t *testing.T) {
	read := func(path string) ([]byte, error) {
		if path == "/Users/ada/.claude/CLAUDE.md" {
			return []byte("be brief"), nil
		}
		return nil, fs.ErrNotExist
	}

	assert.EqualText(t, fmt.Sprintf("%+v", defaults("/Users/ada/src/allele", "/Users/ada", read)),
		"{snapshot:allele-base ttl:7d dir:/home/boxd/allele files:[{Path:.claude/rules/laptop-CLAUDE.md Content:be brief}]}")
	assert.EqualText(t, fmt.Sprintf("%+v", defaults("", "/Users/bob", read)),
		"{snapshot: ttl:7d dir: files:[]}")
	assert.EqualText(t, fmt.Sprintf("%+v", defaults("/src/go-kit", "", read)),
		"{snapshot:go-kit-base ttl:7d dir:/home/boxd/go-kit files:[]}")
}

func TestNewHerdCarriesTheSettings(t *testing.T) {
	s := settings{snapshot: "allele-base", ttl: "7d", dir: "/home/boxd/allele", files: []herd.File{{Path: "x", Content: "y"}}}

	h := newHerd(s).(*herd.Herd)

	assert.EqualText(t, fmt.Sprintf("%s %s %s %v", h.Snapshot, h.TTL, h.Dir, h.Files), "allele-base 7d /home/boxd/allele [{x y}]")
	if h.Machines == nil || h.Mux == nil || h.Shell == nil {
		t.Error("newHerd left a dependency nil")
	}
}
