package appexec

import (
	"context"
	"os/exec"
)

// The next GUI process owns its lifetime. A successful OS start is an actual
// process-created fact, not a claim that its window is ready or update healthy.
// No shell, command-line repository replay, or mutation of the parent's env.
func startRestartProcess(ctx context.Context, executable string, environment []string) (LaunchResult, error) {
	if err := ctx.Err(); err != nil {
		return LaunchResult{}, err
	}
	command := exec.Command(executable)
	command.Env = append([]string(nil), environment...)
	err := command.Start()
	if err != nil {
		return LaunchResult{}, err
	}
	result := LaunchResult{Started: true, ProcessID: command.Process.Pid}
	return result, command.Process.Release()
}
