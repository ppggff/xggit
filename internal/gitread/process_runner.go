package gitread

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

type processGitRunner struct {
	executor Executor
	direct   bool
}

func queryContext(parent context.Context, q gitQuery) (context.Context, context.CancelFunc) {
	budget := q.Timeout
	if budget <= 0 {
		budget = 45 * time.Second
	}
	return context.WithTimeout(parent, budget)
}
func (r processGitRunner) makeCommand(ctx context.Context, q gitQuery) *readCommand {
	ctx = WithExecutor(ctx, r.executor)
	if r.direct {
		args := readOnlyGitArgs(q.Dir, q.Args...)
		if q.Probe {
			args = []string{"--no-optional-locks", "--no-lazy-fetch", "--literal-pathspecs", "--version"}
		}
		return sshDirectCommand(ctx, r.executor.SSH, args)
	}
	if !q.Probe {
		return command(ctx, q.Dir, q.Args...)
	}
	args := []string{"--no-optional-locks", "--no-lazy-fetch", "--literal-pathspecs", "--version"}
	if r.executor.SSH.Host != "" {
		return sshCommand(ctx, r.executor.SSH, remoteRequest{Op: "git", Args: args})
	}
	cmd := command(ctx, q.Dir)
	cmd.Args = append([]string{cmd.Path}, args...)
	return cmd
}
func (r processGitRunner) Run(parent context.Context, q gitQuery) gitResult {
	ctx, cancel := queryContext(WithExecutor(parent, r.executor), q)
	defer cancel()
	cmd := r.makeCommand(ctx, q)
	result := executeBuffered(ctx, q, cmd, commandFailure)
	if q.Probe && result.Err == nil && r.executor.SSH.Host == "" {
		result.localProbePath = cmd.Path
	}
	return result
}
func normalizedExit(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return &commandExitError{exit.ExitCode(), exit.Error()}
	}
	return err
}
func processCode(cmd *readCommand) int {
	if cmd.ProcessState != nil {
		return cmd.ProcessState.ExitCode()
	}
	return -1
}

// The helper resource/Section adapters share the same bounded IO/trace engine.
// Their protocol-specific status mapping remains outside the semantic runner.
func executeBuffered(ctx context.Context, q gitQuery, cmd *readCommand, failure func(context.Context, string, error, string) error) (result gitResult) {
	tracePath := q.DiagnosticPath
	if tracePath == "" {
		tracePath = q.Dir
	}
	trace := traceCommand(ctx, tracePath, q.Operation, cmd)
	defer func() { trace.done(result.Err) }()
	errorLimit := q.ErrorLimit
	if errorLimit <= 0 {
		errorLimit = 64 << 10
	}
	out, stderr := &capped{limit: q.Limit}, &capped{limit: errorLimit}
	cmd.Stdout, cmd.Stderr = io.MultiWriter(&trace.output, out), io.MultiWriter(&trace.stderr, stderr)
	if q.Input != nil {
		cmd.Stdin = io.TeeReader(q.Input, &trace.input)
	}
	err := normalizedExit(cmd.Run())
	result.ExitCode, result.Stderr = processCode(cmd), stderr.Bytes()
	switch {
	case ctx.Err() != nil:
		result.Err = ctx.Err()
	case out.hitLimit || stderr.hitLimit || errors.Is(err, ErrLimit):
		result.Err = ErrLimit
	case err != nil:
		code, exited := exitStatus(err)
		if q.AcceptExitOne && exited && code == 1 {
			break
		}
		result.Err = failure(ctx, q.Operation, err, stderr.String())
	}
	if result.Err == nil {
		result.Output = out.Bytes()
	}
	return result
}

func (r processGitRunner) Stream(parent context.Context, q gitQuery, parse func(io.Reader) error) (result gitResult) {
	ctx, cancel := queryContext(WithExecutor(parent, r.executor), q)
	defer cancel()
	cmd := r.makeCommand(ctx, q)
	// History streams consume a complete, finite log before publishing
	// their batch. Let local Git buffer its writes instead of waking the
	// reader for every commit. SSH owns its own protocol and environment.
	if !r.direct && r.executor.SSH.Host == "" && len(q.Args) > 0 && q.Args[0] == "log" {
		cmd.Env = append(cmd.Env, "GIT_FLUSH=0")
	}
	tracePath := q.DiagnosticPath
	if tracePath == "" {
		tracePath = q.Dir
	}
	trace := traceCommand(ctx, tracePath, q.Operation, cmd)
	defer func() { trace.done(result.Err) }()
	result.ExitCode = -1
	if q.Input != nil {
		cmd.Stdin = io.TeeReader(q.Input, &trace.input)
	}
	stderr := &capped{limit: 64 << 10}
	cmd.Stderr = io.MultiWriter(&trace.stderr, stderr)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		result.Err = err
		return
	}
	defer stdout.Close()
	stop := context.AfterFunc(ctx, func() { _ = stdout.Close() })
	defer stop()
	if err = cmd.Start(); err != nil {
		result.Err = commandFailure(ctx, q.Operation, normalizedExit(err), "")
		return
	}
	readErr := parse(io.TeeReader(stdout, &trace.output))
	if readErr != nil {
		if trace.detail != nil {
			trace.detail.Incomplete = true
		}
		cancel()
	}
	waitErr := normalizedExit(cmd.Wait())
	result.ExitCode, result.Stderr = processCode(cmd), stderr.Bytes()
	switch {
	case parent.Err() != nil:
		result.Err = parent.Err()
	case ctx.Err() == context.DeadlineExceeded:
		result.Err = ctx.Err()
	case r.executor.SSH.transport != nil && r.executor.SSH.transport.closed.Load():
		result.Err = context.Canceled
	case stderr.hitLimit:
		result.Err = ErrLimit
	case waitErr != nil:
		failure := commandFailure(ctx, q.Operation, waitErr, stderr.String())
		if errors.Is(failure, ErrObjectUnavailable) || errors.Is(failure, context.DeadlineExceeded) || readErr == nil {
			result.Err = failure
		} else {
			result.Err = readErr
		}
	default:
		result.Err = readErr
	}
	return
}

// command is adapter-private: it centralizes read-only argv and environment.
// Kept for low-level cancellation/protocol tests; semantics use gitRunner.
func command(ctx context.Context, dir string, args ...string) *readCommand {
	fixed := readOnlyGitArgs(dir)
	if endpoint := ExecutorFromContext(ctx).SSH; endpoint.Host != "" {
		return sshCommand(ctx, endpoint, remoteRequest{Op: "git", Root: dir, Args: append(fixed, args...)})
	}
	if pinned, ok := ctx.Value(originalObjectsKey{}).(string); ok && pinned == dir {
		fixed = append(fixed, "--no-replace-objects")
	}
	cmd := exec.CommandContext(ctx, executableFor(ctx), append(fixed, args...)...)
	cmd.WaitDelay = 250 * time.Millisecond
	if _, err := NormalizeExecutable(ExecutorFromContext(ctx).Executable); err != nil {
		cmd.Err = err
	}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_ATTR_NOSYSTEM=1", "GIT_PAGER=cat", "LC_ALL=C")
	return &readCommand{Cmd: cmd}
}
func readOnlyGitArgs(dir string, args ...string) []string {
	fixed := []string{"--no-pager", "--no-optional-locks", "--no-lazy-fetch", "--literal-pathspecs", "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "-c", "diff.external=", "-c", "core.quotePath=false", "-c", "color.ui=false", "-C", dir}
	return append(fixed, args...)
}
