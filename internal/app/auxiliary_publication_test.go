package app

import (
	"context"
	"errors"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/panels"
	"xggit/internal/operation"
)

func TestAuxiliaryPublicationRejectsMissingTerminalAndForeignExecutionBeforeCallbacks(t *testing.T) {
	for _, scenario := range []string{"missing", "missing-kernel", "terminal", "canceled", "wrong-request", "wrong-command", "missing-intent", "missing-kind", "missing-swap", "closing"} {
		t.Run(scenario, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			v, err := a.resolvePanelClose(panels.CloseRequest{Panel: "message"}, false)
			if err != nil {
				t.Fatal(err)
			}
			e, err := a.newAuxiliaryExecution(cmdexec.Result{RequestID: operation.Token(), CommandID: "panel.close"}, v)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Kernel.Cancel("fixture_done", "done")
			calls := 0
			v.changed = true
			v.validate = func() error { calls++; return nil }
			v.persist = func() error { calls++; return nil }
			v.swap = func() { calls++; a.messagePanel = a.messagePanel.WithOpen(true) }
			target := e
			switch scenario {
			case "missing":
				target = nil
			case "missing-kernel":
				target = &cmdexec.Execution{}
			case "terminal":
				e.Kernel.FinishBody(nil)
			case "canceled":
				e.Kernel.Cancel("user_canceled", "canceled")
			case "wrong-request":
				e.Result.RequestID = "foreign"
			case "wrong-command":
				e.Result.CommandID = "foreign"
			case "missing-intent":
				v = nil
			case "missing-kind":
				v.kind = ""
			case "missing-swap":
				v.swap = nil
			case "closing":
				a.closing = true
			}
			if err := a.publishAuxiliary(target, v); err == nil || calls != 0 || a.messagePanel.Open() || len(e.Kernel.Result.Receipts) != 0 {
				t.Fatal("invalid publication executed callbacks", scenario, err, calls)
			}
		})
	}
}

func TestAuxiliaryPublicationKeepsPreparationAndSaveFailureBeforeStateSwap(t *testing.T) {
	for _, stage := range []string{"validation", "save", "undeclared", "companion-save"} {
		t.Run(stage, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			v, err := a.resolvePanelClose(panels.CloseRequest{Panel: "message"}, false)
			if err != nil {
				t.Fatal(err)
			}
			e, err := a.newAuxiliaryExecution(cmdexec.Result{RequestID: operation.Token(), CommandID: "panel.close"}, v)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Kernel.Cancel("fixture_done", "done")
			v.changed = true
			persisted, swapped := false, false
			if stage == "companion-save" {
				v.source = "message"
			}
			if stage == "undeclared" {
				c := cmdkernel.ResultContract{Effects: []string{"panel.opened"}}.Bind("panel.close", nil)
				e.Kernel.EffectContract = &c
			}
			v.validate = func() error {
				if stage == "validation" {
					return errors.New("stale prepared owner")
				}
				return nil
			}
			v.persist = func() error { persisted = true; return errors.New("save failed") }
			v.swap = func() { swapped = true }
			if err := a.publishAuxiliary(e, v); err == nil || swapped || len(e.Kernel.Result.Receipts) != 0 || persisted != (stage == "save") {
				t.Fatal("failed publication changed model or fabricated effects", stage, err)
			}
		})
	}
}

func TestAuxiliaryAttachedCloseNeedsExplicitExecutionEvenWhenUnrelatedRootIsActive(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.messagePanel = a.messagePanel.WithOpen(true)
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: "unrelated-root", CommandID: "unrelated"})
	if err != nil {
		t.Fatal(err)
	}
	defer k.Cancel("fixture_done", "done")
	a.commands.active = &cmdexec.Execution{Kernel: k, Result: cmdexec.Result{RequestID: "unrelated-root", CommandID: "unrelated"}}
	defer func() { a.commands.active = nil }()
	if err := a.coordinatePanelClose(nil, "message"); err == nil || !a.messagePanel.Open() || len(k.Result.Receipts) != 0 {
		t.Fatal("missing original execution borrowed active root", err)
	}
}
