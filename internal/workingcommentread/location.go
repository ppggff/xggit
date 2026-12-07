// Package workingcommentread verifies comment locations against the live Git
// working tree. It returns derived locations without owning page or store state.
package workingcommentread

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/collaboration"
	"xggit/internal/detailread"
	"xggit/internal/gitread"
)

type Location struct {
	Status, Reason, Path string
	Line, End            int
	EmptyScope           bool
}

func MatchLine(patch editor.FilePatch, anchor collaboration.Anchor) Location {
	width := anchor.EndLine - anchor.Line + 1
	if patch.Binary || len(patch.Hunks) == 0 || width < 1 || width > 4096 || anchor.Side != "old" && anchor.Side != "new" {
		return Location{Status: "pending", Reason: "无法核对原文行"}
	}
	var matches []int
	budget := 8 << 20
	for _, hunk := range patch.Hunks {
		start := hunk.NewStart
		if anchor.Side == "old" {
			start = hunk.OldStart
		}
		lines := make([]string, 0, len(hunk.Lines))
		for _, line := range hunk.Lines {
			if len(line) == 0 || line[0] == '\\' || anchor.Side == "old" && line[0] == '+' || anchor.Side == "new" && line[0] == '-' {
				continue
			}
			lines = append(lines, line[1:])
		}
		for offset := 0; offset+width <= len(lines); offset++ {
			var body strings.Builder
			for _, line := range lines[offset : offset+width] {
				budget -= len(line) + 1
				if budget < 0 {
					return Location{Status: "pending", Reason: "原文超出核对范围"}
				}
				body.WriteString(line)
				body.WriteByte('\n')
			}
			if collaboration.Hash(body.String()) != anchor.Context {
				continue
			}
			number := start + offset
			if number == anchor.Line {
				return Location{Status: "current", Line: number, End: number + width - 1}
			}
			matches = append(matches, number)
		}
	}
	if len(matches) == 1 {
		return Location{Status: "current", Line: matches[0], End: matches[0] + width - 1}
	}
	if len(matches) > 1 {
		return Location{Status: "history", Reason: "原文有多个匹配，无法定位"}
	}
	return Location{Status: "history", Reason: "原改动已变化"}
}

func ValidScope(scope string) bool {
	switch scope {
	case "staged", "unstaged", "untracked", "conflicts", "all":
		return true
	}
	return false
}

func Read(ctx context.Context, repo *gitread.Repo, anchors map[string]collaboration.Anchor) map[string]Location {
	result := make(map[string]Location, len(anchors))
	for id, anchor := range anchors {
		if anchor.Worktree == "" {
			result[id] = Location{Status: "legacy", Reason: "旧记录 · 原工作区未知"}
		}
	}
	if len(result) == len(anchors) {
		return result
	}
	fresh, err := gitread.Open(ctx, repo.Location())
	if err != nil || fresh.Identity() != repo.Identity() {
		return result
	}
	type scopeRead struct {
		files []gitread.File
		err   error
	}
	scopes := map[string]scopeRead{}
	type patchRead struct {
		patch editor.FilePatch
		err   error
	}
	patchCache := map[[2]string]patchRead{}
	for id, anchor := range anchors {
		if ctx.Err() != nil {
			return nil
		}
		if anchor.Worktree == "" {
			continue
		}
		if anchor.Worktree != repo.Location() || !ValidScope(anchor.Source) {
			continue
		}
		scope, ok := scopes[anchor.Source]
		comparison := gitread.Comparison{Scope: anchor.Source}
		if !ok {
			files, readErr := detailread.Files(ctx, fresh, detailread.FilesRequest{Comparison: comparison, Scope: anchor.Source, WithoutStatistics: true})
			scope = scopeRead{files.Files, readErr}
			scopes[anchor.Source] = scope
		}
		if scope.err != nil {
			continue
		}
		if anchor.Kind == "working" {
			switch {
			case fresh.Head != anchor.OID:
				result[id] = Location{Status: "history", Reason: "工作区基线已变化"}
			case len(scope.files) == 0 && !anchor.ScopeOnly:
				result[id] = Location{Status: "history", Reason: "原范围已清空", EmptyScope: true}
			default:
				result[id] = Location{Status: "current"}
			}
			continue
		}
		var chosen gitread.File
		matches := 0
		for _, file := range scope.files {
			if file.Path == anchor.Path || file.OldPath == anchor.Path {
				chosen = file
				matches++
			}
		}
		if matches == 0 {
			result[id] = Location{Status: "history", Reason: "原文件已不在变更中"}
			continue
		}
		if matches != 1 || chosen.Status == "?" || anchor.Source == "conflicts" {
			result[id] = Location{Status: "pending", Reason: "当前差异无法提供可核对的原文行"}
			continue
		}
		key := [2]string{anchor.Source, chosen.Path}
		patch, ok := patchCache[key]
		if !ok {
			data, readErr := fresh.PatchContextWithin(ctx, comparison, chosen, true, 2<<20)
			patch.err = readErr
			if readErr == nil && utf8.Valid(data) && !bytes.ContainsRune(data, 0) {
				if parsed, parseErr := editor.ParsePatch(string(data)); parseErr == nil && len(parsed) == 1 {
					patch.patch = parsed[0]
				}
			}
			patchCache[key] = patch
		}
		if errors.Is(patch.err, gitread.ErrLimit) {
			result[id] = Location{Status: "pending", Reason: "原文超出核对范围", Path: chosen.Path}
			continue
		}
		if patch.err != nil {
			continue
		}
		location := MatchLine(patch.patch, anchor)
		location.Path = chosen.Path
		result[id] = location
	}
	return result
}
