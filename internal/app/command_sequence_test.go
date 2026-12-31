package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/sequence"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commanddefs"
	"xggit/internal/commandschema"
	"xggit/internal/feature"

	"github.com/egoist/mygo/ui"
)

func saveSequence(t *testing.T, a *App, source string) string {
	t.Helper()
	ensureUndoStorage(t, a)
	d := createDefinition(t, a, "preset")
	setDefinitionSource(t, a, d.ID, source)
	if _, issues := a.checkDefinitionDraft(a.commandBook.Draft(d.ID)); len(issues) > 0 {
		t.Fatal("invalid sequence fixture", issues)
	}
	auxiliaryRun(t, a, "commands.definition.save", formExample{Target: d.ID})
	return d.ID
}
func sequenceView(t *testing.T, result cmdexec.Result) UISequenceRun {
	t.Helper()
	v, ok := result.Data.(UISequenceRun)
	if !ok {
		t.Fatalf("not sequence data: %#v", result)
	}
	return v
}
func drainSequence(t *testing.T, a *App, q chan func(), result cmdexec.Result) cmdexec.Result {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for result.Status == "accepted" {
		select {
		case fn := <-q:
			fn()
		case <-deadline:
			t.Fatal("sequence timeout", result)
		}
		result, _ = a.UICommandResult(result.RequestID)
	}
	return result
}
func TestSequencePureQueriesNestedInputsAndIndependentIdentity(t *testing.T) {
	a, _, _ := definitionFixture(t)
	child := saveSequence(t, a, `{"name":"query","parameters":[{"name":"id","type":"string","required":true}],"steps":[{"command":"ui.result","bindings":[{"argument":"requestId","source":"input","input":"id"}]}]}`)
	root := saveSequence(t, a, fmt.Sprintf(`{"name":"nested","steps":[{"id":"first","command":"ui.state"},{"command":%q,"bindings":[{"argument":"id","source":"step","step":"first","field":"requestId"}]}]}`, child))
	result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`))
	view := sequenceView(t, result)
	if result.Status != "completed" || view.Completed != 2 || view.Total != 2 || view.HasEffects || len(view.Steps) != 3 || view.Definitions[child] != 1 {
		t.Fatal("query sequence did not complete", result)
	}
	for _, step := range view.Steps {
		got, ok := a.UICommandResult(step.RequestID)
		if !ok || got.ParentRequestID != step.ParentID || got.RootRequestID != result.RequestID || got.StepID != step.StepID {
			t.Fatal("child identity not independently queryable", step, got)
		}
	}
	records := a.actions.Snapshot()
	found := 0
	for _, record := range records {
		if record.Command != nil && record.Command.RootRequestID == result.RequestID {
			found++
			if record.Command.ID == child && record.Command.ParentRequestID != result.RequestID {
				t.Fatal("nested action lost parent")
			}
		}
	}
	if found != 2 {
		t.Fatal("query children overwrote parent operation", found)
	}
	view.Definitions[child] = 999
	view.Steps[0].Outputs["requestId"] = "changed"
	got, _ := a.sequenceResult(result.RequestID)
	if got.Definitions[child] != 1 || got.Steps[0].Outputs["requestId"] == "changed" {
		t.Fatal("sequence query aliases state")
	}
}
func TestSequenceWaitsForAsyncReadsAndUsesFrozenDefinition(t *testing.T) {
	a, p, _ := definitionFixture(t)
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	child := saveSequence(t, a, `{"name":"child","steps":[{"command":"history.search","arguments":{"query":"First","kind":"message"}}]}`)
	root := saveSequence(t, a, fmt.Sprintf(`{"name":"async","steps":[{"command":"history.search","arguments":{"query":"Second","kind":"message"}},{"command":%q}]}`, child))
	result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`))
	if result.Status != "accepted" || len(sequenceView(t, result).Steps) != 1 {
		t.Fatal("second step started before read completion", result)
	}
	auxiliaryRun(t, a, "commands.definition.edit", formExample{Target: child, Mode: "edit"})
	setDefinitionSource(t, a, child, `{"name":"child new","steps":[{"command":"history.search","arguments":{"query":"Second","kind":"message"}}]}`)
	auxiliaryRun(t, a, "commands.definition.save", formExample{Target: child})
	result = drainSequence(t, a, q, result)
	view := sequenceView(t, result)
	if result.Status != "completed" || p.timeline.Query().Text != "First" || view.Definitions[child] != 1 || a.commandBook.Entry(child).Record.Revision != 2 || p.primaryJob.Busy || p.detailJob.Busy || p.fileJob.Busy {
		t.Fatal("definition drift or early task barrier", result, p.timeline.Query().Text)
	}
	run := sequenceOf(a.commands.Execution(result.RequestID))
	late := cmdkernel.Effect{Kind: "page.activated", After: cmdkernel.Target{Owner: a.historyOwner(a.current(), p)}}
	a.captureSequenceContext(run, cmdkernel.Receipt{Effects: []cmdkernel.Effect{late}}, result)
	if !run.driver.Released() || run.barriers != nil || run.active != nil || run.sources != nil || run.pages != nil || run.owner != nil || run.page != nil || run.groupOwner != nil || run.inverse != nil {
		t.Fatal("terminal run retained plan/binding/page references")
	}
}
func TestSequenceFailuresAndNestedPartialBelongToActualFrames(t *testing.T) {
	for _, inside := range []bool{false, true} {
		a, _, _ := definitionFixture(t)
		steps := `{"command":"file.select","arguments":{"path":"missing.txt"}}`
		if inside {
			steps = `{"command":"editor.configure","arguments":{"scope":"defaults","columns":"1"}},` + steps
		}
		child := saveSequence(t, a, `{"name":"child","steps":[`+steps+`]}`)
		rootSteps := fmt.Sprintf(`{"command":%q}`, child)
		if !inside {
			rootSteps = `{"command":"editor.configure","arguments":{"scope":"defaults","columns":"1"}},` + rootSteps
		}
		root := saveSequence(t, a, `{"name":"partial","steps":[`+rootSteps+`,{"command":"ui.state"}]}`)
		result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`))
		view := sequenceView(t, result)
		if result.Status != "partial" || view.Cause != "failed" || !view.HasEffects || a.prefs.Layout != 1 {
			t.Fatal("partial lost applied preferences", result)
		}
		var nested UISequenceStep
		for _, step := range view.Steps {
			if step.CommandID == child {
				nested = step
			}
		}
		want := "failed"
		if inside {
			want = "partial"
		}
		if nested.Status != want || nested.Effect != inside {
			t.Fatal("nested result borrowed effects from ancestor", inside, nested)
		}
		for _, step := range view.Steps {
			if step.CommandID == "ui.state" {
				t.Fatal("continued past failure")
			}
		}
	}
	a, _, _ := definitionFixture(t)
	root := saveSequence(t, a, `{"name":"first fails","steps":[{"command":"file.select","arguments":{"path":"missing.txt"}},{"command":"ui.state"}]}`)
	if result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`)); result.Status != "failed" || sequenceView(t, result).HasEffects {
		t.Fatal("failure without child effect invented partial", result)
	}
}
func TestSequenceCancelStopsOwnedReadAndNeverRunsFollowingStep(t *testing.T) {
	a, p, _ := definitionFixture(t)
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	root := saveSequence(t, a, `{"name":"cancel","steps":[{"command":"history.search","arguments":{"query":"First","kind":"message"}},{"command":"editor.configure","arguments":{"scope":"defaults","columns":"1"}}]}`)
	result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`))
	if result.Status != "accepted" {
		t.Fatal(result)
	}
	auxiliaryRun(t, a, "commands.sequence.cancel", formExample{Target: result.RequestID})
	final, _ := a.UICommandResult(result.RequestID)
	view := sequenceView(t, final)
	if view.HasEffects && final.CommittedToken == nil {
		t.Fatal("cancel lost actual child committed token")
	}
	if final.Status != "partial" && final.Status != "canceled" || view.Cause != "canceled" || p.primaryJob.Busy || len(view.Steps) != 1 || a.prefs.Layout == 1 {
		t.Fatal("cancel continued or failed to stop owned work", final)
	}
	for i := 0; i < 8; i++ {
		select {
		case fn := <-q:
			fn()
		case <-time.After(5 * time.Millisecond):
		}
	}
	again, _ := a.UICommandResult(result.RequestID)
	if !reflect.DeepEqual(final.Status, again.Status) || len(sequenceView(t, again).Steps) != 1 {
		t.Fatal("late callback restarted canceled sequence")
	}
}
func TestSequenceNewPageOutputAndImplicitContext(t *testing.T) {
	a, p, _ := definitionFixture(t)
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	root := saveSequence(t, a, `{"name":"new page","steps":[{"id":"opened","command":"file.history","arguments":{"path":"README.md"}},{"command":"history.search","arguments":{"query":"First","kind":"message"}}]}`)
	result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`))
	if !sequenceView(t, result).HasEffects || !a.snapshotSequences()[0].HasEffects {
		t.Fatal("published page creation not reflected before read completion")
	}
	result = drainSequence(t, a, q, result)
	view := sequenceView(t, result)
	if result.Status != "completed" || a.current().current() == p || a.current().current().timeline.Query().Text != "First" || view.Steps[0].Outputs["page"] != a.current().current().ID() {
		t.Fatal("new page did not become the sequence context", result)
	}
}

