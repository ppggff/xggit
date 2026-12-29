package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode"
	"xggit/internal/feature/pages"
	undostack "xggit/internal/feature/undo"
	"xggit/internal/operation"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func commandRequest(id, args string) UICommandRequest {
	return UICommandRequest{Version: 1, ID: id, Arguments: json.RawMessage(args), Source: "test"}
}

func testUICommandExecution(t *testing.T, id string) *cmdexec.Execution {
	t.Helper()
	return testCommandWithIntent(t, id, &auxiliaryIntent{})
}

func testCommandWithIntent(t *testing.T, id string, intent any) *cmdexec.Execution {
	t.Helper()
	result := cmdexec.Result{Version: 1, RequestID: operation.Token(), CommandID: id}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: id})
	if err != nil {
		t.Fatal(err)
	}
	e := cmdexec.New(result, k, intent)
	t.Cleanup(func() { e.Kernel.Cancel("test_cleanup", "test ended") })
	return e
}
func TestUIStateQueryIsStableDetachedAndSeparatesDraftFromApplied(t *testing.T) {
	a, _, p := operationFixture(t)
	p.timeline = p.timeline.WithQuery(gitread.Query{Text: "applied", Tips: []string{"abc"}, Filters: []gitread.HistoryFilter{{Path: "src"}}})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsent draft"))
	one := a.UIState()
	two := a.UIState()
	if one.Token != two.Token {
		t.Fatal("read changed revision", one.Token, two.Token)
	}
	page := one.Repositories[0].Pages[0]
	if page.Applied.Text != "applied" || page.Draft.Text != "unsent draft" || page.HistoryState != "unloaded" {
		t.Fatal(page)
	}
	one.Repositories[0].Pages[0].Applied.Tips[0] = "mutated"
	one.Repositories[0].Pages[0].Applied.Filters[0].Path = "mutated"
	if p.timeline.Query().Tips[0] != "abc" || p.timeline.Query().Filters[0].Path != "src" {
		t.Fatal("query snapshot aliases live state")
	}
	result := a.ExecuteUICommand(a.pageCommandRequest("ui.state", "{}"))
	if result.Status != "completed" || len(a.actions.Snapshot()) != 0 || a.UIState().Token != two.Token {
		t.Fatal("state query mutated application", result)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("another draft"))
	if a.UIState().Token == two.Token {
		t.Fatal("draft changes missing from revision")
	}
}
func TestUICommandRejectsStaleMalformedAndUnavailableWithoutEffects(t *testing.T) {
	a, _, _ := operationFixture(t)
	token := a.UIState().Token
	requests := []UICommandRequest{
		{Version: 2, ID: "layout.panel"}, commandRequest("unknown", "{}"), commandRequest("layout.panel", `{"panel":"sidebar","visible":"false"}`), commandRequest("layout.panel", `{"panel":"sidebar","visible":null}`), commandRequest("layout.panel", `{"panel":"sidebar","visible":false,"shell":"anything"}`), commandRequest("layout.panel", `{"panel":"unknown","visible":false}`), commandRequest("layout.panel", `{"panel":"sidebar"}`), commandRequest("navigation.back", "{}"),
	}
	stale := commandRequest("layout.panel", `{"panel":"sidebar","visible":false}`)
	stale.Expected = &cmdkernel.StateToken{Run: "old-run", Revision: token.Revision}
	requests = append(requests, stale)
	for _, req := range requests {
		r := a.ExecuteUICommand(req)
		if r.Status != "rejected" || r.Error == nil || a.prefs.SidebarHidden || len(a.actions.Snapshot()) != 0 {
			t.Fatal(req, r)
		}
	}
	if a.UIState().Token != token {
		t.Fatal("rejected requests changed state")
	}
}
func TestLayoutCommandAndButtonUseSameHandlerAndRecordMetadata(t *testing.T) {
	a, _, _ := operationFixture(t)
	before := a.UIState().Token
	req := commandRequest("layout.panel", `{"panel":"sidebar","visible":false}`)
	req.Expected = &before
	result := a.ExecuteUICommand(req)
	if result.Status != "completed" || !a.prefs.SidebarHidden || result.AfterToken == before || result.ActionID == "" {
		t.Fatal(result)
	}
	records := a.actions.Snapshot()
	if len(records) != 1 || records[0].Command == nil || records[0].Command.ID != "layout.panel" || records[0].Command.Source != "test" || records[0].Command.RequestID != result.RequestID {
		t.Fatal(records)
	}
	stale := req
	stale.Arguments = json.RawMessage(`{"panel":"sidebar","visible":true}`)
	if rejected := a.ExecuteUICommand(stale); rejected.Error == nil || rejected.Error.Code != "stale_state" || !a.prefs.SidebarHidden {
		t.Fatal("stale mutation applied", rejected)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 900) }, 900, 60)
	if err := tt.Click("显示侧栏"); err != nil {
		t.Fatal(err)
	}
	if a.prefs.SidebarHidden {
		t.Fatal("button handler differs")
	}
	records = a.actions.Snapshot()
	last := records[len(records)-1]
	if last.Command == nil || last.Command.ID != "layout.panel" || last.Command.Source != "button" {
		t.Fatal(last)
	}
}
func TestCommandResultsTrackDependentJobsAndRejectLateCompletion(t *testing.T) {
	for _, finish := range []string{"ok", "error", "cancel"} {
		t.Run(finish, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			e := testUICommandExecution(t, "test")
			a.commands.active = e
			first, second := cmdexec.Slot{Busy: true}, cmdexec.Slot{Busy: true}
			a.trackUICommandTask(a.commands.active, a.commands.activeTask, &first, "first", "r", 1, 0)
			a.commands.active = nil
			e.Kernel.FinishBody(nil)
			if executionResult(e).Status != "accepted" {
				t.Fatal("running command reported completed")
			}
			a.completeTask(&first, 0, func() { a.trackUICommandTask(a.commands.active, a.commands.activeTask, &second, "second", "r", 2, 0) }, nil, cmdkernel.DiscardCanceledRead)
			if executionResult(e).Status != "accepted" || len(e.Result.Tasks) != 2 {
				t.Fatal(executionResult(e))
			}
			switch finish {
			case "ok":
				a.completeTask(&second, 0, nil, nil, cmdkernel.DiscardCanceledRead)
			case "error":
				a.completeTask(&second, 0, nil, errors.New("read failed"), cmdkernel.DiscardCanceledRead)
			case "cancel":
				second.Stop()
				a.completeTask(&second, 0, func() { t.Fatal("late apply") }, nil, cmdkernel.DiscardCanceledRead)
			}
			want := map[string]string{"ok": "completed", "error": "failed", "cancel": "canceled"}[finish]
			if executionResult(e).Status != want {
				t.Fatal(executionResult(e))
			}
		})
	}
}
func TestUIStateDistinguishesLoadedEmptyLoadingAndCancellation(t *testing.T) {
	a, _, p := operationFixture(t)
	state := func() string { return a.UIState().Repositories[0].Pages[0].HistoryState }
	if state() != "unloaded" {
		t.Fatal(state())
	}
	p.primaryJob.Busy = true
	if state() != "loading" {
		t.Fatal(state())
	}
	a.completeTask(&p.primaryJob, p.primaryJob.Seq, nil, nil, cmdkernel.DiscardCanceledRead)
	if state() != "loaded" {
		t.Fatal("successful empty read is not loaded", state())
	}
	p.primaryJob.Completed = false
	p.primaryJob.Busy = true
	p.primaryJob.Stop()
	if state() != "canceled" {
		t.Fatal(state())
	}
	p.primaryJob.Err = context.DeadlineExceeded.Error()
	if state() != "error" {
		t.Fatal(state())
	}
}
func TestCommandCatalogUniqueAndAllSchemaEnumsValidate(t *testing.T) {
	seen := map[string]bool{}
	for _, spec := range commandDefinitions() {
		if seen[spec.ID] {
			t.Fatal("duplicate", spec.ID)
		}
		seen[spec.ID] = true
		for _, param := range spec.Parameters {
			allowedExecutable := param.Name == "executable" && (spec.ID == "git.probe" || spec.ID == "git.configure") && len(spec.Parameters) == 1
			profileReference := param.Name == "execution" && (spec.ID == "catalog.add" || spec.ID == "catalog.draft" || spec.ID == "repo.source.configure")
			if param.Name == "shell" || (strings.Contains(param.Name, "exec") && !allowedExecutable && !profileReference) {
				t.Fatal("arbitrary execution exposed")
			}
		}
	}
	a := &App{prefs: defaults()}
	r := a.ExecuteUICommand(a.pageCommandRequest("ui.result", `{"requestId":"gone"}`))
	if r.Status != "rejected" || r.Error.Code != "unknown_request" {
		t.Fatal(r)
	}
}

