package app

import (
	"context"
	"fmt"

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

type readingPolicy struct {
	file          gitread.File
	sourceVersion string
	listOnly      bool
}

type workingReadingBase struct {
	target readtarget.ReadingTarget
	commit gitread.Commit
}

func readWorkingBase(ctx context.Context, repo *gitread.Repo, target readtarget.ReadingTarget, commit gitread.Commit) (*workingReadingBase, error) {
	resolved, live := target.HeadScopedTarget()
	if !live {
		return nil, nil
	}
	resolved.Comparison.Old = repo.WorkingBase()
	if repo.Head == "" {
		commit = gitread.Commit{}
	} else if commit.OID != repo.Head || commit.SummaryOnly {
		var err error
		commit, err = repo.Commit(ctx, repo.Head)
		if err != nil {
			return nil, err
		}
	}
	return &workingReadingBase{target: resolved, commit: commit}, nil
}

func (l *readingLoad) prepare(ctx context.Context, reader filecontent.Reader, repo *gitread.Repo, policy readingPolicy) error {
	base, err := readWorkingBase(ctx, repo, l.ReadingTarget, l.commit)
	if err != nil {
		return err
	}
	if base != nil {
		// A file supplied by an address was already resolved before this load.
		if policy.file.Path != "" && l.Comparison.Old != base.target.Comparison.Old {
			return gitread.ErrReadHeadChanged
		}
		l.ReadingTarget, l.commit = base.target, base.commit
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
	if p.kind == pagekind.Compare && !p.compare.Visiting() && p.SinglePath != "" && len(files) == 1 && files[0].OldPath == p.SinglePath && files[0].Path != "" {
		target := p.ReadingTarget
		target.SinglePath = files[0].Path
		p.installTarget(target)
	}
	p.files = p.listedFiles().WithFiles(files, p.mode == 1)
}
