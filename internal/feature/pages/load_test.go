package pages

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"xggit/internal/detailread"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

func TestLoadUsesTheSameTargetForListContentAndFixedEnds(t *testing.T) {
	ctx := t.Context()
	target := readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: "a", New: "b"}, SinglePath: "prior"}
	p := NewState("id", "file", pagekind.Compare).WithTarget(target).WithCommit(gitread.Commit{OID: "b", Parents: []string{"a"}})
	endpoints := [2]gitread.Commit{{OID: "a"}, {OID: "b"}}
	v := p.Pinned(endpoints)
	if v.SinglePath != "" || v.Comparison != target.Comparison || v.Commit.OID != "b" || v.Endpoints[0].OID != "a" {
		t.Fatal(v)
	}
	v.Commit.Parents[0] = "other"
	if p.ParentAt(0) != "a" {
		t.Fatal("pin borrowed the page")
	}
	v = Load{ReadingTarget: target}
	if got := v.EmptyChangeNotice(); got != "此范围没有文件改动" {
		t.Fatal(got)
	}
	v.SelectSide(1)
	content := &filecontent.Content{Path: "renamed"}
	selectFile := func(_ context.Context, _ *gitread.Repo, sel detailread.Selection, r detailread.FileRequest) filecontent.Selected {
		if sel.Changes == nil || !sel.Changes.SingleChange || sel.Changes.FilterPath != "prior" || !sel.Changes.OnlyFile || !sel.Changes.ListOnly || !sel.Changes.WithoutStatistics || r.Comparison != target.Comparison || !r.Strict || r.Side != 1 {
			t.Fatal(sel, r)
		}
		file := gitread.File{Path: "renamed", OldPath: "prior"}
		return filecontent.Selected{Selection: detailread.SelectionResult{File: file, Files: []gitread.File{file}}, Content: content}
	}
	ops := LoadSources{ResolveWorkingBase: noWorkingBase, Select: selectFile, ReadFixedEnds: func(_ context.Context, _ *gitread.Repo, c gitread.Comparison, _ gitread.Commit) [2]gitread.Commit {
		if c != target.Comparison {
			t.Fatal(c)
		}
		return endpoints
	}}
	if err := v.Prepare(ctx, ops, nil, LoadPolicy{ListOnly: true}); err != nil || v.SelectedFile.Path != "renamed" || v.SinglePath != "renamed" || v.Mode != 0 || v.Content != content || v.Endpoints[1].OID != "b" {
		t.Fatal(v, err)
	}
	if v.EmptyChangeNotice() != "" || (Load{Files: v.Files}).EmptyChangeNotice() != "" || (Load{Content: content}).EmptyChangeNotice() != "" {
		t.Fatal("a populated comparison or unchanged source received an empty notice")
	}
	ops.Select = func(_ context.Context, _ *gitread.Repo, sel detailread.Selection, r detailread.FileRequest) filecontent.Selected {
		if sel.File.Path != "prior" || sel.File.OldPath != "prior" || sel.Changes != nil || r.Mode != 1 || r.Comparison != (gitread.Comparison{Old: "src", New: "src"}) {
			t.Fatal(sel, r)
		}
		return filecontent.Selected{Selection: detailread.SelectionResult{File: sel.File}, Content: content}
	}
	ops.ReadFixedEnds = nil
	v = Load{ReadingTarget: target}
	if err := v.Prepare(ctx, ops, nil, LoadPolicy{SourceVersion: "src"}); err != nil || len(v.Files) != 1 || v.Files[0].Path != "prior" || v.Mode != 1 {
		t.Fatal(v, err)
	}
}

func noWorkingBase(context.Context, *gitread.Repo, readtarget.ReadingTarget, gitread.Commit) (*readtarget.WorkingBase, error) {
	return nil, nil
}

func TestLoadRejectsPartialFilesAndChangedHead(t *testing.T) {
	ctx := t.Context()
	fail := errors.New("lookup failed")
	target := readtarget.ReadingTarget{Comparison: gitread.Comparison{New: "rev"}, SinglePath: "single"}
	for _, s := range []filecontent.Selected{{Failure: fail}, {ContentError: fail}, {}} {
		load := Load{ReadingTarget: target}
		ops := LoadSources{ResolveWorkingBase: noWorkingBase, Select: func(_ context.Context, _ *gitread.Repo, sel detailread.Selection, r detailread.FileRequest) filecontent.Selected {
			if sel.Changes == nil || sel.Changes.Mode != 1 || r.Mode != 1 {
				t.Fatal(sel, r)
			}
			return s
		}}
		err := load.Prepare(ctx, ops, nil, LoadPolicy{})
		if s.Failure != nil || s.ContentError != nil {
			if err != fail {
				t.Error(err)
			}
		} else if err == nil || err.Error() != "页面目标已变化，请重新选择" {
			t.Fatal(err)
		}
	}
	v := Load{ReadingTarget: target}
	var base *readtarget.WorkingBase
	ops := LoadSources{ResolveWorkingBase: func(context.Context, *gitread.Repo, readtarget.ReadingTarget, gitread.Commit) (*readtarget.WorkingBase, error) {
		if base == nil {
			return nil, fail
		}
		return base, nil
	}}
	if err := v.Prepare(ctx, ops, nil, LoadPolicy{}); err != fail {
		t.Fatal(err)
	}
	base = &readtarget.WorkingBase{Target: readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: "changed"}}}
	if err := v.Prepare(ctx, ops, nil, LoadPolicy{File: gitread.File{Path: "single"}}); err != gitread.ErrReadHeadChanged {
		t.Fatal(err)
	}
	// The final check must re-read HEAD after the selected content was
	// prepared. A real unborn branch has no object matching the old head.
	dir := t.TempDir()
	cmd := exec.CommandContext(ctx, "git", "init", "-q", dir)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	repo := &gitread.Repo{Path: dir, Head: "changed"}
	ops.Select = func(context.Context, *gitread.Repo, detailread.Selection, detailread.FileRequest) filecontent.Selected {
		return filecontent.Selected{}
	}
	ops.ReadFixedEnds = func(context.Context, *gitread.Repo, gitread.Comparison, gitread.Commit) [2]gitread.Commit {
		return [2]gitread.Commit{}
	}
	if err := v.Prepare(ctx, ops, repo, LoadPolicy{}); err != gitread.ErrReadHeadChanged {
		t.Fatal(err)
	}
}

func TestOnlyACompletedComparisonAcceptsARename(t *testing.T) {
	p := NewState("", "", pagekind.Compare).WithSinglePath("old")
	changes := []gitread.File{{Path: "next", OldPath: "old"}}
	if v, ok := p.ListedTarget(false, changes); !ok || v.SinglePath != "next" || p.SinglePath() != "old" {
		t.Fatal(v)
	}
	for _, tc := range []struct {
		s        State
		visiting bool
		files    []gitread.File
	}{
		{p, true, changes}, {p.WithKind(pagekind.File), false, changes}, {p, false, nil}, {p.WithSinglePath("other"), false, changes},
	} {
		if v, ok := tc.s.ListedTarget(tc.visiting, tc.files); ok || v != tc.s.ReadingTarget() {
			t.Fatal(tc, v)
		}
	}
}
