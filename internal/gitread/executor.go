package gitread

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// Executor is a value snapshot, never a process-wide mutable Git setting.
// Executable is the user's choice (empty means PATH); Path is the probed path.
type Executor struct {
	SSH        SSHConfig `json:"ssh,omitempty"`
	Executable string    `json:"executable"`
	Path       string    `json:"path,omitempty"`
	Version    string    `json:"version,omitempty"`
}
type executorKey struct{}

func WithExecutor(ctx context.Context, executor Executor) context.Context {
	if current := BindingFromContext(ctx); current.executor == executor {
		return ctx
	}
	return WithBinding(ctx, NewBinding(executor))
}
func ExecutorFromContext(ctx context.Context) Executor {
	return BindingFromContext(ctx).Executor()
}
func NormalizeExecutable(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "git" {
		value = ""
	}
	if len(value) > 4096 || strings.ContainsAny(value, "\x00\r\n") {
		return "", fmt.Errorf("Git 路径格式无效")
	}
	if value != "" && !filepath.IsAbs(value) {
		return "", fmt.Errorf("Git 路径必须是绝对路径，留空使用 PATH 中的 git")
	}
	return value, nil
}
func executableFor(ctx context.Context) string {
	e := ExecutorFromContext(ctx)
	if e.Path != "" {
		return e.Path
	}
	if e.Executable != "" {
		return e.Executable
	}
	return "git"
}

// ProbeExecutable verifies resolution and required read-only flags without opening
// a repository. Arbitrary arguments and shell expressions are never interpreted.
func ProbeExecutable(ctx context.Context, value string) (Executor, error) {
	choice, err := NormalizeExecutable(value)
	if err != nil {
		return Executor{}, err
	}
	name := choice
	if name == "" {
		name = "git"
	}
	resolved, err := exec.LookPath(name)
	if err != nil {
		return Executor{}, fmt.Errorf("%w: %w", ErrGitUnavailable, err)
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return Executor{}, err
	}
	e := Executor{Executable: choice, Path: resolved}
	capabilities, err := probeGit(WithExecutor(ctx, e), "")
	if err != nil {
		return Executor{}, err
	}
	if !strings.HasPrefix(capabilities.GitVersion, "git version ") {
		return Executor{}, fmt.Errorf("%w: 无法识别 Git 版本", ErrGitUnavailable)
	}
	e.Version = capabilities.GitVersion
	return e, nil
}
