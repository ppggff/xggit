package app

import (
	"encoding/json"
	"testing"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/history"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"

	"github.com/egoist/mygo/ui"
)

func (f queryFixture) rejectFindToken(t *testing.T, token string) {
	t.Helper()
	a, p := f.app, f.page
	before, roots := queryCheckpoint(p), a.commands.Len()
	revision, receipt := a.automation.ui.FindRevision(), a.automation.ui.Search()
	cliUICall(t, a, f.req, "find", automation.UIRequest{
		View: token, Find: &automation.UIFindRequest{Action: "set", Query: cmdexec.Text("stale")},
	}, "view_changed")
	if queryCheckpoint(p) != before || a.commands.Len() != roots ||
		a.automation.ui.FindRevision() != revision || a.automation.ui.Search() != receipt {
		t.Fatal("a stale guard changed the page, commands or find receipt")
	}
}

func (f queryFixture) objectFindToken(t *testing.T) string {
	t.Helper()
	out := f.object(t, automation.ObjectRequest{Action: "read", URI: "xggit://ui/current", Include: []string{"find"}})
	find, ok := out["find"].(map[string]any)
	token, _ := find["viewToken"].(string)
	if !ok || find["availability"] != "available" || token == "" || token == out["viewToken"] {
		t.Fatal("missing independent list search guard", find)
	}
	return token
}

// Exercise both the user's file selection and the subsequent asynchronous
// delivery. The page guard must track both, the history search neither.
func TestCommandQueryFindTokenReaderIsolation(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	start := f.find(t, automation.UIFindRequest{Action: "set", Expr: cmdexec.Text("/message Second")})
	v := f.locateState(t)
	if start.Count != 1 || v.Find.ViewToken != start.ViewToken {
		t.Fatal("expected one complete result")
	}
	check := func(event string) {
		t.Helper()
		next := f.locateState(t)
		if next.View == v.View || next.Find.ViewToken != start.ViewToken || next.Find.Status != "complete" || next.Find.Count != 1 {
			t.Fatalf("%s changed page=%t search=%t", event, next.View != v.View, next.Find.ViewToken != start.ViewToken)
		}
		v = next
	}
	roots := a.commands.Len()
	r := a.ExecuteUICommand(a.pageExportRequest("file.select", fileSelectionInput{Path: "other.txt"}))
	if r.Status != "accepted" || !p.fileJob.Busy {
		t.Fatal(r.Status, r.Error)
	}
	check("file request")
	f.command(t, roots, "file.select")
	check("file delivery")
	readRun(t, a, f.wait, "reader.control", readerInput{Scope: "page", Page: p.ID(), Target: "old", Mode: "find.open"})
	check("active diff side")
	readRun(t, a, f.wait, "file.view", displayExample{Mode: "source"})
	check("source preview")
	readRun(t, a, f.wait, "files.filter", filesExample{Query: cmdexec.Text("README")})
	check("file filter")
	readRun(t, a, f.wait, "files.sort", filesExample{Sort: "name-desc"})
	check("file order")
	f.rejectFindToken(t, v.View)
	f.call(t, "cli.object", automation.ObjectRequest{Action: "open", URI: queryFilesURI + "/prev", View: start.ViewToken}, 0, "view_changed")
	before, reader := a.commands.Len(), p.displayedReading()
	data := cliUICall(t, a, f.req, "find", automation.UIRequest{
		View: start.ViewToken, Find: &automation.UIFindRequest{Action: "next"},
	}, "")
	f.command(t, before, "history.find")
	var step cliUIFindView
	if json.Unmarshal(data, &step) != nil || step.Index != 1 || step.Target == nil || step.Target.Commit != p.repo.Head ||
		step.ViewToken == start.ViewToken || p.displayedReading() != reader || f.locateState(t).View != v.View {
		t.Fatal("original search guard could not move independently of the reader", string(data))
	}
	f.rejectFindToken(t, start.ViewToken)
}

