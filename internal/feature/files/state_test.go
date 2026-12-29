package files

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacesnapshot"
)

func paths(names ...string) []gitread.File {
	out := make([]gitread.File, len(names))
	for i, name := range names {
		out[i] = gitread.File{Path: name, Mode: "100644", Status: "M"}
		if folder, ok := strings.CutSuffix(name, "/"); ok {
			out[i] = gitread.File{Path: folder, Mode: folderMode}
		}
	}
	return out
}

func inOrder(s State) (out []string) {
	for f := range s.InOrder() {
		out = append(out, f.Path)
	}
	return out
}

func opened(s State) []string { return slices.Sorted(s.OpenFolders()) }

func rows(s State, folder string) []string {
	v, _ := s.Tree().Folder(folder)
	return v
}

func options(filter string, whole, flat bool, order filelist.Order) filelist.Options {
	return filelist.OrderChange(order).Apply(filelist.LayoutChange(flat, false).Apply(filelist.Options{}).WithFilter(filter).WithWhole(whole))
}

// browsing is the revision c with its top folder and "a" read.
func browsing() State {
	d := NewDirectory(Read{Key: "c", Comparison: gitread.Comparison{New: "c"}, Changes: map[string]gitread.File{
		"a/one.go": {Path: "a/one.go", Status: "R", OldPath: "zero.go", Stats: &gitread.LineStats{Added: 12, Deleted: 3}},
	}})
	d = d.WithFolder("", paths("a/", "b/", "top.go")).WithFolder("a", paths("a/deep/", "a/one.go"))
	return State{}.WithDirectory(d, true)
}

func TestFilesAreListedInFolders(t *testing.T) {
	files := paths("src/net/io/a.go", "src/net/io/b.go", "Docs/x.md", "main.go", "app.go")
	for name, test := range map[string]struct {
		options         filelist.Options
		roots, in, flow []string
	}{
		"as read":       {options("", false, false, filelist.Order{}), []string{"src/net/io", "Docs", "main.go", "app.go"}, []string{"src/net/io/a.go", "src/net/io/b.go"}, []string{"src/net/io/a.go", "src/net/io/b.go", "Docs/x.md", "main.go", "app.go"}},
		"by name":       {options("", false, false, filelist.Order{Sort: filelist.SortName}), []string{"app.go", "Docs", "main.go", "src/net/io"}, []string{"src/net/io/a.go", "src/net/io/b.go"}, []string{"app.go", "Docs/x.md", "main.go", "src/net/io/a.go", "src/net/io/b.go"}},
		"folders first": {options("", false, false, filelist.Order{Sort: filelist.SortNameDescending, FoldersFirst: true}), []string{"src/net/io", "Docs", "main.go", "app.go"}, []string{"src/net/io/b.go", "src/net/io/a.go"}, []string{"src/net/io/b.go", "src/net/io/a.go", "Docs/x.md", "main.go", "app.go"}},
		"flat":          {options("", false, true, filelist.Order{FoldersFirst: true}), []string{"Docs/x.md", "app.go", "main.go", "src/net/io/a.go", "src/net/io/b.go"}, nil, []string{"Docs/x.md", "app.go", "main.go", "src/net/io/a.go", "src/net/io/b.go"}},
		"filtered":      {options("DOC", false, false, filelist.Order{}), []string{"Docs"}, nil, []string{"Docs/x.md"}},
	} {
		s := State{}.WithOptions(test.options).WithFiles(files, false)
		if tree := s.Tree(); !slices.Equal(tree.Roots(), test.roots) || !slices.Equal(rows(s, "src/net/io"), test.in) || !slices.Equal(inOrder(s), test.flow) {
			t.Error(name, tree.Roots(), rows(s, "src/net/io"), inOrder(s))
		}
		if s.Len() != 5 || s.Tree().FileCount() != len(test.flow) || s.HasFolders() == test.options.Flat() {
			t.Error(name, s.Len(), s.Tree().FileCount(), s.HasFolders())
		}
	}

	s := State{}.WithFiles(files, false)
	if tree := s.Tree(); tree.Label("src/net/io") != "src/net/io" || tree.Label("src/net/io/a.go") != "a.go" || tree.FolderCount() != 4 {
		t.Error("folders with nothing else are one row", tree.labels, tree.children)
	}
	if got := s.Tree().Keys(); !slices.IsSorted(got) || !slices.Contains(got, "Docs/x.md") || !slices.Contains(got, "main.go") {
		t.Error(got)
	}
	if f, ok := s.Listed("nowhere"); ok {
		t.Error(f)
	}
}