func TestCommandFileSourcePreservesRenameOldSideAndExplicitTargets(t *testing.T) {
	a, _, p := operationFixture(t)
	p.installPageState(p.WithFile(gitread.File{Path: "new.go", OldPath: "old.go", Status: "R"}))
	p.installPageState(p.WithPath("new.go"))
	p.installPageState(p.WithSide(1))
	p.installPageState(p.WithComparison(gitread.Comparison{Old: strings.Repeat("a", 40), New: strings.Repeat("b", 40)}))
	rev, file := (openingLocations{page: p}).File(true, "", "")
	if rev != p.Comparison().Old || file != "old.go" {
		t.Fatal(rev, file)
	}
	{
		updatedFile := p.File()
		updatedFile.Mode = "160000"
		p.installPageState(p.WithFile(updatedFile))
	}
	args := tabExample{Revision: p.Comparison().New, Path: "normal.go"}
	if _, err := pages.File(cmdexec.Address{}, args.Revision, args.Path, true).Prepare(openingSource{a: a, owner: a.current(), origin: p}); err != nil {
		t.Fatal("unrelated selected submodule blocked explicit file", err)
	}
}
func TestRepeatedEmptyLocateSearchRemainsInvalid(t *testing.T) {
	a, _, p := operationFixture(t)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithKind("提交 ID / 引用"))
	for i := 0; i < 2; i++ {
		d, _ := findCommand("history.search")
		if _, err := d.formalRoute.prepare(a, commandRequest("history.search", `{"query":""}`), commandInput{}); err == nil {
			t.Fatal("empty locate accepted")
		}
	}
}
func TestCommandKeepsLoadedListButReportsNestedContentError(t *testing.T) {
	a, _, p := operationFixture(t)
	// This fixture exercises task settlement without opening a page. The
	// execution needs a reader, with the same empty target as its nested slot.
	e := testCommandWithIntent(t, "file.history", workIntent{})
	a.commands.active = e
	j := cmdexec.Slot{Busy: true}
	a.trackUICommandTask(a.commands.active, a.commands.activeTask, &j, "load-commit", "r", 1, 0)
	a.commands.active = nil
	e.Kernel.FinishBody(nil)
	a.completeTask(&j, 0, func() {
		p.files = p.files.WithFiles([]gitread.File{{Path: "broken.go"}}, p.Mode() == 1)
		p.fileJob.Err = "blob missing"
		a.commandContentFailure(errors.New("blob missing"))
	}, nil, cmdkernel.DiscardCanceledRead)
	if p.files.Len() != 1 || executionResult(e).Status != "failed" || e.Result.Error.Code != "content_read_failed" || e.Result.Tasks[0].Status != "content-error" {
		t.Fatal(executionResult(e))
	}
}
func TestRestoredCommandFormNeverReplaysMutation(t *testing.T) {
	a, _, _ := operationFixture(t)
	openTestPanel(t, a, "commands.open", formExample{Target: "layout.panel"})
	a.commandPanel.State = a.commandPanel.WithField("visible", "false")
	saved := a.snapshotCommandPanel()
	b, _, _ := operationFixture(t)
	b.restoreCommandPanel(saved)
	if b.prefs.SidebarHidden || !b.commandPanel.Open() || b.commandPanel.ID() != "layout.panel" || b.commandPanel.Value("visible") != "false" {
		t.Fatal("form was lost or executed")
	}
	if b.commandPanel.result.CommandID != "ui.state" || len(b.actions.Snapshot()) != 0 {
		t.Fatal("restoration replayed action")
	}
}

