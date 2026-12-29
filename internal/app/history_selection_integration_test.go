package app

import (
	"bytes"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
	"xggit/internal/feature/navigator"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestHistorySelectionPaintsConsistentFileListAndDiff(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	root, head := p.timeline.ID(1), p.timeline.ID(0)
	first := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{root}})
	if done := finishHistorySelection(t, a, queue, first); done.Status != "completed" {
		t.Fatal(done)
	}
	s := a.current()
	type detailPaint struct{ rows, document, cursor string }
	var paints []detailPaint
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.colors.Theme())
		a.detailView(c, s, p)
		c.Root().DrawOver(func(*ui.Painter, ui.Rect) {
			files, _ := a.fileTreeUI.Reading(a.fileTreeScene(s, p))
			body, _ := a.fileBodyUI.Reading(a.fileBodyScene(s, p))
			paints = append(paints, detailPaint{files.Rows, body.DocumentID, files.Cursor})
		})
	}, 1000, 480)
	separator, ok := tt.Find("文件工具栏分隔线")
	if !ok || !p.hasDiff() {
		t.Fatal("fixture has no populated diff")
	}
	capture := func() []byte {
		img := tt.Image()
		pane := image.Rect(0, int(separator.Y+separator.H), img.Bounds().Max.X, img.Bounds().Max.Y)
		return bytes.Clone(img.Pix[img.PixOffset(pane.Min.X, pane.Min.Y):])
	}
	pixels := capture()
	old := detailPaint{p.files.Rows(p.commandInstance), a.fileBodyDocumentIdentity(p), p.CurrentPath()}
	assertPaints := func(wanted detailPaint) {
		t.Helper()
		if len(paints) == 0 {
			t.Fatal("detail skipped paint")
		}
		for _, got := range paints {
			if got != wanted {
				t.Fatalf("painted mixed or uninstalled detail: %+v; want %+v", got, wanted)
			}
		}
	}
	paints = nil
	next := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{head}})
	if next.Status != "accepted" || !detailTargetPending(p) {
		t.Fatal("fixture did not pause history read")
	}
	tt.Frame()
	assertPaints(old)
	if !bytes.Equal(pixels, capture()) {
		t.Fatal("file rows or diff pixels changed before the requested commit was ready")
	}
	paints = nil
	if done := finishHistorySelection(t, a, queue, next); done.Status != "completed" {
		t.Fatal(done)
	}
	tt.Frame()
	want := detailPaint{p.files.Rows(p.commandInstance), a.fileBodyDocumentIdentity(p), p.CurrentPath()}
	assertPaints(want)
	if want.rows == old.rows || want.document == old.document || bytes.Equal(pixels, capture()) {
		t.Fatal("resolved selection did not replace both file rows and diff")
	}
}

func historyReadFixture(t *testing.T) (*App, *page, chan func()) {
	t.Helper()
	a, p, _ := readingFixture(t)
	commits, err := p.repo.History(t.Context(), gitread.Query{Tips: []string{p.repo.Head}})
	if err != nil || len(commits) < 2 {
		t.Fatal(err)
	}
	p.timeline = p.timeline.WithCommits(commits).WithQuery(gitread.Query{Tips: []string{p.repo.Head}})
	p.timeline = p.timeline.WithGraph(graph.Build(commits, nil))
	queue, _ := gitSettingQueue(t, a)
	return a, p, queue
}

func finishHistorySelection(t *testing.T, a *App, queue chan func(), r cmdexec.Result) cmdexec.Result {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for r.Status == "accepted" {
		if latest, ok := a.UICommandResult(r.RequestID); ok && latest.Status != "accepted" {
			return latest
		}
		select {
		case fn := <-queue:
			fn()
		case <-deadline:
			t.Fatal("selection read did not finish", r)
		}
		r, _ = a.UICommandResult(r.RequestID)
	}
	return r
}

