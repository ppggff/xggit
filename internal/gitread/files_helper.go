package gitread

import (
	"context"
	"encoding/json"
	"errors"
	"path"
)

type helperFiles struct{}

func (helperFiles) Read(ctx context.Context, root repositoryRoot, name string, limit int) ([]byte, error) {
	op := "read"
	if root.purpose == commonRoot {
		op = "metadata"
	}
	return helperResource(ctx, op, root.path, name, limit, root.location)
}
func (helperFiles) Size(ctx context.Context, root repositoryRoot, name string) (int64, error) {
	raw, err := helperResource(ctx, "stat", root.path, name, 4096, root.location)
	if err != nil {
		return 0, err
	}
	var value struct {
		Size *int64 `json:"size"`
	}
	if err = json.Unmarshal(raw, &value); err != nil {
		return 0, err
	}
	if value.Size == nil || *value.Size < 0 {
		return 0, errors.New("无效文件大小")
	}
	return *value.Size, nil
}
func (helperFiles) SubmodulePath(ctx context.Context, root repositoryRoot, name string) (string, error) {
	raw, err := helperResource(ctx, "submodule", root.path, name, 4096, root.location)
	if err != nil {
		return "", err
	}
	var value struct {
		Path string `json:"path"`
	}
	if err = json.Unmarshal(raw, &value); err != nil {
		return "", err
	}
	if !path.IsAbs(value.Path) || path.Clean(value.Path) != value.Path || value.Path != path.Join(root.path, name) {
		return "", errors.New("无效子模块路径响应")
	}
	return value.Path, nil
}
