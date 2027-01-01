package body

import (
	"slices"
	"strings"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"

	"github.com/egoist/mygo/ui/editor"
)

func surfaceFixture() (MenuBuilder, SurfaceInput, map[string]MenuInput) {
	entries := map[string]MenuInput{}
	f := MenuBuilder{Text: func(s string) string { return s }, Short: func(s string) string { return s[:min(len(s), 5)] },
		Register: func(id string, args MenuInput, fixed string, disabled bool) string {
			if fixed == "" {
				fixed = id + ":" + cmdkernel.Key(args)
			}
			if !disabled {
				entries[fixed] = args
			}
			return fixed
		}}
	in := SurfaceInput{Kind: pagekind.History, Path: "folder/n.md", Files: 2,
		File:       gitread.File{Path: "folder/n.md", OldPath: "old", Stats: &gitread.LineStats{Added: 3, Deleted: 2}},
		Comparison: gitread.Comparison{Old: "old", New: "new", IgnoreSpace: true}, Markdown: true,
		Context: "3", DiffToken: "window", Sides: []string{"new", "old"},
		Locate: func(side int) FileActions {
			return FileActions{HistoryAvailable: true, HistoryRevision: "deleted", HistoryPath: "file",
				BlameAvailable: side == 1, BlameRevision: []string{"", "parent"}[side], BlamePath: []string{"", "before"}[side]}
		},
	}
	return f, in, entries
}

func TestSurfaceMenuAdmitsOnlyDeclaredAddressesAndOfferedItems(t *testing.T) {
	f, in, entries := surfaceFixture()
	item := MenuInput{Columns: "1"}
	global := item.Addressed("repo.open", feature.TargetPolicy{}, "repo", "page")
	if global.Repository != "" || global.Page != "" {
		t.Fatal(global)
	}
	policy, _, _, _ := (feature.Definition{Parameters: []feature.Parameter{{Name: "repository"}, {Name: "page"}}}).TargetParameters()
	v := item.Addressed("editor.configure", policy, "repo", "page")
	if v.Scope != "page" || v.Repository != "repo" || v.Page != "page" || item.Page != "" {
		t.Fatal("page address", v)
	}
	path := f.CopyPath("absolute", "path", "a", "actual")
	if entries[path.Key].Revision != cmdkernel.Key("actual") {
		t.Fatal("copy identity")
	}
	source := sourceForPlacement(t)
	in.Preview = 2
	m := source.Surface(f, &in)
	if m.BasePath != "n.md" || m.FileStats != "+3 −2" || !m.Markdown || !m.TOC || len(m.Views) != 2 || !m.Views[1].Selected || m.Ignore.Key == "" || entries["copy-path"].Target != in.Path {
		t.Fatal("markdown surface")
	}
	if len(m.FileMenu) != 4 || !m.FileMenu[1].Disabled || entries[m.FileMenu[0].Key].Revision != "deleted" || entries[m.FileMenu[3].Children[1].Key].Path != "before" {
		t.Fatal("public file actions", m.FileMenu)
	}
	if _, ok := entries[m.FileMenu[1].Key]; ok {
		t.Fatal("disabled blame registered")
	}
	in.Scope = "conflicts"
	in.Sides = []string{"worktree", "base", "ours", "theirs"}
	in.Side = 2
	m = source.Surface(f, &in)
	if len(m.FileMenu) != 2 || len(m.Sides) != 4 || !m.Sides[2].Selected || m.Sides[2].Label != "我方" {
		t.Fatal("conflict actions", m.Sides)
	}
	in.File.Stats.Binary = true
	in.Notice = "文件重命名"
	m = source.Surface(f, &in)
	if m.FileStats != "二进制" || !strings.HasPrefix(m.Message, "old → folder/n.md") {
		t.Fatal(m.Message)
	}
	in.Notice = "二进制文件 · 无文本差异预览"
	m = source.Surface(f, &in)
	if !m.HideContent || m.Views != nil || m.TOC || m.Markdown || m.FileStats != "" {
		t.Fatal("binary view")
	}
	in.Path = ""
	if x := source.Surface(f, &in); x.BasePath != "" || !x.Options[0].Disabled {
		t.Fatal("empty path")
	}
}
func TestDiffMenuUsesOneReadingAndKeepsControlsOnOriginalSide(t *testing.T) {
	f, in, requests := surfaceFixture()
	in.Kind, in.Explicit = pagekind.Compare, true
	in.Revealed = [][2]int{{1, 4}}
	patch := editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1, Lines: []string{"-a", "+b"}}}}
	m, err := filereading.New(filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true}, patch, nil), false)
	if err != nil {
		t.Fatal(err)
	}
	s := New().WithModel(m)
	if !s.ReaderVisible(in.Kind, 0, "old", func() int { return 0 }) || s.ReaderVisible(in.Kind, 0, "old", func() int { return 1 }) || !s.ReaderVisible(in.Kind, 0, "new", nil) {
		t.Fatal("layout allowed wrong reader")
	}
	v := s.Surface(f, &in)
	if len(v.FileMenu) != 5 || v.Columns.Icon != "diff-double" || !v.Columns.Selected || len(v.Options[3].Children) != len(preferences.DiffContexts) {
		t.Fatal("double columns")
	}
	for _, item := range append(slices.Clone(v.Options[1:3]), v.Options[3].Children...) {
		if requests[item.Key].ProjectionToken != "window" {
			t.Fatal("foreign context", item.Label)
		}
	}
	in.Layout, in.Context = 1, "full"
	v = s.Surface(f, &in)
	if v.Columns.Icon != "diff-single" || requests[v.Options[1].Key].Direction != "collapse" || !v.Options[1].Checked {
		t.Fatal("full context")
	}
}

