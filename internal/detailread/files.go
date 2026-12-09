// Package detailread prepares repository file lists and directory data. It has
// no UI, application state, storage, publication or command callback authority.
package detailread

import (
	"context"
	"fmt"

	"xggit/internal/gitread"
)

type FilesRequest struct {
	Comparison                     gitread.Comparison
	Mode                           int
	Scope, FilterPath, RestorePath string
	OnlyFile, Follow               bool
	WithoutStatistics              bool
	ExactPath                      bool
	Tips                           []string
}
type FilesResult struct {
	StatisticsError string
	Files           []gitread.File
	Chosen          gitread.File
}

func Files(ctx context.Context, repo *gitread.Repo, request FilesRequest) (FilesResult, error) {
	var result FilesResult
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if repo == nil || request.Mode < 0 || request.Mode > 1 {
		return result, fmt.Errorf("文件清单读取缺少有效目标")
	}
	filter := request.FilterPath
	var files []gitread.File
	var err error
	switch {
	case request.Mode == 1:
		if request.Follow && len(request.Tips) > 0 {
			filter, err = repo.PathAt(ctx, request.Tips[0], request.Comparison.New, filter)
			if err != nil {
				return result, err
			}
		}
		var entry gitread.File
		entry, err = repo.FileEntry(ctx, request.Comparison.New, filter)
		if err == nil {
			files = []gitread.File{entry}
		}
	case request.Scope == "untracked":
		files, err = repo.Untracked(ctx)
	case request.Scope == "conflicts":
		files, err = repo.Conflicts(ctx)
	default:
		if request.WithoutStatistics {
			files, err = repo.ChangedPaths(ctx, request.Comparison)
		} else {
			files, err = repo.Changes(ctx, request.Comparison)
		}
		if err == nil && request.Scope == "all" {
			var extra []gitread.File
			extra, err = repo.Untracked(ctx)
			files = append(files, extra...)
		}
	}
	if err != nil {
		return result, err
	}
	if request.Mode == 1 && (request.Comparison.Old != "" || request.Comparison.Scope != "") {
		var changes map[string]gitread.File
		changes, result.StatisticsError = comparisonStatistics(ctx, repo, request.Comparison)
		for i := range files {
			if change, ok := changes[files[i].Path]; ok {
				files[i].Stats = change.Stats
			}
		}
	}
	if request.OnlyFile && filter != "" {
		if request.Mode != 1 && request.Follow && len(request.Tips) > 0 {
			filter, err = repo.PathAt(ctx, request.Tips[0], request.Comparison.New, filter)
			if err != nil {
				return result, err
			}
		}
		filtered := []gitread.File{}
		for _, file := range files {
			if file.Path == filter || file.OldPath == filter {
				filtered = append(filtered, file)
			}
		}
		files = filtered
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	result.Files = files
	if len(files) > 0 {
		if !request.ExactPath || request.RestorePath == "" {
			result.Chosen = files[0]
		}
		for _, file := range files {
			if file.Path == request.RestorePath {
				result.Chosen = file
				break
			}
		}
	}
	return result, nil
}
