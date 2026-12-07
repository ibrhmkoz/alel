// Package kovan runs coding agents on throwaway boxd VMs. Package petek
// makes the VMs and runs programs in their tabs. kovan adds the agents'
// command lines and finds a VM's only agent.
package kovan

// Claude is the command line that starts Claude Code on task. It skips
// permission prompts, because nobody may be watching to answer them. The
// task goes after --. A dash at its start is not an option.
func Claude(task string) []string {
	argv := []string{"claude", "--permission-mode", "bypassPermissions"}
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
