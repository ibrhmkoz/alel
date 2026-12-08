package kovan

import (
	"errors"
	"fmt"
	"testing"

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