func TestAFileThatBecameAFolderHasItsOwnRow(t *testing.T) {
	for _, files := range [][]gitread.File{paths("x", "x/y"), paths("x/y", "x")} {
		s := State{}.WithFiles(files, false)
		tree := s.Tree()
		if tree.Key("x") != "/x" || tree.Key("x/y") != "x/y" || Path("/x") != "x" || !slices.Equal(slices.Sorted(slices.Values(tree.Roots())), []string{"/x", "x"}) {
			t.Error(tree.Roots(), tree.Key("x"))
		}
		if tree.Label("/x") != "x" || len(inOrder(s)) != 2 {
			t.Error(tree.labels, inOrder(s))
		}
	}
}

func TestOnlyFoldersThatWereReadAreFiltered(t *testing.T) {
	s := browsing()
	if !slices.Equal(s.Tree().Roots(), []string{"a", "b", "top.go"}) || !slices.Equal(rows(s, "a"), []string{"a/deep", "a/one.go"}) || s.Tree().Label("a/one.go") != "one.go" {
		t.Fatal(s.Tree())
	}
	s = s.WithOptions(s.Options().WithFilter("nothing")).Arranged(true, true)
	if !slices.Equal(s.Tree().Roots(), []string{"a", "b"}) || !slices.Equal(rows(s, "a"), []string{"a/deep"}) || s.Tree().FileCount() != 0 {
		t.Error("a folder that was not read may hold a match", s.Tree())
	}
	if len(opened(s)) != 0 {
		t.Error("it stays closed", opened(s))
	}
	s = s.WithOptions(s.Options().WithFilter("one")).Arranged(true, true)
	if !slices.Equal(opened(s), []string{"a"}) {
		t.Error("a match is shown", opened(s))
	}
	if got := s.WithOptions(options("", false, true, filelist.Order{})).Arranged(true, true).Tree().Roots(); !slices.Equal(got, []string{"a/one.go", "top.go"}) {
		t.Error("a flat list has the files that are known", got)
	}
	d := s.Directory().WithAll(paths("a/one.go", "b/far.go"))
	s = s.WithOptions(options("far", true, false, filelist.Order{})).WithDirectory(d, true)
	if !slices.Equal(inOrder(s), []string{"b/far.go"}) || s.Len() != 2 {
		t.Error("every path is searched", inOrder(s))
	}
	if s = s.WithOptions(options("far", false, false, filelist.Order{})).Relisted(true); s.Len() != 2 || len(inOrder(s)) != 0 || !slices.Equal(s.Tree().Roots(), []string{"a", "b"}) {
		t.Error("and back to the folders", s.Files(), s.Tree())
	}
}

