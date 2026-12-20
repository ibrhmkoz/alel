package kovan_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kovan"
)

func TestAgentsAreSortedAndHoldClaudeAndAgy(t *testing.T) {
	names := kovan.Agents()
	assert.EqualText(t, fmt.Sprint(slices.IsSorted(names), slices.Contains(names, "claude"), slices.Contains(names, "agy")), "true true true")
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
	assert.EqualText(t, fmt.Sprint(err), `no agent "vim"; `+strings.Join(kovan.Agents(), " or "))
}
