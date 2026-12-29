package app

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/files"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
)

func TestFileSortSiblingsAndFolds(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	p.files = p.files.WithFiles([]gitread.File{{Path: "b.txt"}, {Path: "z/sub/file.txt"}, {Path: "a/b.txt"}, {Path: "a/Z/sub/f.txt"}, {Path: "a/A.txt"}, {Path: "C.txt"}}, p.Mode() == 1)
	original := slices.Clone(p.files.Files())
	p.files = p.files.Arranged(p.Mode() == 1, true)
	check := func(roots, nested []string) {
		t.Helper()
		if !slices.Equal(p.files.Tree().Roots(), roots) || !slices.Equal(p.fileRows("a"), nested) || !slices.Equal(original, p.files.Files()) {
			t.Fatal(p.files.Tree().Roots(), p.fileRows("a"), p.files.Files())
		}
	}
	check([]string{"b.txt", "z/sub", "a", "C.txt"}, []string{"a/b.txt", "a/Z/sub", "a/A.txt"})
	p.files = p.files.WithOptions(filelist.OrderChange(filelist.Order{FoldersFirst: true}).Apply(p.files.Options()))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	check([]string{"z/sub", "a", "b.txt", "C.txt"}, []string{"a/Z/sub", "a/b.txt", "a/A.txt"})
	p.files = p.files.WithOptions(filelist.OrderChange(filelist.Order{Sort: "name", FoldersFirst: p.files.Options().Order().FoldersFirst}).Apply(p.files.Options()))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	check([]string{"a", "z/sub", "b.txt", "C.txt"}, []string{"a/Z/sub", "a/A.txt", "a/b.txt"})
	p.files = p.files.WithOptions(filelist.OrderChange(filelist.Order{Sort: "name-desc", FoldersFirst: p.files.Options().Order().FoldersFirst}).Apply(p.files.Options()))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	check([]string{"z/sub", "a", "C.txt", "b.txt"}, []string{"a/Z/sub", "a/b.txt", "a/A.txt"})
	var paths []string
	for f := range p.files.InOrder() {
		paths = append(paths, f.Path)
	}
	if !slices.Equal(paths, []string{"z/sub/file.txt", "a/Z/sub/f.txt", "a/b.txt", "a/A.txt", "C.txt", "b.txt"}) {
		t.Fatal(paths)
	}
	p.installPageState(p.WithPath("a/Z/sub/f.txt"))
	if prev, _ := listOf(p).Adjacent(true); prev != "z/sub/file.txt" {
		t.Fatal(prev)
	}
	if next, _ := listOf(p).Adjacent(false); next != "a/b.txt" {
		t.Fatal(next)
	}
	p.files = p.files.WithOptions(p.files.Options().WithFilter("txt"))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	p.files = p.files.Closing("a")
	p.files = p.files.WithOptions(filelist.OrderChange(filelist.Order{Sort: "name", FoldersFirst: p.files.Options().Order().FoldersFirst}).Apply(p.files.Options()))
	p.files = p.files.Arranged(p.Mode() == 1, false)
	if p.files.Opened("a") || !p.files.Opened("z/sub") {
		t.Fatal("sort changed manual fold while filtering")
	}
	p.files = p.files.WithOptions(filelist.LayoutChange(true, false).Apply(p.files.Options()))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	if !slices.Equal(p.files.Tree().Roots(), []string{"a/A.txt", "a/b.txt", "a/Z/sub/f.txt", "b.txt", "C.txt", "z/sub/file.txt"}) {
		t.Fatal(p.files.Tree().Roots())
	}
}