func TestAFilterOpensFoldersForAsLongAsItLasts(t *testing.T) {
	s := State{}.WithFiles(paths("a/x.go", "b/y.go", "c/z.go"), false).Opening("a")
	filter := func(s State, v string) State { return s.WithOptions(s.Options().WithFilter(v)).Arranged(false, true) }
	s = filter(s, "y")
	if !slices.Equal(opened(s), []string{"a", "b"}) || !slices.Equal(s.KeptOpen(), []string{"a"}) {
		t.Fatal(opened(s), s.KeptOpen())
	}
	if got := filter(s, "z"); !slices.Equal(got.KeptOpen(), []string{"a"}) {
		t.Error("typing on remembers the first", got.KeptOpen())
	}
	if got := filter(s, ""); !slices.Equal(opened(got), []string{"a"}) || got.filtering || got.before != nil {
		t.Error(opened(got))
	}
	// What the user opens or closes meanwhile stays.
	if got := filter(s.Expand([]string{"c"}, true).Expand([]string{"a"}, false), ""); !slices.Equal(opened(got), []string{"c"}) {
		t.Error(opened(got))
	}
	if got := filter(s.CollapseAll(), ""); len(opened(got)) != 0 || !got.Collapsed() {
		t.Error(opened(got))
	}
	if got := s.CollapseAll().Arranged(false, true); len(opened(got)) != 0 {
		t.Error("closed folders stay closed", opened(got))
	}
	if got := filter(s.ExpandLoaded(), ""); !slices.Equal(opened(got), []string{"a", "b"}) {
		t.Error("opening all includes what the filter opened", opened(got))
	}
	flat := s.WithOptions(options("z", false, true, filelist.Order{})).Arranged(false, true)
	if slices.Contains(opened(flat), "c") {
		t.Error("a flat list has none", opened(flat))
	}
	if got := s.WithOptions(s.Options().WithFilter("z")).Arranged(false, false); slices.Contains(opened(got), "c") {
		t.Error("only a filter that was typed opens folders", opened(got))
	}
}

func TestOpeningAndClosingFolders(t *testing.T) {
	s := browsing()
	was := s
	s = s.Expand([]string{"a", "a/deep"}, true)
	if len(opened(was)) != 0 || !slices.Equal(opened(s), []string{"a", "a/deep"}) || s.OpenRevision() == was.OpenRevision() {
		t.Fatal("the state before has changed", opened(was), opened(s))
	}
	if s.Place().Version == was.Place().Version || s.Place().Reveal == was.Place().Reveal || s.Rows(1) == was.Rows(1) || s.Token(1) == was.Token(1) || s.Token(1) == s.Token(2) || s.Rows(1) == s.Rows(2) {
		t.Error("the list does not follow", s.Place(), s.Rows(1), s.Token(1))
	}
	if !s.Expanded("a/deep") || s.Closing("a").Expanded("a/deep") || s.Expanded("b") {
		t.Error("a folder in a closed one cannot be seen into")
	}
	if s.Unread() != "a/deep" || s.Opening("b").Unread() != "a/deep" || s.Closing("a").Unread() != "" || s.Closing("a").Opening("b").Unread() != "b" || s.Opening("gone").Closing("a").Unread() != "" {
		t.Error("read next:", s.Unread(), s.Opening("b").Unread())
	}
	if got := s.WithDirectory(s.Directory().WithFailure("a/deep", "broken"), true); got.Unread() != "" {
		t.Error("a folder that failed is read when the user asks", got.Unread())
	}
	if s.AllCollapsed() || !s.CollapseAll().AllCollapsed() || !s.Closing("a").AllCollapsed() {
		t.Error("all closed", s.AllCollapsed())
	}
	c := s.WithReading(Reading{Expand: true}).CollapseAll()
	if !c.Collapsed() || c.Reading().Expand || c.OpenCount() != 0 || c.Expand([]string{"a"}, false).Collapsed() != true || c.Expand([]string{"a"}, true).Collapsed() {
		t.Error(c.Collapsed(), c.Reading())
	}
	if got := c.ExpandLoaded(); !slices.Equal(opened(got), []string{"a"}) || got.Collapsed() {
		t.Error("folders that were not read stay closed", opened(got))
	}
	if got := s.CollapseAll().Revealing("a/deep/f"); got.OpenCount() != 0 {
		t.Error("the user closed them", opened(got))
	}
	if got := was.Revealing("a/deep/f"); !slices.Equal(opened(got), []string{"a", "a/deep"}) {
		t.Error(opened(got))
	}
	list := State{}.WithFiles(paths("a/b", "c/d"), false)
	if got := list.ExpandLoaded(); !slices.Equal(opened(got), []string{"a", "c"}) {
		t.Error(opened(got))
	}
	if (State{}).HasFolders() || !(State{}).AllCollapsed() || (State{}).Unread() != "" {
		t.Error("nothing is listed")
	}
}