func TestHistorySelectionRealGitPendingReuseAndActualEffects(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	parent := p.timeline.Commits()[1]
	oldCommit, oldPath := p.CommitID(), p.CurrentPath()
	r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{parent.OID}})
	if r.Status != "accepted" || len(r.Receipts) != 1 || !p.detail.Next().Selected {
		t.Fatal(r)
	}
	state := a.UIState().Repositories[0].Pages[0]
	if state.SelectedTarget.Commit != parent.OID || state.DisplayedTarget == nil ||
		state.DisplayedTarget.Commit != oldCommit || state.DisplayedTarget.File != oldPath || !state.ReadingPending {
		t.Fatal("requested and displayed identities collapsed", state)
	}
	saved := capturePage(p)
	if saved.Commit != parent.OID || saved.CurrentPath != "" || saved.Reading.Code != nil || saved.Reading.Diff != nil {
		t.Fatal("old file reading bound to selected parent", saved)
	}
	seq := p.detailJob.Seq
	reselected := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{parent.OID}})
	if reselected.Status != "accepted" || p.detailJob.Seq != seq || len(reselected.Tasks) != 1 || reselected.Tasks[0].ReusedExecutionID != r.RequestID {
		t.Fatal("same-target reselect reissued read", reselected)
	}
	got := finishHistorySelection(t, a, queue, r)
	second, _ := a.UICommandResult(reselected.RequestID)
	if got.Status != "completed" || len(got.Receipts) != 2 || got.Receipts[1].Effects[0].Kind != "history.detail.ready" || second.Status != "completed" || len(second.Receipts) != 1 {
		t.Fatal("reuse duplicated/lost publication", got, second)
	}
	if p.detail.Next().Selected || p.CommitID() != parent.OID || p.CurrentPath() == "" {
		t.Fatal("detail not installed")
	}
	state = a.UIState().Repositories[0].Pages[0]
	if state.ReadingPending || state.DisplayedTarget.Commit != parent.OID || state.SelectedTarget.File != p.CurrentPath() {
		t.Fatal(state)
	}
	// Back/forward consumption is separate; no per-paint duplicate visit.
	count := a.current().navigation.Len()
	if !visitAlreadyObserved(&a.current().navigation, p) {
		t.Fatal("effect not observed by navigation")
	}
	if a.current().navigation.Len() != count {
		t.Fatal("query changed trail")
	}
}

func TestHistorySelectionComparisonMRUWaitsForSuccessAndLogsCanBeOff(t *testing.T) {
	for _, logging := range []bool{true, false} {
		t.Run(map[bool]string{true: "logging", false: "no logging"}[logging], func(t *testing.T) {
			a, p, queue := historyReadFixture(t)
			a.prefs.OperationsDisabled = !logging
			a.actions.SetEnabled(logging)
			before := navigator.Records(a.prefs.NavigatorRecent.Save())
			// Reverse argument order; visible graph order still determines New/Old.
			r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1), p.timeline.ID(0)}})
			if r.Status != "accepted" || p.Comparison().New != p.timeline.ID(0) || p.Comparison().Old != p.timeline.ID(1) || !reflect.DeepEqual(before, a.prefs.NavigatorRecent) {
				t.Fatal("comparison recorded before successful reading", r)
			}
			got := finishHistorySelection(t, a, queue, r)
			if got.Status != "completed" || len(got.Receipts) != 2 || a.prefs.NavigatorRecent.Len() == 0 || reflect.DeepEqual(before, a.prefs.NavigatorRecent) {
				t.Fatal("comparison success not projected", got)
			}
			if got.RequestID == "" || !logging && got.ActionID != "" {
				t.Fatal("logging controls business identity", got)
			}
		})
	}
}

