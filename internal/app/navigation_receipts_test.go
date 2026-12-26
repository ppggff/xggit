package app

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/graph"
)

func navigationJSON(t *testing.T, a *App) []byte {
	t.Helper()
	b, err := json.Marshal(struct {
		Recent    []navVisit
		Trail     savedTrail
		Bookmarks any
	}{a.prefs.NavigatorRecent, captureTrail(a.current()), a.prefs.Recent})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestNavigationReceiptDedupNoPaintInferenceAndTerminalRelease(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	r := selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
	if r.Status != "accepted" || len(a.prefs.NavigatorRecent) != 1 || len(s.navigation.visits) != 2 {
		t.Fatal("selection not projected from its applied receipt", r.Status, len(s.navigation.visits))
	}
	e := a.commands.executions[r.RequestID]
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
	count, index := len(s.navigation.visits), s.navigation.index
	p.commit.OID = "unrecorded-difference"
	a.refreshTheme()
	tt := ui.NewTester(func(c *ui.Context) { a.beginWorkspaceFrame(); a.workspace(c, s) }, 1100, 800)
	tt.Frame()
	if len(s.navigation.visits) != count || s.navigation.index != index || s.navigation.visits[index].commit.OID == p.commit.OID {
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
			r := selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{p.timeline.ID(0), p.timeline.ID(1)}})
			if r.Status != "accepted" || len(a.prefs.NavigatorRecent) != 0 {
				t.Fatal("comparison remembered before ready", r.Status)
			}
			if clear {
				auxiliaryRun(t, a, "operations.clear", cmdexec.Args{})
			}
			done := finishHistorySelection(t, a, q, r)
			if done.Status != "completed" || len(a.prefs.NavigatorRecent) != 1 || a.prefs.NavigatorRecent[0].PageKind != "compare" || len(a.actions.Snapshot()) != 0 {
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
			r := a.ExecuteUICommand(a.pageCommandRequest("file.blame", string(cmdexec.EncodeArgs(cmdexec.Args{Revision: p.commit.OID, Path: path}))))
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
				auxiliaryRun(t, a, "page.cancel", cmdexec.Args{})
			}
			if mode == "background" {
				activated := a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Args{Page: p.id}))))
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
				t.Fatal("unarrived body changed MRU/trail", mode, destination.id)
			}
		})
	}
}