func TestSequenceNavigationHandsOffOnlyItsDestination(t *testing.T) {
	a, home, _ := definitionFixture(t)
	q := fileSelectionQueue(a)
	wait := func(r cmdexec.Result) cmdexec.Result { return waitReadLifecycle(t, a, q, r) }
	s := a.current()
	open := saveSequence(t, a, `{"name":"open and filter","steps":[
		{"command":"file.history","arguments":{"path":"README.md"}},
		{"command":"files.filter","arguments":{"query":"chosen"}}]}`)
	var file *page
	for i := range 2 {
		if i > 0 {
			readRun(t, a, wait, "files.filter", filesExample{Query: cmdexec.Text("")})
			readRun(t, a, wait, "page.activate", cmdexec.Address{Page: home.ID()})
		}
		r := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(open, `{}`)))
		if i == 0 {
			file = s.current()
		}
		steps := sequenceView(t, r).Steps
		if r.Status != "completed" || len(steps) != 2 || file == home || s.current() != file || steps[0].Outputs["page"] != file.ID() || steps[1].Outputs["page"] != file.ID() || home.files.Options().Filter() != "" || file.files.Options().Filter() != "chosen" {
			t.Fatalf("run %d did not continue on the file tab: %v", i+1, steps)
		}
	}
	// A single invocation traverses both directions. Updating the other
	// tab explicitly must not make it the next implicit target.
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"trail","steps":[
		{"command":"navigation.back"},
		{"command":"files.filter","arguments":{"query":"home"}},
		{"command":"navigation.forward"},
		{"command":"files.filter","arguments":{"page":%q,"query":"other"}},
		{"command":"files.filter","arguments":{"query":"file"}}]}`, home.ID()))
	result := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)))
	v := sequenceView(t, result)
	if result.Status != "completed" || len(v.Steps) != 5 || s.current() != file || home.files.Options().Filter() != "other" || file.files.Options().Filter() != "file" {
		t.Fatal("navigation or background update retargeted the sequence", v)
	}
	for i, want := range []*page{home, home, file, home, file} {
		if v.Steps[i].Outputs["page"] != want.ID() {
			t.Fatalf("step %d on wrong page: %v", i, v.Steps[i].Outputs)
		}
	}
}

func TestSequencePublicationRejectsStaleOwnersAndReplacements(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	g := a.historyOwnerGuard(s, p)
	next := newPage(p.repo, "new", "history")
	s.pages.Append(next)
	address := a.historyOwnerGuard(s, next).Owner
	run := &commandSequenceRun{driver: &sequence.Driver{}, owner: s, page: p, sources: map[*session]*sequenceSource{s: {epoch: g.SourceEpoch, page: p}}, pages: map[*page]uint64{p: g.PageIncarnation}}
	capture := func(to cmdkernel.Owner, kind string) {
		t.Helper()
		target := cmdkernel.Target{Owner: g.Owner}
		feature.LifecycleFact.Set(&target, &feature.LifecycleSummary{Repository: to.RepoIdentity, SourceID: to.SourceID, PageID: to.PageID, Worktree: to.Worktree})
		a.captureSequenceContext(run, cmdkernel.Receipt{Effects: []cmdkernel.Effect{{Kind: kind, After: target}}}, cmdexec.Result{})
	}
	assertLost := func() {
		t.Helper()
		if run.owner != nil || run.page != nil {
			t.Fatal("unavailable destination fell back to the previous page")
		}
	}
	other := address
	other.SourceID = "missing"
	capture(other, "page.activated")
	assertLost()
	def, _ := findCommand("files.filter")
	repo, _ := json.Marshal(a.repositoryCommandKey(s))
	if _, _, err := a.sequenceLeafOwner(run, def, map[string]json.RawMessage{}); err == nil {
		t.Fatal("missing handoff let an implicit command use the foreground")
	}
	if owner, explicit, err := a.sequenceLeafOwner(run, def, map[string]json.RawMessage{"repository": repo}); err != nil || owner != s || explicit != p {
		t.Fatal("explicit repository lost its own captured page", err)
	}
	run.sources[s].epoch++
	capture(address, "page.created")
	assertLost()
	run.sources[s].epoch = g.SourceEpoch
	run.pages[next] = next.commandInstance + 1
	capture(address, "page.activated")
	assertLost()
	delete(run.pages, next)
	capture(address, "page.created")
	capture(g.Owner, "page.body.ready")
	if run.owner != s || run.page != next || run.pages[next] != next.commandInstance {
		t.Fatal("content displaced the actual destination")
	}
	origins := map[string]sequence.Origin{"page": {Owner: address, Instance: next.commandInstance, Field: commandschema.Page}}
	if err := a.checkStepSources(run, def, nil, origins, s, next); err != nil {
		t.Fatal(err)
	}
	if err := a.checkStepSources(run, def, nil, origins, s, p); err == nil {
		t.Fatal("page binding followed another page")
	}
	repoSource := map[string]sequence.Origin{"repository": {Owner: address, Field: commandschema.Repository}}
	if err := a.checkStepSources(run, def, nil, repoSource, s, p); err != nil {
		t.Fatal(err)
	}
	run.sources[s].epoch++
	if err := a.checkStepSources(run, def, nil, repoSource, s, p); err == nil {
		t.Fatal("repository binding followed a replacement source")
	}
	run.sources[s].epoch--
	clipboard, _ := findCommand("clipboard.copy")
	hash := map[string]sequence.Origin{"target": {Owner: address, Instance: next.commandInstance, Field: commandschema.Commit}}
	if err := a.checkStepSources(run, clipboard, map[string]json.RawMessage{"kind": json.RawMessage(`"operation"`)}, hash, s, p); err == nil {
		t.Fatal("runtime selector changed the meaning of target")
	}
	if err := a.checkStepSources(run, clipboard, map[string]json.RawMessage{"kind": json.RawMessage(`"hash"`)}, hash, &session{}, p); err == nil {
		t.Fatal("cross-repository commit was accepted")
	}
	replacement := newPage(p.repo, "replacement", "history")
	replacement.installPageState(replacement.WithID(next.ID()))
	s.pages.Replace(s.pages.IndexOf(next), replacement)
	capture(address, "page.body.ready")
	for _, args := range []map[string]json.RawMessage{{}, {"page": json.RawMessage(fmt.Sprintf("%q", next.ID()))}} {
		if _, _, err := a.sequenceLeafOwner(run, def, args); err == nil {
			t.Fatal("same ID authorized a new page instance", args)
		}
	}
	// The new page is now known in its own right. The old explicit binding
	// must still refer to the previous incarnation, even through a child.
	capture(address, "page.activated")
	if run.page != replacement || run.pages[replacement] == 0 {
		t.Fatal("replacement was not independently authorized")
	}
	if err := a.checkStepSources(run, def, nil, origins, s, replacement); err == nil {
		t.Fatal("explicit binding crossed a close/reopen")
	}
}
func TestSequenceRestoreRetainsInterruptedRunsWithFullHistoryAndInputForms(t *testing.T) {
	a, _, _ := definitionFixture(t)
	root := saveSequence(t, a, `{"name":"params","parameters":[{"name":"kind","type":"string"}],"steps":[{"command":"ui.state"}]}`)
	auxiliaryRun(t, a, "commands.open", formExample{Target: root, Fields: []cmdexec.FormField{{Name: "kind", Value: "作者"}}})
	for i := 0; i < 10; i++ {
		if result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`)); result.Status != "completed" {
			t.Fatal(result)
		}
	}
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	active := saveSequence(t, a, `{"name":"active","steps":[{"command":"history.search","arguments":{"query":"First"}},{"command":"ui.state"}]}`)
	run := a.ExecuteUICommand(a.pageCommandRequest(active, `{}`))
	if run.Status != "accepted" {
		t.Fatal(run)
	}
	saved := a.snapshotSequences()
	b := &App{prefs: defaults()}
	b.restoreSequences(saved)
	view, ok := b.sequenceResult(run.RequestID)
	if !ok || view.Status != "interrupted" || !view.Historical || b.commands.Count() != 0 || len(b.sequences.live) != 0 {
		t.Fatal("live run lost or replayed at recovery", b.sequenceState())
	}
	panel := a.snapshotCommandPanel()
	b.commandBook.Book = b.commandBook.WithCatalog(a.commandBook.Book)
	b.restoreCommandPanel(panel)
	if b.commandPanel.ID() != root || b.commandPanel.Value("kind") != "作者" || len(b.sequences.live) != 0 {
		t.Fatal("user form lost, normalized or auto-executed", b.commandPanel.ID(), b.commandPanel.Values())
	}
	a.stopSequence(a.sequences.live[run.RequestID], "canceled", nil)
}
func TestSequenceUserFormAndRunButtonUseSameDispatcher(t *testing.T) {
	a, _, _ := definitionFixture(t)
	root := saveSequence(t, a, `{"name":"run me","steps":[{"command":"ui.state"},{"command":"ui.commands"}]}`)
	tt := ui.NewTester(a.commandLibraryView, 1000, 700)
	if err := tt.Click("运行已保存定义"); err != nil {
		t.Fatal(err)
	}
	if !a.commandPanel.Open() || a.commandPanel.ID() != root {
		t.Fatal("run button did not open user form")
	}
	tt = ui.NewTester(a.commandPanelView, 1000, 700)
	if err := tt.Click("执行命令"); err != nil {
		t.Fatal(err)
	}
	if a.commandPanel.result.Status != "completed" || a.commandPanel.result.CommandID != root {
		t.Fatal("user form did not dispatch sequence", a.commandPanel.result)
	}
}
func TestSequenceRejectsUnsupportedAndInvalidInputWithoutAdmission(t *testing.T) {
	a, _, _ := definitionFixture(t)
	root := saveSequence(t, a, `{"name":"unsupported","steps":[{"command":"app.restart"}]}`)
	before := a.commands.Len()
	result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`))
	if result.Status != "rejected" || a.commands.Len() != before || !strings.Contains(result.Error.Message, "组合") {
		t.Fatal("unsupported environment command admitted", result)
	}
	root = saveSequence(t, a, `{"name":"input","parameters":[{"name":"names","type":"string[]","required":true}],"steps":[{"command":"ui.state"}]}`)
	for _, raw := range []string{`{}`, `{"names":[null]}`, `{"names":[],"other":1}`, `{"names":[],"names":[]}`} {
		before = a.commands.Len()
		result = a.ExecuteUICommand(a.pageCommandRequest(root, raw))
		if result.Status != "rejected" || a.commands.Len() != before {
			t.Fatal("invalid input admitted", raw, result)
		}
	}
}

func TestSequenceReusedReadWaitsAndCancelDoesNotStopProducer(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		a, p, q := historyReadFixture(t)
		store, err := commanddefs.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(store.Close)
		a.commandBook.store = store
		rows, key := store.Snapshot()
		a.commandBook.Book = a.commandBook.Load(rows, key, commandSchemas())
		oid := p.timeline.ID(1)
		root := saveSequence(t, a, fmt.Sprintf(`{"name":"reused","steps":[{"command":"history.select","arguments":{"mode":"replace","commits":[%q]}},{"command":"editor.configure","arguments":{"scope":"defaults","columns":"1"}}]}`, oid))
		auxiliaryRun(t, a, "panel.close", panelExample{Panel: "command-library"})
		producer := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{oid}})
		seq := p.detailJob.Seq
		result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`))
		if result.Status != "accepted" || p.detailJob.Seq != seq || a.prefs.Layout == 1 {
			t.Fatal("sequence did not wait for reused producer", result)
		}
		view := sequenceView(t, result)
		child, _ := a.UICommandResult(view.Steps[0].RequestID)
		if len(child.Tasks) != 1 || child.Tasks[0].ReusedExecutionID != producer.RequestID {
			t.Fatal("reused dependency not exposed", child)
		}
		if cancel {
			auxiliaryRun(t, a, "commands.sequence.cancel", formExample{Target: result.RequestID})
			pstate, _ := a.UICommandResult(producer.RequestID)
			if pstate.Status != "accepted" || !p.detailJob.Busy {
				t.Fatal("sequence cancellation stopped shared producer", pstate)
			}
			finished := finishHistorySelection(t, a, q, producer)
			if finished.Status != "completed" || a.prefs.Layout == 1 {
				t.Fatal("producer did not finish independently", finished)
			}
		} else {
			result = drainSequence(t, a, q, result)
			if result.Status != "completed" || a.prefs.Layout != 1 || p.detailJob.Busy || p.fileJob.Busy {
				t.Fatal("reuse barrier skipped continuation", result)
			}
		}
	}
}