func TestFilesViewSortCommandsMenuAndRestore(t *testing.T) {
	a, p, wait := readingFixture(t)
	old, body, path := fileTreeToken(p), p.fileBody.Model(), p.CurrentPath()
	r := readRun(t, a, wait, "files.sort", filesExample{Sort: "name-desc", ProjectionToken: old})
	e := r.Receipts[0].Effects[0]
	if e.Kind != "files.view.applied" || files.ListFact.In(e.Before).Sort != "default" || files.ListFact.In(e.After).Sort != "name-desc" || p.fileBody.Model() != body || p.CurrentPath() != path || !slices.Equal(p.files.Tree().Roots(), []string{"README.md", "other.txt"}) {
		t.Fatal(e, p.files.Tree().Roots())
	}
	for _, args := range []filesExample{{}, {Sort: "bogus"}, {Sort: "name", ProjectionToken: old}} {
		args.Page = p.ID()
		if got := a.ExecuteUICommand(a.pageCommandRequest("files.sort", string(cmdexec.EncodeArgs(args)))); got.Status == "completed" || got.Status == "accepted" || p.files.Options().Order().Sort != "name-desc" {
			t.Fatal(got)
		}
	}
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	if !slices.Equal(p.files.Tree().Roots(), []string{"README.md", "other.txt", "linked", "deep"}) {
		t.Fatal(p.files.Tree().Roots())
	}
	model, seq := p.files.Directory(), p.treeJob.Seq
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
		got, _ := a.UICommandResult(a.commands.LatestID())
		if got.CommandID != "files.sort" || got.Status != "completed" {
			t.Fatal(got)
		}
	}
	choose("文件夹优先")
	state := a.UIState().Repositories[0].Pages[0].FilesView
	if state.Sort != "name-desc" || !state.FoldersFirst || !slices.Equal(p.files.Tree().Roots(), []string{"deep", "README.md", "other.txt", "linked"}) || model != p.files.Directory() || seq != p.treeJob.Seq {
		t.Fatal(state, p.files.Tree().Roots())
	}
	choose("名称升序")
	if !slices.Equal(p.files.Tree().Roots(), []string{"deep", "linked", "other.txt", "README.md"}) {
		t.Fatal(p.files.Tree().Roots())
	}
	saved := roundTripFindPage(t, capturePage(p))
	restored := newPage(p.repo, "new", "history")
	applyPageInputs(restored, saved)
	if restored.files.Options().Order().Sort != "name" || !restored.files.Options().Order().FoldersFirst {
		t.Fatal(saved)
	}
	readRun(t, a, wait, "files.layout", filesExample{Mode: "list"})
	readRun(t, a, wait, "files.layout", filesExample{Mode: "tree"})
	if !p.files.Options().Order().FoldersFirst || p.files.Options().Order().Sort != "name" {
		t.Fatal("layout lost sort")
	}
	readRun(t, a, wait, "files.sort", filesExample{Sort: "default", FoldersFirst: cmdexec.Bool(false)})
	if p.files.Options().Order().Sort != filelist.SortDefault || p.files.Options().Order().FoldersFirst {
		t.Fatal("reset failed")
	}
}

func TestFilesViewSortDuringDirectoryRead(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	q := fileSelectionQueue(a)
	pending := a.ExecuteUICommand(a.pageCommandRequest("files.layout", `{"mode":"list"}`))
	if pending.Status != "accepted" || !p.treeJob.Busy {
		t.Fatal(pending)
	}
	seq := p.treeJob.Seq
	readRun(t, a, wait, "files.sort", filesExample{Sort: "name-desc", FoldersFirst: cmdexec.Bool(true)})
	if !p.treeJob.Busy || p.treeJob.Seq != seq || p.files.Options().Flat() || p.files.Tree().Roots()[0] != "deep" {
		t.Fatal("reordering interrupted directory read", p.files.Tree().Roots())
	}
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(pending.RequestID)
	if done.Status != "completed" || !p.files.Options().Flat() || !p.files.Options().Order().FoldersFirst || !slices.Equal(p.files.Tree().Roots(), []string{"README.md", "other.txt", "linked", "deep/nested/你好 file.go"}) {
		t.Fatal(done.Status, p.files.Tree().Roots())
	}
	if after := files.ListFact.In(done.Receipts[0].Effects[0].After); after.Sort != "name-desc" || !after.FoldersFirst {
		t.Fatal(after)
	}
}

func TestDefaultFileOrderFollowsLazyTree(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	for _, dir := range []string{"deep", "deep/nested"} {
		readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Target: dir, Expanded: cmdexec.Bool(true)})
	}
	const child = "deep/nested/你好 file.go"
	original := slices.Clone(p.files.Files())
	check := func() {
		t.Helper()
		var paths []string
		for file := range p.files.InOrder() {
			paths = append(paths, file.Path)
		}
		if !slices.Equal(paths, []string{"README.md", child, "linked", "other.txt"}) || !slices.Equal(original, p.files.Files()) {
			t.Fatal(paths, p.files.Files())
		}
	}
	check()
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.filesView(c, p) }, 360, 420)
	n, found := tt.Find("你好 file.go")
	root, ok := tt.Find("other.txt")
	if !found || !ok || n.Y >= root.Y {
		t.Fatal(n, root, tt.Texts())
	}
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: child})
	if next, reason := listOf(p).Adjacent(false); next != "linked" || reason != "" {
		t.Fatal(next, reason)
	}
	readRun(t, a, wait, "files.sort", filesExample{Sort: "name"})
	readRun(t, a, wait, "files.sort", filesExample{Sort: "default"})
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Target: "deep", Expanded: cmdexec.Bool(false)})
	check()
	if p.CurrentPath() != child {
		t.Fatal(p.CurrentPath())
	}
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "linked"})
	if prev, reason := listOf(p).Adjacent(true); prev != child || reason != "" {
		t.Fatal(prev, reason)
	}
}