func TestNavigationReceiptBackRefreshAndColdRecoveryKeepForwardTrail(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	first := selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
	finishHistorySelection(t, a, q, first)
	second := selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{p.timeline.ID(0)}})
	finishHistorySelection(t, a, q, second)
	count := len(s.navigation.visits)
	recent, _ := json.Marshal(a.prefs.NavigatorRecent)
	back := a.ExecuteUICommand(a.pageCommandRequest("navigation.back", `{}`))
	finishHistorySelection(t, a, q, back)
	if len(s.navigation.visits) != count || !s.navigation.can(1) || s.navigation.visits[s.navigation.index].commit.OID != p.timeline.ID(1) {
		t.Fatal("back appended or dropped future", len(s.navigation.visits), s.navigation.index)
	}
	refresh := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", `{}`))
	finishHistorySelection(t, a, q, refresh)
	after, _ := json.Marshal(a.prefs.NavigatorRecent)
	if !reflect.DeepEqual(recent, after) || len(s.navigation.visits) != count || !s.navigation.can(1) {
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
	if len(s.navigation.visits) != count || s.navigation.can(1) || p.commit.OID != p.timeline.ID(0) {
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
	readRun(t, a, wait, "history.search", cmdexec.Args{Kind: "message", Query: cmdexec.Text("First")})
	rows := a.prefs.Recent[p.repo.Identity()]
	if len(rows) != 1 || rows[0].Target != p.commit.OID || rows[0].Label != "First" {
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
	readRun(t, a, wait, "history.select", cmdexec.Args{Mode: "replace", Commits: []string{window[0].OID}})
	s := a.current()
	count := len(s.navigation.visits)
	readRun(t, a, wait, "history.load", cmdexec.Args{Mode: "all"})
	v := s.navigation.visits[s.navigation.index]
	if len(s.navigation.visits) != count || v.start != 0 || v.commits.Len() != 7 || !visitAlreadyObserved(&s.navigation, p) {
		t.Fatal("prefix completion left stale visit", v.start, v.commits.Len(), len(s.navigation.visits))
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
	selected := a.ExecuteUICommand(a.pageCommandRequest("history.select", string(cmdexec.EncodeArgs(cmdexec.Args{Mode: "replace", Commits: []string{laterOID}}))))
	selected = waitReadLifecycle(t, a, q, selected)
	if selected.Status != "completed" {
		t.Fatal(selected.Status)
	}
	before := len(a.current().navigation.visits)
	late()
	current, _ := a.UICommandResult(pending.RequestID)
	done := waitReadLifecycle(t, a, q, current)
	n := &a.current().navigation
	if done.Status != "completed" || len(n.visits) != before+1 || n.visits[n.index-1].commit.OID != laterOID {
		t.Fatal("delayed publication inserted stale origin", done.Status, before, len(n.visits), n.index)
	}
}

func TestNavigationReceiptColdPageActivationKeepsSavedDestination(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	cold := newPage(p.repo, "cold blame", "blame")
	saved := savedPage{PageID: cold.id, Kind: "blame", Path: p.repo.Location(), SourceRev: p.repo.Head, CurrentPath: "README.md"}
	applyPageInputs(cold, saved)
	cold.awaitRestore(&saved)
	s.pages.Append(cold)
	r := auxiliaryRun(t, a, "page.activate", cmdexec.Args{Page: cold.id})
	n := &s.navigation
	if n.visits[n.index].page != cold || n.visits[n.index].saved == nil || n.visits[n.index].saved.SourceRev != p.repo.Head {
		t.Fatal("cold activated destination not saved")
	}
	count := len(n.visits)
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
	if len(n.visits) != count || n.visits[n.index].page != cold || len(a.commands.order) != 2 {
		t.Fatal("recovery appended/replayed navigation", len(n.visits), len(a.commands.order))
	}
}

func TestNavigationReceiptColdIdentityKeepsSnapshotUntilHistoryBody(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	cold := newPage(p.repo, "cold revision", "revision")
	saved := capturePage(p)
	saved.PageID = cold.id
	saved.Kind = "revision"
	applyPageInputs(cold, saved)
	cold.awaitRestore(&saved)
	s.pages.Append(cold)
	auxiliaryRun(t, a, "page.activate", cmdexec.Args{Page: cold.id})
	select {
	case identity := <-q:
		identity()
	case <-time.After(10 * time.Second):
		t.Fatal("missing restore identity")
	}
	if cold.listTarget() == nil || s.navigation.visits[s.navigation.index].saved == nil {
		t.Fatal("identity phase discarded cold history snapshot")
	}
	var late func()
	select {
	case late = <-q:
	case <-time.After(10 * time.Second):
		t.Fatal("missing history body")
	}
	count := len(s.navigation.visits)
	back := a.ExecuteUICommand(a.pageCommandRequest("navigation.back", `{}`))
	waitReadLifecycle(t, a, q, back)
	fwd := a.ExecuteUICommand(a.pageCommandRequest("navigation.forward", `{}`))
	late() // Superseded history must not unblock or override the new recovery.
	done := waitReadLifecycle(t, a, q, fwd)
	if done.Status != "completed" || s.current() != cold || cold.timeline.Len() == 0 || cold.listTarget() != nil || len(s.navigation.visits) != count {
		t.Fatal("cold round trip stopped recovery", done.Status, cold.timeline.Len(), cold.listTarget(), len(s.navigation.visits))
	}
}
