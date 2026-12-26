package files

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/filelist"
	"xggit/internal/filetreeview"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

func frame() Frame {
	return Frame{Target: Target{Repository: "r", Page: "p"}, Text: func(key string) string { return key }, Input: "in", Lifetime: "life", ColumnsVersion: 3}
}

func commandOf(t *testing.T, a Actions, key string) Action {
	t.Helper()
	v, ok := a[key]
	if !ok {
		t.Errorf("%q does nothing", key)
	}
	return v
}

func TestControlsOfTheList(t *testing.T) {
	p := Page{State: browsing().At(stdwidgets.ListPosition{Row: 2}, "b", true), Mode: 1, Comparison: gitread.Comparison{New: "c"}, HighlightedPath: "a/one.go"}
	v, actions := View(p, frame())
	if !v.Directory || !v.TreeMode || v.Whole || v.Flat || v.Collapsed || v.CurrentPath != "a/one.go" || v.SelectionToken != "a/one.go" || v.Error != "" || v.Retry.Key != "" {
		t.Error(v)
	}
	if r := v.Reading; !r.Installed || r.Position.Row != 2 || r.Anchor != "b" || r.ColumnsVersion != 3 || r.Version != p.State.Place().Version || r.RevealSerial != p.State.Place().Reveal {
		t.Error(r)
	}
	for name, test := range map[string]struct {
		control            filetreeview.Control
		command, arguments string
		icon               string
	}{
		"clear":  {v.Clear, "files.filter", `{"repository":"r","page":"p","query":""}`, "close"},
		"scope":  {v.Scope, "files.scope", `{"scope":"all","repository":"r","page":"p"}`, "search"},
		"toggle": {v.Toggle, "tree.expand", string(cmdexec.EncodeArgs(cmdexec.Args{Repository: "r", Page: "p", Tree: "files", Expanded: cmdexec.Bool(true)})), "expand"},
	} {
		if a := commandOf(t, actions, test.control.Key); a.Command != test.command || string(a.Arguments) != test.arguments || test.control.Icon != test.icon || test.control.Disabled || test.control.Selected {
			t.Error(name, a.Command, string(a.Arguments), test.control)
		}
	}
	if v.Scope.Label != "查找整个提交" || v.Toggle.Label != "展开文件目录" {
		t.Error(v.Scope.Label, v.Toggle.Label)
	}

	// Everything is listed, one folder is open and a read of folders is running.
	s := p.State.WithDirectory(p.State.Directory().WithFailure("b", "broken"), true).Opening("a")
	p.State, p.Reads = s.WithOptions(s.Options().WithWhole(true)), true
	f := frame()
	f.Read = "the last read failed"
	v, actions = View(p, f)
	if v.Scope.Label != "返回目录浏览" || v.Scope.Tooltip != v.Scope.Label || !v.Scope.Selected || !v.Scope.Disabled || len(actions) == 0 || actions[v.Scope.Key].Command != "" {
		t.Error("a control that is off does nothing", v.Scope)
	}
	if v.Toggle.Label != "折叠文件目录" || v.Toggle.Icon != "collapse" || !slices.Equal(v.Expanded, []string{"a"}) {
		t.Error(v.Toggle, v.Expanded)
	}
	if v.Error != "the last read failed" || commandOf(t, actions, v.Retry.Key).Command != "tree.retry" || string(actions[v.Retry.Key].Arguments) != `{"repository":"r","page":"p"}` {
		t.Error(v.Error, v.Retry)
	}
	p.State = p.State.CollapseAll().WithReading(Reading{Expand: true})
	if v, _ = View(p, frame()); v.Toggle.Icon != "collapse" || !v.Collapsed {
		t.Error("all folders are about to open", v.Toggle)
	}

	p = Page{State: State{}.WithDirectory(browsing().Directory().WithFailure("b", "broken"), false)}
	if v, _ = View(p, f); v.Error != "" || v.Retry.Key != "" {
		t.Error("changes have no folders to read", v.Error, v.Retry)
	}
	p = Page{State: State{}.WithFiles(paths("top.go"), false)}
	if v, _ = View(p, frame()); !v.Toggle.Disabled || v.Directory {
		t.Error("there is no folder", v.Toggle)
	}
	f.Columns = tablecolumns.Columns{}
	if v, _ = View(p, f); v.Error != "" {
		t.Error("the reason belongs to a revision", v.Error)
	}
}

