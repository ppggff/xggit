package app

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/graph"

	"github.com/egoist/mygo/ui"
)

func navigationJSON(t *testing.T, a *App) []byte {
	t.Helper()
	b, err := json.Marshal(struct {
		Recent    []navVisit
		Trail     savedTrail
		Bookmarks any
	}{a.prefs.NavigatorRecent.Save(), captureTrail(a.current()), a.prefs.Recent})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (r *behaviorRun) visitCommand(t *testing.T, id string, args cmdexec.Payload) {
	t.Helper()
	readRun(t, r.a, func(result cmdexec.Result) cmdexec.Result {
		r.settle()
		if latest, ok := r.a.UICommandResult(result.RequestID); ok {
			return latest
		}
		return result
	}, id, args)
}

func TestFirstNavigationFreezesOriginBeforeSelection(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	dir := readingRepository(t, "")
	r := startBehaviorRun(t, newBehaviorRecorder(t, dir), dir)
	defer func() { r.stop() }()
	s := r.a.current()
	p := s.current()
	first, second, file := p.CommitID(), p.timeline.ID(1), p.CurrentPath()
	if first == second || first == "" || s.navigation.Len() != 0 || file == "" {
		t.Fatal("expected the initial reading, without an existing trail")
	}
	r.visitCommand(t, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{second}, Cursor: second})
	if s.navigation.Len() != 2 || s.current().CommitID() != second {
		t.Fatal("first selection did not create exactly two stops")
	}
	origin := s.navigation.At(0)
	if origin.Saved == nil || origin.Commit.OID != first || origin.Saved.Commit != first ||
		origin.Saved.CurrentPath != file || origin.Saved.target() != origin.ReadingTarget {
		t.Error("the origin and its frozen reading describe different visits")
	}
	r.stop()
	r = startBehaviorRun(t, newBehaviorRecorder(t, dir))
	r.visitCommand(t, "navigation.back", cmdexec.Empty{})
	if got := r.a.current().current(); got.ID() != p.ID() || got.CommitID() != first || got.CurrentPath() != file {
		t.Fatalf("back after restart: got %s %q, want %s %q", got.CommitID(), got.CurrentPath(), first, file)
	}
	r.visitCommand(t, "navigation.forward", cmdexec.Empty{})
	if got := r.a.current().current(); got.ID() != p.ID() || got.CommitID() != second {
		t.Fatal("forward after restart lost the destination")
	}
}

func TestNavigationReceiptDedupNoPaintInferenceAndTerminalRelease(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
	if r.Status != "accepted" || a.prefs.NavigatorRecent.Len() != 1 || s.navigation.Len() != 2 {
		t.Fatal("selection not projected from its applied receipt", r.Status, s.navigation.Len())
	}
	e := a.commands.Execution(r.RequestID)
	before := navigationJSON(t, a)
	a.consumeNavigationReceipt(e, r.Receipts[0])
	wrong := r.Receipts[0].Clone()
	wrong.ExecutionID = "other"
	wrong.Sequence++
	a.consumeNavigationReceipt(e, wrong)
	if !reflect.DeepEqual(before, navigationJSON(t, a)) {
		t.Fatal("duplicate/foreign receipt changed projection")
	}
	done := finishHistorySelection(t, a, q, r)
	if done.Status != "completed" || navigationOf(e) != nil || e.Kernel.OnReceipt != nil {
		t.Fatal("terminal projection retained page snapshots")
	}
	before = navigationJSON(t, a)
	for _, receipt := range done.Receipts {
		a.consumeNavigationReceipt(e, receipt)
	}
	a.UIState()
	a.UICommandResult(r.RequestID)
	if !reflect.DeepEqual(before, navigationJSON(t, a)) {
		t.Fatal("query/re-observation wrote navigation")
	}
	// An unrecorded model difference must not become a visit just because UI is
	// drawn. Test the real workspace frame, not a copy of consumer conditionals.
	count, index := s.navigation.Len(), s.navigation.Index()
	{
		updatedCommit := p.Commit()
		updatedCommit.OID = "unrecorded-difference"
		p.installPageState(p.WithCommit(updatedCommit))
	}
	a.refreshTheme()
	tt := ui.NewTester(func(c *ui.Context) { a.beginWorkspaceFrame(); a.workspace(c, s) }, 1100, 800)
	tt.Frame()
	if s.navigation.Len() != count || s.navigation.Index() != index || s.navigation.At(index).Commit.OID == p.CommitID() {
		t.Fatal("painting inferred a navigation effect")
	}
}

