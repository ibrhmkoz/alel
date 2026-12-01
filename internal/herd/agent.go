package herd

// Agent is a program herd starts interactively in a tab, never
// headless: whoever watches the tab can answer it.
type Agent struct {
	Name string
	// Cmd starts the agent with no task.
	Cmd []string
	// TaskFlag, if any, comes before the task.
	TaskFlag string
}

// The agents herd knows. The VM is throwaway, so they skip permission
// prompts: nobody may be watching to answer them. claude reads options
// until --, so a task starting with a dash is not taken for one; agy
// takes its first message after -i.
var (
	Claude = Agent{Name: "claude", Cmd: []string{"claude", "--permission-mode", "bypassPermissions"}, TaskFlag: "--"}
	Agy    = Agent{Name: "agy", Cmd: []string{"agy", "--dangerously-skip-permissions"}, TaskFlag: "-i"}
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
	argv := append([]string{"bash", "-lc", `exec "$@"`, "herd"}, a.Cmd...)
	if a.TaskFlag != "" && task != "" {
		argv = append(argv, a.TaskFlag)
	}
	if task != "" {
		argv = append(argv, task)
	}
	return argv
}
