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

func TestCheckAgent(t *testing.T) {
	assert.EqualText(t, fmt.Sprint(kovan.CheckAgent("claude"), kovan.CheckAgent("agy")), "<nil> <nil>")
	assert.EqualText(t, fmt.Sprint(kovan.CheckAgent("vim")), `no agent "vim"; agy or claude`)
}
