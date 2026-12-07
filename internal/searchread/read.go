// Package searchread prepares concrete Git search and validated context data.
// It owns no UI state and accepts no publication callback.
package searchread

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"xggit/internal/gitread"
)

type Target struct {
	Path string
	Line int
}
type Query struct {
	Revision, Text string
	Regexp         bool
	Subset         []Target
}
type Result struct {
	Hits  []gitread.Match
	Index map[string]map[int]gitread.Match
}

func Read(ctx context.Context, repo *gitread.Repo, query Query) (Result, error) {
	hits, err := repo.Grep(ctx, query.Revision, query.Text, gitread.SearchOptions{Regexp: query.Regexp, WithRanges: true})
	if err != nil {
		return Result{}, err
	}
	// Grep creates new matches and ranges for this read; the result owns them.
	if len(query.Subset) != 0 {
		hits = Filter(hits, query.Subset)
	}
	return Result{Hits: hits, Index: Index(hits)}, nil
}
func Filter(hits []gitread.Match, subset []Target) []gitread.Match {
	if len(subset) == 0 {
		return slices.Clone(hits)
	}
	set := map[Target]bool{}
	for _, key := range subset {
		set[key] = true
	}
	out := []gitread.Match{}
	for _, hit := range hits {
		if set[Target{Path: hit.Path, Line: hit.Line}] {
			out = append(out, hit)
		}
	}
	return out
}
func Index(hits []gitread.Match) map[string]map[int]gitread.Match {
	index := map[string]map[int]gitread.Match{}
	for _, hit := range hits {
		if index[hit.Path] == nil {
			index[hit.Path] = map[int]gitread.Match{}
		}
		index[hit.Path][hit.Line] = hit
	}
	return index
}
func ContextLines(data []byte, hit gitread.Match) ([]string, error) {
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if err := Validate(lines, hit); err != nil {
		return nil, err
	}
	return lines, nil
}
func Validate(lines []string, hit gitread.Match) error {
	if hit.Line < 1 || hit.Line > len(lines) || lines[hit.Line-1] != hit.Text {
		return fmt.Errorf("文件内容已变化，请重新搜索")
	}
	return nil
}
