package app

import (
	"context"
	"fmt"

	"xggit/internal/detailread"
	"xggit/internal/gitread"
)

// A load is detached from the UI. Only the owning command may install it.
// Addresses already checked by sourceread may resolve to an unchanged blob.
// A recent comparison must still have its recorded change.
type readingLoad struct {
	readingTarget
	mode      int
	commit    gitread.Commit
	endpoints [2]gitread.Commit
	files     []gitread.File
	chosen    gitread.File
	content   *fileContent
}

type readingPolicy struct {
	sourceVersion string
	address       bool
	oldAddress    bool
}

func (t readingTarget) fileRequest(mode int, strict bool) detailread.FileRequest {
	return detailread.FileRequest{Comparison: t.comparison, Mode: mode, Side: t.side, Scope: t.scope, Limit: gitread.MaxBlob, Strict: strict}
}

func (t readingTarget) listRequest(mode int) detailread.FilesRequest {
	r := detailread.FilesRequest{Comparison: t.comparison, Scope: t.scope, Mode: mode}
	if t.singlePath != "" {
		r.FilterPath, r.OnlyFile = t.singlePath, true
		if t.comparison.Old != "" && t.comparison.Old != t.comparison.New {
			r.Mode, r.SingleChange = 0, true
		}
	}
	return r
}

func (l *readingLoad) prepare(ctx context.Context, reader fileContentReader, repo *gitread.Repo, policy readingPolicy) error {
	c := l.comparison
	source := l.singlePath != "" && (c.Old == "" || c.Old == c.New || policy.address && l.scope == "untracked")
	if source {
		l.mode = 1
	}
	if !source || !policy.address {
		req := l.listRequest(l.mode)
		req.WithoutStatistics, req.OldSide = policy.address, policy.oldAddress
		req.ListOnly = policy.address && l.singlePath == ""
		read := reader.readSelection(ctx, repo, detailread.Selection{Changes: &req}, l.fileRequest(l.mode, true))
		if read.failure != nil {
			return read.failure
		}
		if read.contentError != nil {
			return read.contentError
		}
		l.files, l.chosen, l.content = read.selection.Files, read.selection.File, read.content
		if l.singlePath != "" && l.chosen.Path == "" {
			if !policy.address || policy.sourceVersion == "" {
				return fmt.Errorf("页面目标已变化，请重新选择")
			}
			source = true
		}
	}
	if source && policy.address {
		l.mode = 1
		l.readingTarget = readingTarget{comparison: gitread.Comparison{Old: policy.sourceVersion, New: policy.sourceVersion}, singlePath: l.singlePath}
		l.chosen = gitread.File{Path: l.singlePath, OldPath: l.singlePath}
		l.files = []gitread.File{l.chosen}
		read := reader.readSelection(ctx, repo, detailread.Selection{File: l.chosen}, l.fileRequest(l.mode, true))
		if read.failure != nil {
			return read.failure
		}
		if read.contentError != nil {
			return read.contentError
		}
		l.content = read.content
	}
	if l.singlePath != "" {
		l.singlePath = l.chosen.Path
	}
	if l.mode != 1 || !policy.address {
		l.endpoints = readFixedEndpoints(ctx, repo, l.comparison, l.commit)
	}
	return ctx.Err()
}

func newReadingPage(repo *gitread.Repo, title string, l readingLoad) *page {
	p := newPage(repo, title, "compare")
	l.install(p)
	return p
}

func (l readingLoad) install(p *page) {
	p.installTarget(l.readingTarget)
	p.mode, p.commit = l.mode, l.commit
	p.installComparisonEndpoints(l.endpoints)
	if l.files != nil {
		p.installReadingList(l.files)
		if l.chosen.Path != "" {
			setFileIdentity(p, l.chosen)
		}
	}
}

// A successful list read is the only authority for a canonical rename.
// A temporary inspection never changes the stored comparison's file scope.
func (p *page) installReadingList(files []gitread.File) {
	p.files = files
	if p.kind == "compare" && p.comparisonInspection == nil && p.singlePath != "" && len(files) == 1 && files[0].OldPath == p.singlePath && files[0].Path != "" {
		target := p.readingTarget
		target.singlePath = files[0].Path
		p.installTarget(target)
	}
	p.buildTree()
}
