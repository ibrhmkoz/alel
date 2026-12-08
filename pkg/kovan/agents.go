// Package kovan runs coding agents on throwaway boxd VMs. Package petek
// makes the VMs and runs programs in their tabs. kovan adds the agents'
// command lines and finds a VM's only agent. A Claude tab logs its turns.
// Send and Wait use the log to pair a message with its reply (ADR-0018).
package kovan

import (
	"context"
	"crypto/rand"
	"fmt"

	"github.com/ibrhmkoz/alel/pkg/claudehook"
	"github.com/ibrhmkoz/alel/pkg/petek"
	"github.com/ibrhmkoz/alel/pkg/rex"
)

// Claude is the command line that starts Claude Code on task. It skips
// permission prompts, because nobody may be watching to answer them. The
// task goes after --. A dash at its start is not an option. With a log,
// Claude appends its hook events to that file.
func Claude(task, log string) []string {
	argv := []string{"claude", "--permission-mode", "bypassPermissions"}
	if log != "" {
		argv = append(argv, "--settings", claudehook.Settings(log))
	}
	if task != "" {
		argv = append(argv, "--", task)
	}
	return argv
}

func Agy(task string) []string {
	argv := []string{"agy", "--dangerously-skip-permissions"}
	if task != "" {
		argv = append(argv, "-i", task)
	}
	return argv
}

// CheckAgent fails for an agent Start does not know.
func CheckAgent(agent string) error {
	if agent != "claude" && agent != "agy" {
		return fmt.Errorf("no agent %q; claude or agy", agent)
	}
	return nil
}

// Start runs agent, claude or agy, on task in a new tab of vm. It returns
// once the agent first reports. A Claude tab logs its turns.
func Start(ctx context.Context, vm *petek.VM, agent, task string) (*rex.Block, error) {
	if err := CheckAgent(agent); err != nil {
		return nil, err
	}
	if agent == "agy" {
		return vm.Start(ctx, agent, Agy(task)...)
	}
	id := rand.Text()
	block, err := vm.Start(ctx, agent, Claude(task, turnLog(id))...)
	if err != nil {
		return block, err
	}
	// The label is known only now.
	return block, vm.Write(ctx, logIDFile(block.Label()), id+"\n")
}

// Where kovan keeps a Claude tab's state, relative to the VM's home. A
// tab's label is known only once it starts. So the log is named by a
// random id, and logIDFile(label) holds the id.
func turnLog(id string) string      { return ".kovan/turns/" + id + ".ndjson" }
func logIDFile(label string) string { return ".kovan/tabs/" + label }
func sentFile(label string) string  { return ".kovan/sent/" + label }