func TestSurfaceKeepsLargeImageAndModuleTargetsDistinct(t *testing.T) {
	f, in, requests := surfaceFixture()
	in.Preview = 2
	in.Markdown = false
	img := New().WithContent(&filecontent.Content{ImageData: "image"}, 0).WithZoom(1.5, true)
	if v := img.Surface(f, &in); !v.HasImage || !v.ImageFit || v.ZoomReset.Label != "150%" || requests[v.Fit.Key].Direction != "fit" {
		t.Fatal("image controls")
	}
	if v := New().Surface(f, &in); v.EmptyText == "" {
		t.Fatal("missing unavailable preview")
	}
	in.Preview = 0
	in.Notice = "文件模式 · 755"
	small := New().WithNotice(nil, true, 500, gitread.MaxOutput+1)
	if v := small.Surface(f, &in); v.Load.Label != "加载所选源码" || v.SelectedSize == "" || v.LimitNotice == "" || v.Message != in.Notice || v.EmptyText == "" {
		t.Fatal("source-only notice")
	}
	if v := New().WithNotice(nil, true, gitread.MaxOutput+1, 0).Surface(f, &in); v.Load.Key != "" || v.LimitNotice == "" {
		t.Fatal("oversize accepted")
	}
	for n, want := range map[int64]string{-1: "大小未知", 24: "24 字节", 1024: "1.0 KiB", 1 << 20: "1.0 MiB"} {
		if PreviewSize(n, f.Text) != want {
			t.Fatal(n)
		}
	}
	in.Remote = true
	m := gitread.SubmoduleInfo{Path: "sub", Recorded: "abcdef", LocalHead: "abcde1", LocalPath: "sub/repo"}
	v := New().WithNotice(&m, false, 0, 0).Surface(f, &in)
	if v.ModuleState != "远端未初始化" || v.OpenModule.Key != "" {
		t.Fatal("uninitialized module")
	}
	m.Initialized, m.Dirty = true, true
	in.ParentID = func(id string, ids []string, length int) string {
		if len(ids) != 2 {
			t.Fatal(ids)
		}
		return id
	}
	v = New().WithNotice(&m, false, 0, 0).Surface(f, &in)
	if v.HeadShort == v.RecordedShort || !strings.Contains(v.ModuleState, "远端有未提交改动") || v.ModuleMissing == "" || requests[v.OpenModule.Key].Path != m.LocalPath {
		t.Fatal("ambiguous or wrong module")
	}
}
func TestWorkingSurfaceSeparatesScopeAndFilterEmptiness(t *testing.T) {
	f, in, requests := surfaceFixture()
	in.Kind, in.Scope, in.Notice = pagekind.Working, "conflicts", "此范围没有文件改动"
	counts := map[string]int{"staged": 0, "unstaged": 0, "all": 0, "untracked": 0, "conflicts": 0}
	in.Counts = func() map[string]int { return counts }
	if v := New().Surface(f, &in); v.EmptyTitle != "工作区干净" || v.EmptyAction.Key != "" {
		t.Fatal("clean working tree")
	}
	counts["all"] = 2
	if v := New().Surface(f, &in); v.EmptyTitle != "没有冲突" || requests[v.EmptyAction.Key].Scope != "all" {
		t.Fatal("scope")
	}
	in.NoMatches = true
	if v := New().Surface(f, &in); v.EmptyTitle != "没有匹配的文件" || !v.HideContent || requests[v.EmptyAction.Key].Query == nil {
		t.Fatal("filter")
	}
	in.Failure, in.ErrorLabel = "missing", "read failed"
	if v := New().Surface(f, &in); v.ErrorTip != "missing" || v.Error != "read failed" || v.EmptyTitle == "没有匹配的文件" {
		t.Fatal("read failure")
	}
}
func TestArtifactSurfaceRequiresTheVisibleCommit(t *testing.T) {
	f, _, requests := surfaceFixture()
	in := ArtifactInput{Comparison: gitread.Comparison{Old: "a", New: "b"}, Commit: gitread.Commit{OID: "b", Author: " Dev ", Message: "subject\nbody"}, Failure: "error", ErrorLabel: "label", Notice: "info"}
	s := sourceForPlacement(t).WithArtifact("mail-patch", "name").WithRaw([]byte("patch"))
	v := s.ArtifactSurface(f, in)
	if v.ArtifactSummary != "Dev · subject body" || v.Error != "label" || v.Message != "info" || requests[v.Next.Key].Revision != cmdkernel.Key("patch") {
		t.Fatal("mail artifact", v.ArtifactSummary)
	}
	in.Commit.OID = "c"
	if s.ArtifactSurface(f, in).ArtifactSummary != "" {
		t.Fatal("another commit")
	}
	for _, kind := range []string{"patch", "unified"} {
		v = New().WithArtifact(kind, "file").ArtifactSurface(f, in)
		if !v.Next.Disabled || !v.Previous.Disabled || !v.HideContent {
			t.Fatal("missing artifact")
		}
	}
}

