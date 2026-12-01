package main

import (
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/ibrhmkoz/allele/internal/herd"
	"github.com/ibrhmkoz/allele/pkg/assert"
)

// These cases all stop before herd runs boxd, rex or ssh; the commands
// themselves run against a real VM in internal/herd's e2e test.

func herdCmd(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut strings.Builder
	h := herd.Herd{Snapshot: "allele-base", TTL: "7d", Dir: "/home/boxd/allele"}
	code = run(t.Context(), args, h, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestBadUsageShowsHelp(t *testing.T) {
	for _, args := range [][]string{
		{}, {"up"}, {"up", "a", "b"}, {"run", "a"}, {"run", "a", "claude", "task", "x"},
		{"ls", "x"}, {"rm"}, {"rm", "a", "b"}, {"deploy"}, {"deploy", "x"}, {"deploy", "x", "y"}, {"-nope"},
	} {
		code, out, errOut := herdCmd(t, args...)

		if code != 2 || out != "" || strings.Count(errOut, "usage: herd") != 1 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
}

func TestUsageListsCommandsAndFlags(t *testing.T) {
	_, _, errOut := herdCmd(t)

	for _, want := range []string{"herd up NAME", "herd run NAME AGENT [TASK]", "herd ls", "herd rm NAME", "-snapshot string", `(default "allele-base")`, "-ttl string", "-dir string"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("usage lacks %q:\n%s", want, errOut)
		}
	}
}

func TestUnknownAgent(t *testing.T) {
	code, out, errOut := herdCmd(t, "run", "feat-a", "vim")

	if code != 1 || out != "" {
		t.Errorf("exit %d, stdout %q", code, out)
	}
	assert.EqualText(t, errOut, `herd: no agent "vim"; claude or agy`+"\n")
}

func TestBadNameFailsBeforeAnyCommandRuns(t *testing.T) {
	code, _, errOut := herdCmd(t, "rm", "-rf")

	if code != 1 {
		t.Errorf("exit %d", code)
	}
	assert.EqualText(t, errOut, `herd: bad VM name "-rf": lowercase letters, digits and inner dashes, at most 63`+"\n")
}

func TestFlagsReachHerd(t *testing.T) {
	code, _, errOut := herdCmd(t, "-snapshot", "", "up", "feat-a")

	if code != 1 {
		t.Errorf("exit %d", code)
	}
	assert.EqualText(t, errOut, "herd: no snapshot or repo dir: run herd in a repo, or pass -snapshot and -dir\n")
}

func TestDefaults(t *testing.T) {
	read := func(path string) ([]byte, error) {
		if path == "/Users/ada/.claude/CLAUDE.md" {
			return []byte("be brief"), nil
		}
		return nil, fs.ErrNotExist
	}

	assert.EqualText(t, fmt.Sprintf("%+v", defaults("/Users/ada/src/allele", "/Users/ada", read)),
		"{Snapshot:allele-base TTL:7d Dir:/home/boxd/allele Files:[{Path:.claude/rules/laptop-CLAUDE.md Content:be brief}]}")
	assert.EqualText(t, fmt.Sprintf("%+v", defaults("", "/Users/bob", read)),
		"{Snapshot: TTL:7d Dir: Files:[]}")
	assert.EqualText(t, fmt.Sprintf("%+v", defaults("/src/go-kit", "", read)),
		"{Snapshot:go-kit-base TTL:7d Dir:/home/boxd/go-kit Files:[]}")
}
