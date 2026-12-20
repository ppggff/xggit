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
	file          gitread.File
	sourceVersion string
	listOnly      bool
}

type workingReadingBase struct {
	target readingTarget
	commit gitread.Commit
}

func readWorkingBase(ctx context.Context, repo *gitread.Repo, target readingTarget, commit gitread.Commit) (*workingReadingBase, error) {
	resolved, live := target.headScopedTarget()
	if !live {
		return nil, nil
	}
	resolved.comparison.Old = repo.WorkingBase()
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

// Incremental operations reuse a file mapping from a completed comparison.
func (t readingTarget) checkWorkingFileBase(ctx context.Context, repo *gitread.Repo) error {
	if _, live := t.headScopedTarget(); !live {
		return nil
	}
	if t.comparison.Old != "" && t.comparison.Old != repo.WorkingBase() {
		return gitread.ErrReadHeadChanged
	}
	return repo.CheckReadHead(ctx)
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
	base, err := readWorkingBase(ctx, repo, l.readingTarget, l.commit)
	if err != nil {
		return err
	}
	if base != nil {
		// A file supplied by an address was already resolved before this load.
		if policy.file.Path != "" && l.comparison.Old != base.target.comparison.Old {
			return gitread.ErrReadHeadChanged
		}
		l.readingTarget, l.commit = base.target, base.commit
	}
	if policy.sourceVersion != "" {
		l.mode = 1
		l.readingTarget = readingTarget{comparison: gitread.Comparison{Old: policy.sourceVersion, New: policy.sourceVersion}, singlePath: l.singlePath}
		policy.file = gitread.File{Path: l.singlePath, OldPath: l.singlePath}
	}
	selection := detailread.Selection{File: policy.file}
	if policy.file.Path == "" {
		c := l.comparison
		if l.singlePath != "" && (c.Old == "" || c.Old == c.New) {
			l.mode = 1
		}
		req := l.listRequest(l.mode)
		req.WithoutStatistics, req.ListOnly = policy.listOnly, policy.listOnly
		selection.Changes = &req
	}
	read := reader.readSelection(ctx, repo, selection, l.fileRequest(l.mode, true))
	if read.failure != nil {
		return read.failure
	}
	if read.contentError != nil {
		return read.contentError
	}
	l.files, l.chosen, l.content = read.selection.Files, read.selection.File, read.content
	if policy.file.Path != "" {
		l.files = []gitread.File{l.chosen}
	}
	if l.singlePath != "" {
		if l.chosen.Path == "" {
			return fmt.Errorf("页面目标已变化，请重新选择")
		}
		l.singlePath = l.chosen.Path
	}
	if policy.sourceVersion == "" {
		l.endpoints = readFixedEndpoints(ctx, repo, l.comparison, l.commit)
	}
	if base != nil {
		return repo.CheckReadHead(ctx)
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
