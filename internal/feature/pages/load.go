package pages

import (
	"context"
	"fmt"
	"path"
	"xggit/internal/detailread"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

type LoadSources struct {
	ResolveWorkingBase func(context.Context, *gitread.Repo, readtarget.ReadingTarget, gitread.Commit) (*readtarget.WorkingBase, error)
	ReadFixedEnds      func(context.Context, *gitread.Repo, gitread.Comparison, gitread.Commit) [2]gitread.Commit
	Select             func(context.Context, *gitread.Repo, detailread.Selection, detailread.FileRequest) filecontent.Selected
}

// A load is detached from the UI. Only the owning command may install it.
// Addresses already checked by sourceread may resolve to an unchanged blob.
// A recent comparison must still have its recorded change.
type Load struct {
	readtarget.ReadingTarget
	Mode         int
	Commit       gitread.Commit
	Endpoints    [2]gitread.Commit
	Files        []gitread.File
	SelectedFile gitread.File
	Content      *filecontent.Content
}

func (l *Load) SelectSide(side int) {
	l.ReadingTarget = l.ReadingTarget.WithSide(side)
}

type LoadPolicy struct {
	File          gitread.File
	SourceVersion string
	ListOnly      bool
}

func (l *Load) Prepare(ctx context.Context, reader LoadSources, repo *gitread.Repo, policy LoadPolicy) error {
	base, err := reader.ResolveWorkingBase(ctx, repo, l.ReadingTarget, l.Commit)
	if err != nil {
		return err
	}
	if base != nil {
		// A file supplied by an address was already resolved before this load.
		if policy.File.Path != "" && l.Comparison.Old != base.Target.Comparison.Old {
			return gitread.ErrReadHeadChanged
		}
		l.ReadingTarget, l.Commit = base.Target, base.Commit
	}
	if policy.SourceVersion != "" {
		l.Mode = 1
		l.ReadingTarget = readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: policy.SourceVersion, New: policy.SourceVersion}, SinglePath: l.SinglePath}
		policy.File = gitread.File{Path: l.SinglePath, OldPath: l.SinglePath}
	}
	selection := detailread.Selection{File: policy.File}
	if policy.File.Path == "" {
		c := l.Comparison
		if l.SinglePath != "" && (c.Old == "" || c.Old == c.New) {
			l.Mode = 1
		}
		req := l.ListRequest(l.Mode)
		req.WithoutStatistics, req.ListOnly = policy.ListOnly, policy.ListOnly
		selection.Changes = &req
	}
	read := reader.Select(ctx, repo, selection, l.FileRequest(l.Mode, true))
	if read.Failure != nil {
		return read.Failure
	}
	if read.ContentError != nil {
		return read.ContentError
	}
	l.Files, l.SelectedFile, l.Content = read.Selection.Files, read.Selection.File, read.Content
	if policy.File.Path != "" {
		l.Files = []gitread.File{l.SelectedFile}
	}
	if l.SinglePath != "" {
		if l.SelectedFile.Path == "" {
			return fmt.Errorf("页面目标已变化，请重新选择")
		}
		l.SinglePath = l.SelectedFile.Path
	}
	if policy.SourceVersion == "" {
		l.Endpoints = reader.ReadFixedEnds(ctx, repo, l.Comparison, l.Commit)
	}
	if base != nil {
		return repo.CheckReadHead(ctx)
	}
	return ctx.Err()
}

// Pin the original comparison, without the current file restriction.
func (s State) Pinned(ends [2]gitread.Commit) Load {
	return Load{ReadingTarget: readtarget.ReadingTarget{Comparison: s.target.Comparison}, Commit: s.Commit(), Endpoints: ends}
}

// Only a published comparison list can canonicalize a renamed file.
// A temporary endpoint inspection must not replace the persistent path.
func (s State) ListedTarget(visiting bool, files []gitread.File) (readtarget.ReadingTarget, bool) {
	if !s.kind.Traits().Comparison || visiting {
		return s.target, false
	}
	return s.target.Renamed(files)
}

// ReopenedTitle uses the path the reader verified, including a rename.
func (l Load) ReopenedTitle(short func(string) string) string {
	if l.SinglePath == "" {
		return "比较 · " + short(l.Comparison.Old) + " → " + short(l.Comparison.New)
	}
	title := path.Base(l.SinglePath)
	if l.Mode == 1 {
		return "文件 · " + title
	}
	return title
}
func (l Load) EmptyChangeNotice() string {
	if l.Content == nil && len(l.Files) == 0 {
		return "此范围没有文件改动"
	}
	return ""
}
