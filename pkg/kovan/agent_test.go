package kovan_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ibrhmkoz/alel/pkg/assert"
	"github.com/ibrhmkoz/alel/pkg/kovan"
)

// These run every agent Start knows through the role kovan.Agent. Each
// agent's package tests its own log format.

func TestEveryAgentStartsOnTheTask(t *testing.T) {
	for _, name := range kovan.Agents() {
		agent, err := kovan.AgentNamed(name)
		if err != nil {
			t.Fatal(err)
		}
		argv := agent.Command("-fix item 4", ".kovan/turns/A1.ndjson")
		// The task is an argument of its own, or the value of a flag.
		found := slices.ContainsFunc(argv, func(arg string) bool { return arg == "-fix item 4" || strings.HasSuffix(arg, "=-fix item 4") })
		logged := slices.ContainsFunc(argv, func(arg string) bool { return strings.Contains(arg, ".kovan/turns/A1.ndjson") })
		bare := agent.Command("", "")
		quiet := !slices.ContainsFunc(bare, func(arg string) bool { return strings.Contains(arg, "-fix") || strings.Contains(arg, ".kovan") })
		assert.EqualText(t, fmt.Sprint(name, " ", found, " ", logged, " ", quiet), name+" true true true")
	}
}

func TestEveryAgentFindsNoReplyInAnEmptyLog(t *testing.T) {
	for _, name := range kovan.Agents() {
		agent, err := kovan.AgentNamed(name)
		if err != nil {
			t.Fatal(err)
		}
		reply, progress := agent.Reply("", 0, "Run the tests.")
		assert.EqualText(t, fmt.Sprintf("%s %v %q %v", name, progress, reply, reply.Failed), name+` unseen "" false`)
		reply, progress = agent.Reply("not json\n{\"torn", 1, "Run the tests.")
		assert.EqualText(t, fmt.Sprintf("%s %v %q %v", name, progress, reply, reply.Failed), name+` unseen "" false`)
	}
}

func TestEveryAgentKeepsItsFilesUnderHome(t *testing.T) {
	for _, name := range kovan.Agents() {
		agent, err := kovan.AgentNamed(name)
		if err != nil {
			t.Fatal(err)
		}
		for path := range agent.Files() {
			outside := strings.HasPrefix(path, "/") || strings.HasPrefix(path, "~") || slices.Contains(strings.Split(path, "/"), "..")
			assert.EqualText(t, fmt.Sprint(name, " ", path, " ", outside), name+" "+path+" false")
		}
	}
}
