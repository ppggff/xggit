package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
)

func TestFileSortSiblingsAndFolds(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	p.files = []gitread.File{{Path: "b.txt"}, {Path: "z/sub/file.txt"}, {Path: "a/b.txt"}, {Path: "a/Z/sub/f.txt"}, {Path: "a/A.txt"}, {Path: "C.txt"}}
	original := slices.Clone(p.files)
	p.buildTree()
	check := func(roots, nested []string) {
		t.Helper()
		if !slices.Equal(p.roots, roots) || !slices.Equal(p.children["a"], nested) || !slices.Equal(original, p.files) {
			t.Fatal(p.roots, p.children, p.files)
		}
	}
	check([]string{"b.txt", "z/sub", "a", "C.txt"}, []string{"a/b.txt", "a/Z/sub", "a/A.txt"})
	p.fileOptions = filelist.OrderChange(filelist.Order{FoldersFirst: true}).Apply(p.fileOptions)
	p.buildTree()
	check([]string{"z/sub", "a", "b.txt", "C.txt"}, []string{"a/Z/sub", "a/b.txt", "a/A.txt"})
	p.fileOptions = filelist.OrderChange(filelist.Order{Sort: "name", FoldersFirst: p.fileOptions.Order().FoldersFirst}).Apply(p.fileOptions)
	p.buildTree()
	check([]string{"a", "z/sub", "b.txt", "C.txt"}, []string{"a/Z/sub", "a/A.txt", "a/b.txt"})
	p.fileOptions = filelist.OrderChange(filelist.Order{Sort: "name-desc", FoldersFirst: p.fileOptions.Order().FoldersFirst}).Apply(p.fileOptions)
	p.buildTree()
	check([]string{"z/sub", "a", "C.txt", "b.txt"}, []string{"a/Z/sub", "a/b.txt", "a/A.txt"})
	var paths []string
	for f := range p.fileList().orderedFiles() {
		paths = append(paths, f.Path)
	}
	if !slices.Equal(paths, []string{"z/sub/file.txt", "a/Z/sub/f.txt", "a/b.txt", "a/A.txt", "C.txt", "b.txt"}) {
		t.Fatal(paths)
	}
	p.currentPath = "a/Z/sub/f.txt"
	if prev, _ := p.fileList().adjacent(true); prev != "z/sub/file.txt" {
		t.Fatal(prev)
	}
	if next, _ := p.fileList().adjacent(false); next != "a/b.txt" {
		t.Fatal(next)
	}
	p.fileOptions = p.fileOptions.WithFilter("txt")
	p.buildTree()
	p.openDirs.Remove("a")
	p.fileOptions = filelist.OrderChange(filelist.Order{Sort: "name", FoldersFirst: p.fileOptions.Order().FoldersFirst}).Apply(p.fileOptions)
	p.rebuildFileTree(false)
	if p.openDirs.Has("a") || !p.openDirs.Has("z/sub") {
		t.Fatal("sort changed manual fold while filtering")
	}
	p.fileOptions = filelist.LayoutChange(true, false).Apply(p.fileOptions)
	p.buildTree()
	if !slices.Equal(p.roots, []string{"a/A.txt", "a/b.txt", "a/Z/sub/f.txt", "b.txt", "C.txt", "z/sub/file.txt"}) {
		t.Fatal(p.roots)
	}
}

func TestFilesViewSortCommandsMenuAndRestore(t *testing.T) {
	a, p, wait := readingFixture(t)
	old, body, path := fileTreeToken(p), p.body, p.currentPath
	r := readRun(t, a, wait, "files.sort", cmdexec.Args{Sort: "name-desc", ProjectionToken: old})
	e := r.Receipts[0].Effects[0]
	if e.Kind != "files.view.applied" || fileTreeFact.In(e.Before).Sort != "default" || fileTreeFact.In(e.After).Sort != "name-desc" || p.body != body || p.currentPath != path || !slices.Equal(p.roots, []string{"README.md", "other.txt"}) {
		t.Fatal(e, p.roots)
	}
	for _, args := range []cmdexec.Args{{}, {Sort: "bogus"}, {Sort: "name", ProjectionToken: old}} {
		args.Page = p.id
		if got := a.ExecuteUICommand(a.pageCommandRequest("files.sort", string(cmdexec.EncodeArgs(args)))); got.Status == "completed" || got.Status == "accepted" || p.fileOptions.Order().Sort != "name-desc" {
			t.Fatal(got)
		}
	}
	readRun(t, a, wait, "detail.mode", cmdexec.Args{Mode: "tree"})
	if !slices.Equal(p.roots, []string{"README.md", "other.txt", "linked", "deep"}) {
		t.Fatal(p.roots)
	}
	model, seq := p.directory, p.treeJob.Seq
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.filesView(c, p) }, 360, 420)
	choose := func(name string) {
		t.Helper()
		if err := tt.Click("排列"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		got, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
		if got.CommandID != "files.sort" || got.Status != "completed" {
			t.Fatal(got)
		}
	}
	choose("文件夹优先")
	state := a.UIState().Repositories[0].Pages[0].FilesView
	if state.Sort != "name-desc" || !state.FoldersFirst || !slices.Equal(p.roots, []string{"deep", "README.md", "other.txt", "linked"}) || model != p.directory || seq != p.treeJob.Seq {
		t.Fatal(state, p.roots)
	}
	choose("名称升序")
	if !slices.Equal(p.roots, []string{"deep", "linked", "other.txt", "README.md"}) {
		t.Fatal(p.roots)
	}
	saved := roundTripFindPage(t, capturePage(p))
	restored := newPage(p.repo, "new", "history")
	applyPageInputs(restored, saved)
	if restored.fileOptions.Order().Sort != "name" || !restored.fileOptions.Order().FoldersFirst {
		t.Fatal(saved)
	}
	readRun(t, a, wait, "files.layout", cmdexec.Args{Mode: "list"})
	readRun(t, a, wait, "files.layout", cmdexec.Args{Mode: "tree"})
	if !p.fileOptions.Order().FoldersFirst || p.fileOptions.Order().Sort != "name" {
		t.Fatal("layout lost sort")
	}
	readRun(t, a, wait, "files.sort", cmdexec.Args{Sort: "default", FoldersFirst: cmdexec.Bool(false)})
	if p.fileOptions.Order().Sort != filelist.SortDefault || p.fileOptions.Order().FoldersFirst {
		t.Fatal("reset failed")
	}
}

