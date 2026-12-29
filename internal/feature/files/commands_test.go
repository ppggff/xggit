package files

import (
	"context"
	"errors"
	"slices"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/tablecolumns"
)

// fakeHost keeps one page of a repository whose folders are in tree.
type fakeHost struct {
	featuretest.Host
	page     Page
	slot     cmdexec.Slot
	epoch    uint64
	tree     map[string][]gitread.File
	all      []gitread.File
	broken   map[string]string
	unbound  error
	asked    []string
	released int
	columns  tablecolumns.Columns
	saved    int
}

func newHost(s State) *fakeHost {
	mode := 0
	if s.directory != nil {
		mode = 1
	}
	return &fakeHost{
		page:   Page{State: s, Mode: mode, Comparison: gitread.Comparison{Old: "o", New: "c"}, Lists: true, Window: true},
		tree:   map[string][]gitread.File{"a/deep": paths("a/deep/x.go"), "b": paths("b/far.go")},
		all:    paths("a/deep/x.go", "a/one.go", "b/far.go", "top.go"),
		broken: map[string]string{},
	}
}

func (h *fakeHost) Place() (string, cmdkernel.Guard) {
	return "/repo", cmdkernel.Guard{Owner: cmdkernel.Owner{RepoIdentity: "repo", PageID: "page"}, SourceEpoch: h.epoch + 1, PageIncarnation: 1}
}
func (h *fakeHost) Page() Page {
	h.page.Reads = h.slot.Busy
	return h.page
}
func (h *fakeHost) Token() string  { return h.page.State.Token(1) }
func (h *fakeHost) List() ListHost { return h }

func (h *fakeHost) Binding() (*gitread.Binding, error) { return nil, h.unbound }
func (h *fakeHost) Slot() *cmdexec.Slot                { return &h.slot }
func (h *fakeHost) InstallFileList(s State)            { h.page.State = s }
func (h *fakeHost) SetFolderRead(r Reading)            { h.page.State = h.page.State.WithReading(r) }
func (h *fakeHost) ReleaseFileFocus()                  { h.released++ }
func (h *fakeHost) Columns() tablecolumns.Columns      { return h.columns }
func (h *fakeHost) SetColumns(v tablecolumns.Columns)  { h.columns = v }
func (h *fakeHost) SaveColumns(*cmdexec.Execution) (bool, error) {
	h.saved++
	return false, nil
}
func (h *fakeHost) Commit(e *cmdexec.Execution, effects []cmdkernel.Effect, apply func()) error {
	_, guard := h.Place()
	return e.Kernel.Commit(guard, effects, func() cmdkernel.StateToken { apply(); return cmdkernel.StateToken{} })
}
func (h *fakeHost) Entries() Entries {
	read := func(folder string, files []gitread.File) ([]gitread.File, error) {
		h.asked = append(h.asked, folder)
		if reason := h.broken[folder]; reason != "" {
			return nil, errors.New(reason)
		}
		return files, nil
	}
	return Entries{
		Location: "/repo",
		All:      func(context.Context) ([]gitread.File, error) { return read(AllFolders, h.all) },
		Folder:   func(_ context.Context, folder string) ([]gitread.File, error) { return read(folder, h.tree[folder]) },
	}
}

// expanding offers tree.expand, which the application shares with the sidebar.
func (h *fakeHost) commands() featuretest.Commands[Host] {
	f := Feature()
	f.Commands = append(f.Commands, feature.NewCommand(feature.Definition{ID: "tree.expand"}, Expand))
	return featuretest.Commands[Host]{Feature: f, Host: h, Base: &h.Host}
}

func (h *fakeHost) run(t *testing.T, id, arguments string) *cmdexec.Execution {
	t.Helper()
	return h.commands().Run(t, id, arguments)
}

