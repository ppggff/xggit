package detailread

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"xggit/internal/gitread"
)

// A detail read chooses a file from a change list, a restored tree, or an
// explicit selection. A tree selection resolves only its missing ancestors.
type Selection struct {
	Changes  *FilesRequest
	Tree     *TreeRequest
	File     gitread.File
	Revision string
	Dirs     map[string][]gitread.File
}
type SelectionResult struct {
	Files           []gitread.File
	File            gitread.File
	StatisticsError string
	Tree            *TreeResult
	Dirs            map[string][]gitread.File
}

func Select(ctx context.Context, repo *gitread.Repo, s Selection) (SelectionResult, error) {
	var result SelectionResult
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if repo == nil {
		return result, fmt.Errorf("详情读取缺少仓库")
	}
	switch {
	case s.Changes != nil:
		data, err := Files(ctx, repo, *s.Changes)
		result.Files, result.File, result.StatisticsError = data.Files, data.Chosen, data.StatisticsError
		return result, err
	case s.Tree != nil:
		data, err := Tree(ctx, repo, *s.Tree)
		if err == nil {
			result.Tree = &data
			result.File = data.Chosen
		}
		return result, err
	case s.File.Path == "":
		return result, fmt.Errorf("读取缺少文件目标")
	case s.Dirs != nil:
		result.Dirs = maps.Clone(s.Dirs)
		var err error
		result.File, err = resolvePath(ctx, repo, s.Revision, s.File.Path, result.Dirs)
		return result, err
	default:
		result.File = s.File
		return result, nil
	}
}

// resolvePath loads only the ancestor directories of a requested path.
// Directory and symlink ancestors are checked explicitly; no first-file fallback.
func resolvePath(ctx context.Context, r *gitread.Repo, rev, name string, dirs map[string][]gitread.File) (gitread.File, error) {
	dir := ""
	parts := strings.Split(name, "/")
	for i := range parts {
		entries, ok := dirs[dir]
		if !ok {
			var err error
			entries, err = r.TreeDirectory(ctx, rev, dir)
			if err != nil {
				return gitread.File{}, err
			}
			dirs[dir] = entries
		}
		item := strings.Join(parts[:i+1], "/")
		found := false
		for _, f := range entries {
			if f.Path != item {
				continue
			}
			found = true
			if i == len(parts)-1 {
				if f.Mode == "040000" {
					return gitread.File{}, fmt.Errorf("目标是目录，请指定文件")
				}
				return f, nil
			}
			if f.Mode != "040000" {
				return gitread.File{}, fmt.Errorf("目标路径的父级不是目录")
			}
			dir = item
			break
		}
		if !found {
			return gitread.File{}, fmt.Errorf("所选版本不存在此文件：%s", name)
		}
	}
	return gitread.File{}, fmt.Errorf("所选版本不存在此文件：%s", name)
}