func TestARevisionIsReadStepByStep(t *testing.T) {
	d := NewDirectory(Read{Key: "k"})
	next := d.WithFolder("", paths("a/")).WithFailure("a", "broken")
	if d.Loaded("") || len(d.Folders()) != 0 || len(d.Failed()) != 0 || next.Failure("a") != "broken" || !slices.Equal(next.Failed(), []string{"a"}) || !next.Loaded("") {
		t.Fatal(d, next)
	}
	if got := next.WithFolder("a", paths("a/f")); got.Failure("a") != "" || next.Failure("a") == "" {
		t.Error(got.Failed())
	}
	found := next.WithFound(map[string][]gitread.File{"": paths("other"), "a": paths("a/f")})
	if len(found.Folders()[""]) != 1 || found.Folders()[""][0].Path != "a" || !found.Loaded("a") || len(found.Failed()) != 0 || next.Loaded("a") {
		t.Error(found)
	}
	if again := found.WithFound(map[string][]gitread.File{"a": nil}); again != found {
		t.Error("nothing is new")
	}
	if later := found.WithFailure("a", "later").WithFound(map[string][]gitread.File{"a": nil}); later.Failure("a") != "" || len(later.Folders()["a"]) != 1 {
		t.Error("it is known", later)
	}
	all := next.WithAll(paths("a/z", "a/b/c", "e", "a/b/a")).Indexed()
	if !all.Whole() || !all.Loaded("a/b") || !slices.EqualFunc(all.Folders()["a"], paths("a/b/", "a/z"), func(a, b gitread.File) bool { return a.Path == b.Path && a.Mode == b.Mode }) || all.Folders()["a/b"][0].Path != "a/b/a" {
		t.Error(all.Folders())
	}
	if len(all.Folders()[""]) != 1 {
		t.Error("what was read stays", all.Folders()[""])
	}
	if got := all.withoutFailures(); len(got.Failed()) != 0 || len(all.Failed()) != 1 {
		t.Error(got.Failed(), all.Failed())
	}
	if empty := NewDirectory(Read{}).WithAll(nil).Indexed(); !empty.Loaded("") {
		t.Error("a revision without files has been read")
	}
	r := all.Read()
	delete(r.Folders, "a")
	if !all.Loaded("a") || r.Key != "k" || !r.Whole || len(r.All) != 4 {
		t.Error("what is known was changed", r)
	}
	if r := (*Directory)(nil).Read(); r.Folders == nil || r.Whole {
		t.Error(r)
	}
}

func TestTheLastRevisionsAreKept(t *testing.T) {
	s := State{}
	for _, key := range []string{"1", "2", "3", "4"} {
		s = s.WithDirectory(NewDirectory(Read{Key: key}), true)
	}
	was := s
	s = s.WithDirectory(NewDirectory(Read{Key: "2"}).WithFolder("", nil), true)
	if !s.Kept("2").Loaded("") || was.Kept("2").Loaded("") || s.Kept("1") == nil {
		t.Error("one that is read further replaces itself")
	}
	s = s.WithDirectory(NewDirectory(Read{Key: "5"}), true)
	if s.Kept("1") != nil || s.Kept("2") == nil || s.Kept("5") == nil || was.Kept("1") == nil || len(s.kept) != keptDirectories {
		t.Error(s.kept)
	}
	if s.WithoutKept().Kept("5") != nil || s.WithoutKept().Directory() == nil || s.WithoutDirectory().Directory() != nil || s.WithoutDirectory().Kept("5") == nil {
		t.Error("the revision on the page and those before are apart")
	}
}

