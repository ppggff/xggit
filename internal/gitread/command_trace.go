package gitread

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"xggit/internal/diagnostic"
)

type traceBuffer struct {
	data  []byte
	limit int
	total int64
}

func (b *traceBuffer) Write(p []byte) (int, error) {
	b.total += int64(len(p))
	n := min(len(p), b.limit-len(b.data))
	if n > 0 {
		b.data = append(b.data, p[:n]...)
	}
	return len(p), nil
}

type commandTrace struct {
	cmd                   *exec.Cmd
	input, output, stderr traceBuffer
	detail                *diagnostic.Detail
	finish                func(string, int, *diagnostic.Detail)
	release               func()
}

func traceCommand(ctx context.Context, path, operation string, cmd *readCommand) *commandTrace {
	if endpoint := ExecutorFromContext(ctx).SSH; endpoint.Host != "" && !strings.HasPrefix(path, "ssh:") {
		path = endpoint.Location(path)
	}
	t := &commandTrace{cmd: cmd.Cmd}
	limit, release := diagnostic.Default.CaptureLimit()
	t.release = release
	if limit > 0 {
		t.input.limit = limit
		t.output.limit = limit
		t.stderr.limit = limit
		t.detail = &diagnostic.Detail{Executable: cmd.Path}
		remaining := 64 << 10
		for _, arg := range cmd.Args[1:] {
			if len(t.detail.Args) >= 4096 {
				t.detail.CommandTruncated = true
				break
			}
			if len(arg) > remaining {
				t.detail.Args = append(t.detail.Args, arg[:remaining])
				t.detail.CommandTruncated = true
				break
			}
			t.detail.Args = append(t.detail.Args, arg)
			remaining -= len(arg)
			if remaining == 0 {
				t.detail.CommandTruncated = true
				break
			}
		}
	} else if diagnostic.Default.Config().Detailed() {
		t.detail = &diagnostic.Detail{Omitted: "capture-budget"}
	}
	_, t.finish = diagnostic.Default.BeginDetail(ctx, path, "git", operation, t.detail)
	return t
}
func (t *commandTrace) done(err error) {
	defer t.release()
	if t.detail != nil && t.detail.Omitted == "" {
		t.detail.Stdin = t.input.data
		t.detail.Stdout = t.output.data
		t.detail.Stderr = t.stderr.data
		t.detail.InputBytes = t.input.total
		t.detail.OutputBytes = t.output.total
		t.detail.ErrorBytes = t.stderr.total
		t.detail.InputTruncated = t.input.total > int64(len(t.input.data))
		t.detail.OutputTruncated = t.output.total > int64(len(t.output.data))
		t.detail.ErrorTruncated = t.stderr.total > int64(len(t.stderr.data))
		t.detail.Incomplete = t.detail.Incomplete || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrLimit)
	}
	result, code := diagnosticResult(err)
	if t.cmd.ProcessState != nil {
		code = t.cmd.ProcessState.ExitCode()
	}
	t.finish(result, code, t.detail)
}
