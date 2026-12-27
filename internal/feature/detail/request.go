package detail

import (
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/detailread"
	"xggit/internal/gitread"
)

type List struct {
	Path, Filter                    string
	Changing, Only, Follow, Shallow bool
	Tips                            []string
}

// ForList selects exactly one source for the applied file list. A saved path
// is a preference, while a mode switch requires this precise path.
func (plan Read) ForList(v List) Read {
	request := plan.ReadingTarget.ListRequest(plan.Mode)
	request.RestorePath, request.ExactPath = v.Path, v.Changing
	if plan.SinglePath == "" {
		request.FilterPath, request.OnlyFile, request.Follow = v.Filter, v.Only, v.Follow
		request.Tips = slices.Clone(v.Tips)
	}
	plan.ListRequest = request
	switch {
	case v.Shallow:
		plan.Kind = Shallow
	case plan.Mode == 1 && !(request.OnlyFile && request.FilterPath != ""):
		plan.Kind = Tree
	default:
		plan.Kind = Changes
	}
	return plan
}

// ForSide keeps the applied file and comparison when switching sides. The
// caller still owns the current list until the new file can be installed.
func (plan Read) ForSide(mode, side int, file gitread.File) Read {
	plan.ReadingTarget = plan.ReadingTarget.WithSide(side)
	plan.Kind, plan.Mode, plan.File, plan.PreserveOnFileError = Side, mode, file, true
	return plan
}

// TreeCache carries a detached copy from the file list, never its live index.
type TreeCache struct {
	Key             string
	Comparison      gitread.Comparison
	Changes         map[string]gitread.File
	StatisticsError string
	Folders         map[string][]gitread.File
	All             []gitread.File
	Whole           bool
}

func (plan Read) ForTree(key, current string, whole bool, known TreeCache) Read {
	path := plan.ListRequest.RestorePath
	if path == "" {
		path = current
	}
	plan.TreeKey, plan.Whole = key, whole
	request := detailread.TreeRequest{Revision: plan.Comparison.New, Path: path, Dirs: known.Folders, Full: known.All, FullLoaded: known.Whole, Whole: whole, ExactPath: plan.ListRequest.ExactPath}
	if c := plan.Comparison; c.Old != "" || c.Scope != "" {
		request.Comparison = &c
		if c.Scope == "" && known.Comparison == c && known.StatisticsError == "" {
			request.CachedChanges = known.Changes
		}
	}
	plan.TreeRequest = request
	return plan
}

func (r Result) Status() string {
	if r.Failure != nil {
		return "failed"
	}
	if r.ContentError != nil {
		return "content-failed"
	}
	return "ready"
}

func (plan Read) Notice(r Result) string {
	switch plan.Kind {
	case Shallow:
		return "浅克隆边界：父提交不在本地，无法计算此提交的变更；可查看文件树"
	case Changes:
		if len(r.Files) == 0 {
			return "此范围没有文件改动"
		}
		if r.SelectedFile.Path == "" {
			return "当前文件在此视图中不可见"
		}
	case Tree:
		if r.SelectedFile.Path == "" {
			if plan.TreeRequest.ExactPath && plan.TreeRequest.Path != "" {
				return "当前文件在此视图中不可见"
			}
			return "选择文件查看内容"
		}
	}
	return ""
}

// Effect retains the old side on failure and consumes just its request.
func (plan Read) Effect(repo *gitread.Repo, owner cmdkernel.Owner, before Reading, r Result) cmdkernel.Effect {
	name := "reading.failed"
	after := before
	if r.Failure == nil {
		name = "reading.applied"
		target := Position{Mode: plan.Mode, Side: plan.Side, Scope: plan.Scope, Path: r.SelectedFile.Path}
		if target.Path != "" {
			target.Revision, target.SourcePath = detailread.FileSource(repo, plan.Comparison, r.SelectedFile, plan.Scope, plan.Side)
		}
		after = target.Reading()
	} else {
		after.PendingMode, after.PendingSide = "", ""
	}
	return cmdkernel.Effect{Kind: name, Before: cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{ReadingFact.Of(&before)}}, After: cmdkernel.Target{Owner: owner, Facts: cmdkernel.Facts{ReadingFact.Of(&after)}}}
}
