package body

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/detailread"
	"xggit/internal/feature"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
	"xggit/internal/repopath"
)

type SelectRequest struct {
	Address
	Path string `json:"path"`
}

// Choice identifies the displayed version. A requested path is kept separate
// until its directory and document are both ready.
type Choice struct {
	readtarget.ReadingTarget
	Mode      int
	Full      bool
	Selection uint64
	Result    string
}

// FilePage describes one admission. None of the page's rows or documents are
// held in a completed selection.
type FilePage struct {
	Choice
	Repo                      *gitread.Repo
	Guard                     cmdkernel.Guard
	Document, Expansion       uint64
	Blocked, Current          string
	Known, Tree, Busy, Failed bool
}

func ValidateFile(name string, tree, known bool) error {
	if err := repopath.Validate(name); err != nil {
		return err
	}
	if !tree && !known {
		return fmt.Errorf("当前文件列表没有此路径；可切换到文件树")
	}
	return nil
}

// Selection keeps only a version key and path after completion.
type Selection struct {
	choice             Choice
	h                  SelectionHost
	repo               *gitread.Repo
	guard              cmdkernel.Guard
	version, expansion uint64
	path               string
	ready              bool
}

func prepareSelect(h Host, r SelectRequest) (feature.Intent[Host], error) {
	if r.Page == "" {
		return nil, fmt.Errorf("请明确指定页面 ID")
	}
	selected := h.FileSelection()
	p := selected.FilePage(r.Path)
	if p.Blocked != "" {
		return nil, fmt.Errorf("%s", p.Blocked)
	}
	if err := ValidateFile(r.Path, p.Tree, p.Known); err != nil {
		return nil, err
	}
	ready := r.Path == p.Current && !p.Busy && !p.Failed
	if !ready {
		if err := selected.HandoffFileInput(); err != nil {
			return nil, err
		}
		p = selected.FilePage(r.Path)
	}
	return &Selection{choice: p.Choice, h: selected, repo: p.Repo, guard: p.Guard, version: p.Document, expansion: p.Expansion, path: r.Path, ready: ready}, nil
}

func (v *Selection) Start(h Host) (feature.Start, error) {
	var binding *gitread.Binding
	if !v.ready {
		var err error
		binding, err = h.FileSelection().BindFile()
		if err != nil {
			return feature.Start{}, err
		}
	}
	target := cmdkernel.Target{Owner: v.guard.Owner, ObjectIDs: []string{v.choice.Comparison.Old, v.choice.Comparison.New}, Path: v.path, Side: fmt.Sprintf("%d:%d:%s", v.choice.Mode, v.choice.Side, v.choice.Scope)}
	return feature.Start{Target: target, Guard: v.guard, Binding: binding, Release: func() { v.repo, v.h = nil, nil }}, nil
}

func (v *Selection) matches(k Choice) bool {
	return k.ReadingTarget == v.choice.ReadingTarget && k.Mode == v.choice.Mode && k.Full == v.choice.Full && k.Selection == v.choice.Selection && (v.choice.Result == "" || k.Result == v.choice.Result)
}

func (v *Selection) live() cmdkernel.Guard {
	if v.h == nil {
		return cmdkernel.Guard{}
	}
	p := v.h.FilePage("")
	if !readtarget.SameComparison(p.Repo, v.repo, v.choice.Comparison, v.choice.Scope) || p.Document != v.version || !v.matches(p.Choice) {
		return cmdkernel.Guard{}
	}
	return p.Guard
}

func (v *Selection) TaskGuard(generation uint64) cmdkernel.Guard {
	g := v.live()
	if g.Owner.PageID != "" {
		g.Requests = []cmdkernel.RequestFence{{Lane: "file", Generation: generation}}
	}
	return g
}

func (v *Selection) Apply(h Host, e *cmdexec.Execution) error {
	if !v.guard.Matches(v.live()) {
		return fmt.Errorf("历史目标已失效")
	}
	return h.FileSelection().BeginFile(e, v.path, v.ready)
}

// SelectionInput contains the read-only list and Git services used by one task.
type SelectionInput struct {
	Reader  filecontent.Reader
	File    gitread.File
	Tree    bool
	Folders map[string][]gitread.File
	Blobs   gitread.DiffBlobHint
}

// SelectionRead freezes the request on the UI thread before dispatch. Even a
// canceled task can finish without consulting the released intent.
func (v *Selection) SelectionRead(input SelectionInput) func(context.Context) (filecontent.Selected, error) {

	target, repo := v.choice.ReadingTarget, v.repo
	selection := detailread.Selection{File: input.File}
	if input.Tree {
		selection.File = gitread.File{Path: v.path}
		selection.Dirs = input.Folders
		selection.Revision = v.choice.Comparison.New
	}
	req := target.FileRequest(v.choice.Mode, true)
	req.Blobs = input.Blobs
	return func(ctx context.Context) (filecontent.Selected, error) {
		result := input.Reader.Select(ctx, repo, selection, req)
		if result.Failure != nil {
			return result, result.Failure
		}
		if result.ContentError != nil {
			return result, result.ContentError
		}
		return result, target.CheckWorkingFileBase(ctx, repo)
	}
}

// Requested returns metadata for the bounded execution list, even after its
// last task released all services and repository references.
func (v *Selection) Requested(k Choice, g cmdkernel.Guard) (string, bool) {

	if v == nil || !v.matches(k) || !v.guard.Matches(g) {
		return "", false
	}
	return v.path, true
}

type Publication struct {
	Guard     cmdkernel.Guard
	Effects   []cmdkernel.Effect
	Expansion uint64
}

// CheckSelection verifies the page, the active job and the precise source on
// which the returned data was read. Only the host can install all three parts
// (tree, current path and document) together in the original kernel commit.
func (v *Selection) CheckSelection(target cmdkernel.Target, binding *gitread.Binding, current string, result *filecontent.Selected, task, validTask, validTree bool) (Publication, error) {

	if v == nil {
		return Publication{}, fmt.Errorf("文件选择缺少原执行")
	}
	g := v.live()
	if !v.guard.Matches(g) {
		return Publication{}, fmt.Errorf("文件选择目标已变化")
	}
	if result != nil {
		if !task || !validTask {
			return Publication{}, fmt.Errorf("文件选择读取已失效")
		}
		chosen, content := result.Selection.File, result.Content
		rev, path := detailread.FileSource(v.repo, v.choice.Comparison, chosen, v.choice.Scope, v.choice.Side)
		if result.Selection.Dirs != nil && !validTree {
			return Publication{}, fmt.Errorf("原文件树已变化")
		}
		if chosen.Path != v.path || content == nil || content.Repo != v.repo || content.Binding != binding || content.Revision != rev || content.Path != path {
			return Publication{}, fmt.Errorf("文件内容与原请求不匹配")
		}
	} else if !v.ready || task {
		return Publication{}, fmt.Errorf("缺少已读取的文件")
	}
	before := target.Clone()
	before.Path = current
	facts := []cmdkernel.Effect{{Kind: "file.selected", Before: before, After: target.Clone()}}
	return Publication{Guard: g, Effects: facts, Expansion: v.expansion}, nil
}
