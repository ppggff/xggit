package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/stdwidgets"

	"github.com/egoist/mygo/ui"
)

func TestFileTreeColumnsFactsSaveFailureRetryAndSnapshotInstallation(t *testing.T) {
	a, p, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	args := rectExample{Page: p.ID(), ColumnOrder: []string{"name", "stats", "status"}, ColumnWidths: []cmdexec.ColumnWidth{{ID: "name", Width: "140"}}}
	r := a.ExecuteUICommand(a.pageCommandRequest("files.columns", string(cmdexec.EncodeArgs(args))))
	if r.Status != "completed" || a.tabLayouts[p.Kind()].Files.Widths["name"] != 140 || len(presentationFacts(r, "reading.presentation.applied")) != 1 {
		t.Fatal(r)
	}
	path := filepath.Join(workspacePath(), "session.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	state := a.filesColumnsState(p)
	state.Order[0] = "mutated"
	state.Widths[0].Width = "1"
	if a.tabLayouts[p.Kind()].Files.Order[0] != "name" || a.tabLayouts[p.Kind()].Files.Widths["name"] != 140 {
		t.Fatal("shared query values")
	}
	if err = os.Chmod(workspacePath(), 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(workspacePath(), 0700) })
	args.ColumnWidths[0].Width = "180"
	failed := a.ExecuteUICommand(a.pageCommandRequest("files.columns", string(cmdexec.EncodeArgs(args))))
	after, err := os.ReadFile(path)
	if failed.Status != "failed" || a.tabLayouts[p.Kind()].Files.Widths["name"] != 180 || len(presentationFacts(failed, "reading.presentation.applied")) != 1 || len(presentationFacts(failed, "files.columns.saved")) != 0 || err != nil || !bytes.Equal(before, after) {
		t.Fatal("lost real prefix/durable snapshot", failed.Status, failed.Error, err)
	}
	if err = os.Chmod(workspacePath(), 0700); err != nil {
		t.Fatal(err)
	}
	retried := a.ExecuteUICommand(a.pageCommandRequest("files.columns", string(cmdexec.EncodeArgs(args))))
	if retried.Status != "completed" || len(presentationFacts(retried, "reading.presentation.applied")) != 0 || len(presentationFacts(retried, "files.columns.saved")) != 1 {
		t.Fatal(retried)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	next := newPage(p.repo, "restored", "history")
	restorePageReading(next, saved.Sessions[0].Pages[0].Reading)
	restarted := &App{}
	restarted.restoreTabLayouts(saved.TabLayouts, saved.ActiveRepo, saved.Sessions, saved.SourceReadings)
	if !reflect.DeepEqual(a.filesColumnsState(p), restarted.filesColumnsState(next)) || next.timeline.ConditionFocus() != "" || next.filesSource.owner != nil {
		t.Fatal("restore replay or lost columns")
	}
	for _, layout := range []ui.TableLayout{{Order: []string{"", "行数", "状态"}, Widths: map[string]float32{"": 180}}, {Order: []string{"", "Lines", "Status"}, Widths: map[string]float32{"": 180}}} {
		legacy := &App{tabLayouts: make(map[pagekind.Kind]tabLayout)}
		legacy.restoreTabLayouts(nil, "", []savedSession{{Pages: []savedPage{{Kind: next.Kind(), Reading: &pageReading{FilesColumns: layout}}}}}, nil)
		if !reflect.DeepEqual(legacy.tabLayouts[next.Kind()].Files.Order, []string{"name", "stats", "status"}) || legacy.tabLayouts[next.Kind()].Files.Widths["name"] != 180 {
			t.Fatal("current saved layout lost")
		}
	}
	beforeState, roots := cmdkernel.Key(capturePage(p)), a.commands.Len()
	for _, args := range []rectExample{{ColumnWidths: []cmdexec.ColumnWidth{{ID: "name", Width: "NaN"}}}, {ColumnOrder: []string{"name", "name"}}, {ColumnOrder: []string{"unknown"}}, {ColumnOrder: []string{"name"}, ProjectionToken: "stale"}} {
		result := a.ExecuteUICommand(a.pageCommandRequest("files.columns", string(cmdexec.EncodeArgs(args))))
		if result.Status != "rejected" || cmdkernel.Key(capturePage(p)) != beforeState || a.commands.Len() != roots {
			t.Fatal("invalid columns changed model", result)
		}
	}
}
func TestFileTreeNativePendingClickCannotSelectSamePathFromReplacementComparison(t *testing.T) {
	a, p, _ := readingFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 500, 500)
	rect, ok := tt.Find("README.md")
	if !ok {
		t.Fatal("missing original row")
	}
	x, y := rect.X+rect.W/2, rect.Y+rect.H/2
	tt.Press(x, y)
	p.installPageState(p.WithComparison(gitread.Comparison{Old: p.Comparison().New, New: p.Comparison().Old}))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	roots := a.commands.Len()
	tt.Release(x, y)
	if a.commands.Len() != roots || p.fileJob.Busy {
		t.Fatal("old native gesture selected replacement source", a.error)
	}
}
func TestFileTreeFinalLayoutCaptureReleaseAndRestoreVersion(t *testing.T) {
	a, p, _ := readingFixture(t)
	p.files = p.files.WithOptions(filelist.LayoutChange(true, false).Apply(p.files.Options()))
	p.installPageState(p.WithPath(""))
	rows := make([]gitread.File, 200)
	for i := range rows {
		rows[i] = gitread.File{Path: fmtFileTreePath(i)}
	}
	p.files = p.files.WithFiles(rows, p.Mode() == 1)
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 500, 280)
	rect, ok := tt.Find("file-000.go")
	if !ok {
		t.Fatal("missing list")
	}
	tt.Scroll(rect.X+20, rect.Y+10, 0, 900)
	pose, ok := a.fileTreeUI.Reading(a.fileTreeScene(a.current(), p))
	if !ok || pose.Reading.Position.Row < 10 {
		t.Fatal("native scroll did not move", pose.Reading.Position)
	}
	saved := captureReading(p)
	if saved.Files != pose.Reading.Position || saved.FilesAnchor != pose.Reading.Anchor {
		t.Fatal("final layout lost", saved.Files, pose.Reading.Position)
	}
	beforeClear := p.files
	p.files = p.files.Emptied()
	if _, ok := p.filesComponentPose(); ok {
		t.Fatal("cleared model borrowed old native rows")
	}
	p.files = beforeClear
	snapshot := *p
	if _, ok := snapshot.filesComponentPose(); ok {
		t.Fatal("copied page borrowed native source")
	}
	p.files = p.files.MovedTo(stdwidgets.ListPosition{Row: 4}, "file-004.go")
	if captureReading(p).Files.Row != 4 {
		t.Fatal("late native pose replaced snapshot version")
	}
	tt.Frame()
	p.captureFilesComponentPose()
	a.fileTreeUI.ReleaseScenes(nil)
	tt.Frame()
	if captureReading(p).Files.Row != 4 {
		t.Fatal("scene release lost saved primitive", captureReading(p).Files)
	}
}
func fmtFileTreePath(i int) string { return fmt.Sprintf("file-%03d.go", i) }
func TestFileTreeRejectedFileReadResetsNativeCandidateToAppliedFile(t *testing.T) {
	a, p, _ := readingFixture(t)
	// Reject before admission even though file.select can run without a window.
	a.bindingFactory.Close()
	original, body := p.CurrentPath(), p.fileBody.Model()
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 500, 500)
	roots := a.commands.Len()
	if err := tt.Click("other.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	pose, ok := a.fileTreeUI.Reading(a.fileTreeScene(a.current(), p))
	if !ok || pose.Cursor != original || p.CurrentPath() != original || p.fileBody.Model() != body || a.commands.Len() != roots || p.fileJob.Busy {
		t.Fatal("rejected selection retained pending business cursor", pose.Cursor, original, a.error)
	}
}
func TestFileTreeEmptyPendingSnapshotCannotOverwriteSavedViewport(t *testing.T) {
	a, p, _ := readingFixture(t)
	p.files = p.files.Emptied()
	p.files = p.files.Arranged(p.Mode() == 1, true)
	p.files = p.files.MovedTo(stdwidgets.ListPosition{Row: 80, Offset: 3}, "file-080.go")
	p.reopenAt(&savedPage{Reading: &pageReading{Files: p.files.Place().Position, FilesAnchor: p.files.Place().Anchor}})
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 500, 280)
	tt.Frame()
	saved := captureReading(p)
	if saved.Files.Row != 80 || saved.Files.Offset != 3 || saved.FilesAnchor != "file-080.go" {
		t.Fatal("empty pending native table discarded saved pose", saved.Files, saved.FilesAnchor)
	}
	p.files = p.files.WithOptions(filelist.LayoutChange(true, false).Apply(p.files.Options()))
	p.installPageState(p.WithPath(""))
	rows := make([]gitread.File, 200)
	for i := range rows {
		rows[i] = gitread.File{Path: fmtFileTreePath(i)}
	}
	p.files = p.files.WithFiles(rows, p.Mode() == 1)
	p.detail.PendingDetail = p.detail.Clear()
	tt.Frame()
	saved = captureReading(p)
	if saved.Files.Row != 80 || saved.FilesAnchor != "file-080.go" {
		t.Fatal("loaded snapshot failed to install original viewport", saved.Files, saved.FilesAnchor)
	}
}
func TestFileTreeNativeColumnPreviewPublishesOnlyAfterRelease(t *testing.T) {
	a, p, _ := readingFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 520, 450)
	tt.Frame()
	if err := tt.Click("排列"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("调整列布局"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("状态"); !ok {
		t.Fatal("arrange menu did not show the column header")
	}
	if err := tt.Click("排列"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("调整列布局"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.RightClick("README.md"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("拖动调整列宽"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	header, ok := tt.Find("状态")
	if !ok {
		t.Fatal("missing status header")
	}
	x, y := header.X-12, header.Y+header.H/2
	roots := a.commands.Len()
	tt.Press(x, y)
	tt.Move(x-30, y)
	if a.commands.Len() != roots || len(a.tabLayouts[p.Kind()].Files.Widths) != 0 || len(captureReading(p).FilesColumns.Widths) != 0 {
		t.Fatal("native column preview leaked into business snapshot")
	}
	tt.Release(x-30, y)
	if a.commands.Len() != roots+1 || a.tabLayouts[p.Kind()].Files.Widths["name"] <= 0 {
		t.Fatal("native release did not publish one actual column root", a.commands.Len()-roots, a.tabLayouts[p.Kind()].Files)
	}
	result := mustUICommandResult(t, a, a.commands.LatestID())
	if result.CommandID != "files.columns" || result.Status != "completed" || len(presentationFacts(result, "reading.presentation.applied")) != 1 {
		t.Fatal("native column result missing actual fact", result)
	}
}

func TestFileTreeOptionDragsFilenameEdgeWithoutHeader(t *testing.T) {
	a, p, _ := readingFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 520, 450)
	tt.Frame()
	if _, ok := tt.Find("调整文件名列宽"); ok {
		t.Fatal("resize edge active without Option")
	}
	tt.Move(420, 225)
	tt.HoldModifiers(ui.Alt)
	tt.Frame()
	tt.Frame()
	handle, ok := tt.Find("调整文件名列宽")
	header, _ := tt.Find("状态")
	if !ok || handle.Y+1 < header.Y+header.H {
		t.Fatal("Option did not expose filename edge below the header", handle, header)
	}
	x, y := handle.X+handle.W/2, handle.Y+handle.H/2
	roots := a.commands.Len()
	path := p.CurrentPath()
	tt.Press(x, y)
	tt.Move(x-45, y)
	tt.CancelPress()
	tt.Frame()
	if a.commands.Len() != roots || len(a.tabLayouts[p.Kind()].Files.Widths) != 0 || p.CurrentPath() != path {
		t.Fatal("canceled resize applied a width or selected a file", a.error)
	}
	tt.Frame()
	handle, ok = tt.Find("调整文件名列宽")
	if !ok {
		t.Fatal("filename handle did not return after cancel")
	}
	x, y = handle.X+handle.W/2, handle.Y+handle.H/2
	tt.Press(x, y)
	tt.Move(x-45, y)
	if a.commands.Len() != roots || len(a.tabLayouts[p.Kind()].Files.Widths) != 0 {
		t.Fatal("file drag preview published while held")
	}
	tt.Release(x-45, y)
	tt.HoldModifiers(0)
	tt.Frame()
	if a.commands.Len() != roots+1 || a.tabLayouts[p.Kind()].Files.Widths["name"] <= 0 || p.CurrentPath() != path {
		t.Fatal("filename resize did not publish exactly once", a.tabLayouts[p.Kind()].Files, a.error)
	}
	if r := mustUICommandResult(t, a, a.commands.RequestID(roots)); r.CommandID != "files.columns" || r.Status != "completed" {
		t.Fatal(r)
	}
}
func TestFileTreePendingNewSelectionDoesNotPersistPreviousAnchor(t *testing.T) {
	_, p, _ := readingFixture(t)
	p.files = p.files.MovedTo(stdwidgets.ListPosition{Row: 40}, "old-file.go")
	p.detail.PendingDetail = p.detail.ExpectSelection(true)
	saved := capturePage(p)
	if saved.CurrentPath != "" || saved.Reading.Files.Row != 0 || saved.Reading.FilesAnchor != "" {
		t.Fatal("pending new source retained previous file anchor", saved.CurrentPath, saved.Reading.Files, saved.Reading.FilesAnchor)
	}
}

func TestFileTreeRowCacheAndLazyMenuKeepOriginalComparison(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	var frame fileTreeFrame
	tester := ui.NewTester(func(c *ui.Context) {
		frame = a.projectFileTree(c, s, p)
		a.filesView(c, p)
	}, 500, 500)
	if node, ok := frame.model.Node("README.md"); !ok || node.Folder {
		t.Fatal("file row missing")
	}
	for _, request := range frame.actions {
		if request.Command == "file.history" || request.Command == "file.blame" {
			t.Fatal("right-click requests were built during projection")
		}
	}
	before := a.fileTreeRows
	tester.Frame()
	if a.fileTreeRows.instance != before.instance || a.fileTreeRows.generation != before.generation {
		t.Fatal("ordinary frames changed the file model")
	}
	p.installPageState(p.WithPath("README.md"))
	setLoadedFileStats(p, &gitread.LineStats{Added: 17, Deleted: 2})
	tester.Frame()
	if node, _ := frame.model.Node("README.md"); !node.Stats.Known || node.Stats.Added != 17 {
		t.Fatal("in-place file stats did not invalidate the detached model", node.Stats)
	}
	if err := tester.RightClick("README.md"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tester.Menu(), "文件历史") {
		t.Fatal("the original native row menu did not open", tester.Menu())
	}
	old := p.Comparison()
	{
		updatedComparison := p.Comparison()
		updatedComparison.Old, updatedComparison.New = old.New, old.Old
		p.installPageState(p.WithComparison(updatedComparison))
	}
	p.files = p.files.Arranged(p.Mode() == 1, true)
	roots := a.commands.Len()
	if err := tester.ChooseMenuItem("文件历史"); err != nil {
		t.Fatal(err)
	}
	if a.commands.Len() != roots || s.current() != p {
		t.Fatal("the old menu executed against a replacement comparison")
	}
	p.installPageState(p.WithComparison(old))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	tester.Frame()
	if err := tester.RightClick("README.md"); err != nil {
		t.Fatal(err)
	}
	if err := tester.ChooseMenuItem("旧版本", "文件历史"); err != nil {
		t.Fatal(err)
	}
	if a.commands.Len() != roots+1 {
		t.Fatal("menu did not issue exactly one command", a.error)
	}
	result, _ := a.UICommandResult(a.commands.LatestID())
	result = wait(result)
	if result.Status != "completed" || s.current().Kind() != "file" || s.current().timeline.Query().Path != "README.md" || !slices.Contains(s.current().timeline.Query().Tips, old.Old) {
		t.Fatal("old-side history did not retain its original target", result.Status, result.Error)
	}
}

func TestFileDirectoryTransitionCommandsAndRows(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	dir := t.TempDir()
	git := func(args ...string) { creationGit(t, dir, args...) }
	git("init")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.test")
	put := func(name, value string) {
		t.Helper()
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("dir/inner", "old child")
	put("node", "removed")
	git("add", ".")
	git("commit", "-m", "First")
	git("rm", "-r", ".")
	put("dir", "added")
	put("node/new", "new child")
	put("other", "ordinary")
	git("add", ".")
	git("commit", "-m", "Second")
	a, p, wait := openReadingFixture(t, dir)
	if p.files.Len() != 5 {
		t.Fatal(p.files)
	}
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other"})
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Target: "node", Expanded: cmdexec.Bool(true)})
	var frame fileTreeFrame
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); frame = a.projectFileTree(c, a.current(), p) }, 400, 400)
	tt.Frame()
	for _, name := range []string{"node", "dir"} {
		folder, ok := frame.model.Node(name)
		leaf, found := frame.model.Node(p.files.Tree().Key(name))
		if !ok || !found || !folder.Folder || leaf.Folder || folder.Label != name || leaf.Label != name || leaf.Tooltip != name || leaf.Status == "" || folder.Status != "" || folder.Stats.Known || len(folder.Children) != 1 {
			t.Fatal(folder, leaf)
		}
		menu, _ := a.fileTreeRowMenu(frame, folder.Key)
		fileMenu, _ := a.fileTreeRowMenu(frame, leaf.Key)
		if len(menu) == 0 || len(fileMenu) <= len(menu) {
			t.Fatal(menu, fileMenu)
		}
		port := mountedFileTreeCommands{app: a, frame: frame, source: "button"}
		if port.SelectFile(folder.Key) == nil {
			t.Fatal("directory accepted as a file")
		}
		if err := port.SelectFile(leaf.Key); err != nil {
			t.Fatal(err)
		}
		result, _ := a.UICommandResult(a.commands.LatestID())
		if result = wait(result); result.Status != "completed" || p.CurrentPath() != name || p.fileJob.Err != "" || !p.hasDiff() {
			t.Fatal(name, result.Status, result.Error, p.CurrentPath(), p.fileJob.Err)
		}
		tt.Frame()
		if frame.model.Values().CurrentPath != leaf.Key {
			t.Fatal("selected directory instead of file")
		}
	}
	saved := roundTripFindPage(t, capturePage(p))
	if saved.CurrentPath != "dir" || !slices.Contains(saved.OpenDirs, "node") {
		t.Fatal(saved.CurrentPath, saved.OpenDirs)
	}
	for _, mode := range []string{"list", "tree"} {
		readRun(t, a, wait, "files.layout", filesExample{Mode: mode})
		for _, name := range []string{"node", "node/new", "dir", "dir/inner", "other"} {
			readRun(t, a, wait, "file.select", fileSelectionInput{Path: name})
			if p.CurrentPath() != name || !p.hasDiff() {
				t.Fatal(mode, name, p.CurrentPath(), p.fileJob.Err)
			}
		}
	}
}