func TestHistorySelectionNewTargetCancelsQueuedReadAndClosedPageRejects(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	clear := selectHistory(t, a, p, historyChoiceInput{Mode: "clear"})
	frozen, _ := a.UICommandResult(r.RequestID)
	if clear.Status != "completed" || frozen.Status != "canceled" {
		t.Fatal(clear, frozen)
	}
	select {
	case fn := <-queue:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("missing canceled callback")
	}
	if p.CommitID() != "" || p.timeline.Selected().Len() != 0 || p.detail.Next().Selected {
		t.Fatal("late callback overrode clear")
	}
	got, _ := a.UICommandResult(r.RequestID)
	got.AfterToken = frozen.AfterToken
	if !reflect.DeepEqual(got, frozen) {
		t.Fatal("late callback changed frozen effects")
	}
	// An explicit page that is gone may not fall back to the active page.
	args := historyMenuInput{Mode: "all", Page: p.ID(), ProjectionToken: historyProjectionToken(p)}
	a.current().pages = workspacenav.Tabs[*page]{}
	if result := a.ExecuteUICommand(a.pageCommandRequest("history.select", string(cmdexec.EncodeArgs(args)))); result.Status != "rejected" {
		t.Fatal("closed owner was retargeted", result)
	}
}

func TestHistorySelectionLateReadPreservesReplacementFileAndReading(t *testing.T) {
	for _, stage := range []string{"detail", "file"} {
		t.Run(stage, func(t *testing.T) {
			a, p, queue := historyReadFixture(t)
			a.initializeSessionReadingOptions(a.current())
			wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
			oldCommit, newCommit := p.timeline.ID(1), p.timeline.ID(0)
			selectCommit := func(id string) cmdexec.Result {
				return selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{id}})
			}
			old := selectCommit(oldCommit)
			if stage == "file" {
				if done := wait(old); done.Status != "completed" || p.CurrentPath() == "other.txt" {
					t.Fatal("old commit needs a different file to select", done.Status, p.CurrentPath())
				}
				old = a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
			}
			if old.Status != "accepted" {
				t.Fatal("expected an outstanding read", old.Status, old.Error)
			}
			// Git has finished reading A. Hold its real UI callback until B is displayed.
			late := receiveProfileCallback(t, queue)
			if done := wait(selectCommit(newCommit)); done.Status != "completed" {
				t.Fatal("replacement selection failed", done)
			}
			readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
			readRun(t, a, wait, "editor.configure", displayExample{Scope: "page", Context: "full"})
			if !p.hasDiff() || p.fileBody.Text() != "# Second\n\nhello\n" {
				t.Fatal("replacement file did not load")
			}
			pose := p.fileBodyReadingValue().Diff
			pose.Y = 12
			restoreBodyDiffFixture(p, pose)
			version := p.bodyDocumentVersion
			late()

			state := a.UIState().Repositories[0].Pages[0]
			saved := pageSnapshot(p)
			if state.DisplayedTarget == nil || state.DisplayedTarget.Commit != newCommit || state.ReadingPending ||
				state.Comparison.Old != oldCommit || state.Comparison.New != newCommit || state.File != "README.md" ||
				p.bodyDocumentVersion != version || p.fileBody.Text() != "# Second\n\nhello\n" {
				t.Fatal("late read changed the displayed commit, comparison or file", state.DisplayedTarget, state.Comparison, state.File)
			}
			if state.EffectiveOptions.Context != "full" || saved.Reading.Diff == nil || !saved.Reading.Diff.ExpandUnchanged ||
				saved.Reading.Diff.Y != 12 || saved.Commit != newCommit || saved.Comparison != state.Comparison || saved.CurrentPath != state.File {
				t.Fatal("late read changed the replacement page checkpoint", saved.Reading.Diff)
			}
			if done, _ := a.UICommandResult(old.RequestID); done.Status != "canceled" || len(done.Receipts) != len(old.Receipts) {
				t.Fatal("late read published an additional effect", done.Status, done.Receipts)
			}
		})
	}
}

