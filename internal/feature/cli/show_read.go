package cli

import (
	"context"
	"errors"
	"fmt"
	"xggit/internal/collaboration"
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/readtarget"
	"xggit/internal/sourceread"
)

// ShowRead is detached before scheduling. No live page, grant, receipt
// or owner callbacks follow the source into the worker.
type ShowRead struct {
	binding SourceBinding
	target  sourceread.Target
}

func (d ShowRead) Location() string { return d.binding.Location }

type ShowLoad struct {
	Target            readtarget.ReadingTarget
	Commit            gitread.Commit
	OldSide, ListOnly bool
	File              gitread.File
	Version           string
}
type ShowArrival struct {
	Repo *gitread.Repo
	Side string
	Line int
}

// Use the same comparison and file loader as other reading requests. The
// mounted page is created separately, after rechecking the foreground fence.
func (d ShowRead) ReadShow(ctx context.Context, binding *gitread.Binding,
	prepare func(context.Context, *gitread.Repo, ShowLoad) (*filecontent.Content, int, error)) (ShowArrival, error) {
	var v ShowArrival
	source := sourceread.Read(ctx, binding, d.binding.Location, d.binding.Identity, d.target, 0)
	if source.Status != "current" {
		return v, TodoError(source.Status, source.Status)
	}
	ctx = gitread.WithBinding(ctx, binding)
	location := d.binding.Location
	if source.Worktree != "" {
		location = source.Worktree
	}
	repo, err := gitread.Open(ctx, location)
	if err != nil {
		return v, err
	}
	if repo.Identity() != d.binding.Identity {
		return v, fmt.Errorf("repository_changed")
	}
	v.Repo = repo

	target := readtarget.ForFile(gitread.Comparison{Old: source.Old, New: source.New, Scope: source.Scope}, source.Scope, source.Path, 0)
	head := source.Head
	if source.Kind == "file" {
		if source.Version == "HEAD" {
			source.Version = head
		}
		target = target.WithComparison(gitread.Comparison{Old: source.Version, New: source.Version})
	}
	load := ShowLoad{Target: target, ListOnly: source.Path == ""}
	if head == "" && historyread.FixedRevision(target.Comparison.New) {
		head = target.Comparison.New
	}
	if head != "" {
		if load.Commit, err = repo.Commit(ctx, head); err != nil {
			return v, err
		}
	}
	v.Side, v.Line = source.Side, source.Line
	if v.Line == 0 {
		v.Line = d.target.Start
	}
	if source.Side == "old" {
		load.OldSide = true
	}

	if source.Path != "" {
		if source.Reading == nil || source.Reading.File.Path == "" || source.Reading.SourceOnly && source.Version == "" {
			return v, TodoError("target_unavailable", "target_unavailable")
		}
		load.File = source.Reading.File
		if source.Reading.SourceOnly {
			load.Version = source.Version
		}
	}
	content, mode, err := prepare(ctx, repo, load)
	if err != nil {
		if errors.Is(err, gitread.ErrReadHeadChanged) {
			return v, TodoError("source_changed", "source_changed")
		}
		return v, err
	}
	if source.Path == "" {
		return v, nil
	}
	return d.validate(ctx, source, v, content, mode)
}

func (d ShowRead) validate(ctx context.Context, source sourceread.Result, v ShowArrival, content *filecontent.Content, mode int) (ShowArrival, error) {
	strictDiff := d.target.RequiresDiffLine()
	if strictDiff && mode != 0 {
		return v, TodoError("source_changed", "source_changed")
	}
	if content == nil || content.Large || content.NoticeOnly {
		return v, TodoError("target_unavailable", "target_unavailable")
	}
	if mode == 1 {
		v.Side = "source"
	} else if v.Line > 0 && filereading.DiffRow(content.Model.Document(), v.Side, v.Line) == 0 {
		if strictDiff {
			return v, TodoError("target_changed", "target_changed")
		}
		// A verified source line can be outside the patch or in a change
		// without text hunks. Keep the comparison and the selected version.
		v.Side = "source"
	}
	if !content.Model.HasSource() && (v.Side == "source" || !content.Model.HasPatch()) {
		return v, TodoError("target_unavailable", "target_unavailable")
	}
	if source.Version != "" && (content.Revision != source.Version || content.Path != source.Path) ||
		source.ContentDigest != "" && collaboration.Hash(string(content.Raw)) != source.ContentDigest {
		return v, TodoError("source_changed", "source_changed")
	}
	if err := source.ValidateReading(ctx, v.Repo); err != nil {
		failure := sourceread.Failure(err)
		return v, TodoError(failure.Status, failure.Reason)
	}
	return v, nil
}
