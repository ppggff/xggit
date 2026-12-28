package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"xggit/internal/feature/navigator"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/tag"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func fileSelectionQueue(a *App) chan func() {
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	return q
}

func fileSelectionApply(t *testing.T, q chan func()) {
	t.Helper()
	select {
	case fn := <-q:
		fn()
	case <-time.After(10 * time.Second):
		t.Fatal("file selection callback timed out")
	}
}

func TestFileSelectionTypedPublicationAndRequestedDisplayedState(t *testing.T) {
	a, p, wait := readingFixture(t, "sha256")
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	oldCode, oldPath := p.fileBody.Model(), p.CurrentPath()
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
	if r.Status != "accepted" || r.Target.Path != "other.txt" || len(r.Receipts) != 0 || p.CurrentPath() != oldPath || p.fileBody.Model() != oldCode {
		t.Fatal("request replaced prior publication", r)
	}
	state := a.UIState().Repositories[0].Pages[0]
	if state.File != oldPath || state.FileRequest == nil || state.FileRequest.Path != "other.txt" || state.FileRequest.Status != "accepted" {
		t.Fatal("request/display identity confused", state)
	}
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "completed" || p.CurrentPath() != "other.txt" || p.fileBody.Text() != "new\n" || len(done.Receipts) != 1 {
		t.Fatal("prepared payload not committed", done)
	}
	fact := done.Receipts[0].Effects[0]
	if fact.Kind != "file.selected" || fact.Before.Path != oldPath || fact.After.Path != "other.txt" || len(fact.After.ObjectIDs[1]) != 64 || done.Tasks[0].Binding == nil {
		t.Fatal("missing fixed read/actual effect", done)
	}
	done.Target.Path = "external mutation"
	done.Receipts[0].Effects[0].After.ObjectIDs[0] = "external mutation"
	actual, _ := a.UICommandResult(r.RequestID)
	if actual.Target.Path != "other.txt" || actual.Receipts[0].Effects[0].After.ObjectIDs[0] == "external mutation" {
		t.Fatal("mutable result aliases kernel")
	}
	// Same-file reveal is a real model action with a receipt and no read.
	p.info = p.info.WithHidden(true)
	fast := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
	if fast.Status != "completed" || p.info.Hidden() || len(fast.Tasks) != 0 || len(fast.Receipts) != 1 {
		t.Fatal("same-file reveal", fast)
	}
}

