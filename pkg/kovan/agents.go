// Package kovan runs coding agents on throwaway boxd VMs. Package petek
// makes the VMs and runs programs in their tabs. kovan adds the agents and
// finds a VM's only agent. An agent's tab logs its turns. Send and Wait
// use the log to pair a message with its reply (ADR-0018, ADR-0020).
package kovan

import (
	"context"
	"crypto/rand"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/ibrhmkoz/alel/pkg/agyhook"
	"github.com/ibrhmkoz/alel/pkg/claudehook"
	"github.com/ibrhmkoz/alel/pkg/petek"
	"github.com/ibrhmkoz/alel/pkg/rex"
	"github.com/ibrhmkoz/alel/pkg/turn"
)

// Agent is what kovan needs from a coding agent's package (ADR-0020).
type Agent interface {
	// Command is the command line that starts the agent on task, with no
	// permission prompts. With a log, a path relative to the home
	// directory, the agent appends its turns to that file, one per line.
	Command(task, log string) []string
	// Files are what Command needs in the home directory, by path.
	Files() map[string]string
	// Reply finds in log, the text of the log, the end of the turn that
	// took message. The first skip lines of log were there before message
	// was sent.
	Reply(log string, skip int, message string) (turn.Reply, turn.Progress)
}

var agents = map[string]Agent{
	"claude": claudehook.Agent{},
	"agy":    agyhook.Agent{},
}

// Agents are the names Start knows, in order.
func Agents() []string { return slices.Sorted(maps.Keys(agents)) }

// AgentNamed returns the agent Start runs for name. It fails for a name
// Start does not know.
func AgentNamed(name string) (Agent, error) {
	agent, ok := agents[name]
	if !ok {
		return nil, fmt.Errorf("no agent %q; %s", name, strings.Join(Agents(), " or "))
	}
	return agent, nil
}

// Start runs agent name on task in a new tab of vm. It returns once the
// agent first reports. The tab logs its turns.
func Start(ctx context.Context, vm *petek.VM, name, task string) (*rex.Block, error) {
	agent, err := AgentNamed(name)
	if err != nil {
		return nil, err
	}
	files := agent.Files()
	for _, path := range slices.Sorted(maps.Keys(files)) {
		if err := vm.Write(ctx, path, files[path]); err != nil {
			return nil, err
		}
	}
	id := rand.Text()
	block, err := vm.Start(ctx, name, agent.Command(task, turnLog(id))...)
	if err != nil {
		return block, err
	}
	// The label is known only now.
	return block, vm.Write(ctx, logIDFile(block.Label()), id+" "+name+"\n")
}

// Where kovan keeps a tab's state, relative to the VM's home. A tab's
// label is known only once it starts. So the log is named by a random id.
// logIDFile(label) holds the id and the agent's name.
func turnLog(id string) string      { return ".kovan/turns/" + id + ".ndjson" }
func logIDFile(label string) string { return ".kovan/tabs/" + label }
func sentFile(label string) string  { return ".kovan/sent/" + label }
