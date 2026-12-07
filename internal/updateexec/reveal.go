package updateexec

import (
	"context"
	"os/exec"
)

type RevealResult struct {
	Started, Accepted bool
	ProcessID         int
}
type Revealer interface {
	Target() string
	RevealRecovery(context.Context, string, string) (RevealResult, error)
}

// Accepted means the native open helper accepted a Finder reveal request; it
// does not claim Finder is visible or that the recovery script was executed.
func (n *Native) RevealRecovery(ctx context.Context, target, path string) (RevealResult, error) {
	var result RevealResult
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if n == nil || target != n.target || !nativeTargetCurrent(target) {
		return result, ErrTargetChanged
	}
	command := exec.CommandContext(ctx, "/usr/bin/open", "-R", path)
	if err := command.Start(); err != nil {
		return result, err
	}
	result.Started = true
	result.ProcessID = command.Process.Pid
	err := command.Wait()
	result.Accepted = err == nil
	return result, err
}
