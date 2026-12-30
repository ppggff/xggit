package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/feature/clipboard"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func clipboardFixture(t *testing.T) (*App, *page, *ui.Tester) {
	t.Helper()
	a, p, _ := readingFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c); ui.Text(c, "clipboard") }, 320, 160)
	return a, p, tt
}
func copyRun(t *testing.T, a *App, args cmdexec.Payload) cmdexec.Result {
	t.Helper()
	r := a.ExecuteUICommand(a.pageCommandRequest("clipboard.copy", string(cmdexec.EncodeArgs(args))))
	if r.Status != "completed" {
		t.Fatalf("copy: %+v", r)
	}
	return r
}
func TestClipboardCommandFrozenOwnerMetadataAndNoPayloadRetention(t *testing.T) {
	a, p, tt := clipboardFixture(t)
	s := a.current()
	{
		updatedCommit := p.Commit()
		updatedCommit.Message = "Subject\n\n" + strings.Repeat("你好\tfull message\n", 3000)
		p.installPageState(p.WithCommit(updatedCommit))
	}
	before := viewerFingerprint(t, p.repo.Path)
	co := p.Commit()
	for kind, want := range map[string]string{"hash": co.OID, "short-hash": a.short(co.OID), "message": co.Message, "author-name": co.Author, "author-email": co.Identity().Email, "committer-name": co.Identity().Committer, "committer-email": co.Identity().CommitterEmail} {
		r := copyRun(t, a, copyExample{Kind: kind, Target: co.OID, Repository: a.repositoryCommandKey(s), Page: p.ID()})
		if tt.Clipboard() != want {
			t.Fatal(kind, "clipboard differs")
		}
		facts := presentationFacts(r, "clipboard.written")
		if len(facts) != 1 || feature.ClipboardFact.In(facts[0].After).Bytes != len(want) || facts[0].After.Owner.PageID != p.ID() || feature.ClipboardFact.In(*r.Target).Kind != kind {
			t.Fatal(kind, r)
		}
		e := a.commands.Execution(r.RequestID)
		if clipboardOf(e).text != "" || clipboardOf(e).owner != nil || clipboardOf(e).page != nil {
			t.Fatal("terminal payload retained")
		}
		feature.ClipboardFact.In(facts[0].After).Kind = "mutated"
		cached, _ := a.UICommandResult(r.RequestID)
		if feature.ClipboardFact.In(presentationFacts(cached, "clipboard.written")[0].After).Kind != kind {
			t.Fatal("fact aliases")
		}
	}
	// A resolved command copies its captured body even if a surrounding model is
	// changed before application; a closed/rebuilt owner is rejected instead.
	v, err := a.resolveClipboard(clipboard.Request{Kind: "message", Target: co.OID})
	if err != nil {
		t.Fatal(err)
	}
	{
		updatedCommit := p.Commit()
		updatedCommit.Message = "Later body"
		p.installPageState(p.WithCommit(updatedCommit))
	}
	e, err := a.newClipboardExecution(cmdexec.Result{RequestID: "frozen", CommandID: "clipboard.copy"}, v)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.applyClipboard(e); err != nil || tt.Clipboard() != co.Message {
		t.Fatal("retargeted", err)
	}
	e.Kernel.FinishBody(nil)
	v, err = a.resolveClipboard(clipboard.Request{Kind: "hash"})
	if err != nil {
		t.Fatal(err)
	}
	e, err = a.newClipboardExecution(cmdexec.Result{RequestID: "closed", CommandID: "clipboard.copy"}, v)
	if err != nil {
		t.Fatal(err)
	}
	old := tt.Clipboard()
	s.pages = workspacenav.Tabs[*page]{}
	if err = a.applyClipboard(e); err == nil || tt.Clipboard() != old {
		t.Fatal("closed owner copied")
	}
	s.pages = workspacenav.Of(p)
	if !reflect.DeepEqual(before, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("copied by writing Git repo")
	}
}
func TestClipboardCommandRejectsStaleTargetsAndCopiesLargeArtifact(t *testing.T) {
	a, p, tt := clipboardFixture(t)
	s := a.current()
	copyRun(t, a, copyExample{Kind: "hash"})
	old := tt.Clipboard()
	for _, args := range []copyExample{{Kind: "hash", Target: "unknown"}, {Kind: "path", Target: "other"}, {Kind: "hash", Revision: "stale"}, {Kind: "hash", Page: "closed"}, {Kind: "hash", Repository: "missing"}, {Kind: "artifact"}} {
		r := a.ExecuteUICommand(a.pageCommandRequest("clipboard.copy", string(cmdexec.EncodeArgs(args))))
		if r.Status != "rejected" || len(r.Receipts) != 0 || tt.Clipboard() != old {
			t.Fatal("invalid copy side effect", args, r)
		}
	}
	p.installPageState(p.WithKind("artifact"))
	p.fileBody = p.fileBody.WithRaw([]byte(strings.Repeat("diff 日本語\n", 20000)))
	setBodySourceFixture(p, textCode("change.body", p.fileBody.Raw()))
	r := copyRun(t, a, copyExample{Kind: "artifact"})
	if tt.Clipboard() != p.fileBody.Text() || feature.ClipboardFact.In(*r.Target).Bytes != len(p.fileBody.Text()) {
		t.Fatal("artifact truncated")
	}
	rbytes, _ := json.Marshal(r)
	if len(rbytes) > 6000 || strings.Contains(string(rbytes), "日本語") {
		t.Fatal("body stored in fact")
	}
	p.fileJob.Busy = true
	if _, err := a.resolveClipboard(clipboard.Request{Kind: "artifact"}); err == nil {
		t.Fatal("pending body allowed")
	}
	p.fileJob.Busy = false
	p.installPageState(p.WithKind("history"))
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{"refs/heads/main": true})
	copyRun(t, a, copyExample{Kind: "condition", Target: "include:refs/heads/main"})
	if tt.Clipboard() != "refs/heads/main" {
		t.Fatal("reference label instead of full name")
	}
}
func TestClipboardCommandsResultSnapshotUIAndRecoveryWithoutReplay(t *testing.T) {
	a, p, tt := clipboardFixture(t)
	s := a.current()
	// An actual app-owned button and the command API share the same resolver.
	tt = ui.NewTester(func(c *ui.Context) {
		a.detailView(c, s, p)
	}, 900, 500)
	if err := tt.Click("提交"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("复制完整 message"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != p.Commit().Message {
		t.Fatal("button failed")
	}
	records := a.operationStore().Snapshot()
	if records[len(records)-1].Command.ID != "clipboard.copy" {
		t.Fatal("button bypassed command")
	}
	a.commandPanel.result = cmdexec.Result{RequestID: "previous-result"}
	a.commandPanel.State, _ = a.commandPanel.WithResult([]byte(strings.Repeat("{full output}\n", 12000)))
	copyRun(t, a, copyExample{Kind: "command-result", Target: "previous-result"})
	if tt.Clipboard() != a.commandPanel.JSON() {
		t.Fatal("copied preview instead of full output")
	}
	a.operations.Refresh(a.operationsHost())
	copyRun(t, a, copyExample{Kind: "operation", Target: records[len(records)-1].ID})
	if !strings.Contains(tt.Clipboard(), "clipboard.copy") {
		t.Fatal("operation not copied")
	}
	a.selectPanelCommand("clipboard.copy")
	a.commandPanel.State = a.commandPanel.WithField("kind", "message")
	a.commandPanel.State = a.commandPanel.WithField("target", "unsubmitted draft")
	before := capturePage(p)
	form := a.snapshotCommandPanel()
	clip := tt.Clipboard()
	fresh := restorePresentationPage(t, p)
	after := capturePage(fresh)
	if !reflect.DeepEqual(before.Query, after.Query) || !reflect.DeepEqual(before.Inputs, after.Inputs) || before.Comparison != after.Comparison || tt.Clipboard() != clip {
		t.Fatal("restore replayed or changed saved page")
	}
	b := &App{}
	b.restoreCommandPanel(form)
	if b.commandPanel.Value("target") != "unsubmitted draft" || b.commands.Count() != 0 {
		t.Fatal("form draft not preserved or replayed")
	}
	// Hidden stale fields must not become executable arguments.
	a.commandPanel.State = a.commandPanel.WithField("kind", "artifact")
	def, _ := findCommand("clipboard.copy")
	var args copyExample
	json.Unmarshal(a.panelCommandArguments(def.UICommandSpec), &args)
	if args.Target != "" || args.Kind != "artifact" {
		t.Fatal("hidden target submitted", args)
	}
}

func TestClipboardBlamePersonAndRestoredMessageSnapshot(t *testing.T) {
	a, p, tt := clipboardFixture(t)
	oid := strings.Repeat("b", 40)
	p.installPageState(p.WithKind("blame"))
	showBlameLines(p, []gitread.BlameLine{{OID: oid, Line: 2, Author: "Line author", Email: "line@example.test", Committer: "Line committer", CommitterEmail: "line-commit@example.test"}})
	for kind, want := range map[string]string{"author-name": "Line author", "author-email": "line@example.test", "committer-name": "Line committer", "committer-email": "line-commit@example.test"} {
		copyRun(t, a, copyExample{Kind: kind, Target: oid})
		if tt.Clipboard() != want {
			t.Fatal("blame copied displayed commit instead of line", kind)
		}
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("clipboard.copy", `{"kind":"message","target":"`+oid+`"}`)); r.Status != "rejected" {
		t.Fatal("fabricated unread blame message")
	}
	// Message panel may show a non-current commit after search.open or restart.
	// Preserve the original application-owned MessageCommit, including old v2 saves.
	a.messagePanel = a.messagePanel.WithOpen(true)
	a.messagePanel = a.messagePanel.WithCommit(gitread.Commit{OID: oid, Message: "Non-current commit\n\nFull preserved body"})
	a.resume = &workspaceRuntime{}
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var snapshot workspaceState
	if err = json.Unmarshal(data, &snapshot); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: defaults(), resume: &workspaceRuntime{panels: &snapshot.Panels}}
	b.refreshTheme()
	b.restorePanels()
	restored := ui.NewTester(b.commitMessageView, 900, 700)
	if err = restored.Click("复制完整 message"); err != nil {
		t.Fatal(err)
	}
	if restored.Clipboard() != a.messagePanel.Commit().Message {
		t.Fatal("restored non-current message failed")
	}
	if err = restored.Click("复制完整 hash"); err != nil {
		t.Fatal(err)
	}
	if restored.Clipboard() != oid {
		t.Fatal("restored non-current hash failed")
	}
	for _, r := range b.operationStore().Snapshot() {
		if r.Command == nil || r.Command.ID != "clipboard.copy" {
			t.Fatal("restore replayed commands")
		}
	}
}

func TestClipboardDoesNotCancelUndoOrRetargetNamedObjects(t *testing.T) {
	a, p, tt := clipboardFixture(t)
	s := a.current()
	canceled := 0
	s.undoRun.progress = s.undoRun.progress.Begin()
	s.undoRun.cancel = func() {
		canceled++
		q := p.timeline.Query()
		q.Text = "rolled back"
		p.timeline = p.timeline.WithQuery(q)
	}
	other := &session{repo: s.repo, pages: workspacenav.Of(newPage(s.repo, "other", "history"))}
	other.undoRun.cancel = func() { canceled++ }
	a.sessions.Append(other)
	before := p.timeline.Query().Clone()
	seq := p.primaryJob.Seq
	copyRun(t, a, copyExample{Kind: "hash"})
	if canceled != 0 || !s.undoRun.progress.Busy() || !reflect.DeepEqual(before, p.timeline.Query()) || seq != p.primaryJob.Seq {
		t.Fatal("copy canceled pending undo")
	}
	old := tt.Clipboard()
	p.installPageState(p.WithKind("artifact"))
	p.fileBody = p.fileBody.WithRaw([]byte("diff"))
	setBodySourceFixture(p, textCode("change.body", p.fileBody.Raw()))
	if r := a.ExecuteUICommand(a.pageCommandRequest("clipboard.copy", `{"kind":"artifact","target":"old-artifact"}`)); r.Status != "rejected" || tt.Clipboard() != old {
		t.Fatal("wrong named object copied")
	}
	s.undoRun.cancel = nil
	other.undoRun.cancel = nil
	s.undoRun.progress = s.undoRun.progress.Moved()
}

func TestClipboardFormSuggestionsUseSelectedOwnerAndContentSemantics(t *testing.T) {
	a, p, _ := clipboardFixture(t)
	a.selectPanelCommand("clipboard.copy")
	if got := a.commandSuggestions("clipboard.copy", "target").IDs; len(got) == 0 || got[0] != p.CommitID() {
		t.Fatal("missing current OID", got)
	}
	if got := a.commandSuggestions("clipboard.copy", "revision").IDs; len(got) != 0 {
		t.Fatal("Git revisions offered as content CAS", got)
	}
	a.commandPanel.State = a.commandPanel.WithField("repository", "closed owner")
	if got := a.commandSuggestions("clipboard.copy", "target").IDs; len(got) != 0 {
		t.Fatal("borrowed foreground candidates", got)
	}
	a.commandPanel.State = a.commandPanel.WithField("kind", "command-result")
	a.commandPanel.result.RequestID = "fixed-result"
	if got := a.commandSuggestions("clipboard.copy", "target").IDs; !reflect.DeepEqual(got, []string{"fixed-result"}) {
		t.Fatal("result identity suggestions", got)
	}
}

func (a *App) resolveClipboard(r clipboard.Request) (*clipboardIntent, error) {
	h := &clipboardHost{featureHost: featureHost{a}}
	value, err := clipboard.Resolve(h, r)
	if err != nil {
		return nil, err
	}
	return h.intent(value), nil
}