func TestFileSelectionStaleContextReplacementAndClosedOwner(t *testing.T) {
	for _, mode := range []string{"replacement", "scope", "side", "single-file", "context", "selection", "reinstalled-document", "closed", "background"} {
		t.Run(mode, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
			oldCode, oldPath := p.fileBody.Model(), p.CurrentPath()
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
			switch mode {
			case "replacement":
				r2 := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"README.md"}`))
				for p.fileJob.Busy {
					fileSelectionApply(t, q)
				}
				done, _ := a.UICommandResult(r2.RequestID)
				if done.Status != "completed" {
					t.Fatal(done)
				}
			case "scope":
				p.installPageState(p.WithScope("staged"))
			case "side":
				p.installPageState(p.WithSide(p.Side() + 1))
			case "single-file":
				target := p.ReadingTarget()
				target.SinglePath = "README.md"
				p.installTarget(target)
			case "context":
				p.fileBody = p.fileBody.WithFull(!p.fileBody.Full())
			case "selection":
				p.timeline = p.timeline.Clearing()
			case "reinstalled-document":
				p.bodyDocumentVersion++
			case "closed":
				a.current().pages = workspacenav.Tabs[*page]{}
			case "background":
				other := newPage(p.repo, "foreground", "tag")
				a.sessions.Append(&session{repo: p.repo, pages: workspacenav.Of(other)})
				a.sessions.SelectAt(1)
			}
			if mode != "replacement" {
				fileSelectionApply(t, q)
			}
			done, _ := a.UICommandResult(r.RequestID)
			if mode == "background" {
				if done.Status != "completed" || p.CurrentPath() != "other.txt" || a.sessions.Index() != 1 {
					t.Fatal("background owner lost", done)
				}
			} else if done.Status != "canceled" || p.CurrentPath() != oldPath || (mode != "replacement" && p.fileBody.Model() != oldCode) || len(done.Receipts) != 0 {
				t.Fatal("stale publication changed displayed file", done)
			}
		})
	}
}

func TestFileSelectionFailureAndPendingRestartDoNotReplay(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	oldModel, oldCode := p.files.Directory(), p.fileBody.Model()
	q := fileSelectionQueue(a)
	failed := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"deep/missing.go"}`))
	fileSelectionApply(t, q)
	failed, _ = a.UICommandResult(failed.RequestID)
	if failed.Status != "failed" || p.CurrentPath() != "README.md" || p.fileBody.Model() != oldCode || p.files.Directory() != oldModel || len(failed.Receipts) != 0 {
		t.Fatal("failed target published", failed)
	}
	request := a.UIState().Repositories[0].Pages[0].FileRequest
	if request == nil || request.Path != "deep/missing.go" || request.Status != "failed" {
		t.Fatal(request)
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"deep/nested/你好 file.go"}`))
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted search C"))
	saved := capturePage(p)
	if saved.CurrentPath != "README.md" {
		t.Fatal("pending path saved as displayed", saved.CurrentPath)
	}
	bytes, _ := json.Marshal(saved)
	var restored savedPage
	if err := json.Unmarshal(bytes, &restored); err != nil {
		t.Fatal(err)
	}
	p.fileJob.Stop()
	fileSelectionApply(t, q)
	canceled, _ := a.UICommandResult(r.RequestID)
	if canceled.Status != "canceled" {
		t.Fatal(canceled)
	}
	b := &App{prefs: defaults()}
	b.prefs.NavigatorRecent = navigator.Records(a.prefs.NavigatorRecent.Save())
	before := navigator.Records(b.prefs.NavigatorRecent.Save())
	dest := newPage(p.repo, "restored", "history")
	owner := &session{repo: p.repo, pages: workspacenav.Of(dest)}
	b.sessions = workspacenav.Of(owner)
	rq := fileSelectionQueue(b)
	dest.awaitRestore(&restored)
	b.readRestoredPage(owner, dest)
	for dest.primaryJob.Busy || dest.detailJob.Busy || dest.fileJob.Busy {
		fileSelectionApply(t, rq)
	}
	if dest.CurrentPath() != "README.md" || dest.timeline.Draft().Text() != p.timeline.Draft().Text() || b.commands.Count() != 0 || b.fileRequestState(owner, dest) != nil || !reflect.DeepEqual(before, b.prefs.NavigatorRecent) {
		t.Fatal("restoration replayed request or lost actual reading", dest.CurrentPath())
	}
	owner.stop()
	if b.bindingFactory != nil {
		b.bindingFactory.Close()
	}
}

func TestFileSelectionExplicitOwnerRejectsWithoutMutation(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	q := fileSelectionQueue(a)
	other := newPage(p.repo, "foreground", "tag")
	a.sessions.Append(&session{repo: p.repo, pages: workspacenav.Of(other)})
	a.sessions.SelectAt(1)
	r := a.ExecuteUICommand(a.pageCommandRequest("file.select", string(cmdexec.EncodeArgs(filesExample{Page: p.ID(), Path: "other.txt"}))))
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "completed" || p.CurrentPath() != "other.txt" || a.sessions.Index() != 1 {
		t.Fatal(done)
	}
	before := a.UIState().Token
	for _, args := range []filesExample{{Page: "closed-page", Path: "other.txt"}, {Repository: "wrong-repo", Page: p.ID(), Path: "other.txt"}, {Page: p.ID(), Path: "../other.txt"}} {
		r := a.ExecuteUICommand(a.pageCommandRequest("file.select", string(cmdexec.EncodeArgs(args))))
		if r.Status != "rejected" || a.UIState().Token != before {
			t.Fatal("rejection mutated model", r)
		}
	}
}

func TestFileSelectionCapturedBindingSurvivesPreferenceChange(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
	if len(r.Tasks) != 1 || r.Tasks[0].Binding == nil {
		t.Fatal("uncaptured binding", r)
	}
	bound := *r.Tasks[0].Binding
	a.prefs.GitExecutable = "/nonexistent/git-after-admission"
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "completed" || p.CurrentPath() != "other.txt" || *done.Tasks[0].Binding != bound {
		t.Fatal("configuration change redirected or canceled an admitted read", done)
	}
}

func TestFileTreeBulkButtonsUseCommandsAndRestore(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.filesView(c, p) }, 440, 450)
	tt.Frame()
	// Loaded-only expansion must not read lazy directories.
	r := readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Expanded: cmdexec.Bool(true), Mode: "loaded"})
	if len(r.Tasks) != 0 || p.files.Directory().Whole() {
		t.Fatal("loaded expansion read whole tree", r)
	}
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Expanded: cmdexec.Bool(true)})
	if !p.files.Directory().Whole() || !p.files.Opened("deep/nested") {
		t.Fatal("full expansion missing directory")
	}
	tt.Frame()
	if err := tt.Click("排列"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("折叠全部目录"); err != nil {
		t.Fatal(err)
	}
	latest, _ := a.UICommandResult(a.commands.LatestID())
	if latest.CommandID != "tree.expand" || !p.files.Collapsed() {
		t.Fatal("toolbar bypassed command", latest)
	}
	saved := capturePage(p)
	dest := newPage(p.repo, "restored", "history")
	applyPageInputs(dest, saved)
	if !dest.files.Collapsed() || dest.files.OpenCount() != 0 {
		t.Fatal("bulk state not restored")
	}
}

func TestTagOpenStablePublicEntryFreezesObjectAndPalette(t *testing.T) {
	a, p, wait := readingFixture(t)
	recentTagGit(t, a, "tag", "-a", "details", "-m", "Details")
	s := a.current()
	refs, err := s.repo.Refs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	s.refs = refs
	var ref gitread.Ref
	for _, r := range refs {
		if r.Name == "refs/tags/details" {
			ref = r
		}
	}
	openTestPanel(t, a, "commands.open", formExample{Target: "tag.open"})
	if a.commandPanel.Value("revision") != "" {
		t.Fatal("implicit tag CAS")
	}
	a.commandPanel.State = a.commandPanel.WithField("target", ref.Name)
	a.commandPanel.State = a.commandPanel.WithField("revision", ref.ObjectOID)
	panel := a.snapshotCommandPanel()
	b := &App{}
	b.restoreCommandPanel(panel)
	if b.commandPanel.Value("target") != ref.Name || b.commandPanel.Value("revision") != ref.ObjectOID || b.commands.Count() != 0 {
		t.Fatal("command draft recovery replayed or lost CAS")
	}
	a.commandPanel.State = a.commandPanel.WithVisibility(false, a.commandPanel.Session())
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("tag.open", string(cmdexec.EncodeArgs(filesExample{Target: ref.Name, Page: p.ID(), Revision: ref.ObjectOID}))))
	dest := s.current()
	count := s.pages.Len()
	reused := a.ExecuteUICommand(a.pageCommandRequest("tag.open", string(cmdexec.EncodeArgs(filesExample{Target: ref.Name, Page: p.ID(), Revision: ref.ObjectOID}))))
	if reused.Status != "completed" || len(reused.Tasks) != 0 || s.pages.Len() != count || !dest.primaryJob.Busy || dest.tagContent.Loaded() {
		t.Fatal("reuse must only activate the existing pending page", reused)
	}
	// A ref refresh after admission cannot redirect the captured object read.
	for i := range s.refs {
		if s.refs[i].Name == ref.Name {
			s.refs[i].ObjectOID = p.repo.EmptyTree
		}
	}
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "completed" || !dest.tagContent.Loaded() || dest.tagContent.Info().OID != ref.ObjectOID || dest.SourceRevision() != ref.ObjectOID {
		t.Fatal(done)
	}
	if done.Target == nil || done.Target.Revision != ref.ObjectOID || len(done.Receipts) != 2 || done.Receipts[1].Effects[0].Kind != "tag.loaded" || tag.ObjectFact.In(done.Receipts[1].Effects[0].After).OID != ref.ObjectOID {
		t.Fatal("tag publication missing guarded facts", done)
	}
	if a.prefs.NavigatorRecent.At(0).PageKind != "tag" {
		t.Fatal("tag MRU missing")
	}
	s.refs = refs
	// Blob tags now have a reproducible command with no hidden candidate.
	recentTagGit(t, a, "tag", "blob-details", p.repo.Head+":README.md")
	s.refs, err = s.repo.Refs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	v := navCandidate{Kind: "tag", Target: "refs/tags/blob-details", Owner: s, Common: s.repo.Identity(), Worktree: s.repo.Path, Title: "blob-details"}
	id, args := navigatorCommand(v)
	if id != "tag.open" || args.Revision == "" {
		t.Fatal(id, args)
	}
	a.executeNavigator(v)
	fileSelectionApply(t, q)
	latest, _ := a.UICommandResult(a.commands.LatestID())
	if latest.CommandID != "tag.open" || latest.Status != "completed" || s.current().tagContent.Info().TargetType != "blob" {
		t.Fatal(latest)
	}
	before := a.UIState().Token
	args.Revision = p.repo.EmptyTree
	bad := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
	if bad.Status != "rejected" || a.UIState().Token != before {
		t.Fatal("tag CAS changed state", bad)
	}
	// Reusing a failed page also activates it; retry is an explicit refresh.
	dest = s.current()
	dest.tagContent = tag.Content{}
	dest.primaryJob.Err = "prior read failed"
	seq := dest.primaryJob.Seq
	args.Revision = ""
	reused = a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
	if reused.Status != "completed" || dest.primaryJob.Busy || dest.primaryJob.Seq != seq || dest.primaryJob.Err != "prior read failed" {
		t.Fatal("reuse unexpectedly replayed a failed read", reused)
	}
	_ = wait
}

func TestFileSelectionLateDeliveryAfterWorktreeActivation(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Page: p.ID(), Path: "README.md"})
	s := a.current()
	dir := filepath.Join(t.TempDir(), "linked")
	creationGit(t, p.repo.Path, "worktree", "add", "-b", "file-selection-linked", dir, p.repo.Head)
	if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("linked worktree\n"), 0600); err != nil {
		t.Fatal(err)
	}
	creationGit(t, dir, "commit", "-am", "Different bytes in linked worktree")
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	s.worktrees, err = s.repo.Worktrees(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	queue := fileSelectionQueue(a)
	drain := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	pending := a.ExecuteUICommand(a.pageCommandRequest("file.select", string(cmdexec.EncodeArgs(filesExample{Page: p.ID(), Path: "other.txt"}))))
	if pending.Status != "accepted" {
		t.Fatal(pending)
	}
	deliver := receiveProfileCallback(t, queue)
	readRun(t, a, drain, "worktree.activate", tabExample{Page: p.ID(), Path: dir})
	replacement := s.current()
	if replacement.repo.Path != dir {
		t.Fatalf("worktree activation selected %s, want %s", replacement.repo.Path, dir)
	}
	readRun(t, a, drain, "file.select", fileSelectionInput{Page: replacement.ID(), Path: "other.txt"})
	pose := fileBodyPoseKey(replacement)
	deliver()
	got, _ := a.UICommandResult(pending.RequestID)
	if got.Status != "canceled" || len(got.Receipts) != 0 || fileBodyPoseKey(replacement) != pose || string(replacement.fileBody.Raw()) != "linked worktree\n" {
		t.Fatal("old file reached replacement worktree", got, replacement.CurrentPath(), string(replacement.fileBody.Raw()))
	}
}