func TestChoosingWhatIsListed(t *testing.T) {
	h := newHost(State{}.WithFiles(paths("a/x.go", "b/y.go"), false))
	e := h.run(t, "files.filter", `{"query":"y"}`)
	featuretest.ExpectKinds(t, e, "files.filter.applied")
	if effect := featuretest.Effects(e)[0]; ListFact.In(effect.Before).Filter != "" || ListFact.In(effect.After).Filter != "y" || !slices.Equal(effect.After.ObjectIDs, []string{"o", "c"}) || ListFact.In(e.Kernel.Result.Target).Filter != "y" {
		t.Error(effect)
	}
	if !slices.Equal(inOrder(h.page.State), []string{"b/y.go"}) || h.released != 1 {
		t.Error(inOrder(h.page.State), h.released)
	}
	h.run(t, "files.filter", `{}`)
	if o := h.page.State.Options(); o.Filter() != "" || h.page.State.Len() != 2 {
		t.Error("no text is no filter", o)
	}

	h.page.State = h.page.State.At(h.page.State.Place().Position, "a", true)
	e = h.run(t, "files.sort", `{"sort":"name-desc"}`)
	featuretest.ExpectKinds(t, e, "files.view.applied")
	if o := h.page.State.Options().Order(); o.Sort != filelist.SortNameDescending || o.FoldersFirst || !slices.Equal(inOrder(h.page.State), []string{"b/y.go", "a/x.go"}) || h.page.State.Place().Anchor != "" {
		t.Error(o, inOrder(h.page.State), h.page.State.Place())
	}
	h.run(t, "files.sort", `{"foldersFirst":true}`)
	if o := h.page.State.Options().Order(); o.Sort != filelist.SortNameDescending || !o.FoldersFirst {
		t.Error("the other choice stays", o)
	}
	before := h.page.State.Generation()
	h.run(t, "files.sort", `{"foldersFirst":true}`)
	if h.page.State.Generation() != before {
		t.Error("the same order lists nothing anew")
	}

	h.run(t, "files.layout", `{"mode":"list"}`)
	if !h.page.State.Options().Flat() || h.Waiting() != 0 || h.page.State.HasFolders() {
		t.Error("changes need no read", h.page.State.Options())
	}
	h.run(t, "files.layout", `{"mode":"tree"}`)
	if h.page.State.Options().Flat() || !h.page.State.HasFolders() {
		t.Error(h.page.State.Options())
	}

	c := h.commands()
	c.Refuses(t, "files.sort", `{}`, "请指定排序方式")
	// Even a caller that bypassed public schema decoding must not receive a
	// successful intent which silently applies the stored default.
	if edit, err := reorder(h, SortRequest{Sort: "unknown", FoldersFirst: cmdexec.Bool(true)}); err == nil || edit != nil {
		t.Fatal("unsupported order was accepted")
	}
	c.Refuses(t, "files.scope", `{"scope":"all"}`, "请先切换到文件树")
	c.Refuses(t, "files.filter", `{"projectionToken":"old"}`, "目录视图已变化")
	if _, err := c.Prepare("files.filter", `{"projectionToken":"`+h.Token()+`"}`); err != nil {
		t.Error(err)
	}
	h.page.Refused = errors.New("busy")
	for id, arguments := range map[string]string{"files.filter": `{}`, "files.sort": `{"sort":"name"}`, "files.layout": `{"mode":"list"}`, "files.scope": `{"scope":"all"}`, "tree.retry": `{}`, "tree.expand": `{"tree":"files","expanded":true}`} {
		c.Refuses(t, id, arguments, "busy")
	}
	h.page.Refused, h.page.Mode = nil, 1
	c.Refuses(t, "files.layout", `{"mode":"list"}`, "请先加载文件树")
	c.Refuses(t, "tree.retry", `{}`, "请先切换到文件树")
}

