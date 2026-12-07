package gitread

import (
	"context"
	"errors"
	"path"
	"path/filepath"
	"strings"
)

type targetPaths struct{ remote bool }

func (p targetPaths) absolute(value string) (string, error) {
	if strings.ContainsRune(value, 0) {
		return "", errors.New("无效仓库路径")
	}
	if p.remote {
		if !path.IsAbs(value) {
			return "", errors.New("远程仓库须为绝对路径")
		}
		return path.Clean(value), nil
	}
	return filepath.Abs(value)
}
func (p targetPaths) clean(value string) string {
	if p.remote {
		return path.Clean(value)
	}
	return filepath.Clean(value)
}
func (p targetPaths) equal(a, b string) bool { return p.clean(a) == p.clean(b) }

type rootPurpose uint8

const (
	worktreeRoot rootPurpose = iota
	commonRoot
)

// Only Repo creates these roots, from Git-discovered worktree/common locations.
// No exported arbitrary-root or filesystem-write API is available to UI callers.
type repositoryRoot struct {
	path     string
	purpose  rootPurpose
	location string
}
type repositoryFiles interface {
	Read(context.Context, repositoryRoot, string, int) ([]byte, error)
	Size(context.Context, repositoryRoot, string) (int64, error)
	SubmodulePath(context.Context, repositoryRoot, string) (string, error)
}
type boundRoot struct {
	repositoryRoot
	binding *Binding
}

func (r *Repo) fileRoot(ctx context.Context, purpose rootPurpose) (boundRoot, error) {
	ctx = r.Context(ctx)
	if purpose != worktreeRoot && purpose != commonRoot {
		return boundRoot{}, errors.New("无效仓库文件根")
	}
	if purpose == worktreeRoot {
		if err := r.Require(CapWorkingTree); err != nil {
			return boundRoot{}, err
		}
	}
	b := BindingFromContext(ctx)
	location := r.Path
	if purpose == commonRoot {
		location = r.Common
	}
	if location == "" {
		return boundRoot{}, errors.New("仓库文件根不可用")
	}
	abs, err := b.paths.absolute(location)
	if err != nil {
		return boundRoot{}, err
	}
	return boundRoot{repositoryRoot{path: abs, purpose: purpose, location: r.Location()}, b}, nil
}
func (r boundRoot) read(ctx context.Context, name string, limit int) ([]byte, error) {
	if err := validateRootName(r.repositoryRoot, name); err != nil {
		return nil, err
	}
	if limit < 0 || limit == int(^uint(0)>>1) {
		return nil, ErrLimit
	}
	return r.binding.files.Read(WithBinding(ctx, r.binding), r.repositoryRoot, name, limit)
}
func (r boundRoot) size(ctx context.Context, name string) (int64, error) {
	if r.purpose != worktreeRoot {
		return 0, errors.New("仓库元数据根仅提供受限读取")
	}
	if err := validateRootName(r.repositoryRoot, name); err != nil {
		return 0, err
	}
	return r.binding.files.Size(WithBinding(ctx, r.binding), r.repositoryRoot, name)
}
func (r boundRoot) submodulePath(ctx context.Context, name string) (string, error) {
	if r.purpose != worktreeRoot {
		return "", errors.New("子模块必须位于工作区")
	}
	if err := validateRootName(r.repositoryRoot, name); err != nil {
		return "", err
	}
	return r.binding.files.SubmodulePath(WithBinding(ctx, r.binding), r.repositoryRoot, name)
}
func validateRootName(root repositoryRoot, name string) error {
	if name == "" || path.IsAbs(name) || strings.ContainsRune(name, 0) {
		return errors.New("非法仓库相对路径")
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return errors.New("非法仓库相对路径")
		}
	}
	if root.purpose == commonRoot && name != "shallow" {
		return errors.New("不支持的仓库元数据读取")
	}
	return nil
}

// WorkingFileWithSize combines the selected worktree preflight and bounded read
// when its adapter supports it. Other adapters retain the original size-first
// semantics; no local export/config file access is routed through this API.
func (r *Repo) WorkingFileWithSize(ctx context.Context, name string, limit int) ([]byte, int64, error) {
	ctx = r.Context(ctx)
	root, err := r.fileRoot(ctx, worktreeRoot)
	if err != nil {
		return nil, -1, err
	}
	if err := validateRootName(root.repositoryRoot, name); err != nil {
		return nil, -1, err
	}
	if limit < 0 || limit > MaxOutput {
		return nil, -1, ErrLimit
	}
	ctx = WithBinding(ctx, root.binding)
	if fast, ok := root.binding.files.(interface {
		ReadWithSize(context.Context, repositoryRoot, string, int) ([]byte, int64, error)
	}); ok {
		return fast.ReadWithSize(ctx, root.repositoryRoot, name, limit)
	}
	size, err := root.size(ctx, name)
	if err != nil {
		return nil, -1, err
	}
	if size > int64(limit) {
		return nil, size, ErrLimit
	}
	data, err := root.read(ctx, name, limit)
	return data, size, err
}
