package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"xggit/internal/feature/sidebar"

	"xggit/internal/cmdexec"
	"xggit/internal/filetreeui"
	"xggit/internal/filetreeview"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestDirectoryCandidateDoesNotPublishAndCompressesRecursiveGesture(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Expanded: cmdexec.Bool(true)})
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Expanded: cmdexec.Bool(false)})
	var frame fileTreeFrame
	ui.NewTester(func(c *ui.Context) { frame = a.projectFileTree(c, a.current(), p) }, 500, 500)
	before := capturePage(p)
	candidate := filetreeui.Report{Scene: frame.scene, Actions: []filetreeui.Action{{Kind: filetreeview.Expand, Scene: frame.scene, Token: frame.token, Source: "button", Changes: []filetreeview.Expansion{{Target: "deep", Expanded: true, Recursive: true}}}}}
	if p.files.Opened("deep") || len(before.OpenDirs) != 0 {
		t.Fatal("candidate escaped into model")
	}
	a.fileTreeUI = filetreeui.New()
	if err := a.consumeFileTreeReport(frame, candidate); err != nil {
		t.Fatal(err)
	}
	if !p.files.Opened("deep/nested") {
		t.Fatal("candidate did not publish")
	}
	r, _ := a.UICommandResult(a.commands.LatestID())
	if r.CommandID != "tree.expand" || r.Status != "completed" {
		t.Fatal(r)
	}
	// The old scene token cannot retarget a subsequent tree projection.
	roots := a.commands.Len()
	if err := a.consumeFileTreeReport(frame, candidate); err == nil || a.commands.Len() != roots {
		t.Fatal("stale native candidate accepted")
	}

}

func TestDirectoryNativeKeysDispatchAndPreserveChildPreference(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.filesView(c, p) }, 500, 500)
	if err := tt.Click("deep"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	if !p.files.Opened("deep") {
		t.Fatal("native Right bypassed candidate publication")
	}
	rid := a.commands.LatestID()
	r, _ := a.UICommandResult(rid)
	if r.CommandID != "tree.expand" {
		t.Fatal(r)
	}
	for p.treeJob.Busy {
		wait(r)
		tt.Frame()
		r, _ = a.UICommandResult(rid)
	}
	tt.Key(0, ui.KeyLeft)
	if p.files.Opened("deep") {
		t.Fatal("native Left did not collapse")
	}
	// A nonrecursive collapse retains remembered descendants.
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Target: "deep", Expanded: cmdexec.Bool(true), Recursive: cmdexec.Bool(true)})
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Target: "deep", Expanded: cmdexec.Bool(false)})
	if p.files.Opened("deep") || !p.files.Opened("deep/nested") {
		t.Fatal("single collapse erased child preference")
	}
}

func TestDirectoryReadCancellationAndProjectionAdmissionRealGit(t *testing.T) {
	a, p, wait := readingFixture(t, "sha256")
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	q := fileSelectionQueue(a)
	oldFile, oldCode, model := p.CurrentPath(), p.fileBody.Model(), p.files.Directory()
	token := fileTreeToken(p)
	r := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", string(cmdexec.EncodeArgs(treeExample{Tree: "files", Target: "deep", Expanded: cmdexec.Bool(true), ProjectionToken: token}))))
	if r.Status != "accepted" || len(r.Tasks) != 1 || r.Tasks[0].Binding == nil || p.files.Directory() != model {
		t.Fatal(r)
	}
	closed := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","target":"deep","expanded":false}`))
	if closed.Status != "completed" || p.treeJob.Busy {
		t.Fatal(closed)
	}
	fileSelectionApply(t, q)
	r, _ = a.UICommandResult(r.RequestID)
	if r.Status != "canceled" || p.files.Directory() != model || p.CurrentPath() != oldFile || p.fileBody.Model() != oldCode {
		t.Fatal("collapsed directory published late", r)
	}
	before := a.UIState().Token
	for _, args := range []treeExample{
		{Tree: "files", Target: "deep", Expanded: cmdexec.Bool(true), ProjectionToken: token},
		{Tree: "files", Target: "../deep", Expanded: cmdexec.Bool(true)},
		{Tree: "files", Target: "README.md", Expanded: cmdexec.Bool(true)},
		{Tree: "files", Target: "deep", Mode: "all", Expanded: cmdexec.Bool(true)},
		{Tree: "files", Target: "deep", Page: "closed-page", Expanded: cmdexec.Bool(true)},
	} {
		bad := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", string(cmdexec.EncodeArgs(args))))
		if bad.Status != "rejected" || a.UIState().Token != before {
			t.Fatal("bad directory intent mutated state", bad)
		}
	}
}