func TestListingEveryPathOfARevision(t *testing.T) {
	h := newHost(browsing())
	e := h.run(t, "files.scope", `{"scope":"all","query":"far"}`)
	featuretest.ExpectKinds(t, e, "files.filter.applied")
	if o := h.page.State.Options(); o.Filter() != "far" || o.Whole() {
		t.Fatal("what was typed applies at once", o)
	}
	r := h.page.State.Reading()
	if r.Folder != AllFolders || !r.All || r.Asked == nil || r.Asked.Scope != "all" || h.slot.Command.Kind != "configure-files" {
		t.Fatal(r)
	}
	h.page.Request = "q"
	if v := h.Page().Summary(); v.Pending == nil || *v.Pending != (Pending{"q", "all", "tree"}) || h.Page().FolderRead("load") != nil {
		t.Error(v)
	}
	// Typing goes on while the paths are read.
	install := h.Next(t)
	h.page.State = h.page.State.WithOptions(h.page.State.Options().WithFilter("one")).Arranged(true, true)
	install()
	featuretest.ExpectKinds(t, e, "files.filter.applied", "files.view.applied")
	if o := h.page.State.Options(); o.Filter() != "one" || !o.Whole() || !slices.Equal(inOrder(h.page.State), []string{"a/one.go"}) || h.page.State.Len() != 4 {
		t.Error(o, inOrder(h.page.State))
	}
	if r := h.page.State.Reading(); r.Folder != "" || r.All || r.Asked != nil {
		t.Error("the read is over", r)
	}
	h.run(t, "files.scope", `{"scope":"loaded"}`)
	h.run(t, "files.scope", `{"scope":"all"}`)
	if h.Waiting() != 0 || !h.page.State.Options().Whole() || len(h.asked) != 1 {
		t.Error("the paths are known", h.asked)
	}

	h = newHost(browsing())
	h.run(t, "files.layout", `{"mode":"list"}`)
	first := h.page.State.Reading().Choice
	install = h.Next(t)
	h.run(t, "files.layout", `{"mode":"tree"}`)
	if h.page.State.Reading().Choice != first+1 || h.slot.Busy {
		t.Error("the second choice ends the read", h.page.State.Reading())
	}
	install()
	if o := h.page.State.Options(); o.Flat() || o.Whole() || h.page.State.Directory().Whole() {
		t.Error("the first choice came late", o)
	}

	h = newHost(browsing())
	h.broken[AllFolders] = "no such revision"
	h.run(t, "files.scope", `{"scope":"all"}`)
	h.Finish(t)
	if h.Result.Error == nil || h.page.State.Options().Whole() || h.page.State.Reading().Asked != nil || h.slot.Err != "no such revision" {
		t.Error("a failed read changes nothing", h.Result.Error, h.page.State.Options())
	}

	h = newHost(browsing())
	h.run(t, "files.scope", `{"scope":"all"}`)
	install = h.Next(t)
	h.page.State = h.page.State.WithDirectory(NewDirectory(Read{Key: "other"}), true)
	install()
	if h.page.State.Options().Whole() || h.page.State.Directory().Whole() {
		t.Error("the page went on to another revision")
	}

	h = newHost(browsing())
	h.page.Window = false
	h.commands().Refuses(t, "files.scope", `{"scope":"all"}`, "需要应用窗口")
	h.commands().Refuses(t, "files.layout", `{"mode":"list"}`, "需要应用窗口")
	if _, err := h.commands().Prepare("files.layout", `{"mode":"tree"}`); err != nil {
		t.Error("folders need no read", err)
	}
	h.page.Window, h.unbound = true, errors.New("no git")
	v, err := h.commands().Prepare("files.scope", `{"scope":"all"}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Start(h); err != h.unbound {
		t.Error(err)
	}
}

func TestAnEmptyFilterEndsTheReadOfFolders(t *testing.T) {
	for name, test := range map[string]struct {
		query         string
		busy, paused  bool
		ends, pausing bool
	}{
		"reading":     {"", true, false, true, true},
		"was stopped": {"", false, true, true, true},
		"idle":        {"", false, false, true, false},
		"typed":       {"x", true, false, false, false},
	} {
		h := newHost(browsing().WithReading(Reading{Folder: "b", Expand: true, Paused: test.paused}))
		h.slot.Busy = test.busy
		h.run(t, "files.filter", `{"query":"`+test.query+`"}`)
		if r := h.page.State.Reading(); (r.Folder == "") != test.ends || r.Expand == test.ends || r.Paused != test.pausing || (r.Choice == 1) != test.ends || h.slot.Busy != (test.busy && !test.ends) {
			t.Error(name, r, h.slot.Busy)
		}
	}
}

func TestOpeningFoldersReadsThem(t *testing.T) {
	h := newHost(browsing())
	e := h.run(t, "tree.expand", `{"tree":"files","target":"a","expanded":true}`)
	featuretest.ExpectKinds(t, e, "directory.expansion.applied")
	if h.Waiting() != 0 || !slices.Equal(opened(h.page.State), []string{"a"}) {
		t.Fatal("it is known", opened(h.page.State))
	}
	e = h.run(t, "tree.expand", `{"tree":"files","target":"a/deep","expanded":true}`)
	if e.Kernel.Result.Target.Path != "a/deep" || !FolderFact.In(e.Kernel.Result.Target).Expanded || h.slot.Command.Kind != "load-directory" {
		t.Error(e.Kernel.Result.Target)
	}
	h.page.Request = "q"
	if v := h.Page().FolderRead("load"); v == nil || *v != (FolderRead{"q", "a/deep", "load"}) || h.Page().Summary().Pending != nil {
		t.Error(v)
	}
	// Another open folder follows.
	h.page.State = h.page.State.Opening("b")
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "directory.expansion.applied", "directory.metadata.loaded", "directory.metadata.loaded")
	last := featuretest.Effects(e)[2]
	if last.After.Path != "b" || !FolderFact.In(last.After).Loaded || FolderFact.In(last.Before).Loaded || FolderFact.In(last.After).LoadedCount != 4 || !slices.Equal(h.asked, []string{"a/deep", "b"}) {
		t.Error(last, h.asked)
	}
	if _, ok := h.page.State.Listed("a/deep/x.go"); !ok || h.page.State.Reading().Folder != "" || h.slot.Busy {
		t.Error(h.page.State.Reading())
	}

	// Closing the folder that is being read ends its read, and that of another
	// goes on.
	for target, ends := range map[string]bool{"b": true, "a": false} {
		h = newHost(browsing().Opening("a"))
		h.run(t, "tree.expand", `{"tree":"files","target":"b","expanded":true}`)
		h.run(t, "tree.expand", `{"tree":"files","target":"`+target+`","expanded":false}`)
		if h.slot.Busy == ends || (h.page.State.Reading().Folder == "") != ends {
			t.Error(target, h.slot.Busy, h.page.State.Reading())
		}
	}

	h = newHost(browsing())
	h.broken["b"] = "broken"
	e = h.run(t, "tree.expand", `{"tree":"files","target":"b","expanded":true}`)
	h.Finish(t)
	if h.Result.Error == nil || h.page.State.Directory().Loaded("b") {
		t.Error(h.Result.Error)
	}
	e = h.run(t, "tree.expand", `{"tree":"files","target":"b","expanded":true}`)
	if h.Waiting() != 0 && h.page.State.Directory().Failure("b") != "" {
		t.Error("a folder that failed waits for the user", featuretest.Effects(e))
	}
}

func TestOpeningAndClosingAllFolders(t *testing.T) {
	h := newHost(browsing().WithReading(Reading{Paused: true}))
	e := h.run(t, "tree.expand", `{"tree":"files","expanded":true}`)
	if r := h.page.State.Reading(); !r.All || !r.Expand || r.Paused || r.Folder != AllFolders || h.slot.Command.Kind != "load-tree" || len(featuretest.Effects(e)) != 0 {
		t.Fatal(r)
	}
	h.page.State = h.page.State.WithDirectory(h.page.State.Directory().WithFailure("b", "broken"), true)
	before := h.page.State
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "directory.metadata.loaded")
	changed := featuretest.Effects(e)[0]
	if *FolderFact.In(changed.Before) != before.About("") || *FolderFact.In(changed.After) != h.page.State.About("") {
		t.Error("metadata receipt disagrees with the installed tree")
	}
	if after := FolderFact.In(featuretest.Effects(e)[0].After); !after.Expanded || !after.FullLoaded || after.LoadedCount != 4 {
		t.Error(after)
	}
	if s := h.page.State; !slices.Equal(opened(s), []string{"a", "a/deep", "b"}) || s.Reading().Expand || len(s.Directory().Failed()) != 0 {
		t.Error(opened(s), s.Reading(), s.Directory().Failed())
	}
	e = h.run(t, "tree.expand", `{"tree":"files","expanded":false}`)
	if !h.page.State.Collapsed() || h.page.State.OpenCount() != 0 || FolderFact.In(featuretest.Effects(e)[0].After).Expanded {
		t.Error(opened(h.page.State))
	}
	h.run(t, "tree.expand", `{"tree":"files","expanded":true}`)
	if h.Waiting() != 0 || h.page.State.OpenCount() != 3 {
		t.Error("every path is known", opened(h.page.State))
	}

	h = newHost(browsing())
	h.run(t, "tree.expand", `{"tree":"files","expanded":true,"mode":"loaded"}`)
	if h.Waiting() != 0 || !slices.Equal(opened(h.page.State), []string{"a"}) {
		t.Error("only what is known", opened(h.page.State))
	}

	// Closing all ends a read for open folders, but not one for the list.
	for name, test := range map[string]struct {
		reading Reading
		ends    bool
	}{
		"a folder": {Reading{Folder: "a"}, true}, "opening all": {Reading{Folder: AllFolders, All: true, Expand: true}, true}, "the list": {Reading{Folder: AllFolders, All: true}, false},
	} {
		h = newHost(browsing().Opening("a").WithReading(test.reading))
		h.slot.Busy = true
		h.run(t, "tree.expand", `{"tree":"files","expanded":false}`)
		if h.slot.Busy == test.ends || h.page.State.Reading().Expand || (h.page.State.Reading().Folder == "") != test.ends {
			t.Error(name, h.slot.Busy, h.page.State.Reading())
		}
	}

	h = newHost(browsing())
	h.broken[AllFolders] = "broken"
	h.run(t, "tree.expand", `{"tree":"files","expanded":true}`)
	h.Finish(t)
	if h.Result.Error == nil || h.page.State.Reading().Expand || h.page.State.OpenCount() != 0 {
		t.Error(h.Result.Error, h.page.State.Reading())
	}
}

func TestSeveralFoldersAtOnce(t *testing.T) {
	// Opening known folders, in a batch or as one group, must not cancel
	// a pending read in an unrelated open folder or clear its error.
	for _, args := range []string{`{"tree":"files","expanded":true,"mode":"loaded"}`, `{"tree":"files","treeChanges":[{"target":"a","expanded":true}]}`} {
		h := newHost(browsing().Opening("b").WithReading(Reading{Folder: "b"}))
		h.slot.Busy, h.slot.Err = true, "previous"
		generation := h.page.State.Generation()
		h.run(t, "tree.expand", args)
		if !h.slot.Busy || h.slot.Err != "previous" || h.page.State.Generation() != generation || !h.page.State.Opened("b") {
			t.Error("unrelated read changed", args, h.slot.Err, h.slot.Busy)
		}
	}
	h := newHost(browsing().Opening("a"))
	before := h.page.State
	e := h.run(t, "tree.expand", `{"tree":"files","treeChanges":[{"target":"a","expanded":false},{"target":"b","expanded":true}],"projectionToken":"`+h.Token()+`"}`)
	featuretest.ExpectKinds(t, e, "directory.expansion.applied", "directory.expansion.applied")
	for _, effect := range featuretest.Effects(e) {
		if *FolderFact.In(effect.Before) != before.About(effect.Before.Path) || *FolderFact.In(effect.After) != h.page.State.About(effect.After.Path) {
			t.Error("folder receipt disagrees with installed batch", effect)
		}
	}
	if effects := featuretest.Effects(e); effects[0].After.Path != "a" || FolderFact.In(effects[0].After).Expanded || !FolderFact.In(effects[0].Before).Expanded || !FolderFact.In(effects[1].After).Expanded {
		t.Error(effects)
	}
	if h.Finish(t); !slices.Equal(opened(h.page.State), []string{"b"}) || !h.page.State.Directory().Loaded("b") {
		t.Error(opened(h.page.State))
	}
	h.run(t, "tree.expand", `{"tree":"files","target":"a","expanded":true,"recursive":true}`)
	if !slices.Equal(opened(h.page.State), []string{"a", "a/deep", "b"}) || h.Waiting() != 1 {
		t.Error(opened(h.page.State), h.Waiting())
	}

	h = newHost(browsing())
	c, change := h.commands(), func(v string) string { return `{"tree":"files",` + v + `}` }
	c.Refuses(t, "tree.expand", change(`"treeChanges":[{"target":"a","expanded":true}],"expanded":true`), "不能混合单项目标")
	c.Refuses(t, "tree.expand", change(`"treeChanges":[{"target":"a","expanded":true}],"recursive":false`), "不能混合单项目标")
	c.Refuses(t, "tree.expand", change(`"treeChanges":[{"expanded":true}]`), "缺少路径")
	c.Refuses(t, "tree.expand", change(`"treeChanges":[{"target":"a","expanded":true,"recursive":true},{"target":"a/deep","expanded":false}]`), "目标重叠")
	c.Refuses(t, "tree.expand", change(`"treeChanges":[{"target":"a","expanded":true},{"target":"gone","expanded":false}]`), "目录已不可见")
	c.Refuses(t, "tree.expand", change(`"treeChanges":[{"target":"a","expanded":true}],"projectionToken":"old"`), "目录视图已变化")
	for arguments, reason := range map[string]string{
		`{"tree":"refs","expanded":true}`:                              "缺少正式文件目录合同",
		`{"tree":"files"}`:                                             "缺少正式文件目录合同",
		change(`"expanded":true,"recursive":true`):                     "请指定目录",
		change(`"expanded":true,"projectionToken":"x"`):                "请指定目录",
		change(`"expanded":false,"mode":"loaded"`):                     "仅用于展开",
		change(`"target":"a","expanded":true,"mode":"loaded"`):         "不能与批量范围同时使用",
		change(`"target":"../a","expanded":true`):                      "",
		change(`"target":"a","expanded":true,"projectionToken":"old"`): "目录视图已变化",
		change(`"target":"top.go","expanded":true`):                    "目录已不可见",
		change(`"target":"nowhere","expanded":false`):                  "目录已不可见",
	} {
		c.Refuses(t, "tree.expand", arguments, reason)
	}
	h.page.Window = false
	c.Refuses(t, "tree.expand", change(`"expanded":true`), "需要应用窗口")
	c.Refuses(t, "tree.expand", change(`"target":"b","expanded":true`), "需要应用窗口")
	for _, v := range []string{`"target":"a","expanded":true`, `"expanded":false`, `"expanded":true,"mode":"loaded"`, `"target":"b","expanded":false`} {
		if _, err := c.Prepare("tree.expand", change(v)); err != nil {
			t.Error(v, err)
		}
	}
	h.page.Window = true
	h.slot.Busy, h.page.State = true, h.page.State.WithReading(Reading{All: true, Folder: AllFolders})
	c.Refuses(t, "tree.expand", change(`"target":"b","expanded":true`), "请等待读取完成")
	if _, err := c.Prepare("tree.expand", change(`"expanded":true`)); err != nil {
		t.Error("opening all takes over the read", err)
	}
	flat := newHost(State{}.WithOptions(options("", false, true, filelist.Order{})).WithFiles(paths("a/b"), false))
	flat.commands().Refuses(t, "tree.expand", change(`"target":"a","expanded":true`), "目录已不可见")
}

func TestReadingFailedFoldersAgain(t *testing.T) {
	failed := func() *fakeHost {
		s := browsing().Opening("a", "b")
		return newHost(s.WithDirectory(s.Directory().WithFailure("a/deep", "broken").WithFailure("b", "broken"), true).WithReading(Reading{Paused: true}))
	}
	h := failed()
	h.slot.Err = "broken"
	e := h.run(t, "tree.retry", `{}`)
	if r := h.page.State.Reading(); r.Folder != "a/deep" || !r.Retry || r.Paused || h.page.State.Directory().Failure("a/deep") == "" {
		t.Error("it is a failed one until it has been read", r)
	}
	h.broken["a/deep"] = "still broken"
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "directory.retry.requested", "directory.metadata.failed", "directory.metadata.loaded")
	if d := h.page.State.Directory(); d.Failure("a/deep") != "still broken" || d.Failure("b") != "" || FolderFact.In(featuretest.Effects(e)[1].After).Error != "still broken" {
		t.Error("one that fails again does not hold up the others", d.Failed())
	}

	h = failed()
	e = h.run(t, "tree.retry", `{}`)
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "directory.retry.requested", "directory.metadata.loaded", "directory.metadata.loaded")
	if len(h.page.State.Directory().Failed()) != 0 || !slices.Equal(h.asked, []string{"a/deep", "b"}) {
		t.Error(h.asked)
	}
	h.commands().Refuses(t, "tree.retry", `{}`, "没有需要重试的目录")

	h = failed()
	h.run(t, "tree.retry", `{"target":"b"}`)
	h.Finish(t)
	if !slices.Equal(h.page.State.Directory().Failed(), []string{"a/deep"}) {
		t.Error(h.page.State.Directory().Failed())
	}
	c := h.commands()
	c.Refuses(t, "tree.retry", `{"target":"b"}`, "没有需要重试的目录")
	c.Refuses(t, "tree.retry", `{"target":"../b"}`, "")
	c.Refuses(t, "tree.retry", `{"projectionToken":"old"}`, "目录视图已变化")
	h.page.Window = false
	c.Refuses(t, "tree.retry", `{}`, "需要应用窗口")
	h.page.Mode = 0
	c.Refuses(t, "tree.retry", `{}`, "请先切换到文件树")
}

// A command holds on to what it was given for: the page with the same revision
// and nothing else about to be shown.
func TestCommandsLetGoOfAPageThatMovedOn(t *testing.T) {
	changes := map[string]func(*Page){
		"another comparison": func(p *Page) { p.Comparison.New = "d" }, "another mode": func(p *Page) { p.Mode = 0 }, "the other side": func(p *Page) { p.Side = 1 },
		"another scope": func(p *Page) { p.Scope = "staged" }, "another selection": func(p *Page) { p.Selection++ }, "waiting": func(p *Page) { p.Waiting = true },
	}
	for name, change := range changes {
		for id, arguments := range map[string]string{"files.scope": `{"scope":"all"}`, "tree.expand": `{"tree":"files","target":"b","expanded":true}`} {
			h := newHost(browsing())
			c := h.commands()
			v, err := c.Prepare(id, arguments)
			if err != nil {
				t.Fatal(err)
			}
			e := c.Start(t, id, v)
			change(&h.page)
			if err := v.Apply(h, e); err == nil {
				t.Error(name, id, "was carried out")
			}

			h = newHost(browsing())
			h.run(t, id, arguments)
			install := h.Next(t)
			was := h.page.State.Generation()
			change(&h.page)
			if install(); h.page.State.Generation() != was {
				t.Error(name, id, "installed its read")
			}
		}
	}
	h := newHost(browsing())
	e := h.run(t, "tree.expand", `{"tree":"files","target":"b","expanded":true}`)
	install := h.Next(t)
	h.page.State = h.page.State.WithDirectory(NewDirectory(Read{Key: "other"}), true)
	if install(); h.page.State.Directory().Loaded("b") {
		t.Error("the folder belongs to another revision")
	}
	target, _ := cmdexec.IntentAs[feature.Reader](e)
	e.Kernel.Cancel("done", "")
	if target.TaskGuard(1).Owner.PageID != "" {
		t.Error("a command that is over holds on to its page")
	}

	b := Browse(newHost(browsing()))
	if !b.Current() {
		t.Error("nothing has changed")
	}
	h = newHost(browsing())
	b = Browse(h)
	h.page.State = h.page.State.WithDirectory(NewDirectory(Read{Key: "other"}), true)
	if b.Current() {
		t.Error("another revision")
	}
	h = newHost(browsing())
	b = Browse(h)
	if h.epoch++; b.Current() {
		t.Error("the page was replaced")
	}
}

func TestColumnsWaitForThePage(t *testing.T) {
	h := newHost(browsing())
	h.run(t, "files.columns", `{"columnOrder":["stats","name","status"]}`)
	if got := tablecolumns.Of(h.columns).Order; len(got) == 0 || got[0] != "stats" {
		t.Error(got)
	}
	h.page.Restoring = true
	h.commands().Refuses(t, "files.columns", `{"columnOrder":["name","status","stats"]}`, "请等待页面恢复完成")
	h.page.Restoring, h.page.Lists = false, false
	h.commands().Refuses(t, "files.columns", `{"columnOrder":["name","status","stats"]}`, "不支持文件列布局")
}

func TestWhenCommandsAreOffered(t *testing.T) {
	rule := Feature().Rules[0]
	h := newHost(browsing())
	ask := func(id string) string { return rule.Unavailable(h, feature.Question{Command: id}) }
	if ask("files.scope") != "" || ask("files.filter") != "" {
		t.Error(ask("files.scope"))
	}
	h.page.State = h.page.State.WithoutDirectory()
	if ask("files.scope") != "请先切换到文件树" || ask("files.filter") != "" {
		t.Error(ask("files.scope"))
	}
	h.page.Lists = false
	if ask("files.scope") != "当前页面不支持此阅读操作" || ask("files.filter") != "当前页面不支持此阅读操作" {
		t.Error(ask("files.filter"))
	}

	p := &Page{State: State{}.WithOptions(options("q", true, true, filelist.Order{Sort: filelist.SortName, FoldersFirst: true}))}
	for id, want := range map[string]map[string]string{
		"files.scope": {"query": "q", "scope": "all"}, "files.layout": {"mode": "list"}, "files.filter": {"query": "q"}, "files.sort": {"sort": "name", "foldersFirst": "true"},
	} {
		got := Defaults(id, p)
		if len(got) != len(want) {
			t.Error(id, got)
		}
		for key := range want {
			if got[key] != want[key] {
				t.Error(id, key, got)
			}
		}
	}
	if got := Defaults("files.layout", nil); got["mode"] != "tree" || Defaults("files.sort", nil) != nil || Defaults("files.scope", nil)["scope"] != "all" {
		t.Error(got)
	}
}

func TestFileReadFencesAndLateSettlement(t *testing.T) {
	// Exercise publication itself after a worker's initial acceptance. The
	// unbound answer cannot commit a page effect, even for the current epoch.
	for _, stale := range []bool{false, true} {
		h := newHost(browsing())
		c := h.commands()
		v, err := c.Prepare("tree.expand", `{"tree":"files","target":"b","expanded":true}`)
		if err != nil {
			t.Fatal(err)
		}
		e := c.Start(t, "tree.expand", v)
		if stale {
			h.epoch++
		}
		v.(*folding).publishFolder(e, h.Answer(e), "b", h.tree["b"], nil)
		if h.page.State.Directory().Loaded("b") || (h.Result.Error == nil) != stale || !stale && h.Result.Error.Code != "publication_failed" {
			t.Fatal("stale or refused directory publication", stale, h.Result.Error)
		}
		e.Kernel.Cancel("end", "")
	}

	for _, tc := range []struct {
		command, args string
		list          bool
	}{
		{"files.scope", `{"scope":"all"}`, true},
		{"tree.expand", `{"tree":"files","target":"b","expanded":true}`, false},
	} {
		h := newHost(browsing().WithReading(Reading{Choice: 41}))
		e := h.run(t, tc.command, tc.args)
		reader, ok := cmdexec.IntentAs[feature.Reader](e)
		if !ok {
			t.Fatal(tc.command)
		}
		want := []cmdkernel.RequestFence{{Lane: "tree-job", Generation: 73}}
		if tc.list {
			want = append([]cmdkernel.RequestFence{{Lane: "files-view", Generation: 42}}, want...)
		}
		g := reader.TaskGuard(73)
		if g.Owner.PageID != "page" || !slices.Equal(g.Requests, want) {
			t.Fatal(tc.command, g)
		}
		done := h.slot.OnResult
		if done == nil {
			t.Fatal("no settlement", tc.command)
		}
		h.slot.Seq++
		later := Reading{Folder: "later", Choice: 56, Expand: true}
		h.SetFolderRead(later)
		done(context.Canceled)
		if h.page.State.Reading() != later {
			t.Fatal("old settlement cleared the new request")
		}
		if tc.list {
			if g := reader.TaskGuard(74); g.Owner.PageID != "" || len(g.Requests) != 0 {
				t.Fatal("old choice still accepted", g)
			}
		} else {
			h.page.State = h.page.State.WithoutDirectory()
			if g := reader.TaskGuard(74); g.Owner.PageID != "" || len(g.Requests) != 0 {
				t.Fatal("removed revision still accepted", g)
			}
		}
		e.Kernel.Cancel("done", "")
		if g := reader.TaskGuard(75); g.Owner.PageID != "" || len(g.Requests) != 0 {
			t.Fatal("released read", g)
		}
	}
}

func TestExpandingAnAlreadyReadTreeIndexesItsPaths(t *testing.T) {
	h := newHost(browsing())
	d := h.page.State.Directory().WithAll(h.all)
	h.page.State = h.page.State.WithDirectory(d, true)
	if d.Loaded("b") {
		t.Fatal("already indexed")
	}
	e := h.run(t, "tree.expand", `{"tree":"files","expanded":true}`)
	featuretest.ExpectKinds(t, e, "directory.expansion.applied")
	after := FolderFact.In(featuretest.Effects(e)[0].After)
	if h.page.State.hints != nil {
		t.Error("revision tree replaced by ordinary file paths")
	}
	if !after.FullLoaded || after.LoadedCount != 4 || h.Waiting() != 0 || !h.page.State.Directory().Loaded("b") || d.Loaded("b") {
		t.Fatal(after, h.Waiting(), h.page.State.Directory().Read())
	}
}

func TestListSnapshotsCannotEditTheDisplayedFiles(t *testing.T) {
	s := browsing()
	files := s.Files()
	first := s.First()
	files[0].Path = "other"
	roots := s.Tree().Roots()
	key := roots[0]
	roots[0] = "other"
	children, ok := s.Tree().Folder("a")
	if !ok || len(children) == 0 {
		t.Fatal(children)
	}
	child := children[0]
	children[0] = "other"
	d := s.Directory()
	before := d.Folders()["a"][0]
	v := d.Read()
	v.Folders["a"][0].Path = "other"
	delete(v.Folders, "a")
	again, _ := s.Tree().Folder("a")
	if s.First() != first || s.Tree().Roots()[0] != key || again[0] != child || d.Folders()["a"][0] != before {
		t.Fatal("snapshot changed the original")
	}
}

func TestScopeFactsFollowTheDisplayedMode(t *testing.T) {
	for _, tc := range []struct {
		s     State
		scope string
	}{
		{State{}.WithFiles(paths("a/one.go", "b/one.go"), false), "changes"},
		{browsing(), "loaded"},
	} {
		h := newHost(tc.s)
		e := h.run(t, "files.filter", `{"query":"one"}`)
		change := featuretest.Effects(e)[0]
		for _, target := range []cmdkernel.Target{e.Kernel.Result.Target, change.Before, change.After} {
			if got := ListFact.In(target); got == nil || got.Scope != tc.scope {
				t.Fatal(tc.scope, got)
			}
		}
		if tc.scope == "loaded" && !h.page.State.Tree().IsFolder("b") {
			t.Fatal("unread folders must remain searchable")
		}
		if tc.scope == "changes" && h.page.State.Hint("a/one.go") == "" {
			t.Fatal("missing path hint for changes")
		}
	}
	h := newHost(browsing())
	h.run(t, "files.scope", `{"scope":"all","query":"far"}`)
	h.Finish(t)
	if !h.page.State.Options().Whole() || h.page.State.Len() != 4 {
		t.Fatal(h.page.State.Options())
	}
	e := h.run(t, "files.filter", `{"query":""}`)
	effect := featuretest.Effects(e)[0]
	if h.page.State.Options().Whole() || h.page.State.Len() != 2 || ListFact.In(effect.Before).Scope != "all" || ListFact.In(effect.After).Scope != "loaded" || !h.page.State.Tree().IsFolder("b") {
		t.Fatal(h.page.State.Options(), h.page.State.Len(), effect)
	}
	h.run(t, "files.scope", `{"scope":"all"}`)
	h.run(t, "files.scope", `{"scope":"loaded"}`)
	if h.page.State.Len() != 2 || h.page.State.Options().Whole() {
		t.Fatal("failed to return to loaded folders")
	}
	h.page.Mode = 0
	h.commands().Refuses(t, "files.scope", `{"scope":"all"}`, "请先切换到文件树")
	h = newHost(State{})
	h.page.Mode = 1
	h.commands().Refuses(t, "files.scope", `{"scope":"all"}`, "请先切换到文件树")
}

func TestFolderReadAdmissionAndRelease(t *testing.T) {
	for _, stale := range []bool{false, true} {
		h := newHost(browsing())
		c := h.commands()
		v, err := c.Prepare("tree.expand", `{"tree":"files","target":"b","expanded":true}`)
		if err != nil {
			t.Fatal(err)
		}
		e := c.Start(t, "tree.expand", v)
		if stale {
			h.epoch++
			h.slot.Busy = true
		} else {
			e.Kernel.EffectContract = &cmdkernel.ResultContract{Effects: []string{"unrelated"}}
		}
		if v.Apply(h, e) == nil || h.page.State.Opened("b") || h.Waiting() != 0 || (stale && !h.slot.Busy) {
			t.Fatal("refused expansion disturbed the current reader", stale)
		}
		e.Kernel.Cancel("end", "")
	}

	h := newHost(browsing())
	c := h.commands()
	h.page.Window = false
	c.Refuses(t, "tree.expand", `{"tree":"files","expanded":true}`, errWindow.Error())
	c.Refuses(t, "tree.expand", `{"tree":"files","expanded":true,"target":"b"}`, errWindow.Error())
	for _, args := range []string{`{"tree":"files","expanded":false}`, `{"tree":"files","expanded":true,"mode":"loaded"}`, `{"tree":"files","target":"a","expanded":true}`} {
		if _, err := c.Prepare("tree.expand", args); err != nil {
			t.Fatal(args, err)
		}
	}
	h.page.Window = true
	c.Refuses(t, "tree.expand", `{"tree":"files","target":"a","expanded":true,"projectionToken":"old"}`, errRows.Error())
	c.Refuses(t, "tree.expand", `{"tree":"files","target":"../a","expanded":true}`, "路径")
	h.unbound = errors.New("no binding")
	for _, tc := range []struct {
		id, args string
		read     bool
	}{
		{"tree.expand", `{"tree":"files","target":"b","expanded":true}`, true},
		{"tree.expand", `{"tree":"files","target":"a","expanded":true}`, false},
		{"files.scope", `{"scope":"all"}`, true},
		{"files.layout", `{"mode":"tree"}`, false},
	} {
		v, err := c.Prepare(tc.id, tc.args)
		if err != nil {
			t.Fatal(err)
		}
		start, err := v.Start(h)
		if tc.read {
			if !errors.Is(err, h.unbound) {
				t.Fatal(tc, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(tc, err)
		}
		start.Release()
		switch v := v.(type) {
		case *folding:
			if v.h != nil || v.folders != nil || v.changes != nil {
				t.Fatal("retained folders")
			}
		case *listing:
			if v.h != nil {
				t.Fatal("retained files")
			}
		}
	}
}

func TestClosingOneFolderRetiresOnlyItsOwnRead(t *testing.T) {
	for _, tc := range []struct {
		folder          string
		busy, all, stop bool
	}{
		{"a", true, false, true}, {"b", true, false, false}, {"a", false, false, false}, {"a", true, true, false},
	} {
		h := newHost(browsing().Opening("a", "b").WithReading(Reading{Folder: tc.folder, All: tc.all}))
		h.slot.Busy = tc.busy
		h.run(t, "tree.expand", `{"tree":"files","target":"a","expanded":false}`)
		if (h.slot.Seq != 0) != tc.stop || (h.page.State.Reading().Folder == "") != tc.stop || h.slot.Busy != (tc.busy && !tc.stop) {
			t.Fatal(tc, h.slot.Seq, h.page.State.Reading())
		}
	}
}

func TestFolderIndexKeepsOldEntriesAndSortsNewOnes(t *testing.T) {
	d := NewDirectory(Read{}).WithFolder("", paths("known/")).WithAll(paths("z/b", "z/a", "z/a1", "top"))
	indexed := d.Indexed()
	rows := indexed.Folders()
	if len(rows[""]) != 1 || rows[""][0].Path != "known" || len(rows["z"]) != 3 || rows["z"][0].Path != "z/a" || rows["z"][2].Path != "z/b" || d.Loaded("z") {
		t.Fatal(rows)
	}
	s := State{}.WithDirectory(d, true)
	if s.Len() != 0 || s.WithOptions(s.Options().WithWhole(true)).Relisted(true).Len() != 4 {
		t.Fatal("wrong extent")
	}
}