func TestFilesViewSortDuringDirectoryRead(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", cmdexec.Args{Mode: "tree"})
	q := fileSelectionQueue(a)
	pending := a.ExecuteUICommand(a.pageCommandRequest("files.layout", `{"mode":"list"}`))
	if pending.Status != "accepted" || !p.treeJob.Busy {
		t.Fatal(pending)
	}
	seq := p.treeJob.Seq
	readRun(t, a, wait, "files.sort", cmdexec.Args{Sort: "name-desc", FoldersFirst: cmdexec.Bool(true)})
	if !p.treeJob.Busy || p.treeJob.Seq != seq || p.fileOptions.Flat() || p.roots[0] != "deep" {
		t.Fatal("reordering interrupted directory read", p.roots)
	}
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(pending.RequestID)
	if done.Status != "completed" || !p.fileOptions.Flat() || !p.fileOptions.Order().FoldersFirst || !slices.Equal(p.roots, []string{"README.md", "other.txt", "linked", "deep/nested/你好 file.go"}) {
		t.Fatal(done.Status, p.roots)
	}
	if after := fileTreeFact.In(done.Receipts[0].Effects[0].After); after.Sort != "name-desc" || !after.FoldersFirst {
		t.Fatal(after)
	}
}

func TestDefaultFileOrderFollowsLazyTree(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", cmdexec.Args{Mode: "tree"})
	for _, dir := range []string{"deep", "deep/nested"} {
		readRun(t, a, wait, "tree.expand", cmdexec.Args{Tree: "files", Target: dir, Expanded: cmdexec.Bool(true)})
	}
	const child = "deep/nested/你好 file.go"
	original := slices.Clone(p.files)
	check := func() {
		t.Helper()
		var paths []string
		for file := range p.fileList().orderedFiles() {
			paths = append(paths, file.Path)
		}
		if !slices.Equal(paths, []string{"README.md", child, "linked", "other.txt"}) || !slices.Equal(original, p.files) {
			t.Fatal(paths, p.files)
		}
	}
	check()
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.filesView(c, p) }, 360, 420)
	n, found := tt.Find("你好 file.go")
	root, ok := tt.Find("other.txt")
	if !found || !ok || n.Y >= root.Y {
		t.Fatal(n, root, tt.Texts())
	}
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: child})
	if next, reason := p.fileList().adjacent(false); next != "linked" || reason != "" {
		t.Fatal(next, reason)
	}
	readRun(t, a, wait, "files.sort", cmdexec.Args{Sort: "name"})
	readRun(t, a, wait, "files.sort", cmdexec.Args{Sort: "default"})
	readRun(t, a, wait, "tree.expand", cmdexec.Args{Tree: "files", Target: "deep", Expanded: cmdexec.Bool(false)})
	check()
	if p.currentPath != child {
		t.Fatal(p.currentPath)
	}
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "linked"})
	if prev, reason := p.fileList().adjacent(true); prev != child || reason != "" {
		t.Fatal(prev, reason)
	}
}

func TestChangedFileAndDirectorySharePath(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	paths := []string{"base/dir/inner", "base/dir", "base/node", "base/node/new", "other"}
	for _, name := range paths {
		p.files = append(p.files, gitread.File{Path: name})
	}
	for _, flat := range []bool{false, true} {
		for _, order := range []string{"", "name", "name-desc"} {
			for _, first := range []bool{false, true} {
				p.fileOptions = filelist.LayoutChange(flat, false).Apply(filelist.OrderChange(filelist.Order{Sort: order, FoldersFirst: first}).Apply(p.fileOptions))
				p.buildTree()
				var got []string
				for f := range p.fileList().orderedFiles() {
					got = append(got, f.Path)
				}
				if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(paths))) {
					t.Fatalf("flat=%v sort=%q folders=%v: %v", flat, order, first, got)
				}
				for i, name := range got {
					p.currentPath = name
					if next, code := p.fileList().adjacent(false); i+1 < len(got) && (next != got[i+1] || code != "") {
						t.Fatal(name, next, code)
					}
					if prev, code := p.fileList().adjacent(true); i > 0 && (prev != got[i-1] || code != "") {
						t.Fatal(name, prev, code)
					}
				}
			}
		}
	}
	p.fileOptions = filelist.LayoutChange(false, false).Apply(p.fileOptions).WithFilter("base/dir")
	p.buildTree()
	if !p.openDirs.Has("base/dir") || len(slices.Collect(p.fileList().orderedFiles())) != 2 {
		t.Fatal("filter lost directory or file")
	}
	p.fileOptions = p.fileOptions.WithFilter("")
	p.buildTree()
	if p.openDirs.Has("base/dir") || len(slices.Collect(p.fileList().orderedFiles())) != len(paths) {
		t.Fatal("clearing filter lost rows or changed expansion")
	}
}