func TestCommandQueryFindTokenCommitSelection(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "history.filters.clear", cmdexec.Empty{})
	first, second := p.ParentAt(0), p.CommitID()
	original := f.locateState(t)
	for _, target := range []string{first, second} {
		roots := a.commands.Len()
		r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{target}})
		if r.Status != "accepted" {
			t.Fatal(r.Status, r.Error)
		}
		pending := f.locateState(t)
		if pending.Selected == nil || pending.Selected.Commit != target || pending.Readiness != "loading" ||
			pending.Find.ViewToken == original.Find.ViewToken {
			t.Fatal("selecting a commit did not protect the new search context")
		}
		f.rejectFindToken(t, original.Find.ViewToken)
		f.command(t, roots, "history.select")
		ready := f.locateState(t)
		if ready.Displayed == nil || ready.Displayed.Commit != target || ready.Readiness != "ready" ||
			pending.View == ready.View || pending.Find.ViewToken != ready.Find.ViewToken {
			t.Fatal("installing a selected commit's detail invalidated its search guard")
		}
	}
	f.rejectFindToken(t, original.Find.ViewToken)
}

func TestCommandQueryFindTokenHistoryLifetime(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	change := func(id string, args cmdexec.Payload) {
		t.Helper()
		v := f.locateState(t)
		readRun(t, a, f.wait, id, args)
		f.rejectFindToken(t, v.Find.ViewToken)
	}
	change("search.input", historyMenuInput{Query: cmdexec.Text("draft")})
	change("history.filters.clear", cmdexec.Empty{})
	change("history.order", historyMenuInput{Sort: "topo"})
	change("page.refresh", cmdexec.Empty{})
	change("history.find", historyMenuInput{Mode: "set", Query: cmdexec.Text("First")})
	change("history.find", historyMenuInput{Direction: "previous"})
	change("history.find", historyMenuInput{Mode: "cancel"})
	change("history.find", historyMenuInput{Mode: "retry"})
	// A result delivery changes the list's searchable state even when the
	// final count happens to equal the provisional count.
	running := f.locateState(t)
	for p.historyLocate().Status == "running" {
		fileSelectionApply(t, f.queue)
	}
	complete := f.locateState(t)
	if running.Find.Status != "running" || complete.Find.Status != "complete" || complete.Find.Count != 1 ||
		running.Find.Count != complete.Find.Count || complete.Find.Index != 0 {
		t.Fatal("unexpected provisional or final state", running.Find, complete.Find)
	}
	f.rejectFindToken(t, running.Find.ViewToken)
	req := f.req
	req.Method = "cli.ui.find"
	req.Arguments = mustJSON(automation.UIRequest{Find: &automation.UIFindRequest{Action: "next"}})
	if failure := (cliService{window: a}).prepareLocalRequest(&req); failure.Error != nil {
		t.Fatal(failure.Error)
	}
	frozen, err := automation.DecodeUIRequest(req)
	if err != nil || frozen.View != complete.Find.ViewToken {
		t.Fatal("shorthand must use the original search guard", err)
	}
	readRun(t, a, f.wait, "todo.open", cmdexec.Empty{})
	readRun(t, a, f.wait, "page.activate", cmdexec.Address{Page: p.ID()})
	roots := a.commands.Len()
	if r := a.executeCLIUI(req, frozen); r.Error == nil || r.Error.Code != "view_changed" || a.commands.Len() != roots {
		t.Fatal("returning to the original page revived a frozen request", r.Error)
	}
	f.rejectFindToken(t, complete.Find.ViewToken)
}

