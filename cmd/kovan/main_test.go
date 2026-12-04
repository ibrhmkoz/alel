package main

import (
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kovan"
)

// These cases all stop before kovan runs boxd, rex or ssh; the commands
// themselves run against a real VM in pkg/kovan's e2e test.

func kovanCmd(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut strings.Builder
	cfg := kovan.Config{Snapshot: "alel-base", TTL: "7d", Dir: "/home/boxd/alel"}
	code = run(t.Context(), args, cfg, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestBadUsageShowsHelp(t *testing.T) {
	for _, args := range [][]string{
		{}, {"up"}, {"up", "a", "b"}, {"run", "a"}, {"run", "a", "claude", "task", "x"},
		{"ls", "x"}, {"rm"}, {"rm", "a", "b"}, {"deploy"}, {"deploy", "x"}, {"deploy", "x", "y"}, {"-nope"},
	} {
		code, out, errOut := kovanCmd(t, args...)

		if code != 2 || out != "" || strings.Count(errOut, "usage: kovan") != 1 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
}

func TestUsageListsCommandsAndFlags(t *testing.T) {
	_, _, errOut := kovanCmd(t)

	for _, want := range []string{"kovan up NAME", "kovan run NAME AGENT [TASK]", "kovan ls", "kovan rm NAME", "-snapshot string", `(default "alel-base")`, "-ttl string", "-dir string"} {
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
	assert.EqualText(t, errOut, `kovan: bad VM name "-rf": lowercase letters, digits and inner dashes, at most 63`+"\n")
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
