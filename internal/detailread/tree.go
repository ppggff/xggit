package detailread

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"xggit/internal/gitread"
)

type TreeRequest struct {
	CachedChanges     map[string]gitread.File
	Comparison        *gitread.Comparison
	Revision, Path    string
	Dirs              map[string][]gitread.File
	Full              []gitread.File
	FullLoaded, Whole bool
	ExactPath         bool
}
type TreeResult struct {
	Changes         map[string]gitread.File
	StatisticsError string
	Dirs            map[string][]gitread.File
	Full            []gitread.File
	FullLoaded      bool
	Chosen          gitread.File
}

func Tree(ctx context.Context, repo *gitread.Repo, request TreeRequest) (TreeResult, error) {
	var result TreeResult
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if repo == nil || request.Revision == "" {
		return result, fmt.Errorf("目录读取缺少有效目标")
	}
	result.Dirs = map[string][]gitread.File{}
	for key, files := range request.Dirs {
		result.Dirs[key] = slices.Clone(files)
	}
	result.Full, result.FullLoaded = slices.Clone(request.Full), request.FullLoaded
	root, ok := result.Dirs[""]
	if !ok {
		var err error
		root, err = repo.TreeDirectory(ctx, request.Revision, "")
		if err != nil {
			return TreeResult{}, err
		}
		result.Dirs[""] = root
	}
	if request.Path != "" {
		parts := strings.Split(request.Path, "/")
		for i := 1; i < len(parts); i++ {
			directory := strings.Join(parts[:i], "/")
			if _, ok := result.Dirs[directory]; !ok {
				entries, err := repo.TreeDirectory(ctx, request.Revision, directory)
				if err != nil {
					if ctx.Err() != nil {
						return TreeResult{}, ctx.Err()
					}
					break
				}
				result.Dirs[directory] = entries
			}
		}
		directory := path.Dir(request.Path)
		if directory == "." {
			directory = ""
		}
		for _, file := range result.Dirs[directory] {
			if file.Path == request.Path && file.Mode != "040000" {
				result.Chosen = file
				break
			}
		}
	}
	if result.Chosen.Path == "" && (!request.ExactPath || request.Path == "") {
		for _, file := range root {
			if file.Mode != "040000" {
				result.Chosen = file
				break
			}
		}
	}
	if request.Whole && !result.FullLoaded {
		var err error
		result.Full, err = repo.Tree(ctx, request.Revision)
		if err != nil {
			return TreeResult{}, err
		}
		result.FullLoaded = true
	}
	if request.Comparison != nil && request.CachedChanges != nil {
		result.Changes = maps.Clone(request.CachedChanges)
	} else if request.Comparison != nil {
		result.Changes, result.StatisticsError = comparisonStatistics(ctx, repo, *request.Comparison)
	}
	if err := ctx.Err(); err != nil {
		return TreeResult{}, err
	}
	return result, nil
}