func TestDirectoryRestoreUsesPublishedStateAndDraftDoesNotReplay(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Target: "deep", Expanded: cmdexec.Bool(true)})
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "deep/nested/你好 file.go"})
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Target: "deep", Expanded: cmdexec.Bool(false)})
	candidate := filetreeview.Expansion{Target: "deep", Expanded: true}
	_ = candidate // Detached native proposal is never part of capturePage.
	saved := capturePage(p)
	data, _ := json.Marshal(saved)
	var decoded savedPage
	json.Unmarshal(data, &decoded)
	if !reflect.DeepEqual(saved.OpenDirs, decoded.OpenDirs) || len(saved.OpenDirs) != 1 || saved.OpenDirs[0] != "deep/nested" {
		t.Fatal("saved widget candidate", saved.OpenDirs)
	}
	b := &App{prefs: defaults()}
	dest := newPage(p.repo, "history", "history")
	s := &session{repo: p.repo, pages: workspacenav.Of(dest)}
	b.sessions = workspacenav.Of(s)
	q := fileSelectionQueue(b)
	dest.awaitRestore(&decoded)
	b.readRestoredPage(s, dest)
	for dest.primaryJob.Busy || dest.detailJob.Busy || dest.fileJob.Busy {
		fileSelectionApply(t, q)
	}
	if dest.files.Opened("deep") || !dest.files.Opened("deep/nested") || dest.CurrentPath() != saved.CurrentPath || b.commands.Count() != 0 {
		t.Fatal("restore replayed or lost expansion")
	}
	if dest.files.Opened("deep") {
		t.Fatal("restored model not projected")
	}
	openTestPanel(t, a, "commands.open", formExample{Target: "tree.expand"})
	a.commandPanel.State = a.commandPanel.WithField("tree", "files")
	a.commandPanel.State = a.commandPanel.WithField("target", "deep")
	a.commandPanel.State = a.commandPanel.WithField("recursive", "true")
	draft := a.snapshotCommandPanel()
	b.restoreCommandPanel(draft)
	if b.commandPanel.Value("target") != "deep" || b.commandPanel.Value("recursive") != "true" || b.commands.Count() != 0 {
		t.Fatal("draft replayed")
	}
	s.stop()
	if b.bindingFactory != nil {
		b.bindingFactory.Close()
	}
}

func TestDirectoryExplicitBackgroundAndSidebarParity(t *testing.T) {
	a, p, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	s := a.current()
	other := newPage(p.repo, "other", "tag")
	a.sessions.Append(&session{repo: p.repo, pages: workspacenav.Of(other)})
	a.sessions.SelectAt(1)
	r := readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Target: "deep", Page: p.ID(), Expanded: cmdexec.Bool(true)})
	if !p.files.Opened("deep") || a.sessions.Index() != 1 || r.OriginContext.PageID != other.ID() {
		t.Fatal("lost explicit owner", r)
	}
	a.sessions.SelectAt(0)
	for _, row := range a.sideRows(s) {
		if row.Header {
			readRun(t, a, wait, "tree.expand", treeExample{Tree: "sidebar", Target: sidebar.RowKey(row), Expanded: cmdexec.Bool(false)})
			if !s.current().sidebar.Closed(row.Target) {
				t.Fatal("sidebar command did not collapse")
			}
			readRun(t, a, wait, "sidebar.navigate", sidebarInput{Direction: "open", Target: sidebar.RowKey(row)})
			if s.current().sidebar.Closed(row.Target) {
				t.Fatal("sidebar keyboard did not use same state")
			}
			return
		}
	}
	t.Fatal("no sidebar group fixture")
}

func TestDirectoryStateCopiesBulkFormAndTagAction(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	state := a.UIState().Repositories[0].Pages[0]
	if state.FileTreeToken == "" || len(state.FileDirectories) == 0 {
		t.Fatal("missing query candidates")
	}
	state.FileDirectories[0].Path = "mutated"
	if a.UIState().Repositories[0].Pages[0].FileDirectories[0].Path == "mutated" {
		t.Fatal("query aliases model")
	}
	openTestPanel(t, a, "commands.open", formExample{Target: "tree.expand"})
	a.commandPanel.State = a.commandPanel.WithField("tree", "files")
	a.commandPanel.State = a.commandPanel.WithField("expanded", "false")
	d, _ := findCommand("tree.expand")
	r := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", string(a.panelCommandArguments(d.UICommandSpec))))
	if r.Status != "completed" {
		t.Fatal("optional unchecked recursive broke bulk form", r)
	}
	s := a.current()
	s.refs = []gitread.Ref{{Name: "refs/tags/blob", Kind: "tag", TargetType: "blob"}}
	if (navCandidate{Kind: "tag", Target: "refs/tags/blob", Owner: s}).ActionHint(english.Text(nil), candidateReferences) != "Enter 查看标签详情" {
		t.Fatal("blob tag falsely advertises commit location")
	}
}

