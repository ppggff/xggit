package app

import (
	"context"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"
)

func TestLogConsolePublicSelectionOwnsExactBodyAndPublishesActualFields(t *testing.T) {
	a := diagnosticCommandFixture(t)
	entries := logFixtureEntries()
	showLogs(a, entries...)
	key := diagnostic.Default.Run() + "/2"
	token := a.logs.Token(a.commandRun())
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.select", `{"target":"`+key+`","projectionToken":"`+token+`"}`))
	if r.Status != "completed" || len(r.Receipts) != 1 || r.Receipts[0].Effects[0].Kind != "log.record.selected" || logs.ConsoleFact.In(r.Receipts[0].Effects[0].After).Detail.Key != key || !logs.ConsoleFact.In(r.Receipts[0].Effects[0].After).Detail.HasOutput {
		t.Fatal("selection did not own actual target/snapshot", r.Status, r.Error)
	}
	entries[2].Detail.Stdout[0] = '!'
	if x := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.wrap", `{"enabled":true,"projectionToken":"`+token+`"}`)); x.Status != "rejected" || a.logs.Console().Detail.Wrap {
		t.Fatal("stale console token changed new detail")
	}
	logs.ConsoleFact.In(r.Receipts[0].Effects[0].After).Detail.Key = "mutate result"
	if x, _ := a.UICommandResult(r.RequestID); logs.ConsoleFact.In(x.Receipts[0].Effects[0].After).Detail.Key != key {
		t.Fatal("result returned shared command metadata")
	}
	diagnosticExecute(t, a, "section", `{"section":"stdout"}`)
	if logText(t, a)[0] != 'A' {
		t.Fatal("selected detail borrowed mutable output")
	}
}

func TestLogConsolePublicCloseOwnsReadGenerationsWithoutNewRoot(t *testing.T) {
	for _, id := range []string{"diagnostics.close", "panel.close"} {
		t.Run(id, func(t *testing.T) {
			a := diagnosticCommandFixture(t)
			stopped := 0
			logTask(a).Seq, logFollow(a).Seq = 7, 9
			for _, j := range []*cmdexec.Slot{logTask(a), logFollow(a)} {
				j.Busy = true
				j.Cancel = func() { stopped++ }
			}
			count, session := a.commands.Count(), a.logs.State.Session()
			args := `{}`
			if id == "panel.close" {
				args = `{"panel":"diagnostics"}`
			}
			r := a.ExecuteUICommand(a.pageCommandRequest(id, args))
			if r.Status != "completed" || a.logs.State.Open() || a.logs.State.DetailOpen() || stopped != 2 || a.commands.Count() != count+1 || len(presentationFacts(r, "log.console.closed")) != 1 || len(presentationFacts(r, "task.cancel.requested")) != 2 {
				t.Fatal("close lost exact cancellation or created a user root", r.Status, r.Error, stopped)
			}
			if logTask(a).Seq != 8 || logFollow(a).Seq != 10 || a.logs.State.Session() != session+1 {
				t.Fatal("closed lifetime still accepts original callbacks")
			}
		})
	}
}

func TestLogConsoleIndependentReadingRestoreDoesNotSubmitAnIntent(t *testing.T) {
	a := diagnosticCommandFixture(t)
	diagnosticExecute(t, a, "select", `{"target":"`+diagnostic.Default.Run()+"/2"+`"}`)
	diagnosticExecute(t, a, "filter", `{"query":"unsent later read filter","source":"all"}`)
	diagnosticExecute(t, a, "wrap", `{"enabled":true}`)
	reading := a.logs.Save().Logs
	b := diagnosticCommandFixture(t)
	before := b.commands.Count()
	restoreLogs(b, reading)
	showLogs(b, logFixtureEntries()...)
	if b.logs.State.Query() != reading.Query || !b.logs.Console().Detail.Wrap || b.logs.Console().Detail.Key != reading.DetailRun+"/2" || b.commands.Count() != before || logTask(b).Busy || logFollow(b).Busy {
		t.Fatal("reading restore lost state or submitted a user intent")
	}
	// A query of the projection must not publish a new command/effect.
	state := b.UIState()
	b.UIState()
	if state.Diagnostics.Token == "" || b.commands.Count() != before {
		t.Fatal("query executed console work")
	}
}

