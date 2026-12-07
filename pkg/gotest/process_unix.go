//go:build unix

package gotest

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

// command starts name in its own process group. Cancel kills the group.
// A mutant can make a test leak a child that loops forever.
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	// A leaked child holding stdout would keep Output waiting for it.
	cmd.WaitDelay = 100 * time.Millisecond
	return cmd
}

// output kills the process group after cmd exits. Leaked children die too.
func output(cmd *exec.Cmd) ([]byte, error) {
	out, err := cmd.Output()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	return out, err
}