func TestMenuOfTheList(t *testing.T) {
	marks := func(o filelist.Options) (out string) {
		v, actions := View(Page{State: State{}.WithOptions(o).WithFiles(paths("a/b"), false)}, frame())
		for _, item := range v.Arrange {
			switch {
			case item.Separator:
				out += "|"
			case item.Disabled:
				out += "-"
			case item.Checked:
				out += "x"
			default:
				out += "."
			}
			if !item.Separator && !item.Disabled {
				commandOf(t, actions, item.Key)
			}
		}
		return out
	}
	for want, o := range map[string]filelist.Options{
		"....|x.|x..|.": options("", false, false, filelist.Order{}),
		"....|x.|.x.|x": options("", false, false, filelist.Order{Sort: filelist.SortName, FoldersFirst: true}),
		"....|.x|..x|-": options("", false, true, filelist.Order{Sort: filelist.SortNameDescending}),
	} {
		if got := marks(o); got != want {
			t.Error(got, want)
		}
	}
	v, actions := View(Page{State: State{}.WithOptions(options("", false, false, filelist.Order{FoldersFirst: true}))}, frame())
	want := []string{
		`tree.expand {"expanded":false,"page":"p","repository":"r","tree":"files"}`, `tree.expand {"expanded":true,"page":"p","repository":"r","tree":"files"}`,
		`tree.expand {"expanded":true,"mode":"loaded","page":"p","repository":"r","tree":"files"}`, `layout.panel {"page":"p","panel":"files","repository":"r","visible":false}`, "",
		`files.layout {"mode":"tree","page":"p","repository":"r"}`, `files.layout {"mode":"list","page":"p","repository":"r"}`, "",
		`files.sort {"page":"p","repository":"r","sort":"default"}`, `files.sort {"page":"p","repository":"r","sort":"name"}`, `files.sort {"page":"p","repository":"r","sort":"name-desc"}`, "",
		`files.sort {"foldersFirst":false,"page":"p","repository":"r"}`,
	}
	for i, item := range v.Arrange {
		if item.Separator {
			if want[i] != "" {
				t.Error(i, want[i])
			}
			continue
		}
		a := actions[item.Key]
		if got := a.Command + " " + sorted(t, a.Arguments); got != want[i] {
			t.Error(i, got, want[i])
		}
	}
}

func TestWhatTheFilterFieldAsksFor(t *testing.T) {
	changes := State{}.WithFiles(paths("a", "b"), false).WithOptions(filelist.Options{}.WithFilter("q"))
	tree := browsing()
	whole := tree.WithOptions(tree.Options().WithWhole(true))
	for name, test := range map[string]struct {
		s                  State
		placeholder, short string
	}{
		"changes":  {changes, "过滤 2 个文件", "过滤 2"},
		"partial":  {changes.WithPartial(true), "过滤已加载路径", "过滤"},
		"revision": {tree, "过滤已加载路径 · 回车搜索全部", "过滤"},
		"all":      {whole, "过滤全部路径", "过滤"},
	} {
		v, _ := View(Page{State: test.s}, frame())
		if f := v.Input; f.Placeholder != test.placeholder || f.Short != test.short || f.Minimal != "过滤" || f.Key != "in" || f.Lifetime != "life" || f.Value != test.s.Options().Filter() {
			t.Error(name, f)
		}
	}
}

func TestWhatIsMissingFromTheList(t *testing.T) {
	changes := State{}.WithFiles(paths("a"), false)
	failed := changes.WithStatisticsError("no numbers")
	for name, test := range map[string]struct {
		p          Page
		loading    bool
		hint, said string
	}{
		"complete":            {Page{State: changes}, false, "", ""},
		"reading the list":    {Page{State: failed.WithPartial(true), Counting: true}, false, "正在读取完整改动文件清单…", ""},
		"incomplete":          {Page{State: changes.WithPartial(true)}, false, "", "改动文件清单不完整，请刷新详情"},
		"incomplete, why":     {Page{State: failed.WithPartial(true)}, false, "", "改动文件清单不完整，请刷新详情 · no numbers"},
		"restoring":           {Page{State: changes.WithPartial(true)}, true, "", ""},
		"counting":            {Page{State: failed, Counting: true}, false, "正在计算改动行数…", ""},
		"not counted":         {Page{State: failed}, false, "", "未能取得改动行数 · no numbers"},
		"nothing to count":    {Page{State: State{}.WithStatisticsError("no numbers")}, false, "", ""},
		"files of a revision": {Page{State: failed, Mode: 1}, false, "", ""},
	} {
		f := frame()
		f.Values.Loading = test.loading
		if v, _ := View(test.p, f); v.StatisticsHint != test.hint || v.Error != test.said {
			t.Error(name, v.StatisticsHint, v.Error)
		}
	}
}

