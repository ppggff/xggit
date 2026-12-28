package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func projectedFilePicker(a *App) navigationview.Snapshot {
	var frame navigationview.Snapshot
	_ = ui.NewTester(func(c *ui.Context) { frame = a.versionsFrame(c) }, 900, 650)
	return frame
}
func TestFilePickerRejectsOldReportsAndNativeOpenAcrossTargetReplacement(t *testing.T) {
	for _, change := range []string{"same-id-page", "epoch", "config", "reload", "reopen"} {
		t.Run(change, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
			readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
			frame := projectedFilePicker(a)
			tt := ui.NewTester(a.versionsView, 900, 650)
			bounds, ok := tt.Find("打开")
			if !ok {
				t.Fatal("open missing")
			}
			tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			switch change {
			case "same-id-page":
				replacement := *p
				replacement.commandInstance++
				a.current().pages.Replace(0, &replacement)
			case "epoch":
				a.current().commandEpoch++
			case "config":
				a.prefs.GitExecutable = "/new-config-must-not-run"
			case "reload":
				readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
			case "reopen":
				auxiliaryRun(t, a, "navigation.files.close", cmdexec.Empty{})
				auxiliaryRun(t, a, "navigation.files.open", cmdexec.Empty{})
			}
			roots, pages, selected := a.commands.Len(), a.current().pages.Len(), versionWindow(a).Selected
			tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			settleKeyboard(tt)
			report := navigationui.Report{Scene: frame.Values().FilePicker.Scene, Reading: frame.Values().FilePicker.Reading, Actions: []navigationui.Action{{Kind: navigationview.Activate, Scene: frame.Values().FilePicker.Scene, Token: frame.Values().FilePicker.Token, Source: "button"}}}
			err := a.consumeVersions(frame, report)
			if err == nil || a.commands.Len() != roots || a.current().pages.Len() != pages || versionWindow(a).Selected != selected {
				t.Fatal("old picker event adopted replacement target", err)
			}
		})
	}
}
func TestFilePickerUnloadedRestoreRetainsPendingViewportWithoutReplay(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	saved := a.versions.Save(a.versionsHost())
	saved.Position = stdwidgets.ListPosition{Row: 49, Offset: 12}
	a.restoreVersions(saved)
	roots, generation := a.commands.Len(), a.current().versionFilesJob.Seq
	tt := ui.NewTester(a.versionsView, 900, 650)
	tt.Frame()
	tt.Frame()
	if got := a.versions.Save(a.versionsHost()); got.Position != saved.Position || got.Selected != saved.Selected || a.versions.State.SeeksQuery() || projectedFilePicker(a).Values().FilePicker.FocusRevision || a.current().versionFilesJob.Seq != generation || a.commands.Len() != roots {
		t.Fatal("empty restored list overwrote pending position or replayed input", got.Position)
	}
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	if a.versions.State.Save().Position != saved.Position || versionWindow(a).Restoring {
		t.Fatal("exact restored tree/path did not install saved position")
	}
}
func TestFilePickerSameReportDraftPrefixLoadsActualRevisionAndEmptyDraft(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	frame := projectedFilePicker(a)
	report := navigationui.Report{Scene: frame.Values().FilePicker.Scene, Reading: frame.Values().FilePicker.Reading, Actions: []navigationui.Action{
		{Kind: navigationview.Input, Name: "revision", Value: "HEAD~1", Scene: frame.Values().FilePicker.Scene, Token: frame.Values().FilePicker.Token, Source: "button"},
		{Kind: navigationview.Load, Scene: frame.Values().FilePicker.Scene, Token: frame.Values().FilePicker.Token, Source: "button"},
	}}
	roots := a.commands.Len()
	if err := a.consumeVersions(frame, report); err != nil {
		t.Fatal(err)
	}
	pending := mustUICommandResult(t, a, a.commands.LatestID())
	done := wait(pending)
	if done.Status != "completed" || a.commands.Len() != roots+2 || versionWindow(a).RevisionDraft != "HEAD~1" || !versionWindow(a).Loaded {
		t.Fatal("draft prefix failed actual fixed tree load", done.Status)
	}
	frame = projectedFilePicker(a)
	report = navigationui.Report{Scene: frame.Values().FilePicker.Scene, Reading: frame.Values().FilePicker.Reading, Actions: []navigationui.Action{{Kind: navigationview.Input, Name: "revision", Value: "", Scene: frame.Values().FilePicker.Scene, Token: frame.Values().FilePicker.Token, Source: "button"}}}
	if err := a.consumeVersions(frame, report); err != nil || versionWindow(a).RevisionDraft != "" {
		t.Fatal("empty draft omitted from command arguments", err)
	}
}

