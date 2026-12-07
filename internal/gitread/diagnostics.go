package gitread

import (
	"context"
	"errors"
	"os/exec"
	"xggit/internal/diagnostic"
)

const DiagnosticCapacity = diagnostic.Capacity

type Diagnostic = diagnostic.Entry

func beginDiagnostic(path, operation string) func(error) {
	return beginDiagnosticContext(context.Background(), path, operation)
}
func beginDiagnosticContext(ctx context.Context, path, operation string) func(error) {
	_, done := diagnostic.Default.Begin(ctx, path, "git", operation)
	return func(err error) { result, code := diagnosticResult(err); done(result, code) }
}

// ClassifyDiagnosticError excludes raw error messages and command output.
func ClassifyDiagnosticError(err error) (string, int) { return diagnosticResult(err) }
func diagnosticResult(err error) (string, int) {
	switch {
	case err == nil:
		return "ok", 0
	case errors.Is(err, context.Canceled):
		return "canceled", -1
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout", -1
	case errors.Is(err, ErrLimit):
		return "limit", -1
	case errors.Is(err, ErrUnsupported):
		return "unsupported", -1
	case errors.Is(err, ErrSSH):
		return "ssh-error", -1
	case errors.Is(err, ErrObjectUnavailable):
		return "object-unavailable", -1
	case errors.Is(err, exec.ErrNotFound):
		return "git-not-found", -1
	}
	if code, ok := exitStatus(err); ok {
		return "exit", code
	}
	return "error", -1
}

func Diagnostics() []Diagnostic               { return diagnostic.Default.Snapshot() }
func DiagnosticRepository(path string) string { return diagnostic.Default.Repository(path) }