func TestRowsShowTheChange(t *testing.T) {
	look := Look{
		Text: func(key string) string { return "<" + key + ">" }, Icon: func(path string) string { return "file:" + path },
		Status: func(status string, selected bool) ui.Color {
			c := ui.Color{R: status[0]}
			if selected {
				c.G = 1
			}
			return c
		},
	}
	files := paths("a/x.go", "b/x.go", "lib", "same", "same/f")
	files[0].Stats, files[1].Stats, files[1].Status = &gitread.LineStats{Added: 7, Deleted: 1234}, &gitread.LineStats{Added: 123}, "A"
	files[2].Mode, files[3].Stats = "160000", &gitread.LineStats{Binary: true}
	model, widest := Rows(Page{State: State{}.WithFiles(files, false)}, look)
	if widest != [2]string{"+123", "−1234"} {
		t.Error(widest)
	}
	x, _ := model.Node("a/x.go")
	if x.Label != "x.go" || x.Icon != "file:a/x.go" || x.PathHint == "" || x.Status == "" || !strings.HasSuffix(x.StatusTooltip, "> · M") || x.Stats != (filetreeview.Stats{Known: true, Added: 7, Deleted: 1234}) || x.ShowStats {
		t.Error(x)
	}
	if x.StatusColor != look.Status("M", false) || x.SelectedStatusColor != look.Status("M", true) || x.AddedColor != look.Status("A", false) || x.SelectedDeletedColor != look.Status("D", true) || x.SelectedAddedColor != look.Status("A", true) || x.DeletedColor != look.Status("D", false) {
		t.Error(x)
	}
	if v, _ := model.Node("lib"); v.Icon != "worktree" || v.StatusColor.R != 's' || v.Folder {
		t.Error("a submodule", v)
	}
	if v, _ := model.Node("same"); !v.Folder || v.Icon != "folder" || v.Status != "" || !slices.Equal(v.Children, []string{"same/f"}) {
		t.Error("the folder", v)
	}
	if v, _ := model.Node("/same"); v.Folder || v.Tooltip != "same" || !v.Stats.Binary {
		t.Error("the file of the same name", v)
	}

	// In a revision the numbers are those of the comparison on the page.
	p := Page{State: browsing(), Mode: 1, Comparison: gitread.Comparison{New: "c"}}
	model, widest = Rows(p, look)
	one, _ := model.Node("a/one.go")
	if one.Stats.Added != 12 || widest[0] != "+12" || !strings.HasSuffix(one.StatusTooltip, "· R") {
		t.Error(one, widest)
	}
	if v, _ := model.Node("a"); v.PathHint != "" || !v.Folder {
		t.Error(v)
	}
	p.Comparison.New = "d"
	model, _ = Rows(p, look)
	if one, _ = model.Node("a/one.go"); one.Stats.Known {
		t.Error("of another comparison", one)
	}
}

func TestObservingAPage(t *testing.T) {
	c := gitread.Comparison{New: "c"}
	p := Page{State: browsing(), Mode: 1, Comparison: c, HighlightedPath: "a/one.go", Lists: true}
	if row := p.Row(gitread.File{Path: "a/one.go", Mode: "100644"}); row.Status != "R" || row.OldPath != "" || row.Stats == nil {
		t.Error("the name is that of the revision", row)
	}
	if p.Count() != 2 || len(slices.Collect(p.Highlighted())) != 1 || p.Numbered() || p.StatisticsError() != "" {
		t.Error(p.Count(), p.Numbered())
	}
	d := p.State.Directory().Read()
	d.StatisticsError = "no numbers"
	p.State = p.State.WithDirectory(NewDirectory(d), true).WithStatisticsError("of the changes")
	if !p.Numbered() || p.StatisticsError() != "no numbers" || p.Summary().StatisticsError != "no numbers" {
		t.Error(p.StatisticsError())
	}
	other := p
	other.Comparison.New = "d"
	if other.Numbered() || other.StatisticsError() != "" || other.HasChanges() {
		t.Error("another comparison", other.StatisticsError())
	}
	changed := p
	changed.Mode = 0
	if changed.Numbered() || changed.HasChanges() || changed.StatisticsError() != "" {
		t.Error("the list of changes", changed.StatisticsError())
	}
	unread := Page{State: State{}.WithStatisticsError("of the changes"), Mode: 1, Comparison: c}
	if !unread.Numbered() || unread.StatisticsError() != "of the changes" || unread.Count() != 0 {
		t.Error("before the revision is read", unread.StatisticsError())
	}
	if unread.Mode = 0; unread.StatisticsError() != "" {
		t.Error("nothing is listed")
	}
	if unread.State = unread.State.WithFiles(paths("a", "b"), false); unread.StatisticsError() != "of the changes" || unread.Count() != 2 {
		t.Error(unread.StatisticsError())
	}
	bare := Page{State: State{files: paths("a", "b")}, HighlightedPath: "b"}
	if bare.Count() != 2 || len(slices.Collect(bare.Highlighted())) != 1 || len(inOrder(bare.State)) != 2 {
		t.Error("before the files are arranged", bare.Count())
	}
	hidden := Page{State: State{}.WithFiles(paths("a", "b"), false).WithOptions(filelist.Options{}.WithFilter("a")).Arranged(false, true), HighlightedPath: "b"}
	if got := slices.Collect(hidden.Highlighted()); len(got) != 1 || got[0].Path != "b" {
		t.Error("the filter hides it", got)
	}
	if hidden.HighlightedPath = ""; len(slices.Collect(hidden.Highlighted())) != 0 {
		t.Error("none is chosen")
	}
	if hidden.HighlightedPath = "gone"; len(slices.Collect(hidden.Highlighted())) != 0 {
		t.Error("it is not in the list")
	}
	if (Page{}).Summary() != nil {
		t.Error("a page without files")
	}

	asked := p
	asked.State = asked.State.WithReading(Reading{Folder: "b"})
	if asked.FolderRead("k") != nil {
		t.Error("nothing is read")
	}
	asked.Reads, asked.Request = true, "q"
	if v := asked.FolderRead("k"); v == nil || *v != (FolderRead{"q", "b", "k"}) {
		t.Error(v)
	}
	asked.State = asked.State.WithReading(Reading{})
	if asked.FolderRead("k") != nil {
		t.Error("another read")
	}
	asked.State = asked.State.WithReading(Reading{Folder: AllFolders, Asked: &filelist.View{Scope: "all", Layout: "list"}})
	if v := asked.Summary().Pending; v == nil || v.Layout != "list" {
		t.Error(v)
	}
	if asked.Waiting = true; asked.Summary().Pending != nil {
		t.Error("the page is about to show something else")
	}
}