func TestCommandQueryFindTokenFilterCancellation(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "history.filters.clear", cmdexec.Empty{})
	start := func() cmdexec.Result {
		t.Helper()
		r := a.ExecuteUICommand(a.pageExportRequest("history.search", historyMenuInput{Mode: "set", Query: cmdexec.Text("/message First")}))
		if r.Status != "accepted" || !p.primaryJob.Busy {
			t.Fatal("missing filter task", r.Status, r.Error)
		}
		return r
	}
	cancel := func(token, wantErr string) {
		t.Helper()
		cliUICall(t, a, f.req, "find", automation.UIRequest{
			View: token, Find: &automation.UIFindRequest{Scope: "filter", Action: "cancel"},
		}, wantErr)
	}
	first := start()
	token := f.locateState(t).Find.ViewToken
	readRun(t, a, f.wait, "task.cancel", a.cancelArguments(p.jobRefs(a.current())[pageHistorySlot]))
	if r := f.wait(first); r.Status != "canceled" {
		t.Fatal(r.Status, r.Error)
	}
	second := start()
	current := f.locateState(t)
	before, generation := a.commands.Len(), p.primaryJob.Seq
	cancel(token, "view_changed")
	if a.commands.Len() != before || p.primaryJob.Seq != generation || !p.primaryJob.Busy {
		t.Fatal("an older cancellation reached another filter with the same expression")
	}
	cancel(current.Find.ViewToken, "")
	f.command(t, before, "task.cancel")
	if r := f.wait(second); r.Status != "canceled" || p.primaryJob.Busy {
		t.Fatal(r.Status, r.Error)
	}
}

func TestCommandQueryFindTokenTodo(t *testing.T) {
	f := newQueryFixture(t)
	a := f.app
	original := f.locateState(t)
	readRun(t, a, f.wait, "todo.open", cmdexec.Empty{})
	f.page = a.current().current()
	f.rejectFindToken(t, original.Find.ViewToken)
	first := collabRun(t, a, f.page, "todo.create", collaboration.Request{Title: "One"}).Data.(collaboration.Result).ID
	second := collabRun(t, a, f.page, "todo.create", collaboration.Request{Title: "Two"}).Data.(collaboration.Result).ID
	collabRun(t, a, f.page, "collaboration.view", collaboration.Request{Kind: "select", Target: first})
	before := f.objectFindToken(t)
	collabRun(t, a, f.page, "collaboration.view", collaboration.Request{Kind: "select", Target: second})
	f.rejectFindToken(t, before)
	before = f.objectFindToken(t)
	collabRun(t, a, f.page, "todo.create", collaboration.Request{Title: "Three"})
	collabRun(t, a, f.page, "collaboration.view", collaboration.Request{Kind: "select", Target: second})
	f.rejectFindToken(t, before)
}

func TestCommandQueryFindTokenComparison(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	cmp := showFile(t, a, req, wait)(automation.GitRequest{Old: p.ParentAt(0), New: p.repo.Head})
	req.Local, req.Grant, req.Author = true, "", ""
	queue := fileSelectionQueue(a)
	f := queryFixture{app: a, page: cmp, req: req, queue: queue, wait: waitReadQueue(a, queue, t)}
	token := f.objectFindToken(t)
	readRun(t, a, f.wait, "file.select", fileSelectionInput{Path: "other.txt"})
	if token != f.objectFindToken(t) {
		t.Fatal("file selection invalidated a search over the same pair")
	}
	readRun(t, a, f.wait, "layout.panel", panelExample{Panel: "comparison-history", Visible: cmdexec.Bool(true)})
	f.rejectFindToken(t, token)
	pending := f.objectFindToken(t)
	a.maintainComparisonHistoryRead()
	for a.comparisonHistoryRead.job.Busy {
		fileSelectionApply(t, f.queue)
	}
	if f.page.comparison().Observe().Status != "ready" {
		t.Fatal("expected an installed comparison history")
	}
	f.rejectFindToken(t, pending)
	gap := f.objectFindToken(t)
	readRun(t, a, f.wait, "file.select", fileSelectionInput{Path: "README.md"})
	if gap != f.objectFindToken(t) {
		t.Fatal("unfiltered comparison history should be independent of file selection")
	}
	readRun(t, a, f.wait, "layout.panel", panelExample{Panel: "comparison-file-history", Visible: cmdexec.Bool(true)})
	f.rejectFindToken(t, gap)
	path := f.objectFindToken(t)
	readRun(t, a, f.wait, "file.select", fileSelectionInput{Path: "other.txt"})
	if v := f.page.comparison().Observe(); v.Path != "other.txt" || !v.FilterFile {
		t.Fatal("expected a comparison scoped to the new file", v)
	}
	f.rejectFindToken(t, path)
}

