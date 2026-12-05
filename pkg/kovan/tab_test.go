package kovan

import (
	"errors"
	"fmt"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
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
	if !errors.Is(err, ErrNoTab) {
		t.Errorf("%v is not ErrNoTab", err)
	}
}

// Two agents are not a missing tab: the caller must name one.
func TestOnlyAgentWithTwoAgents(t *testing.T) {
	_, err := onlyAgent("feat-a", []rex.BlockInfo{{Label: "shell"}, {Label: "claude"}, {Label: "agy"}})
	assert.EqualText(t, fmt.Sprint(err), "feat-a has agents claude, agy: name one")
	if errors.Is(err, ErrNoTab) {
		t.Errorf("%v is ErrNoTab", err)
	}
}