func TestNumbersOfLines(t *testing.T) {
	two, three := &gitread.LineStats{Added: 2}, &gitread.LineStats{Added: 3}
	s := State{}.WithFiles(paths("a", "b"), false)
	one := s.WithCount("a", two)
	if f, _ := one.Listed("a"); (f.Stats == nil || *f.Stats != *two) || one.Counts() != s.Counts()+1 {
		t.Error(f, one.Counts())
	}
	if f, _ := s.Listed("a"); f.Stats != nil {
		t.Error("the state before has changed")
	}
	if f, _ := one.Known("a"); f.Stats == nil || *f.Stats != *two {
		t.Error(f)
	}
	for f := range one.InOrder() {
		if f.Path == "a" && (f.Stats == nil || *f.Stats != *two) {
			t.Error(f)
		}
	}
	if again := one.WithCount("a", &gitread.LineStats{Added: 2}); again.Counts() != one.Counts() {
		t.Error("the same number")
	}
	if gone := one.WithCount("gone", two); gone.Counts() != one.Counts() {
		t.Error("a file that is not listed")
	}
	counted := []gitread.File{{Path: "a", Stats: three}, {Path: "b", Stats: three}, {Path: "more", Stats: three}}
	all, chosen := one.WithStatisticsError("failed").WithCounts(counted, "b")
	a, _ := all.Listed("a")
	b, _ := all.Listed("b")
	if (a.Stats == nil || *a.Stats != *two) || (b.Stats == nil || *b.Stats != *three) || chosen != three || all.StatisticsError() != "" || all.Counts() != one.Counts()+1 {
		t.Error("what was counted before stays", a.Stats, b.Stats, chosen, all.StatisticsError())
	}
	if f, _ := one.Listed("b"); f.Stats != nil || one.Files()[1].Stats != nil {
		t.Error("the state before has changed")
	}
	if _, chosen := one.WithCounts(counted, "a"); chosen != nil {
		t.Error("it had one", chosen)
	}
	if _, chosen := s.WithCounts([]gitread.File{{Path: "b", Stats: two}}, "b"); chosen != nil {
		t.Error("another list", chosen)
	}
	if got := one.WithFiles(paths("a"), false); len(got.counted) != 0 {
		t.Error("other files", got.counted)
	}
}

// Every path can be read again without losing the numbers of what is listed.
func TestCountsLastWhileTheSameRevisionIsListed(t *testing.T) {
	stats := &gitread.LineStats{Added: 1}
	read := func(key, revision string, whole bool) *Directory {
		return NewDirectory(Read{Key: key, Comparison: gitread.Comparison{New: revision}, All: paths("a"), Whole: whole}).WithFolder("", paths("a"))
	}
	whole := State{}.WithOptions(filelist.Options{}.WithWhole(true)).WithDirectory(read("k", "c", true), true).WithCount("a", stats)
	for name, test := range map[string]struct {
		from State
		to   *Directory
		kept bool
	}{
		"same":               {whole, read("k", "c", true), true},
		"another revision":   {whole, read("l", "c", true), false},
		"another comparison": {whole, read("k", "d", true), false},
		"only folders":       {whole, read("k", "c", false), false},
		"browsed":            {whole.WithOptions(filelist.Options{}), read("k", "c", true), false},
		"nothing before":     {whole.WithoutDirectory(), read("k", "c", true), false},
	} {
		if f, _ := test.from.WithDirectory(test.to, true).Listed("a"); (f.Stats != nil) != test.kept {
			t.Error(name, f.Stats)
		}
	}
}

func TestThePlaceInTheList(t *testing.T) {
	at := stdwidgets.ListPosition{Row: 4, Offset: 2}
	s := State{}.At(at, "d", true)
	if p := s.Place(); p.Position != at || p.Anchor != "d" || !p.Known || p.Version != 0 {
		t.Error("a list that scrolled by itself is where it is", p)
	}
	moved := s.MovedTo(stdwidgets.ListPosition{Row: -3, Offset: -1e300}, "x")
	if p := moved.Place(); p.Position.Row != 0 || !p.Known || p.Anchor != "x" || p.Version != 1 || p.Reveal != 1 {
		t.Error(p)
	}
	if p := s.Reset().Place(); p.Position.Row != 0 || p.Anchor != "" || p.Known || p.Version != 1 {
		t.Error(p)
	}
	if got := s.Emptied(); got.Len() != 0 || got.Tree().FileCount() != 0 || got.Place() != s.Place() {
		t.Error(got)
	}
	r := Reading{Folder: "a", All: true, Expand: true, Paused: true, Retry: true, Asked: &filelist.View{}, Choice: 7}
	s = s.WithReading(r).Opening("a")
	shown := s.Shown(Place{Anchor: "e"})
	if shown.Place().Anchor != "e" || shown.Reading() != (Reading{}) || shown.OpenRevision() != 1 || !shown.Opened("a") {
		t.Error(shown)
	}
	if got := s.WithoutRead().Reading(); got != (Reading{Expand: true, Paused: true, Choice: 7}) {
		t.Error(got)
	}
	if got := s.Stopped().Resumed().Reading(); got != (Reading{Choice: 7}) {
		t.Error(got)
	}
	if got := s.WithRead("b").Reading(); got != (Reading{Folder: "b", Expand: true, Paused: true, Choice: 7}) {
		t.Error(got)
	}
}