func TestCommandQueryFindTokenFailureDelivery(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "history.find", historyMenuInput{Mode: "expression", Query: cmdexec.Text("/regex /hash [")})
	start := f.locateState(t)
	for p.historyLocate().Status == "running" {
		fileSelectionApply(t, f.queue)
	}
	failed := f.locateState(t)
	if start.Find.Status != "running" || failed.Find.Status != "failed" || !failed.Find.CanRetry {
		t.Fatal("missing scan failure")
	}
	f.rejectFindToken(t, start.Find.ViewToken)
}

func TestCommandQueryFindTokenIndexIdentity(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "history.filters.clear", cmdexec.Empty{})
	readRun(t, a, f.wait, "history.find", historyMenuInput{Mode: "set", Query: cmdexec.Text("Second")})
	original := f.locateState(t)
	rows := historyProjectionToken(p)
	// A restored list can reuse its visible rows and query while installing
	// a different index. Freeze the interval before the next scheduler pass.
	replacement, err := p.repo.HistoryIndex(t.Context(), p.timeline.Query())
	if err != nil || replacement == p.historyIndex {
		t.Fatal("expected an independent index", err)
	}
	p.historyIndex = replacement
	if historyProjectionToken(p) != rows || p.historyLocate().Status != "running" {
		t.Fatal("expected identical rows and phase")
	}
	f.rejectFindToken(t, original.Find.ViewToken)
}