func TestSurfaceObservesOnlyVisibleDiffAndFilteredRoots(t *testing.T) {
	in := SurfaceInput{Kind: pagekind.Working}
	in.Observe(New(), SurfaceSources{})
	if in.NoMatches {
		t.Fatal("unfiltered working tree")
	}
	in.Observe(New(), SurfaceSources{Filter: "x", Roots: func() int { return 0 }})
	if !in.NoMatches {
		t.Fatal("missing empty working filter")
	}
	in.Observe(New(), SurfaceSources{Filter: "x", Roots: func() int { return 1 }})
	if in.NoMatches {
		t.Fatal("matching working filter")
	}
	m, err := filereading.New(filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true}, editor.FilePatch{}, nil), false)
	if err != nil {
		t.Fatal(err)
	}
	s := New().WithModel(m)
	in = SurfaceInput{Kind: pagekind.Compare, Preview: 1}
	in.Observe(s, SurfaceSources{})
	if in.DiffToken != "" {
		t.Fatal("hidden diff")
	}
	in.Preview = 0
	pose := s.Reading()
	pose.Diff.Revealed = [][2]int{{1, 2}}
	page := Page{State: s, DiffID: "id", Path: "file"}
	in.Observe(s, SurfaceSources{Filter: "unused", Context: "3", Pose: func() filebodyview.Reading { return pose }, Compared: func() bool { return true }, Page: func() Page { return page }})
	if !in.Explicit || in.DiffToken != page.DiffTokenAt(pose) || in.Context != s.EffectiveContext("3") || len(in.Revealed) != 1 {
		t.Fatal(in)
	}
}