func TestSequenceLaterReadsRetainCapturedGitExecutor(t *testing.T) {
	a, p, _ := definitionFixture(t)
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	root := saveSequence(t, a, `{"name":"binding","steps":[{"command":"history.search","arguments":{"query":"First","kind":"message"}},{"command":"history.search","arguments":{"query":"Second","kind":"message"}}]}`)
	result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`))
	if result.Status != "accepted" {
		t.Fatal(result)
	}
	a.prefs.GitExecutable = "/missing/git-after-admission"
	result = drainSequence(t, a, q, result)
	if result.Status != "completed" || p.timeline.Query().Text != "Second" {
		t.Fatal("later step used live changed Git configuration", result)
	}
	for _, step := range sequenceView(t, result).Steps {
		if child := a.commands.Execution(step.RequestID); child != nil && child.Kernel.OnReceipt != nil {
			t.Fatal("terminal child retained sequence observer")
		}
	}
}

func TestSequenceJournalBudgetAndOperationRecordingRemainIndependent(t *testing.T) {
	a, _, _ := definitionFixture(t)
	root := saveSequence(t, a, `{"name":"no record","steps":[{"command":"ui.state"},{"command":"ui.commands"}]}`)
	a.actions.SetEnabled(false)
	result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`))
	view := sequenceView(t, result)
	if result.Status != "completed" || result.ActionID != "" || view.Completed != 2 {
		t.Fatal("recording flag controlled execution", result)
	}
	large := view
	large.Steps = nil
	for i := 0; i < 256; i++ {
		large.Steps = append(large.Steps, UISequenceStep{StepID: "s", CommandID: "ui.state", Status: "completed", Outputs: map[string]string{"path": strings.Repeat("x", 4096)}})
	}
	saved := sequence.SavedRun(large)
	if !saved.DetailsOmitted || len(saved.Steps) != 256 || !sequence.ValidRun(saved) {
		t.Fatal("journal budget lost identities or retained oversized details")
	}
	if len(large.Steps[0].Outputs["path"]) != 4096 {
		t.Fatal("journal compaction mutated live result")
	}
}