func TestCommandCatalogTitlesAndParametersAreLocalized(t *testing.T) {
	a := &App{prefs: defaults()}
	a.prefs.Language = "en"
	for _, spec := range a.UICommands() {
		if strings.ContainsFunc(spec.Title, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			t.Fatal(spec.ID, spec.Title)
		}
		for _, p := range spec.Parameters {
			if strings.ContainsFunc(p.Title, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
				t.Fatal(spec.ID, p)
			}
		}
	}
}

func TestCommandStateReportsTreeExpansionAndGuardsUndoChanges(t *testing.T) {
	a, s, _ := operationFixture(t)
	ensureUndoStorage(t, a)
	s.refs = []gitread.Ref{{Name: "refs/heads/folder/main", Kind: "branch"}}
	before := a.UIState().Token
	result := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"sidebar","expanded":false}`))
	if result.Status != "completed" || len(a.UIState().Repositories[0].SidebarCollapsed) == 0 || a.UIState().Token == before {
		t.Fatal("collapse is not represented in state", result)
	}
	token := a.UIState().Token
	s.undo = undostack.FromStacks[undoCommand](append(s.undo.Entries(false), undoCommand{Stored: savedUndo{Kind: "favorite", Bookmark: bookmark.Bookmark{Target: "a"}}}), s.undo.Entries(true))
	if a.UIState().Token == token {
		t.Fatal("undo stack change missing from state guard")
	}
}

// Legacy UI-flow fixtures capture their page at the event boundary, just like
// invokeCommand. Formal missing-target and wrong-source tests use commandRequest
// directly and therefore exercise the production admission unchanged.
func (a *App) pageCommandRequest(id, raw string) UICommandRequest {
	req := commandRequest(id, raw)
	var args commandInput
	if json.Unmarshal(req.Arguments, &args) != nil {
		return req
	}
	d, ok := findCommand(id)
	if ok && commandNeedsPage(d, args) && args.Page == "" && a.current() != nil && a.current().current() != nil {
		var fields map[string]json.RawMessage
		if json.Unmarshal(req.Arguments, &fields) == nil {
			if fields == nil {
				fields = map[string]json.RawMessage{}
			}
			fields["page"], _ = json.Marshal(a.current().current().ID())
			req.Arguments, _ = json.Marshal(fields)
		}
	}
	return req
}

func (a *App) pageExportRequest(id string, args cmdexec.Payload) UICommandRequest {
	return a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args)))
}
