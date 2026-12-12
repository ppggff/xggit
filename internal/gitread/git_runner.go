package gitread

import (
	"context"
	"errors"
	"io"
	"time"
)

// Only the Git semantic layer creates queries. This is not a UI/shell command
// API. Streaming callbacks synchronously consume stdout on the worker thread.
type gitQuery struct {
	Dir, DiagnosticPath, Operation string
	Args                           []string
	Input                          io.Reader // internal finite, immutable input
	Limit, ErrorLimit              int
	Timeout                        time.Duration
	Probe, AcceptExitOne           bool
}
type gitResult struct {
	localProbePath string
	Output, Stderr []byte
	ExitCode       int // -1 when no normal child exit is available
	Err            error
}
type gitRunner interface {
	Run(context.Context, gitQuery) gitResult
	Stream(context.Context, gitQuery, func(io.Reader) error) gitResult
}

func runQuery(ctx context.Context, q gitQuery) gitResult {
	return BindingFromContext(ctx).runner.Run(ctx, q)
}
func run(ctx context.Context, dir string, limit int, args ...string) ([]byte, error) {
	result := runQuery(ctx, gitQuery{Dir: dir, Args: args, Limit: limit, Operation: args[0]})
	return result.Output, result.Err
}
func runOptionalGit(ctx context.Context, dir string, limit int, args ...string) ([]byte, error) {
	result := runQuery(ctx, gitQuery{Dir: dir, Args: args, Limit: limit, Operation: args[0], AcceptExitOne: true})
	return result.Output, result.Err
}
func streamHistoryCommand(ctx context.Context, path string, args []string, input io.Reader, parse func(io.Reader) error) error {
	result := BindingFromContext(ctx).runner.Stream(ctx, gitQuery{Dir: path, Args: args, Input: input, Operation: args[0]}, parse)
	return result.Err
}

// Process-specific ExitError types do not cross the runner result boundary.
type commandExitError struct {
	code    int
	message string
}

func (e *commandExitError) Error() string { return e.message }
func (e *commandExitError) ExitCode() int { return e.code }
func exitStatus(err error) (int, bool) {
	var exit interface {
		error
		ExitCode() int
	}
	if errors.As(err, &exit) {
		return exit.ExitCode(), true
	}
	return -1, false
}
func isExitStatus(err error, code int) bool { got, ok := exitStatus(err); return ok && got == code }
