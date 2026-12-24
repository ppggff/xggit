package app

import (
	"context"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func TestLogConsolePublicSelectionOwnsExactBodyAndPublishesActualFields(t *testing.T) {
	a := diagnosticCommandFixture(t)
	key := diagnosticKey(a.diagnostic.entries[2])
	token := a.diagnosticConsoleToken()
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.select", `{"target":"`+key+`","projectionToken":"`+token+`"}`))
	if r.Status != "completed" || len(r.Receipts) != 1 || r.Receipts[0].Effects[0].Kind != "log.record.selected" || logConsoleFact.In(r.Receipts[0].Effects[0].After).Detail.Key != key || !logConsoleFact.In(r.Receipts[0].Effects[0].After).Detail.HasOutput || a.diagnostic.detail.Detail == a.diagnostic.entries[2].Detail {
		t.Fatal("selection did not own actual target/snapshot", r.Status, r.Error)
	}
	a.diagnostic.entries[2].Detail.Stdout[0] = '!'
	if a.diagnostic.detail.Detail.Stdout[0] != 'A' {
		t.Fatal("selected detail borrowed mutable output")
	}
	if x := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.wrap", `{"enabled":true,"projectionToken":"`+token+`"}`)); x.Status != "rejected" || a.diagnostic.detailWrap {
		t.Fatal("stale console token changed new detail")
	}
	logConsoleFact.In(r.Receipts[0].Effects[0].After).Detail.Key = "mutate result"
	if x, _ := a.UICommandResult(r.RequestID); logConsoleFact.In(x.Receipts[0].Effects[0].After).Detail.Key != key {
		t.Fatal("result returned shared command metadata")
	}
	if auxiliaryOf(a.commands.executions[r.RequestID]).logConsole != nil {
		t.Fatal("terminal kept detached body authority")
	}
}

func TestLogConsolePublicCloseOwnsReadGenerationsWithoutNewRoot(t *testing.T) {
	for _, id := range []string{"diagnostics.close", "panel.close"} {
		t.Run(id, func(t *testing.T) {
			a := diagnosticCommandFixture(t)
			stopped := 0
			a.diagnostic.job.Seq, a.diagnostic.liveJob.Seq = 7, 9
			for _, j := range []*cmdexec.Slot{&a.diagnostic.job, &a.diagnostic.liveJob} {
				j.Busy = true
				j.Cancel = func() { stopped++ }
			}
			count := len(a.commands.executions)
			args := `{}`
			if id == "panel.close" {
				args = `{"panel":"diagnostics"}`
			}
			r := a.ExecuteUICommand(a.pageCommandRequest(id, args))
			if r.Status != "completed" || a.diagnostic.open || a.diagnostic.detailOpen || stopped != 2 || len(a.commands.executions) != count+1 || len(presentationFacts(r, "log.console.closed")) != 1 || len(presentationFacts(r, "task.cancel.requested")) != 2 {
				t.Fatal("close lost exact cancellation or created a user root", r.Status, r.Error, stopped)
			}
			if a.diagnostic.job.Seq != 8 || a.diagnostic.liveJob.Seq != 10 || a.diagnostic.consoleEpoch != 1 {
				t.Fatal("closed lifetime still accepts original callbacks")
			}
		})
	}
}

func TestLogConsolePreparedIntentRejectsChangedOwnerAndMissingContract(t *testing.T) {
	a := diagnosticCommandFixture(t)
	text := "prepared query"
	v, err := a.resolveDiagnosticConsole("diagnostics.filter", cmdexec.Args{Query: &text})
	if err != nil {
		t.Fatal(err)
	}
	text = "later raw caller mutation"
	if v.logConsole.plan.After.Query != "prepared query" {
		t.Fatal("prepared query borrowed caller")
	}
	e, err := a.newAuxiliaryExecution(cmdexec.Result{RequestID: "owned-log-core", CommandID: "diagnostics.filter"}, v)
	if err != nil {
		t.Fatal(err)
	}
	a.diagnostic.consoleEpoch++
	if err = a.applyAuxiliary(e); err == nil || a.diagnostic.query != "" || len(e.Kernel.Result.Receipts) != 0 {
		t.Fatal("changed console accepted stale intent")
	}
	e.Kernel.Cancel("fixture_done", "done")
	if err = a.applyAuxiliary(&cmdexec.Execution{Result: cmdexec.Result{CommandID: "diagnostics.filter"}}); err == nil {
		t.Fatal("missing log contract accepted")
	}

}

func TestLogConsoleIndependentReadingRestoreDoesNotSubmitAnIntent(t *testing.T) {
	a := diagnosticCommandFixture(t)
	diagnosticExecute(t, a, "select", `{"target":"`+diagnosticKey(a.diagnostic.entries[2])+`"}`)
	diagnosticExecute(t, a, "filter", `{"query":"unsent later read filter","source":"all"}`)
	diagnosticExecute(t, a, "wrap", `{"enabled":true}`)
	reading := a.snapshotLogView()
	b := diagnosticCommandFixture(t)
	before := len(b.commands.executions)
	b.restoreLogView(reading)
	b.resolveDiagnosticDetail()
	if b.diagnostic.query != reading.Query || !b.diagnostic.detailWrap || diagnosticKey(b.diagnostic.detail) != reading.DetailRun+"/2" || len(b.commands.executions) != before || b.diagnostic.job.Busy || b.diagnostic.liveJob.Busy {
		t.Fatal("reading restore lost state or submitted a user intent")
	}
	// A query of the projection must not publish a new command/effect.
	state := b.UIState()
	b.UIState()
	if state.Diagnostics.Token == "" || len(b.commands.executions) != before {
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
	count := len(a.commands.executions)
	if err := a.coordinatePanelClose(e, "diagnostics"); err != nil {
		t.Fatal(err)
	}
	if len(otherKernel.Result.Receipts) != 0 {
		t.Fatal("attached close borrowed another active root")
	}
	if a.diagnostic.open || len(k.Result.Receipts) != 1 || k.Result.Receipts[0].ExecutionID != "original-page-execution" || k.Result.Receipts[0].Effects[0].Kind != "log.console.closed" || len(a.commands.executions) != count {
		t.Fatal("attached close lost original scope or invented another root", a.error)
	}
}

func TestLogConsoleOptionalFenceKeepsArgumentFreeNavigatorCommandsDirect(t *testing.T) {
	for _, id := range []string{"diagnostics.close", "diagnostics.filters.clear", "diagnostics.detail.close"} {
		t.Run(id, func(t *testing.T) {
			a := diagnosticCommandFixture(t)
			a.diagnostic.detailOpen, a.diagnostic.query = true, "clear this condition"
			d, ok := findCommand(id)
			if !ok || commandNeedsForm(d) {
				t.Fatal("optional fence changed argument-free launch", id)
			}
			a.executeNavigator(navCandidate{Kind: "command", Command: id})
			if a.commands.panel.open {
				t.Fatal("argument-free navigation opened a form")
			}
			if id == "diagnostics.close" && a.diagnostic.open || id == "diagnostics.filters.clear" && a.diagnostic.query != "" || id == "diagnostics.detail.close" && a.diagnostic.detailOpen {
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
	s.undo.busy = true
	s.undo.cancel = func() { canceled++ }
	defer func() { s.undo.busy = false; s.undo.cancel = nil }()
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.filter", `{"query":"independent log filter"}`))
	if r.Status != "completed" || a.diagnostic.query != "independent log filter" || canceled != 0 || !s.undo.busy {
		t.Fatal("application log state consumed an unrelated inverse execution", r.Status, r.Error, canceled)
	}
}