func TestCommandQueryFindTokenExactSet(t *testing.T) {
	a := stateScaleFixture("exact", 10000)
	a.prefs.AutomationContentRead = true
	s := a.current()
	p := s.current()
	token := func() string {
		t.Helper()
		v := a.cliFindGuard(s, p, cli.FromGrant(collaboration.Grant{CLIAccess: collaboration.CLICollaborate}), true)
		if v.availability != "available" || v.token == "" {
			t.Fatal("missing search guard", v.availability)
		}
		return v.token
	}
	before := token()
	// List identity, selection, query length and backing array all stay
	// unchanged. The same guard must still detect a new exact scope.
	{
		nextQuery := p.timeline.Query()
		nextQuery.Exact[len(nextQuery.Exact)-1] = "ffffffffffffffffffffffffffffffffffffffff"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	after := token()
	if before == after || after != token() {
		t.Fatal("missed an in-place scope edit or the unchanged token drifted")
	}
}

func TestCommandQueryFindTokenPreparationSkipsPreview(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	readRun(t, a, f.wait, "history.find", historyMenuInput{Mode: "set", Query: cmdexec.Text("Second")})
	state := f.locateState(t)
	if state.Find.Status != "running" || state.Find.Count != 1 || p.historyFindCache.Query() == "" {
		t.Fatal("expected a local preview before the Git scan")
	}
	p.historyFindCache = historyFindCache{}
	req := f.req
	req.Method = "cli.ui.find"
	req.Arguments = mustJSON(automation.UIRequest{Find: &automation.UIFindRequest{Action: "next"}})
	if failure := (cliService{window: a}).prepareLocalRequest(&req); failure.Error != nil {
		t.Fatal(failure.Error)
	}
	edit, err := automation.DecodeUIRequest(req)
	if err != nil || edit.View != state.Find.ViewToken {
		t.Fatal("observing counts changed the guard", err)
	}
	f.rejectFindToken(t, state.View)
	if p.historyFindCache.Query() != "" {
		t.Fatal("freezing or rejecting a request recomputed preview matches")
	}
}

func TestCommandQueryFindTokenEnrichment(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit = 1, 0
	readRun(t, a, f.wait, "history.filters.clear", cmdexec.Empty{})
	if !p.timeline.More() || p.timeline.Len() != 1 || p.historyIndex == nil || p.enrich.state.Current(p.historyIndex) {
		t.Fatal("expected an installed page with background work not yet initialized")
	}
	token := func() string { return f.locateState(t).Find.ViewToken }
	initial := token()
	tt := ui.NewTester(func(c *ui.Context) { a.advanceHistoryWorkers(c) }, 1100, 500)
	tt.Frame()
	if !p.enrich.task.Busy || !p.enrich.state.Current(p.historyIndex) || token() != initial {
		t.Fatal("starting optional background work invalidated the installed list")
	}
	readRun(t, a, f.wait, "history.background", backgroundInput{Mode: "pause"})
	f.rejectFindToken(t, initial)
	paused := token()
	readRun(t, a, f.wait, "history.background", backgroundInput{Mode: "resume"})
	f.rejectFindToken(t, paused)
	f.rejectFindToken(t, initial)
	resumed := token()
	// A startup error has no block callback. It is delivered by the
	// scheduler on the next frame. Hide is legal both before and after
	// failure, so only the generation distinguishes the old button.
	hide := a.backgroundRequest(a.current(), p, "hide")
	p.enrich.task.Err = "permission denied"
	tt.Frame()
	if p.enrich.state.Progress().Failure == "" || p.enrich.task.Busy || cliBackground(a.current(), p)["action"] != "retry" {
		t.Fatal("missing retry after background startup failure")
	}
	f.rejectFindToken(t, resumed)
	failed := token()
	if r := a.ExecuteUICommand(hide); r.Status != "rejected" || p.enrich.state.Hidden() {
		t.Fatal("an old hide action masked the new failure", r.Status, r.Error)
	}
	f.call(t, "cli.ui.find", automation.UIRequest{
		View: failed, Find: &automation.UIFindRequest{Scope: "background", Action: "retry"},
	}, 0, "")
	f.rejectFindToken(t, failed)
	retried := token()
	stop := a.backgroundRequest(a.current(), p, "pause")
	tt.Frame()
	for p.enrich.task.Busy {
		fileSelectionApply(t, f.queue)
	}
	if !p.enrich.state.Progress().Complete || token() != retried {
		t.Fatal("background completion invalidated the search guard")
	}
	before := a.commands.Len()
	if r := a.ExecuteUICommand(stop); r.Status != "rejected" || a.commands.Len() != before || a.current().suspension.Paused() {
		t.Fatal("retired background control affected the page", r.Status, r.Error)
	}
	readRun(t, a, f.wait, "history.load", historyMenuInput{Mode: "next"})
	f.rejectFindToken(t, retried)
}

func TestCommandQueryFindTokenRetiredBackground(t *testing.T) {
	f := newQueryFixture(t)
	a, p := f.app, f.page
	a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit = 1, 0
	readRun(t, a, f.wait, "history.filters.clear", cmdexec.Empty{})
	a.current().suspension = history.Suspended(true)
	ui.NewTester(func(c *ui.Context) { a.advanceHistoryWorkers(c) }, 1100, 500)
	old := a.backgroundRequest(a.current(), p, "resume")
	token := f.locateState(t).Find.ViewToken
	if !p.enrich.state.Current(p.historyIndex) || p.enrich.state.Progress().Started.IsZero() || p.enrich.state.Progress().Complete {
		t.Fatal("expected paused enrichment")
	}
	readRun(t, a, f.wait, "history.search", historyMenuInput{Mode: "set", Query: cmdexec.Text("/message First")})
	if p.enrich.state.Current(p.historyIndex) {
		t.Fatal("the filter did not install a new index")
	}
	f.rejectFindToken(t, token)
	before := a.commands.Len()
	if r := a.ExecuteUICommand(old); r.Status != "rejected" || a.commands.Len() != before || !a.current().suspension.Paused() {
		t.Fatal("retired index still accepted its old background action", r.Status, r.Error)
	}
}
