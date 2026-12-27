package app

// Cross-feature coordination. Join the comparison endpoints, working base, file selection and
// content as one detached load.

import (
	"context"
	"fmt"
	"xggit/internal/feature/detail"

	"xggit/internal/detailread"
	"xggit/internal/feature/compare"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// A load is detached from the UI. Only the owning command may install it.
// Addresses already checked by sourceread may resolve to an unchanged blob.
// A recent comparison must still have its recorded change.
type readingLoad struct {
	readtarget.ReadingTarget
	mode      int
	commit    gitread.Commit
	endpoints [2]gitread.Commit
	files     []gitread.File
	chosen    gitread.File
	content   *filecontent.Content
}

func (l *readingLoad) selectSide(side int) {
	l.ReadingTarget = l.ReadingTarget.WithSide(side)
}

type readingPolicy struct {
	file          gitread.File
	sourceVersion string
	listOnly      bool
}

func (l *readingLoad) prepare(ctx context.Context, reader filecontent.Reader, repo *gitread.Repo, policy readingPolicy) error {
	base, err := detail.ResolveWorkingBase(ctx, repo, l.ReadingTarget, l.commit)
	if err != nil {
		return err
	}
	if base != nil {
		// A file supplied by an address was already resolved before this load.
		if policy.file.Path != "" && l.Comparison.Old != base.Target.Comparison.Old {
			return gitread.ErrReadHeadChanged
		}
		l.ReadingTarget, l.commit = base.Target, base.Commit
	}
	if policy.sourceVersion != "" {
		l.mode = 1
		l.ReadingTarget = readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: policy.sourceVersion, New: policy.sourceVersion}, SinglePath: l.SinglePath}
		policy.file = gitread.File{Path: l.SinglePath, OldPath: l.SinglePath}
	}
	selection := detailread.Selection{File: policy.file}
	if policy.file.Path == "" {
		c := l.Comparison
		if l.SinglePath != "" && (c.Old == "" || c.Old == c.New) {
			l.mode = 1
		}
		req := l.ListRequest(l.mode)
		req.WithoutStatistics, req.ListOnly = policy.listOnly, policy.listOnly
		selection.Changes = &req
	}
	read := reader.Select(ctx, repo, selection, l.FileRequest(l.mode, true))
	if read.Failure != nil {
		return read.Failure
	}
	if read.ContentError != nil {
		return read.ContentError
	}
	l.files, l.chosen, l.content = read.Selection.Files, read.Selection.File, read.Content
	if policy.file.Path != "" {
		l.files = []gitread.File{l.chosen}
	}
	if l.SinglePath != "" {
		if l.chosen.Path == "" {
			return fmt.Errorf("页面目标已变化，请重新选择")
		}
		l.SinglePath = l.chosen.Path
	}
	if policy.sourceVersion == "" {
		l.endpoints = compare.ReadFixedEnds(ctx, repo, l.Comparison, l.commit)
	}
	if base != nil {
		return repo.CheckReadHead(ctx)
	}
	return ctx.Err()
}

func newReadingPage(repo *gitread.Repo, title string, l readingLoad) *page {
	p := newPage(repo, title, pagekind.Compare)
	l.install(p)
	return p
}

func (l readingLoad) install(p *page) {
	p.installTarget(l.ReadingTarget)
	p.pageState = p.withMode(l.mode).withCommit(l.commit)
	p.installComparisonEnds(l.endpoints)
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
	if p.kind.Traits().Comparison && !p.compare.Visiting() {
		if target, ok := p.ReadingTarget.Renamed(files); ok {
			p.installTarget(target)
		}
	}
	p.installFilesState(p.listedFiles().WithFiles(files, p.mode == 1))
}

// Capture both endpoints together before a new tab is published.
func (p *page) pinnedReading() readingLoad {
	return readingLoad{ReadingTarget: readtarget.ReadingTarget{Comparison: p.Comparison}, commit: p.commit, endpoints: p.comparison().Commits()}
}