func TestHistorySelectionRestoreSelectedBDoesNotReplayOrUseAReading(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted C"))
	saved := capturePage(p)
	data, _ := json.Marshal(saved)
	var decoded savedPage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	before := navigator.Records(a.prefs.NavigatorRecent.Save())
	a.current().stop()
	// New application/process model; restorePage reads B, not history.select.
	b := &App{prefs: defaults()}
	q := newPage(p.repo, "restored", "history")
	owner := &session{repo: p.repo, pages: workspacenav.Of(q)}
	b.sessions = workspacenav.Of(owner)
	restoredQueue, _ := gitSettingQueue(t, b)
	q.awaitRestore(&decoded)
	b.readRestoredPage(owner, q)
	deadline := time.After(10 * time.Second)
	for q.primaryJob.Busy || q.detailJob.Busy || q.fileJob.Busy {
		select {
		case fn := <-restoredQueue:
			fn()
		case <-deadline:
			t.Fatal("restore timeout")
		}
	}
	if q.CommitID() != saved.Commit || q.timeline.Draft().Text() != "unsubmitted C" || b.commands.Count() != 0 || b.prefs.NavigatorRecent.Len() != 0 {
		t.Fatal("restore replayed or restored wrong target", q.CommitID(), q.timeline.Draft().Text())
	}
	if !reflect.DeepEqual(before, a.prefs.NavigatorRecent) {
		t.Fatal("cancel changed MRU")
	}
	_ = queue
	owner.stop()
	if b.bindingFactory != nil {
		b.bindingFactory.Close()
	}
}

func TestHistorySelectionPresentationChangesKeepCompletedFileReading(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	for _, context := range []string{"full", "3", "full"} {
		if r := a.invokeDiffReading(p, "diff.context", "test", diffInput{Context: context}); r.Status != "completed" {
			t.Fatal(r)
		}
		p.info = p.info.At(p.info.X(), 37)
		saved := capturePage(p)
		if saved.CurrentPath != "other.txt" || saved.Reading.Diff == nil || saved.Reading.InfoY != 37 {
			t.Fatal("display option discarded completed reading", context, saved.CurrentPath)
		}
		q := newPage(p.repo, "restored", "history")
		applyPageInputs(q, saved)
		if q.CurrentPath() != "other.txt" || q.detail.Next().Reading == nil || q.detail.Next().Reading.Reading.Diff == nil {
			t.Fatal("completed file reading not restorable")
		}
	}
}

func TestHistorySelectionTrailTracksExpandedWindow(t *testing.T) {
	a, s, p := selectionFixture(t, 4, 40)
	all := slices.Clone(p.timeline.Commits())
	p.timeline = p.timeline.WithCommits(p.timeline.Commits()[:2])
	p.timeline = p.timeline.WithGraph(graph.Build(p.timeline.Commits(), nil))
	p.timeline = p.timeline.WithMore(true)
	selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{all[0].OID}})
	p.timeline = p.timeline.WithCommits(all)
	p.timeline = p.timeline.WithGraph(graph.Build(all, nil))
	{
		nextQuery := p.timeline.Query()
		nextQuery.Limit = 4
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.timeline = p.timeline.WithMore(false)
	p.primaryJob.Seq++
	if visitAlreadyObserved(&s.navigation, p) {
		t.Fatal("expanded window considered unchanged")
	}
	s.navigation = pushVisit(s.navigation, currentVisit(p))
	selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{all[1].OID}})
	result := a.ExecuteUICommand(a.pageExportRequest("navigation.back", cmdexec.Empty{}))
	if result.Status != "accepted" && result.Status != "completed" {
		t.Fatal("formal Back failed", result.Status, result.Error)
	}
	if p.timeline.Len() != 4 || p.timeline.More() || p.timeline.Query().Limit != 4 || p.CommitID() != all[0].OID {
		t.Fatal("Back lost expanded history window", p.timeline.Len(), p.timeline.More(), p.timeline.Query())
	}
}