func TestSequenceExplicitNewPageBindingAndTerminalCancelAreStable(t *testing.T) {
	a, p, _ := definitionFixture(t)
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	root := saveSequence(t, a, `{"name":"bound page","steps":[{"id":"opened","command":"file.history","arguments":{"path":"README.md"}},{"command":"layout.detail","arguments":{"expanded":true},"bindings":[{"argument":"page","source":"step","step":"opened","field":"page"}]}]}`)
	result := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(root, `{}`)))
	if result.Status != "completed" || a.current().current() == p || !a.current().current().info.Focused() || result.CommittedToken == nil {
		t.Fatal("page output did not target admitted destination", result)
	}
	before := a.sequenceState()
	auxiliaryRun(t, a, "commands.sequence.cancel", formExample{Target: result.RequestID})
	if !reflect.DeepEqual(before, a.sequenceState()) {
		t.Fatal("terminal cancel altered history")
	}
}

func TestSequenceRawInputsDoNotGrowWithHTMLCharacters(t *testing.T) {
	s := definitionStep{ID: "s", Arguments: []byte(`{}`), Bindings: []definitionBinding{{Argument: "query", Source: "input", Input: "query"}}}
	value := `"` + strings.Repeat("<", 4000) + `"`
	inputs := map[string]json.RawMessage{"query": json.RawMessage(value)}
	raw, err := sequence.Arguments(inputs, nil, s)
	if err != nil || len(raw) > 16<<10 || strings.Contains(string(raw), `\u003c`) {
		t.Fatal("unnecessary escaping exceeded transport budget", len(raw), err)
	}
}

