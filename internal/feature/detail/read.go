package detail

import (
	"context"
	"fmt"
	"slices"
	"xggit/internal/detailread"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

type Kind uint8

const (
	Changes Kind = iota + 1
	Tree
	Side
	Shallow
)

type Read struct {
	Kind Kind
	readtarget.ReadingTarget
	Mode, Preview       int
	Full                bool
	PreserveOnFileError bool
	Pair                bool
	ListRequest         detailread.FilesRequest
	TreeRequest         detailread.TreeRequest
	MergeCache          *gitread.MergeChanges
	MergeStats          *gitread.PendingMerge
	TreeKey             string
	Whole               bool
	File                gitread.File
	Endpoints           [2]gitread.Commit
}

// Refresh replaces a scoped working comparison or a single-file reader in
// place. Its saved position goes through the same file and digest checks
// as a restored visit. Other commands may be switching to a new target.
func (r Read) KeepsReading(command string) bool {
	_, scope := r.HeadScopedTarget()
	return command == "page.refresh" && (scope || r.SinglePath != "")
}

type Result struct {
	Tree    *detailread.TreeResult
	Applied readtarget.ReadingTarget

	WorkingBase           *WorkingBase
	WorkingCounts         map[string]int
	Complete              gitread.Commit
	FirstOnly             bool
	StatisticsError       string
	Files                 []gitread.File
	SelectedFile          gitread.File
	Content               *filecontent.Content
	Failure, ContentError error
}

type WorkingBase = readtarget.WorkingBase

func ResolveWorkingBase(ctx context.Context, repo *gitread.Repo, target readtarget.ReadingTarget, commit gitread.Commit) (*WorkingBase, error) {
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
	return &WorkingBase{Target: resolved, Commit: commit}, nil
}

func (plan Read) Operation() string {
	operation := "load-commit"
	if plan.MergeStats != nil {
		operation = "file-statistics"
	} else if plan.Kind == Tree {
		operation = "load-tree"
	} else if plan.Kind == Side {
		operation = "select-file"
	}

	return operation
}

// Load is a worker with no access to the page or task slots. Merge selection
// may outlive this one task, so its context is passed explicitly.
func (plan Read) Load(ctx context.Context, repo *gitread.Repo, reader filecontent.Reader, selected gitread.Commit, mergeSelection context.Context) (Result, *gitread.PendingMerge, error) {
	selection := detailread.Selection{File: plan.File}
	switch plan.Kind {
	case Changes:
		files := plan.ListRequest
		selection.Changes = &files
	case Tree:
		tree := plan.TreeRequest
		selection.Tree = &tree
	}

	file := plan.FileRequest(plan.Mode, plan.Kind == Side)
	readTarget := plan.ReadingTarget
	var base *WorkingBase
	if plan.Kind == Side {
		if err := readTarget.CheckWorkingFileBase(ctx, repo); err != nil {
			return Result{}, nil, err
		}
	} else {
		var err error
		base, err = ResolveWorkingBase(ctx, repo, readTarget, selected)
		if err != nil {
			return Result{}, nil, err
		}
		if base != nil {
			readTarget = base.Target
			file.Comparison, file.Scope = readTarget.Comparison, readTarget.Scope
			if selection.Changes != nil {
				selection.Changes.Comparison, selection.Changes.Scope = file.Comparison, file.Scope
			}
			if selection.Tree != nil {
				selection.Tree.Comparison = &file.Comparison
				selection.Tree.Revision = file.Comparison.New
			}
		}
	}
	var full gitread.Commit
	var read filecontent.Selected
	if selected.SummaryOnly && !plan.Pair && base == nil {
		var err error
		full, err = repo.CompleteCommit(ctx, selected)
		if err == nil && (!slices.Equal(full.Parents, selected.Parents) || full.Shallow != selected.Shallow) {
			// The comparison was admitted against these exact parents. Never
			// publish a new commit next to a diff prepared for the old graph.
			err = fmt.Errorf("提交父关系已变化，请刷新历史")
			full = gitread.Commit{}
		}
		if err != nil {
			read.Failure = err
		}
	}
	var pending *gitread.PendingMerge
	switch {
	case read.Failure != nil || plan.Kind == Shallow:
	case plan.MergeStats.NeedsPaths():
		read.Selection.Files, pending, read.Failure = plan.MergeStats.Expand(ctx, repo, file.Comparison)
	case plan.MergeStats != nil:
		read.Selection.Files, read.Failure = plan.MergeCache.Complete(ctx, repo, file.Comparison, plan.MergeStats)
	case plan.MergeCache != nil:
		read, pending = reader.SelectMerge(ctx, repo, plan.MergeCache, selection, file, mergeSelection)
	default:
		read = reader.Select(ctx, repo, selection, file)
	}
	data := read.Selection
	result := Result{Tree: data.Tree, Applied: readTarget, WorkingBase: base, Complete: full, FirstOnly: pending.NeedsPaths(), Failure: read.Failure, ContentError: read.ContentError, Content: read.Content, Files: data.Files, SelectedFile: data.File, StatisticsError: data.StatisticsError}
	if plan.Kind == Changes && readTarget.Comparison.Scope != "" && readTarget.Scope != "" && read.Failure == nil {
		countsFor := readTarget.Comparison
		countsFor.Scope = readTarget.Scope
		result.WorkingCounts = detailread.WorkingCounts(ctx, repo, countsFor, data.Files)
	}

	return result, pending, nil
}

// Verified runs after the comparison endpoints have also been read.
func (result Result) Verified(ctx context.Context, repo *gitread.Repo) error {
	if _, live := result.Applied.HeadScopedTarget(); live {
		if err := repo.CheckReadHead(ctx); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	return nil
}

func (plan Read) KeepPrior(result Result) Result {
	if plan.PreserveOnFileError && result.ContentError != nil {
		result.Failure = result.ContentError
	}

	return result
}

func (plan Read) Matches(repo *gitread.Repo, binding *gitread.Binding, result Result, treeMatches bool) bool {
	if result.Failure != nil {
		return true
	}
	if plan.Kind == Tree && !treeMatches {
		return false
	}
	if plan.Kind == Side && result.SelectedFile != plan.File {
		return false
	}
	target := plan.ReadingTarget
	if base := result.WorkingBase; base != nil {
		if !target.SameHeadScopedTarget(base.Target) || base.Target.Comparison.Old != repo.WorkingBase() || base.Commit.OID != repo.Head {
			return false
		}
		target = base.Target
	}
	if result.Content != nil {
		revision, path := detailread.FileSource(repo, target.Comparison, result.SelectedFile, target.Scope, plan.Side)
		if result.Content.Repo != repo || result.Content.Binding != binding || result.Content.Revision != revision || result.Content.Path != path {
			return false
		}
	}
	return result.SelectedFile.Path == "" || result.Content != nil || result.ContentError != nil
}