func TestNavigationReceiptClearAndDisabledRecordingDoNotControlConsumers(t *testing.T) {
	for _, clear := range []bool{false, true} {
		t.Run(map[bool]string{false: "disabled", true: "cleared"}[clear], func(t *testing.T) {
			a, p, q := historyReadFixture(t)
			a.actions.Clear()
			if !clear {
				a.actions.SetEnabled(false)
				a.prefs.OperationsDisabled = true
			}
			r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(0), p.timeline.ID(1)}})
			if r.Status != "accepted" || a.prefs.NavigatorRecent.Len() != 0 {
				t.Fatal("comparison remembered before ready", r.Status)
			}
			if clear {
				auxiliaryRun(t, a, "operations.clear", cmdexec.Empty{})
			}
			done := finishHistorySelection(t, a, q, r)
			if done.Status != "completed" || a.prefs.NavigatorRecent.Len() != 1 || a.prefs.NavigatorRecent.At(0).PageKind != "compare" || len(a.actions.Snapshot()) != 0 {
				t.Fatal("recording storage controlled actual navigation", done.Status, a.prefs.NavigatorRecent)
			}
			if !visitAlreadyObserved(&a.current().navigation, p) {
				t.Fatal("detail did not refresh trail")
			}
		})
	}
}

func TestNavigationReceiptFailedCanceledAndBackgroundReadsDoNotArrive(t *testing.T) {
	for _, mode := range []string{"cancel", "background", "fail"} {
		t.Run(mode, func(t *testing.T) {
			a, p, q := historyReadFixture(t)
			// Blame arrival waits for a successful primary body publication.
			path := "README.md"
			if mode == "fail" {
				path = "missing.go"
			}
			r := a.ExecuteUICommand(a.pageCommandRequest("file.blame", string(cmdexec.EncodeArgs(tabExample{Revision: p.CommitID(), Path: path}))))
			if r.Status != "accepted" {
				t.Fatal(r)
			}
			destination := a.current().current()
			before := navigationJSON(t, a)
			var late func()
			select {
			case late = <-q:
			case <-time.After(10 * time.Second):
				t.Fatal("no read result")
			}
			if mode == "cancel" {
				auxiliaryRun(t, a, "page.cancel", cmdexec.Empty{})
			}
			if mode == "background" {
				activated := a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: p.ID()}))))
				if activated.Status != "completed" {
					t.Fatalf("activate %s: %+v", activated.Status, activated.Error)
				}
				before = navigationJSON(t, a)
			}
			late()
			if mode == "fail" {
				if got, _ := a.UICommandResult(r.RequestID); got.Status != "failed" {
					t.Fatal("missing file should fail", got.Status)
				}
			}
			if !reflect.DeepEqual(before, navigationJSON(t, a)) {
				t.Fatal("unarrived body changed MRU/trail", mode, destination.ID())
			}
		})
	}
}

func TestNavigationReceiptBackRefreshAndColdRecoveryKeepForwardTrail(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	first := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
	finishHistorySelection(t, a, q, first)
	second := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(0)}})
	finishHistorySelection(t, a, q, second)
	count := s.navigation.Len()
	recent, _ := json.Marshal(a.prefs.NavigatorRecent)
	back := a.ExecuteUICommand(a.pageCommandRequest("navigation.back", `{}`))
	finishHistorySelection(t, a, q, back)
	if s.navigation.Len() != count || !s.navigation.Can(1) || s.navigation.At(s.navigation.Index()).Commit.OID != p.timeline.ID(1) {
		t.Fatal("back appended or dropped future", s.navigation.Len(), s.navigation.Index())
	}
	refresh := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", `{}`))
	finishHistorySelection(t, a, q, refresh)
	after, _ := json.Marshal(a.prefs.NavigatorRecent)
	if !reflect.DeepEqual(recent, after) || s.navigation.Len() != count || !s.navigation.Can(1) {
		t.Fatal("refresh reordered MRU or trimmed forward")
	}
	saved := captureTrail(s)
	encoded, _ := json.Marshal(saved)
	// Installing original saved trail does not consume any stored facts.
	s.navigation = navigation{}
	restoreTrail(s, saved)
	restored, _ := json.Marshal(captureTrail(s))
	if !reflect.DeepEqual(encoded, restored) {
		t.Fatal("trail snapshot restore changed data")
	}
	// Explicit cold forward hydrates the existing entry without extending it.
	fwd := a.ExecuteUICommand(a.pageCommandRequest("navigation.forward", `{}`))
	finishHistorySelection(t, a, q, fwd)
	if s.navigation.Len() != count || s.navigation.Can(1) || p.CommitID() != p.timeline.ID(0) {
		t.Fatal("cold forward lost restored target")
	}
	final, _ := json.Marshal(a.prefs.NavigatorRecent)
	if !reflect.DeepEqual(recent, final) {
		t.Fatal("cold reconstruction reordered MRU")
	}
}

func TestNavigationReceiptPrimaryHistoryKeepsSidebarRecent(t *testing.T) {
	a, p, wait := readingFixture(t)
	a.prefs.Recent[p.repo.Identity()] = nil
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("First")})
	rows := a.prefs.Recent[p.repo.Identity()]
	if len(rows) != 1 || rows[0].Target != p.CommitID() || rows[0].Label != "First" {
		t.Fatal("primary chosen commit was not consumed", rows)
	}
}