func TestSequenceDeepSharedDefinitionsRetainWholeSummary(t *testing.T) {
	a, _, _ := definitionFixture(t)
	child := saveSequence(t, a, `{"name":"leaf","steps":[{"command":"ui.commands"},{"command":"ui.commands"}]}`)
	for i := 0; i < 6; i++ {
		child = saveSequence(t, a, fmt.Sprintf(`{"name":"level","steps":[{"command":%q}]}`, child))
	}
	steps := []string{}
	for i := 0; i < 32; i++ {
		steps = append(steps, fmt.Sprintf(`{"command":%q}`, child))
	}
	root := saveSequence(t, a, `{"name":"shared","steps":[`+strings.Join(steps, ",")+`]}`)
	a.actions.SetEnabled(false)
	result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`))
	view := sequenceView(t, result)
	if result.Status != "completed" || len(view.Steps) != 288 || view.Completed != 64 {
		t.Fatal("shared nested sequence exceeded wrong budget", result.Status, len(view.Steps), view.Completed)
	}
	b := &App{prefs: defaults()}
	b.restoreSequences(a.snapshotSequences())
	restored, ok := b.sequenceResult(result.RequestID)
	if !ok || len(restored.Steps) != 288 || !restored.Historical {
		t.Fatal("valid large execution summary was discarded on recovery")
	}
}

func TestSequenceNestedTerminalDataDoesNotChangeWithParent(t *testing.T) {
	a, _, _ := definitionFixture(t)
	q := make(chan func(), 100)
	a.uiPost = func(fn func()) { q <- fn }
	child := saveSequence(t, a, `{"name":"child","steps":[{"command":"ui.state"},{"command":"ui.commands"}]}`)
	root := saveSequence(t, a, fmt.Sprintf(`{"name":"parent","steps":[{"command":%q},{"command":"history.search","arguments":{"query":"First"}}]}`, child))
	result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`))
	view := sequenceView(t, result)
	nested, _ := a.UICommandResult(view.Steps[0].RequestID)
	data := sequenceView(t, nested)
	if nested.Status != "completed" || data.Status != "completed" || data.DefinitionID != child || len(data.Steps) != 2 {
		t.Fatal("nested data used parent progress", nested)
	}
	result = drainSequence(t, a, q, result)
	after, _ := a.UICommandResult(nested.RequestID)
	if result.Status != "completed" || !reflect.DeepEqual(data, sequenceView(t, after)) {
		t.Fatal("terminal nested result changed with parent")
	}
}