func TestHistorySelectionHeadlessAndBackgroundDelivery(t *testing.T) {
	for _, scene := range []string{"headless", "A-B-A"} {
		t.Run(scene, func(t *testing.T) {
			a, p, queue := historyReadFixture(t)
			wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
			other := openOtherNavigationRepo(t, a, wait)
			target := p.timeline.ID(1)
			owner := a.historyOwnerGuard(a.sessionForPage(p), p).Owner
			otherPose := fileBodyPoseKey(other)
			if scene == "headless" {
				a.uiPost = nil
			} else {
				readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: p.repo.Identity()})
			}
			result := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{target}})
			if scene == "A-B-A" {
				if result.Status != "accepted" {
					t.Fatal(result)
				}
				deliver := receiveProfileCallback(t, queue)
				readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: other.repo.Identity()})
				readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: p.repo.Identity()})
				deliver()
				result = wait(result)
			} else if a.current().current() != other {
				t.Fatal("headless command moved foreground")
			}
			queried, ok := a.UICommandResult(result.RequestID)
			if !ok || result.Status != "completed" || queried.AfterToken != result.AfterToken || len(result.Receipts) != 2 || result.Receipts[1].Effects[0].Kind != "history.detail.ready" || result.Receipts[1].Effects[0].After.Owner != owner || p.CommitID() != target || p.SourceRevision() != target || p.CurrentPath() != "README.md" || p.fileBody.Text() != "# First\n" || fileBodyPoseKey(other) != otherPose || string(other.fileBody.Raw()) != "repository B\n" {
				t.Fatal("detail installed on wrong owner or lost completion", scene, result, p.CurrentPath(), p.fileBody.Text())
			}
		})
	}
}

func TestHistorySelectionLateDeliveryAfterCloseUndo(t *testing.T) {
	a, p, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	readRun(t, a, wait, "file.history", tabExample{Path: "README.md", Revision: p.repo.Head})
	original := a.current().current()
	if original.timeline.Len() < 2 {
		t.Fatal("file history fixture", original.timeline.Len())
	}
	queue := fileSelectionQueue(a)
	drain := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	pending := selectHistory(t, a, original, historyChoiceInput{Mode: "replace", Commits: []string{original.timeline.ID(1)}})
	if pending.Status != "accepted" {
		t.Fatal(pending)
	}
	deliver := receiveProfileCallback(t, queue)
	readRun(t, a, drain, "page.close", cmdexec.Address{Page: original.ID()})
	readRun(t, a, drain, "history.undo", cmdexec.Empty{})
	replacement := a.current().current()
	if replacement == original || replacement.ID() != original.ID() {
		t.Fatal("undo did not reopen original page ID")
	}
	pose := fileBodyPoseKey(replacement)
	deliver()
	result, _ := a.UICommandResult(pending.RequestID)
	if result.Status != "canceled" || len(result.Receipts) != 1 || fileBodyPoseKey(replacement) != pose {
		t.Fatal("old detail reached reopened page", result)
	}
}

func TestHistorySelectionHeadlessReadErrorAndRetry(t *testing.T) {
	a, p, _ := historyReadFixture(t)
	a.uiPost = nil
	target := p.timeline.ID(1)
	gitDir := filepath.Join(p.repo.Path, ".git")
	moved := filepath.Join(t.TempDir(), "offline.git")
	if err := os.Rename(gitDir, moved); err != nil {
		t.Fatal(err)
	}
	selectTarget := func() cmdexec.Result {
		return selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{target}})
	}
	failed := selectTarget()
	if err := os.Rename(moved, gitDir); err != nil {
		t.Fatal(err)
	}
	if failed.Status != "failed" || len(failed.Receipts) != 2 || failed.Receipts[1].Effects[0].Kind != "history.detail.failed" || p.detailJob.Busy {
		t.Fatal("headless read failure did not settle", failed)
	}
	done := selectTarget()
	if done.Status != "completed" || len(done.Receipts) != 2 || done.Receipts[1].Effects[0].Kind != "history.detail.ready" || p.SourceRevision() != target || p.fileBody.Text() != "# First\n" {
		t.Fatal("retry did not install requested commit", done, p.CurrentPath())
	}
}