func TestChangedFileAndDirectorySharePath(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	paths := []string{"base/dir/inner", "base/dir", "base/node", "base/node/new", "other"}
	for _, name := range paths {
		p.files = p.files.WithFiles(append(p.files.Files(), gitread.File{Path: name}), p.Mode() == 1)
	}
	for _, flat := range []bool{false, true} {
		for _, order := range []string{"", "name", "name-desc"} {
			for _, first := range []bool{false, true} {
				p.files = p.files.WithOptions(filelist.LayoutChange(flat, false).Apply(filelist.OrderChange(filelist.Order{Sort: order, FoldersFirst: first}).Apply(p.files.Options())))
				p.files = p.files.Arranged(p.Mode() == 1, true)
				var got []string
				for f := range p.files.InOrder() {
					got = append(got, f.Path)
				}
				if !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(paths))) {
					t.Fatalf("flat=%v sort=%q folders=%v: %v", flat, order, first, got)
				}
				for i, name := range got {
					p.installPageState(p.WithPath(name))
					if next, code := listOf(p).Adjacent(false); i+1 < len(got) && (next != got[i+1] || code != "") {
						t.Fatal(name, next, code)
					}
					if prev, code := listOf(p).Adjacent(true); i > 0 && (prev != got[i-1] || code != "") {
						t.Fatal(name, prev, code)
					}
				}
			}
		}
	}
	p.files = p.files.WithOptions(filelist.LayoutChange(false, false).Apply(p.files.Options()).WithFilter("base/dir"))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	if !p.files.Opened("base/dir") || len(slices.Collect(p.files.InOrder())) != 2 {
		t.Fatal("filter lost directory or file")
	}
	p.files = p.files.WithOptions(p.files.Options().WithFilter(""))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	if p.files.Opened("base/dir") || len(slices.Collect(p.files.InOrder())) != len(paths) {
		t.Fatal("clearing filter lost rows or changed expansion")
	}
}

// Exercise every advertised value, including the first option after an
// explicit non-default choice. Expected rows are independent of menu data.
func TestDeclaredFileOrders(t *testing.T) {
	d, ok := findCommand("files.sort")
	if !ok {
		t.Fatal("missing files.sort")
	}
	var keys []string
	for _, f := range d.Parameters {
		if f.Name == "sort" {
			keys = f.Enum
		}
	}
	input := []string{"test.go", "Zeta.md", "a.txt", "b.go"}
	want := map[string][]string{
		"default":   input,
		"name":      {"a.txt", "b.go", "test.go", "Zeta.md"},
		"name-desc": {"Zeta.md", "test.go", "b.go", "a.txt"},
	}
	if len(keys) == 0 {
		t.Fatal("files.sort has no declared choices")
	}
	a, _, p, _ := keyboardFixture(t)
	var items []gitread.File
	for _, path := range input {
		items = append(items, gitread.File{Path: path, Status: "M"})
	}
	p.files = p.files.WithFiles(items, false)
	check := func(t *testing.T, key string) {
		t.Helper()
		result := a.ExecuteUICommand(a.pageCommandRequest(d.ID, string(cmdexec.EncodeArgs(filesExample{Sort: key}))))
		if result.Status != "completed" || len(result.Receipts) != 1 || len(result.Receipts[0].Effects) != 1 {
			t.Fatalf("%s did not publish its effect: %+v", key, result)
		}
		effect := result.Receipts[0].Effects[0]
		if effect.Kind != "files.view.applied" || files.ListFact.In(effect.After).Sort != key {
			t.Fatalf("%s effect: %+v", key, effect)
		}
		if actual := p.files.Options().Order().Sort; actual != key {
			t.Fatalf("%s applied as %s", key, actual)
		}
		if shown := a.UIState().Repositories[0].Pages[0].FilesView.Sort; shown != key || a.commandFormDefaults(d.ID)["sort"] != key {
			t.Fatalf("%s disagrees with state or prefill: %s", key, shown)
		}
		if roots := p.files.Tree().Roots(); want[key] == nil || !slices.Equal(roots, want[key]) {
			t.Fatalf("%s rows: %v want %v", key, roots, want[key])
		}
		v, actions := files.View(a.filesPage(p), files.Frame{Text: func(s string) string { return s }})
		var menu, checked []string
		for _, item := range v.Arrange {
			action := actions[item.Key]
			if action.Command != d.ID {
				continue
			}
			var req files.SortRequest
			if err := json.Unmarshal(action.Arguments, &req); err != nil {
				t.Fatal(err)
			}
			if req.Sort == "" {
				continue
			}
			menu = append(menu, req.Sort)
			if item.Checked {
				checked = append(checked, req.Sort)
			}
		}
		if !slices.Equal(menu, keys) || !slices.Equal(checked, []string{key}) {
			t.Fatalf("%s menu=%v checked=%v, declared %v", key, menu, checked, keys)
		}
		saved := roundTripFindPage(t, capturePage(p))
		restored := newPage(p.repo, "restored", "history")
		applyPageInputs(restored, saved)
		recovered := restored.files.WithFiles(items, false)
		if recovered.Options().Order().Sort != key || !slices.Equal(recovered.Tree().Roots(), want[key]) {
			t.Fatalf("%s lost during restore: %v", key, recovered.Tree().Roots())
		}
	}
	for i := range keys {
		key := keys[(i+1)%len(keys)]
		t.Run(key, func(t *testing.T) { check(t, key) })
	}
	if len(keys) != len(want) {
		t.Fatalf("declared choices %v; row expectations %v", keys, want)
	}
}