func TestSequenceNestedCanceledAndInterruptedCausesStayFrozen(t *testing.T) {
	for _, cause := range []string{"canceled", "interrupted"} {
		a, _, _ := definitionFixture(t)
		q := make(chan func(), 100)
		a.uiPost = func(fn func()) { q <- fn }
		child := saveSequence(t, a, `{"name":"waiting child","steps":[{"command":"layout.detail","arguments":{"expanded":true}},{"command":"history.search","arguments":{"query":"First"}},{"command":"ui.state"}]}`)
		root := saveSequence(t, a, fmt.Sprintf(`{"name":"outer","steps":[{"command":%q},{"command":"ui.commands"}]}`, child))
		result := a.ExecuteUICommand(a.pageCommandRequest(root, `{}`))
		view := sequenceView(t, result)
		if result.Status != "accepted" {
			t.Fatal(result)
		}
		id := view.Steps[0].RequestID
		if cause == "canceled" {
			auxiliaryRun(t, a, "commands.sequence.cancel", formExample{Target: result.RequestID})
		} else {
			a.cancelUICommands()
		}
		nested, _ := a.UICommandResult(id)
		data := sequenceView(t, nested)
		if data.Cause != cause || !data.HasEffects || nested.CommittedToken == nil {
			t.Fatal("nested terminal cause or actual effect was lost", cause, nested)
		}
	}
}

func TestSequenceLateFrameCannotFinishAnotherRequest(t *testing.T) {
	r := &commandSequenceRun{}
	h := sequenceBridge{r: r}
	stale := sequence.FrameResult{RequestID: "old"}
	h.CloseFrame(stale)
	e := &cmdexec.Execution{Result: cmdexec.Result{RequestID: "new"}}
	r.barriers = []sequenceBarrier{{execution: e}}
	h.CloseFrame(stale)
	if len(r.barriers) != 1 || r.barriers[0].execution != e || e.Result.Data != nil {
		t.Fatal("stale terminal callback adopted the current frame")
	}
}