func TestFilePickerSameReportEmptyMatchQueryPrefixCanActivateNewMatch(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	auxiliaryRun(t, a, "navigation.files.filter", navigatorInput{Query: cmdexec.Text("no-such-path")})
	frame := projectedFilePicker(a)
	if frame.Values().FilePicker.Selected >= 0 {
		t.Fatal("fixture not empty")
	}
	report := navigationui.Report{Scene: frame.Values().FilePicker.Scene, Reading: frame.Values().FilePicker.Reading, Actions: []navigationui.Action{{Kind: navigationview.Input, Name: "query", Value: "other", Scene: frame.Values().FilePicker.Scene, Token: frame.Values().FilePicker.Token, Source: "button"}, {Kind: navigationview.Activate, Scene: frame.Values().FilePicker.Scene, Token: frame.Values().FilePicker.Token, Source: "shortcut"}}}
	if err := a.consumeVersions(frame, report); err != nil {
		t.Fatal(err)
	}
	done := wait(mustUICommandResult(t, a, a.commands.LatestID()))
	if done.CommandID != "navigation.files.activate" || done.Status != "completed" || a.current().current().timeline.Query().Path != "other.txt" || versionWindow(a).Open {
		t.Fatal("query prefix lost actual new match activation", done.Status)
	}
}

func TestFilePickerSaveFailureRetainsAcceptedUIAndOldDurableSnapshot(t *testing.T) {
	a, _, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(workspacePath(), "session.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.versionsView, 900, 650)
	tt.Type("other")
	if versionWindow(a).Query != "other" || versionWindow(a).Selected != "other.txt" {
		t.Fatal("actual UI draft not accepted")
	}
	if err = os.Chmod(workspacePath(), 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(workspacePath(), 0700) })
	if err = a.checkpoint(true); err == nil {
		t.Fatal("real workspace save unexpectedly succeeded")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) || versionWindow(a).Query != "other" {
		t.Fatal("save failure lost accepted state or prior snapshot", err)
	}
	if err = os.Chmod(workspacePath(), 0700); err != nil {
		t.Fatal(err)
	}
	if err = a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	after, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(after, &saved); err != nil {
		t.Fatal(err)
	}
	roots := a.commands.Len()
	a.restoreVersions(saved.Panels.VersionFiles)
	if versionWindow(a).Query != "other" || versionWindow(a).Selected != "other.txt" || versionWindow(a).Loaded || a.current().versionFilesJob.Busy || a.commands.Len() != roots {
		t.Fatal("durable retry/restart snapshot replayed execution or lost accepted state")
	}
}

func TestFilePickerKeepsWhereItsReaderIs(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	frame := projectedFilePicker(a)
	picker := frame.Values().FilePicker
	reading := picker.Reading
	reading.Position = stdwidgets.ListPosition{Row: 1, Offset: 3}
	if err := a.consumeVersions(frame, navigationui.Report{Scene: picker.Scene, Reading: reading}); err != nil {
		t.Fatal(err)
	}
	if got := a.versions.State.Save().Position; got != reading.Position {
		t.Fatal("lost the position of the report", got)
	}
}

func TestFilePickerStopsAtWhatIsNotThere(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	frame := projectedFilePicker(a)
	picker := frame.Values().FilePicker
	next := navigationui.Action{Kind: navigationview.Close, Scene: picker.Scene, Token: picker.Token, Source: "button"}
	open, load := next, next
	open.Kind, load.Kind = navigationview.Activate, navigationview.Load
	roots := a.commands.Len()
	// Nothing is selected, so there is nothing to open, and what follows is not
	// taken either.
	report := navigationui.Report{Scene: picker.Scene, Reading: picker.Reading, Actions: []navigationui.Action{open, next}}
	if err := a.consumeVersions(frame, report); err != nil || a.commands.Len() != roots || !a.versions.State.Open() {
		t.Fatal(err, a.commands.Len()-roots)
	}
	// Loading takes the window to itself.
	report.Actions = []navigationui.Action{load, next}
	if err := a.consumeVersions(frame, report); err != nil || a.commands.Len() != roots+1 || !a.versions.State.Open() {
		t.Fatal(err, a.commands.Len()-roots)
	}
	wait(mustUICommandResult(t, a, a.commands.RequestID(roots)))
}

func TestFilePickerIsReleasedWhenItIsNoLongerDrawn(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	tt := ui.NewTester(a.versionsView, 900, 650)
	tt.Frame()
	scene := a.versions.Scene(a.versionsHost())
	if _, ok := a.navigationUI.FilePickerReading(scene); !ok || a.navigationFilePickerScene != scene {
		t.Fatal("the drawn window is not known")
	}
	a.releaseVersions()
	if _, ok := a.navigationUI.FilePickerReading(scene); !ok || a.navigationFilePickerScene != scene {
		t.Fatal("released a window that is drawn")
	}
	auxiliaryRun(t, a, "navigation.files.close", cmdexec.Empty{})
	a.releaseVersions()
	if _, ok := a.navigationUI.FilePickerReading(scene); ok || a.navigationFilePickerScene != "" {
		t.Fatal("keeps a window that is gone")
	}
}

