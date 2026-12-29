package app

import (
	"encoding/json"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/palette"
	"xggit/internal/operation"
)

func outputCommandFixture(t *testing.T) *App {
	a, _, _ := operationFixture(t)
	a.setCommandPanelResult(cmdexec.Result{CommandID: "fixture", Status: "completed", Data: strings.Repeat("complete payload\n", palette.PreviewBytes)})
	return a
}

func TestCommandOutputPublishesActualPresentationAndRejectsStaleResult(t *testing.T) {
	a := outputCommandFixture(t)
	p := &a.commandPanel
	reading := palette.ReadingValue(p.Reading())
	reading.FindOpen, reading.Find = true, "payload"
	reading.CaseSensitive = true
	p.State = p.WithReading(&reading)
	complete, token := p.JSON(), a.UIState().CommandOutput.ProjectionToken
	undoCanceled := 0
	a.current().undoRun.cancel = func() { undoCanceled++ }
	r := a.invokeCommand("commands.output", "test", formExample{Expanded: cmdexec.Bool(true), ProjectionToken: token})
	facts := presentationFacts(r, "command.output.applied")
	if r.Status != "completed" || len(facts) != 1 || r.Target == nil || feature.PanelFact.In(*r.Target).Panel != "command-output" || !feature.PanelFact.In(facts[0].After).OutputExpanded || feature.PanelFact.In(facts[0].After).OutputBytes != p.output.index.Len() || p.output.index.Len() <= palette.PreviewBytes || p.JSON() != complete || undoCanceled != 0 {
		t.Fatal("missing actual output effect or replaced full result", r)
	}
	if now := palette.ReadingValue(p.Reading()); !now.FindOpen || now.Find != "payload" || !now.CaseSensitive {
		t.Fatal("expansion discarded current reading draft")
	}
	if r := a.invokeCommand("commands.output", "test", formExample{Expanded: cmdexec.Bool(false), ProjectionToken: token}); r.Status != "rejected" || len(r.Receipts) != 0 || !p.Expanded() {
		t.Fatal("stale output mount changed current presentation", r)
	}
	if r := a.invokeCommand("commands.output", "test", formExample{Expanded: cmdexec.Bool(true)}); r.Status != "completed" || len(r.Receipts) != 0 {
		t.Fatal("no-op fabricated output publication", r)
	}
	feature.PanelFact.In(facts[0].After).OutputBytes = 1
	again, _ := a.UICommandResult(r.RequestID)
	if feature.PanelFact.In(presentationFacts(again, "command.output.applied")[0].After).OutputBytes == 1 {
		t.Fatal("output facts shared mutable state")
	}
}

func TestCommandOutputPreparedPublicationRejectsReplacementAndCancel(t *testing.T) {
	for _, scenario := range []string{"result", "reading", "cancel", "closing"} {
		a := outputCommandFixture(t)
		v, err := prepareWindowCommand(a, "commands.output", formUpdateExample{Expanded: cmdexec.Bool(true)})
		if err != nil {
			t.Fatal(err)
		}
		e, err := v.start(cmdexec.Result{RequestID: operation.Token(), CommandID: "commands.output"})
		if err != nil {
			t.Fatal(err)
		}
		a.commands.active = e
		switch scenario {
		case "result":
			a.setCommandPanelResult(cmdexec.Result{Data: strings.Repeat("replacement", palette.PreviewBytes)})
		case "reading":
			r := palette.ReadingValue(a.commandPanel.Reading())
			r.FindOpen, r.Find = true, "later input"
			a.commandPanel.State = a.commandPanel.WithReading(&r)
		case "cancel":
			e.Kernel.Cancel("canceled", "test")
		case "closing":
			a.closing = true
		}
		if err := a.applyAuxiliary(e); err == nil || len(e.Kernel.Snapshot().Receipts) != 0 || a.commandPanel.Expanded() {
			t.Fatal("old output request published", scenario, err)
		}
	}
}

func TestCommandOutputQueriesDoNotAdvanceTheirOwnModelToken(t *testing.T) {
	a := outputCommandFixture(t)
	before := a.UIState()
	for range 4 {
		if next := a.UIState(); next.Token != before.Token || next.CommandOutput.ProjectionToken != before.CommandOutput.ProjectionToken {
			t.Fatal("pure query invalidated its own result")
		}
	}
	// Displaying ui.state omits only its own runtime output token, just as it
	// omits its own reader mount; external observations still include that token.
	a.setCommandPanelResult(a.ExecuteUICommand(a.pageCommandRequest("ui.state", "{}")))
	var shown struct {
		Data UIStateSnapshot `json:"data"`
	}
	if json.Unmarshal([]byte(a.commandPanel.JSON()), &shown) != nil || shown.Data.CommandOutput.ProjectionToken != "" || a.UIState().CommandOutput.ProjectionToken == "" {
		t.Fatal("self-referential output token or missing external CAS")
	}
}