func TestStoppingAReadLeavesItToTryAgain(t *testing.T) {
	s := browsing().WithRead("b")
	got := s.Canceled("stopped", true)
	if r := got.Reading(); r.Folder != "" || !r.Paused || got.Directory().Failure("b") != "stopped" || s.Directory().Failure("b") != "" {
		t.Error(r, got.Directory().Failed())
	}
	for name, r := range map[string]Reading{"every path": {Folder: AllFolders, All: true, Expand: true}, "none": {}} {
		if got := s.WithReading(r).Canceled("stopped", true); len(got.Directory().Failed()) != 0 || !got.Reading().Paused || got.Reading().Expand {
			t.Error(name, got.Directory().Failed(), got.Reading())
		}
	}
	if got := (State{}).WithRead("b").Canceled("stopped", true); got.Directory() != nil || !got.Reading().Paused {
		t.Error(got)
	}
}

func TestEachModeIsLeftAsItIs(t *testing.T) {
	c := gitread.Comparison{Old: "o", New: "n"}
	s := State{}.WithFiles(paths("a/x", "b/y"), false).Opening("a").At(stdwidgets.ListPosition{Row: 3}, "a/x", true)
	s = s.WithOptions(s.Options().WithFilter("y")).Arranged(false, true)
	tree, restore := s.Leaving(0, 1, c, "a/x")
	if restore != nil || tree.OpenCount() != 0 || tree.Place().Known || tree.filtering {
		t.Fatal(restore, opened(tree), tree.Place())
	}
	left := tree.Left(0, c)
	if left == nil || left.Path != "a/x" || left.Anchor != "a/x" || Position(left.Position).Row != 3 || !slices.Equal(left.OpenDirs, []string{"a"}) || left.Collapsed {
		t.Fatal(left)
	}
	if tree.Left(1, c) != nil || tree.Left(0, gitread.Comparison{New: "n"}) != nil {
		t.Error("another mode or comparison")
	}
	left.OpenDirs[0] = "changed"
	tree = tree.Opening("t").CollapseAll()
	back, restore := tree.Leaving(1, 0, c, "t/f")
	if restore == nil || restore.Path != "a/x" || !slices.Equal(opened(back), []string{"a"}) || back.Collapsed() {
		t.Error(restore, opened(back))
	}
	if again, _ := back.Leaving(0, 1, c, ""); !again.Collapsed() {
		t.Error("the tree was closed")
	}
	if s.WithLeft(c, &workspacesnapshot.AppFilesModeReading{Mode: 2}).other != nil || tree.WithLeft(c, nil).other != nil {
		t.Error("a mode that does not exist")
	}
}