func TestFilePickerTakesThePlaceOfTheOtherPanels(t *testing.T) {
	a, _, wait := readingFixture(t)
	for _, panel := range []UICommandRequest{commandRequest("navigation.open", `{}`), commandRequest("commands.open", `{"target":"layout.panel"}`)} {
		if r := a.ExecuteUICommand(panel); r.Error != nil {
			t.Fatal(panel.ID, r.Error)
		}
		if !a.navigator.Open() && !a.commandPanel.Open() {
			t.Fatal(panel.ID, "opened nothing")
		}
		readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
		if a.navigator.Open() || a.commandPanel.Open() {
			t.Fatal(panel.ID, "stays over the files")
		}
	}
}

func TestVersionFilesRepositoryIsInFrontOnlyWithAPage(t *testing.T) {
	a, _, _ := readingFixture(t)
	h := a.versionsHost()
	if _, ok := h.Front(); !ok || !h.HasWindow() {
		t.Fatal("the repository in front is not known")
	}
	s := a.current()
	s.pages = workspacenav.Tabs[*page]{}
	if _, ok := h.Front(); ok {
		t.Fatal("a repository without a page is in front")
	}
	s.repo = nil
	if _, ok := h.Front(); ok {
		t.Fatal("a repository that is not open is in front")
	}
	if _, ok := h.Repository(s.commandIdentity()); ok {
		t.Fatal("found a repository that is not open")
	}
	a.uiPost = nil
	if h.HasWindow() {
		t.Fatal("claims a window")
	}
}

// The window belongs to the application: using it neither ends a reading of the
// page behind it nor counts as an operation of that page.
func TestFilePickerLeavesThePageBehindItAlone(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	r := a.ExecuteUICommand(a.pageCommandRequest("navigation.files.load", `{}`))
	defer a.cancelUICommands()
	if e := a.commands.Execution(r.RequestID); e == nil || !e.ApplicationControl {
		t.Fatal(r.Status, r.Error)
	}
}

func TestFilePickerKnowsItsRepositoryAmongSeveral(t *testing.T) {
	a, first, _ := operationFixture(t)
	repo := &gitread.Repo{Path: "/other", Common: "/other/.git"}
	second := &session{commandEpoch: historyCommandIdentity.Add(1), repo: repo, pages: workspacenav.Of(newPage(repo, "历史", "history"))}
	a.sessions.Append(second)
	for _, s := range []*session{first, second} {
		if r, ok := a.versionsHost().Repository(s.commandIdentity()); !ok || r.ID() != s.commandIdentity() || r.Slot() != &s.versionFilesJob {
			t.Fatal("found another repository", ok)
		}
	}
}

// These commands act on the repository in front. One that names another is
// refused by the window, which says why.
func TestFilePickerCommandsDoNotLookForARepository(t *testing.T) {
	a, _, wait := readingFixture(t)
	const closed = "请先打开版本文件选择"
	filter, _ := findCommand("navigation.files.filter")
	sessions := a.sessions
	a.sessions = workspacenav.Tabs[*session]{}
	if got := a.commandDisabled(filter); got != a.tr(closed) {
		t.Fatal(got)
	}
	a.sessions = sessions
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	r := a.ExecuteUICommand(commandRequest("navigation.files.open", `{"repository":"gone"}`))
	if r.Error == nil || r.Error.Message != "仓库来源或工作区已变化，请重新打开版本文件选择" {
		t.Fatal(r.Error)
	}
	args := filesExample{Query: cmdexec.Text("a")}
	prepared, err := filter.formalRoute.prepare(a, UICommandRequest{Version: UICommandSchema, ID: filter.ID, Arguments: cmdexec.EncodeArgs(args)}, commandInput{Repository: args.Repository, Page: args.Page})
	if err != nil || prepared.invocation.owner != nil || !prepared.invocation.applicationControl {
		t.Fatal("the filter belongs to a repository", err)
	}
}

func TestFilePickerStartsAtTheVersionThatIsShown(t *testing.T) {
	a, p, wait := readingFixture(t)
	shown := p.ParentAt(0)
	{
		updatedCommit := p.Commit()
		updatedCommit.OID = shown
		p.installPageState(p.WithCommit(updatedCommit))
	}
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	if got := versionWindow(a).RevisionDraft; got != shown || got == p.repo.Head {
		t.Fatal(got, shown)
	}
}