func TestLogConsoleAttachedClosePublishesUnderOriginalPageExecution(t *testing.T) {
	a := diagnosticCommandFixture(t)
	s := a.current()
	g := a.historyOwnerGuard(s, s.current())
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: "original-page-execution", CommandID: "page.refresh", Guard: g, Target: cmdkernel.Target{Owner: g.Owner}})
	if err != nil {
		t.Fatal(err)
	}
	// Exercise an explicitly delegated close. The actual page.refresh route
	// does not receive a permanent right to close unrelated windows.
	permitted := feature.EffectPlan{}.Companion("diagnostics", "log.console.closed", "task.cancel.requested").Result(k.Result.CommandID, cmdkernel.ResultContract{})
	k.EffectContract = &permitted
	e := &cmdexec.Execution{Kernel: k, Result: cmdexec.Result{RequestID: "original-page-execution", CommandID: "page.refresh"}}
	otherKernel, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: "unrelated", CommandID: "other"})
	if err != nil {
		t.Fatal(err)
	}
	a.commands.active = &cmdexec.Execution{Kernel: otherKernel, Result: cmdexec.Result{RequestID: "unrelated", CommandID: "other"}}
	defer func() {
		a.commands.active = nil
		k.Cancel("fixture_done", "done")
		otherKernel.Cancel("fixture_done", "done")
	}()
	count := a.commands.Count()
	if err := a.coordinatePanelClose(e, "diagnostics"); err != nil {
		t.Fatal(err)
	}
	if len(otherKernel.Result.Receipts) != 0 {
		t.Fatal("attached close borrowed another active root")
	}
	if a.logs.State.Open() || len(k.Result.Receipts) != 1 || k.Result.Receipts[0].Source != "diagnostics" || k.Result.Receipts[0].ExecutionID != "original-page-execution" || k.Result.Receipts[0].Effects[0].Kind != "log.console.closed" || a.commands.Count() != count {
		t.Fatal("attached close lost original scope or invented another root", a.error)
	}
}

func TestLogConsoleOptionalFenceKeepsArgumentFreeNavigatorCommandsDirect(t *testing.T) {
	for _, id := range []string{"diagnostics.close", "diagnostics.filters.clear", "diagnostics.detail.close"} {
		t.Run(id, func(t *testing.T) {
			a := diagnosticCommandFixture(t)
			setLogs(a, func(v *logs.Saved) { v.Logs.DetailOpen, v.Logs.Query = true, "clear this condition" })
			d, ok := findCommand(id)
			if !ok || commandNeedsForm(d) {
				t.Fatal("optional fence changed argument-free launch", id)
			}
			a.executeNavigator(navCandidate{Kind: "command", Command: id})
			if a.commandPanel.Open() {
				t.Fatal("argument-free navigation opened a form")
			}
			if id == "diagnostics.close" && a.logs.State.Open() || id == "diagnostics.filters.clear" && a.logs.State.Query() != "" || id == "diagnostics.detail.close" && a.logs.State.DetailOpen() {
				t.Fatal("navigation did not execute actual log intention", id, a.error)
			}
			records := a.actions.Snapshot()
			if len(records) == 0 || records[len(records)-1].Command.ID != id {
				t.Fatal("navigation did not share stable command identity")
			}
		})
	}
	for _, id := range []string{"diagnostics.select", "diagnostics.follow", "diagnostics.wrap"} {
		d, _ := findCommand(id)
		if !commandNeedsForm(d) {
			t.Fatal("required semantic arguments skipped form", id)
		}
	}
}

func TestLogConsoleApplicationIntentDoesNotConsumeRepositoryUndo(t *testing.T) {
	a := diagnosticCommandFixture(t)
	s := a.current()
	canceled := 0
	s.undoRun.progress = s.undoRun.progress.Begin()
	s.undoRun.cancel = func() { canceled++ }
	defer func() { s.undoRun.progress = s.undoRun.progress.Moved(); s.undoRun.cancel = nil }()
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.filter", `{"query":"independent log filter"}`))
	if r.Status != "completed" || a.logs.State.Query() != "independent log filter" || canceled != 0 || !s.undoRun.progress.Busy() {
		t.Fatal("application log state consumed an unrelated inverse execution", r.Status, r.Error, canceled)
	}
}