func TestDirectoryFilteredGestureKeepsUnrelatedTemporaryExpansionOutOfSave(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Expanded: cmdexec.Bool(true)})
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Expanded: cmdexec.Bool(false)})
	p.files = p.files.Expand(nil, true) // Permit automatic filter reveal after the explicit bulk collapse.
	p.files = p.files.WithOptions(p.files.Options().WithFilter("file.go"))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	if !p.files.Opened("deep") || len(p.files.KeptOpen()) != 0 {
		t.Fatal("fixture did not temporarily reveal filter matches")
	}
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Target: "deep/nested", Expanded: cmdexec.Bool(false)})
	if len(capturePage(p).OpenDirs) != 0 {
		t.Fatal("unrelated auto-expanded parent persisted")
	}
	p.files = p.files.WithOptions(p.files.Options().WithFilter(""))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	if p.files.Opened("deep") {
		t.Fatal("clearing filter retained temporary parent expansion")
	}
	// Explicit expansion is remembered independently of automatic parents.
	p.files = p.files.WithOptions(p.files.Options().WithFilter("file.go"))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Target: "deep/nested", Expanded: cmdexec.Bool(true)})
	saved := capturePage(p)
	if len(saved.OpenDirs) != 1 || saved.OpenDirs[0] != "deep/nested" {
		t.Fatal("explicit filtered choice lost", saved.OpenDirs)
	}
}

func TestDirectoryRecursiveIntentAndStateBudget(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	many := make([]gitread.File, 10000)
	for i := range many {
		many[i].Path = fmt.Sprintf("root/%05d/file", i)
	}
	p.files = p.files.WithFiles(many, false)
	args := treeExample{Tree: "files", TreeChanges: []cmdexec.DirectoryChange{{Target: "root", Expanded: true, Recursive: true}}}
	if len(cmdexec.EncodeArgs(args)) > 1024 {
		t.Fatal("recursive gesture produced oversized request")
	}
	if len(p.files.Folders()) != 256 {
		t.Fatal("directory query exceeded candidate budget")
	}
}

func TestDirectorySidebarQueryAndRejectedCommandDoNotWriteDefaults(t *testing.T) {
	a := navFixture()
	s := a.current()
	s.current().sidebar = s.current().sidebar.WithCollapsed(nil)
	s.refs = append(s.refs, gitread.Ref{Name: "refs/remotes/new-server/topic", Kind: "remote"})
	first := a.UIState()
	second := a.UIState()
	if s.current().sidebar.Collapsed() != nil || first.Token != second.Token || !reflect.DeepEqual(first.Repositories[0].SidebarDirectories, second.Repositories[0].SidebarDirectories) {
		t.Fatal("query wrote sidebar defaults")
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"sidebar","target":"missing","expanded":true}`))
	if r.Status != "rejected" || s.current().sidebar.Collapsed() != nil {
		t.Fatal("pure admission initialized defaults", r)
	}
	for _, entry := range first.Repositories[0].SidebarDirectories {
		if entry.Key == sidebar.RowKey(sideRow{Header: true, Target: "BRANCHES"}) && entry.Expanded {
			t.Fatal("query ignored default collapsed state")
		}
	}
}

func TestDirectoryAdmissionRequiresCompletionChannelOnlyForReads(t *testing.T) {
	p := directoryFixture()
	a := &App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
	before := a.UIState().Token
	r := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","target":"src","expanded":true}`))
	if r.Status != "rejected" || p.treeJob.Busy || p.files.OpenCount() != 0 || a.UIState().Token != before {
		t.Fatal("read admitted without completion channel", r)
	}
	r = a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","target":"src","expanded":false}`))
	if r.Status != "completed" {
		t.Fatal("collapse incorrectly requires window", r)
	}
	next := p.files.Directory()
	next = next.WithFolder("src", []gitread.File{})
	p.files = p.files.WithDirectory(next, p.Mode() == 1)
	r = a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","target":"src","expanded":true}`))
	if r.Status != "completed" || !p.files.Opened("src") || p.treeJob.Busy {
		t.Fatal("loaded expansion incorrectly requires window", r)
	}
}

func TestDirectoryRestoreRevealRequiresSameComparison(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	p.installPageState(p.WithComparison(gitread.Comparison{Old: "parent", New: "B"}))
	saved := capturePage(p)
	saved.CurrentPath = "deep/nested/file.go"
	p.detail.PendingDetail = p.detail.KeepReading(&saved)
	setFileIdentity(p, gitread.File{Path: saved.CurrentPath})
	if p.files.OpenCount() != 0 {
		t.Fatal("same-version restoration reopened a hidden parent")
	}
	// A new selection can supersede restoration while its old file is pending.
	// The saved path matches B's first file, but this is a different comparison.
	p.installPageState(p.WithComparison(gitread.Comparison{Old: "B", New: "C"}))
	setFileIdentity(p, gitread.File{Path: saved.CurrentPath})
	if !p.files.Opened("deep") || !p.files.Opened("deep/nested") {
		t.Fatal("old restoration suppressed revealing a new commit's file")
	}
}