func TestNavigationReceiptLocatedLoadUpdatesExistingWindow(t *testing.T) {
	a, p, wait := historyLoadFixture(t)
	window, more, err := p.historyIndex.Read(t.Context(), 3, 2)
	if err != nil {
		t.Fatal(err)
	}
	p.timeline = p.timeline.WithCommits(window).WithGraph(graph.Build(window, p.timeline.Folds())).WithStart(3).WithMore(more)
	{
		nextQuery := p.timeline.Query()
		nextQuery.Skip = 3
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{window[0].OID}})
	s := a.current()
	count := s.navigation.Len()
	readRun(t, a, wait, "history.load", historyMenuInput{Mode: "all"})
	v := s.navigation.At(s.navigation.Index())
	if s.navigation.Len() != count || v.Start != 0 || v.Commits.Len() != 7 || !visitAlreadyObserved(&s.navigation, p) {
		t.Fatal("prefix completion left stale visit", v.Start, v.Commits.Len(), s.navigation.Len())
	}
}

func TestNavigationReceiptDelayedBodyDoesNotReinsertAdmissionOrigin(t *testing.T) {
	a, p, _ := historyLoadFixture(t)
	q := fileSelectionQueue(a)
	pending := a.ExecuteUICommand(a.pageCommandRequest("history.search", `{"query":"First","kind":"message"}`))
	if pending.Status != "accepted" {
		t.Fatal(pending.Status)
	}
	var late func()
	select {
	case late = <-q:
	case <-time.After(10 * time.Second):
		t.Fatal("no queued history")
	}
	laterOID := p.timeline.ID(1)
	selected := a.ExecuteUICommand(a.pageCommandRequest("history.select", string(cmdexec.EncodeArgs(historyChoiceInput{Mode: "replace", Commits: []string{laterOID}}))))
	selected = waitReadLifecycle(t, a, q, selected)
	if selected.Status != "completed" {
		t.Fatal(selected.Status)
	}
	before := a.current().navigation.Len()
	late()
	current, _ := a.UICommandResult(pending.RequestID)
	done := waitReadLifecycle(t, a, q, current)
	n := &a.current().navigation
	if done.Status != "completed" || n.Len() != before+1 || n.At(n.Index()-1).Commit.OID != laterOID {
		t.Fatal("delayed publication inserted stale origin", done.Status, before, n.Len(), n.Index())
	}
}

func TestNavigationReceiptColdPageActivationKeepsSavedDestination(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	cold := newPage(p.repo, "cold blame", "blame")
	saved := savedPage{PageID: cold.ID(), Kind: "blame", Path: p.repo.Location(), SourceRev: p.repo.Head, CurrentPath: "README.md"}
	applyPageInputs(cold, saved)
	cold.awaitRestore(&saved)
	s.pages.Append(cold)
	r := auxiliaryRun(t, a, "page.activate", cmdexec.Address{Page: cold.ID()})
	n := &s.navigation
	if n.At(n.Index()).Page != cold || n.At(n.Index()).Saved == nil || n.At(n.Index()).Saved.SourceRev != p.repo.Head {
		t.Fatal("cold activated destination not saved")
	}
	count := n.Len()
	// The activation is complete independently of read-only recovery.
	if r.Status != "completed" {
		t.Fatal(r.Status)
	}
	select {
	case fn := <-q:
		fn()
	case <-time.After(10 * time.Second):
		t.Fatal("cold recovery missing")
	}
	if n.Len() != count || n.At(n.Index()).Page != cold || a.commands.Len() != 2 {
		t.Fatal("recovery appended/replayed navigation", n.Len(), a.commands.Len())
	}
}

func TestNavigationReceiptColdIdentityKeepsSnapshotUntilHistoryBody(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	cold := newPage(p.repo, "cold revision", "revision")
	saved := capturePage(p)
	saved.PageID = cold.ID()
	saved.Kind = "revision"
	applyPageInputs(cold, saved)
	cold.awaitRestore(&saved)
	s.pages.Append(cold)
	auxiliaryRun(t, a, "page.activate", cmdexec.Address{Page: cold.ID()})
	select {
	case identity := <-q:
		identity()
	case <-time.After(10 * time.Second):
		t.Fatal("missing restore identity")
	}
	if cold.listTarget() == nil || s.navigation.At(s.navigation.Index()).Saved == nil {
		t.Fatal("identity phase discarded cold history snapshot")
	}
	var late func()
	select {
	case late = <-q:
	case <-time.After(10 * time.Second):
		t.Fatal("missing history body")
	}
	count := s.navigation.Len()
	back := a.ExecuteUICommand(a.pageCommandRequest("navigation.back", `{}`))
	waitReadLifecycle(t, a, q, back)
	fwd := a.ExecuteUICommand(a.pageCommandRequest("navigation.forward", `{}`))
	late() // Superseded history must not unblock or override the new recovery.
	done := waitReadLifecycle(t, a, q, fwd)
	if done.Status != "completed" || s.current() != cold || cold.timeline.Len() == 0 || cold.listTarget() != nil || s.navigation.Len() != count {
		t.Fatal("cold round trip stopped recovery", done.Status, cold.timeline.Len(), cold.listTarget(), s.navigation.Len())
	}
}