func TestSavingWhatIsListed(t *testing.T) {
	visible := State{}
	hidden := visible.WithHidden(true)
	if visible.Hidden() || !hidden.Hidden() || !hidden.Emptied().Fresh().Shown(Place{}).Hidden() || hidden.WithHidden(false).Hidden() {
		t.Fatal("list replacement or projection changed the page's visibility")
	}

	c := gitread.Comparison{New: "n"}
	s := State{}.WithOptions(options("q", true, true, filelist.Order{Sort: filelist.SortName, FoldersFirst: true})).Opening("a").WithLeft(c, &workspacesnapshot.AppFilesModeReading{Mode: 1, OpenDirs: []string{"z"}})
	v := s.CollapseAll().Opening("a").Save()
	if v.OtherFilesMode != nil || !v.TreeCollapsed || !slices.Equal(v.OpenDirs, []string{"a"}) || v.FileFilter != "q" || !v.WholeTree || !v.FlatFiles {
		t.Fatal(v)
	}
	v.OtherFilesMode = s.Left(1, c)
	back := browsing().Opening("b").Restored(v, c)
	if back.Options() != s.Options() || !back.Collapsed() || !slices.Equal(opened(back), []string{"a"}) || back.Left(1, c) == nil {
		t.Error(back.Options(), opened(back))
	}
	set := options("before", false, false, filelist.Order{Sort: filelist.SortNameDescending})
	viewed := State{}.WithOptions(set).Opening("b").Viewed(v, c)
	if o := viewed.Options(); o.Filter() != "q" || o.Order().Sort != filelist.SortNameDescending || !viewed.Collapsed() || !slices.Equal(opened(viewed), []string{"a", "b"}) || viewed.Left(1, c) == nil {
		t.Error(o, opened(viewed))
	}
	fresh := viewed.Fresh()
	if o := fresh.Options(); o.Filter() != "" || o.Whole() || o.Flat() || o.Order().Sort != filelist.SortNameDescending || fresh.OpenCount() != 0 || fresh.Collapsed() || fresh.Left(1, c) != nil {
		t.Error(o, opened(fresh))
	}
	raw, _ := json.Marshal(restoreKept(v).Save())
	var again Saved
	if err := json.Unmarshal(raw, &again); err != nil || !reflect.DeepEqual(again, v) {
		t.Error(string(raw), err)
	}
	if got := restoreKept(Saved{}).Save(); got.OtherFilesMode != nil {
		t.Error(got)
	}
}

func TestListOwnsInputAndPublishedSnapshots(t *testing.T) {
	stats := &gitread.LineStats{Added: 7}
	items := []gitread.File{{Path: "a", Stats: stats}}
	folders := map[string][]gitread.File{"": items}
	changes := map[string]gitread.File{"a": items[0]}
	d := NewDirectory(Read{Folders: folders, Changes: changes, All: items}).WithFolder("b", items).WithFound(map[string][]gitread.File{"c": items}).WithAll(items)
	s := State{}.WithFiles(items, false)
	items[0].Path = "b"
	stats.Added = 42
	delete(changes, "a")
	delete(folders, "")
	files := d.Read()
	for _, f := range []gitread.File{s.First(), files.Folders[""][0], files.Folders["b"][0], files.Folders["c"][0], files.All[0], files.Changes["a"]} {
		if f.Path != "a" || f.Stats == nil || f.Stats.Added != 7 {
			t.Fatal(f)
		}
		f.Stats.Added++
	}
	if s.First().Stats.Added != 7 || d.Read().Changes["a"].Stats.Added != 7 {
		t.Fatal("published counts alias the stored values")
	}
}

func TestSelectedFoldersRebuildOnlyOnNewInformation(t *testing.T) {
	for _, whole := range []bool{false, true} {
		for _, flat := range []bool{false, true} {
			s := State{}.WithOptions(options("", whole, flat, filelist.Order{}))
			if s.NeedsWholeTree() != (whole || flat) {
				t.Fatal(whole, flat)
			}
		}
	}
	dirs := map[string][]gitread.File{"b": paths("b/new.go")}
	if got := (State{}).WithSelectedFolders(dirs, true, nil); got.Directory() != nil {
		t.Fatal("invented a tree")
	}
	s := browsing()
	pos := stdwidgets.ListPosition{Row: 2, Offset: 3}
	calls := 0
	next := s.WithSelectedFolders(dirs, true, func() State { calls++; return s.At(pos, "b", true) })
	if calls != 1 || s.Directory().Loaded("b") || !next.Directory().Loaded("b") || next.Place().Position != pos || next.Place().Anchor != "b" {
		t.Fatal(calls, next.Place())
	}
	if kept := next.WithSelectedFolders(dirs, true, nil); kept.Directory() != next.Directory() || kept.Generation() != next.Generation() {
		t.Fatal("unchanged tree was rebuilt")
	}
	dirs["b"][0].Path = "changed"
	if got := next.Directory().Folders()["b"][0].Path; got != "b/new.go" {
		t.Fatal("retained mutable read", got)
	}
}
