package herd

// Agent is a coding agent CLI that herd starts interactively, never
// headless: whoever watches the tab can answer it.
type Agent struct {
	Name string
	// cmd starts the agent with no task. The VM is throwaway, so agents
	// skip permission prompts: nobody may be watching to answer them.
	cmd []string
	// taskFlag comes before the task: claude reads options until --, so
	// a task starting with a dash would otherwise be an option; agy
	// takes its first message after -i.
	taskFlag string
}

// The agents herd knows.
var (
	Claude = Agent{Name: "claude", cmd: []string{"claude", "--permission-mode", "bypassPermissions"}, taskFlag: "--"}
	Agy    = Agent{Name: "agy", cmd: []string{"agy", "--dangerously-skip-permissions"}, taskFlag: "-i"}
)

// AgentNamed returns the agent called name.
func AgentNamed(name string) (Agent, bool) {
	for _, a := range []Agent{Claude, Agy} {
		if a.Name == name {
			return a, true
		}
	}
	return Agent{}, false
}

// argv runs the agent in a login shell, where mise puts the toolchain on
// PATH. The task travels as an argument, never through a shell, so its
// quotes and $ reach the agent untouched.
func (a Agent) argv(task string) []string {
	argv := append([]string{"bash", "-lc", `exec "$@"`, "herd"}, a.cmd...)
	if task != "" {
		argv = append(argv, a.taskFlag, task)
	}
	return argv
}
