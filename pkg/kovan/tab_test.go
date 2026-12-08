package kovan

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/petek"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

func TestOnlyAgentSkipsTheShell(t *testing.T) {
	label, err := onlyAgent("feat-a", []rex.BlockInfo{{Label: "shell"}, {Label: "claude"}})
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, label, "claude")
}

func TestOnlyAgentWithNoAgent(t *testing.T) {
	_, err := onlyAgent("feat-a", []rex.BlockInfo{{Label: "shell"}})
	assert.EqualText(t, fmt.Sprint(err), "no tab: feat-a has no agent: kovan run feat-a AGENT")
	if !errors.Is(err, petek.ErrNoTab) {
		t.Errorf("%v is not ErrNoTab", err)
	}
}

func TestOnlyAgentWithTwoAgents(t *testing.T) {
	_, err := onlyAgent("feat-a", []rex.BlockInfo{{Label: "shell"}, {Label: "claude"}, {Label: "agy"}})
	assert.EqualText(t, fmt.Sprint(err), "feat-a has agents claude, agy: name one")
	if errors.Is(err, petek.ErrNoTab) {
		t.Errorf("%v is ErrNoTab", err)
	}
}

func TestFindTabOfABadNameFailsBeforeAnythingRuns(t *testing.T) {
	_, err := FindTab(t.Context(), "Feat", "")
	assert.EqualText(t, fmt.Sprint(err), `bad VM name "Feat": start with a lowercase letter, then lowercase letters, digits and dashes; do not end with a dash; 2 to 63 characters`)
	_, err = FindTab(t.Context(), "Feat", "claude")
	assert.EqualText(t, fmt.Sprint(err), `bad VM name "Feat": start with a lowercase letter, then lowercase letters, digits and dashes; do not end with a dash; 2 to 63 characters`)
}

func TestHintSaysHowToStartAStoppedVM(t *testing.T) {
	stopped := fmt.Errorf("%w: feat-a is %w", petek.ErrNoTab, petek.ErrStopped)
	got := hint("feat-a", stopped)
	assert.EqualText(t, fmt.Sprint(got), "no tab: feat-a is stopped: kovan up feat-a")
	if !errors.Is(got, petek.ErrNoTab) {
		t.Errorf("%v is not ErrNoTab", got)
	}
	gone := fmt.Errorf("%w: VM feat-a is gone", petek.ErrNoTab)
	assert.EqualText(t, fmt.Sprint(hint("feat-a", gone)), "no tab: VM feat-a is gone")
}

func TestReadFileOfABadNameFailsBeforeAnythingRuns(t *testing.T) {
	_, err := ReadFile(t.Context(), "Feat", "/tmp/answer.md")
	assert.EqualText(t, fmt.Sprint(err), `bad VM name "Feat": start with a lowercase letter, then lowercase letters, digits and dashes; do not end with a dash; 2 to 63 characters`)
}

func TestASendRecordLastsUntilTheNextSend(t *testing.T) {
	file := filepath.Join(t.TempDir(), "feat-a", "claude.json")
	record := sentRecord{ID: "A1", Skip: 4, Message: "go on", Before: time.Date(2026, 12, 8, 14, 0, 0, 0, time.UTC)}
	if err := keepAt(file, record); err != nil {
		t.Fatal(err)
	}
	got, ok := recallAt(file)
	assert.EqualText(t, fmt.Sprint(got, ok), "{A1 4 go on 2026-12-08 14:00:00 +0000 UTC} true")

	// A Send to a tab with no turn log leaves no record behind.
	if err := keepAt(file, sentRecord{}); err != nil {
		t.Fatal(err)
	}
	_, ok = recallAt(file)
	assert.EqualText(t, fmt.Sprint(ok), "false")
	if err := keepAt(file, sentRecord{}); err != nil {
		t.Fatal(err)
	}
}

func TestATornSendRecordIsNone(t *testing.T) {
	file := filepath.Join(t.TempDir(), "claude.json")
	if err := os.WriteFile(file, []byte(`{"id":"A1","sk`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, ok := recallAt(file)
	assert.EqualText(t, fmt.Sprint(ok), "false")
}

func TestAnAnswerPrintsTheReplyUnderTheStatus(t *testing.T) {
	answer := Answer{Label: "claude", Status: rex.Status{State: "done"}, Text: "ALPHA\n\nBRAVO"}
	assert.Prints(t, answer, `
		claude [done]
		ALPHA

		BRAVO
	`)
	blocked := Answer{Label: "claude", Status: rex.Status{State: "blocked", Msg: "pick a branch"}}
	assert.Prints(t, blocked, "claude [blocked]: pick a branch")
}

func TestASendRecordThatCannotBeKeptIsAnError(t *testing.T) {
	dir := t.TempDir()
	// A file where the record's directory should be.
	blocker := filepath.Join(dir, "feat-a")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err := keepAt(filepath.Join(blocker, "claude.json"), sentRecord{ID: "A1"})
	assert.EqualText(t, fmt.Sprint(errors.Is(err, syscall.ENOTDIR)), "true")

	// A directory where the record should be cannot be written or removed.
	record := filepath.Join(dir, "claude.json")
	if err := os.MkdirAll(filepath.Join(record, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	err = keepAt(record, sentRecord{ID: "A1"})
	assert.EqualText(t, fmt.Sprint(errors.Is(err, syscall.EISDIR)), "true")
	err = keepAt(record, sentRecord{})
	assert.EqualText(t, fmt.Sprint(err != nil), "true")
}