func TestFilesNextToTheChosenOne(t *testing.T) {
	p := Page{State: State{}.WithFiles(paths("a", "b", "c"), false)}
	for _, test := range []struct {
		chosen       string
		previous     bool
		path, reason string
	}{
		{"b", false, "c", ""}, {"b", true, "a", ""}, {"c", false, "", "end_of_list"}, {"a", true, "", "end_of_list"},
		{"", false, "a", ""}, {"", true, "c", ""}, {"gone", false, "", "target_unavailable"}, {"gone", true, "", "target_unavailable"},
	} {
		p.HighlightedPath = test.chosen
		if path, reason := p.Adjacent(test.previous); path != test.path || reason != test.reason {
			t.Error(test, path, reason)
		}
	}
	if path, reason := (Page{}).Adjacent(false); path != "" || reason != "target_unavailable" {
		t.Error(path, reason)
	}
}

func TestDescribingFolders(t *testing.T) {
	s := browsing().Opening("a")
	s = s.WithDirectory(s.Directory().WithFailure("b", "broken"), true)
	want := []Folder{{"a", true, true, ""}, {"a/deep", false, false, ""}, {"b", false, false, "broken"}}
	if got := s.Folders(); !slices.Equal(got, want) {
		t.Error(got)
	}
	if got := s.WithOptions(s.Options().WithWhole(true)).Folders(); !got[2].Loaded || got[2].Error != "" {
		t.Error("every path is known", got)
	}
	many := make([]gitread.File, 300)
	for i := range many {
		many[i].Path = strings.Repeat("d", i+1) + "/f"
	}
	if got := (State{}).WithFiles(many, false).Folders(); len(got) != maxFolders || got[0].Path != "d" {
		t.Error(len(got))
	}
	if got := s.About("a"); got != (FolderSummary{Expanded: true, Loaded: true, LoadedCount: 2}) {
		t.Error(got)
	}
	if got := s.About("b"); got != (FolderSummary{LoadedCount: 2, Error: "broken"}) {
		t.Error(got)
	}
	if got := s.About(""); got != (FolderSummary{Expanded: true, LoadedCount: 2}) {
		t.Error(got)
	}
	all := s.WithDirectory(s.Directory().WithAll(paths("a/one.go")), true).CollapseAll()
	if got := all.About(""); got != (FolderSummary{Loaded: true, LoadedCount: 2, FullLoaded: true}) {
		t.Error(got)
	}
	if got := (State{}).WithFiles(paths("a/b"), false).About("a"); got != (FolderSummary{Loaded: true}) {
		t.Error(got)
	}
}

// sorted writes arguments with their names in order.
func sorted(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Error(string(raw), err)
	}
	out, _ := json.Marshal(v)
	return string(out)
}
