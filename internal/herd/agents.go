package herd

// Claude is the command line that starts Claude Code with task as its
// first message, or idle if task is empty. The VM is throwaway, so it
// skips permission prompts: nobody may be watching to answer them. The
// task goes after --, so one starting with a dash is not an option.
func Claude(task string) []string {
	argv := []string{"claude", "--permission-mode", "bypassPermissions"}
	if task != "" {
		argv = append(argv, "--", task)
	}
	return argv
}

// Agy is the command line that starts agy (Gemini) with task as its
// first message, or idle if task is empty, skipping permission prompts
// as Claude does.
func Agy(task string) []string {
	argv := []string{"agy", "--dangerously-skip-permissions"}
	if task != "" {
		argv = append(argv, "-i", task)
	}
	return argv
}
