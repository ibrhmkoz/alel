package kovan_test

import (
	"fmt"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kovan"
)

func TestAgents(t *testing.T) {
	assert.EqualText(t, fmt.Sprint(kovan.Agents()), "[agy claude]")
}

func TestAgentNamed(t *testing.T) {
	claude, err := kovan.AgentNamed("claude")
	if err != nil {
		t.Fatal(err)
	}
	agy, err := kovan.AgentNamed("agy")
	if err != nil {
		t.Fatal(err)
	}
	assert.EqualText(t, fmt.Sprint(claude.Command("", "")[0], " ", agy.Command("", "")[0]), "claude agy")
	_, err = kovan.AgentNamed("vim")
	assert.EqualText(t, fmt.Sprint(err), `no agent "vim"; agy or claude`)
}
