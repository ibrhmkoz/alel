package main

import (
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/petek"
)

// These cases all stop before kovan runs boxd, rex or ssh; the commands
// themselves run against a real VM in pkg/petek's e2e test (up, ls, rm,
// run, send, wait) and pkg/kovan's (real Claude).

func kovanCmd(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return kovanCmdIn(t, "", args...)
}

func kovanCmdIn(t *testing.T, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut strings.Builder
	cfg := petek.Config{Snapshot: "alel-base", TTL: "7d", Dir: "/home/boxd/alel"}
	code = run(t.Context(), args, cfg, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestBadUsageShowsHelp(t *testing.T) {
	for _, args := range [][]string{
		{}, {"up"}, {"up", "a", "b"}, {"run", "a"}, {"run", "a", "claude", "task", "x"},
		{"ls", "x"}, {"rm"}, {"rm", "a", "b"},
		{"send"}, {"send", "a"}, {"send", "a", "claude", "hi", "x"}, {"wait"}, {"wait", "a", "claude", "x"},
		{"screen"}, {"screen", "a", "claude", "x"}, {"deploy"}, {"deploy", "x"}, {"deploy", "x", "y"}, {"-nope"},
	} {
		code, out, errOut := kovanCmd(t, args...)

		if code != 2 || out != "" || strings.Count(errOut, "usage: kovan") != 1 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
}

func TestUsageListsCommandsAndFlags(t *testing.T) {
	_, _, errOut := kovanCmd(t)

	for _, want := range []string{"kovan up NAME", "kovan run NAME AGENT [TASK]", "kovan ls", "kovan rm NAME",
		"kovan send NAME [TAB] MESSAGE", "kovan wait NAME [TAB]", "kovan screen NAME [TAB]", "-snapshot string", `(default "alel-base")`, "-ttl string", "-dir string"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("usage lacks %q:\n%s", want, errOut)
		}
	}
}

func TestUnknownAgent(t *testing.T) {
	code, out, errOut := kovanCmd(t, "run", "feat-a", "vim")

	if code != 1 || out != "" {
		t.Errorf("exit %d, stdout %q", code, out)
	}
	assert.EqualText(t, errOut, `kovan: no agent "vim"; claude or agy`+"\n")
}

func TestBadNameFailsBeforeAnyCommandRuns(t *testing.T) {
	code, _, errOut := kovanCmd(t, "rm", "-rf")

	if code != 1 {
		t.Errorf("exit %d", code)
	}
	assert.EqualText(t, errOut, `kovan: bad VM name "-rf": start with a lowercase letter, then lowercase letters, digits and dashes; do not end with a dash; 2 to 63 characters`+"\n")
}

// A message of only newlines would press Enter on nothing, and the
// agent would never answer. So send refuses it before it looks for the VM.
func TestSendNeedsAMessage(t *testing.T) {
	for _, args := range [][]string{{"send", "feat-a", ""}, {"send", "feat-a", "claude", "\n"}, {"send", "feat-a", "-"}} {
		code, out, errOut := kovanCmdIn(t, "\n\n", args...)

		if code != 1 || out != "" {
			t.Errorf("%q: exit %d, stdout %q", args, code, out)
		}
		assert.EqualText(t, errOut, "kovan: nothing to send\n")
	}
}

func TestTextFromStdin(t *testing.T) {
	got, err := text("-", strings.NewReader("fix item 4\nthen open a PR\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, got, "fix item 4\nthen open a PR")
	// Any other argument is the text itself, even one that reads like a
	// file or a flag.
	got, err = text("-x\n", strings.NewReader("unread"))
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, got, "-x")
}

func TestTabCommandsCheckTheNameFirst(t *testing.T) {
	for _, args := range [][]string{{"send", "Feat", "hi"}, {"wait", "Feat"}, {"screen", "Feat", "claude"}} {
		code, _, errOut := kovanCmd(t, args...)

		if code != 1 {
			t.Errorf("%q: exit %d", args, code)
		}
		assert.EqualText(t, errOut, `kovan: bad VM name "Feat": start with a lowercase letter, then lowercase letters, digits and dashes; do not end with a dash; 2 to 63 characters`+"\n")
	}
}

func TestFlagsReachKovan(t *testing.T) {
	code, _, errOut := kovanCmd(t, "-snapshot", "", "up", "feat-a")

	if code != 1 {
		t.Errorf("exit %d", code)
	}
	assert.EqualText(t, errOut, "kovan: no snapshot or repo dir: run kovan in a repo, or pass -snapshot and -dir\n")
}

func TestDefaults(t *testing.T) {
	read := func(path string) ([]byte, error) {
		switch path {
		case "/Users/ada/.agents/AGENTS.md":
			return []byte("spell words out"), nil
		case "/Users/ada/.claude/CLAUDE.md":
			return []byte("be brief"), nil
		case "/Users/ada/.gemini/GEMINI.md", "/Users/carol/.gemini/GEMINI.md":
			return []byte("use Go"), nil
		case "/Users/ada/.codex/AGENTS.md":
			return []byte("write tests first"), nil
		}
		return nil, fs.ErrNotExist
	}

	assert.EqualText(t, fmt.Sprintf("%+v", defaults("/Users/ada/src/alel", "/Users/ada", read)),
		"{Snapshot:alel-base TTL:7d Dir:/home/boxd/alel Files:["+
			"{Path:.agents/AGENTS.md Content:spell words out} "+
			"{Path:.claude/CLAUDE.md Content:be brief} "+
			"{Path:.gemini/GEMINI.md Content:use Go} "+
			"{Path:.codex/AGENTS.md Content:write tests first}]}")
	assert.EqualText(t, fmt.Sprintf("%+v", defaults("/src/alel", "/Users/carol", read)),
		"{Snapshot:alel-base TTL:7d Dir:/home/boxd/alel Files:[{Path:.gemini/GEMINI.md Content:use Go}]}")
	assert.EqualText(t, fmt.Sprintf("%+v", defaults("", "/Users/bob", read)),
		"{Snapshot: TTL:7d Dir: Files:[]}")
	assert.EqualText(t, fmt.Sprintf("%+v", defaults("/src/go-kit", "", read)),
		"{Snapshot:go-kit-base TTL:7d Dir:/home/boxd/go-kit Files:[]}")
}
